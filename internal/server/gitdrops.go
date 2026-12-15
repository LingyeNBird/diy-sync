package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"sync"
	"time"

	"fdsync/internal/protocol"
)

// `fdsync repo drop` deletes a project's git history on a client. The
// client asks first (POST /git/drops) and waits; the admin approves or
// denies in the panel. Requests live in memory for gitDropTTL.

const (
	gitDropTTL        = 10 * time.Minute
	maxGitDropsPerDev = 5
	maxGitDrops       = 20
)

// gitDrop is one request as the panel shows it.
type gitDrop struct {
	ID           string    `json:"id"`
	Code         string    `json:"code"`
	ConnectionID string    `json:"connectionId"`
	Path         string    `json:"path"`
	Managed      bool      `json:"managed"`
	Branch       string    `json:"branch,omitempty"`
	Commits      int       `json:"commits"`
	Bytes        int64     `json:"bytes"`
	Requested    time.Time `json:"requestedAt"`
	Expires      time.Time `json:"expiresAt"`
	state        string    // pending | approved | denied
	changed      chan struct{}
}

type gitDrops struct {
	mu sync.Mutex
	m  map[string]*gitDrop
}

func newGitDrops() *gitDrops { return &gitDrops{m: map[string]*gitDrop{}} }

func (g *gitDrops) gcLocked() {
	now := time.Now()
	for id, d := range g.m {
		// Kept a while after expiring, so a waiting client still reads the end state.
		if now.After(d.Expires.Add(time.Minute)) {
			delete(g.m, id)
		}
	}
}

func (d *gitDrop) stateAt(now time.Time) string {
	if d.state == "pending" && now.After(d.Expires) {
		return "expired"
	}
	return d.state
}

func (d *gitDrop) ticket() protocol.GitDropTicket {
	return protocol.GitDropTicket{ID: d.ID, Code: d.Code, State: d.stateAt(time.Now()), Expires: d.Expires}
}

// pending lists requests waiting for the admin, oldest first.
func (g *gitDrops) pending() []gitDrop {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.gcLocked()
	now := time.Now()
	out := []gitDrop{}
	for _, d := range g.m {
		if d.stateAt(now) == "pending" {
			out = append(out, *d)
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Requested.Before(out[j-1].Requested); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// handleGitDropStart (sync API): a client asks to delete a repository.
func (s *Server) handleGitDropStart(w http.ResponseWriter, r *http.Request) {
	dev, ok := device(w, r)
	if !ok {
		return
	}
	var req protocol.GitDropRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !path.IsAbs(req.Path) || len(req.Path) > 4096 {
		writeErr(w, http.StatusBadRequest, errors.New("path must be an absolute path"))
		return
	}
	g := s.drops
	g.mu.Lock()
	g.gcLocked()
	mine := 0
	for _, d := range g.m {
		if d.ConnectionID == dev && d.state == "pending" {
			mine++
		}
	}
	if mine >= maxGitDropsPerDev || len(g.m) >= maxGitDrops {
		g.mu.Unlock()
		writeErr(w, http.StatusTooManyRequests, errors.New("too many drop requests waiting; approve or deny them in the panel first"))
		return
	}
	now := time.Now()
	d := &gitDrop{ID: newID(), Code: userCode(), ConnectionID: dev, Path: req.Path, Managed: req.Managed,
		Branch: trimTo(req.Branch, 200), Commits: req.Commits, Bytes: req.Bytes,
		Requested: now, Expires: now.Add(gitDropTTL), state: "pending", changed: make(chan struct{})}
	g.m[d.ID] = d
	t := d.ticket()
	g.mu.Unlock()
	s.ev.add(Event{Kind: "git", Level: "warn", ConnectionID: dev, Path: d.Path, Code: "gitDropRequested",
		Params: map[string]any{"name": s.reg.name(dev), "path": d.Path, "code": d.Code, "commits": d.Commits}})
	s.events.publish("gitdrop", map[string]any{
		"action":       "requested",
		"id":           d.ID,
		"code":         d.Code,
		"connectionId": dev,
		"name":         s.reg.name(dev),
		"path":         d.Path,
		"branch":       d.Branch,
		"commits":      d.Commits,
	})
	writeJSON(w, t)
}

// handleGitDropWait (sync API): the requesting client waits for the answer.
func (s *Server) handleGitDropWait(w http.ResponseWriter, r *http.Request) {
	dev, ok := device(w, r)
	if !ok {
		return
	}
	g := s.drops
	g.mu.Lock()
	d := g.m[r.PathValue("id")]
	if d == nil || d.ConnectionID != dev {
		g.mu.Unlock()
		writeErr(w, http.StatusNotFound, errors.New("no such drop request (it may have expired)"))
		return
	}
	changed, t := d.changed, d.ticket()
	g.mu.Unlock()
	if t.State == "pending" {
		wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
		wait = min(max(wait, 0), 30)
		timer := time.NewTimer(min(time.Duration(wait)*time.Second, time.Until(t.Expires)+time.Second))
		select {
		case <-changed:
		case <-timer.C:
		case <-r.Context().Done():
		}
		timer.Stop()
		g.mu.Lock()
		t = d.ticket()
		g.mu.Unlock()
	}
	writeJSON(w, t)
}

// apiGitDropAnswer (panel): approve or deny a drop request.
func (s *Server) apiGitDropAnswer(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g := s.drops
		g.mu.Lock()
		d := g.m[r.PathValue("id")]
		ok := d != nil && d.stateAt(time.Now()) == "pending"
		if ok {
			d.state = map[bool]string{true: "approved", false: "denied"}[approve]
			close(d.changed)
		}
		g.mu.Unlock()
		if !ok {
			writeErr(w, http.StatusNotFound, errors.New("no pending drop request with this id (it may have expired)"))
			return
		}
		code := "gitDropDenied"
		if approve {
			code = "gitDropApproved"
		}
		s.ev.add(Event{Kind: "git", Admin: true, ConnectionID: d.ConnectionID, Path: d.Path, Code: code,
			Params: map[string]any{"name": s.reg.name(d.ConnectionID), "path": d.Path, "code": d.Code}})
		s.events.publish("gitdrop", map[string]any{"action": d.state, "id": d.ID, "code": d.Code})
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiGitInfo (panel): a taken-over project's repository, read on the client now.
func (s *Server) apiGitInfo(w http.ResponseWriter, r *http.Request) {
	a, err := s.broker.ask(r.Context(), r.PathValue("id"), protocol.Request{Kind: protocol.ReqGitInfo, Path: r.URL.Query().Get("path")})
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, errNoAnswer) {
			code = http.StatusGatewayTimeout
		}
		writeErr(w, code, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(a.body)
}
