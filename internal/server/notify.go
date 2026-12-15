package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"fdsync/internal/protocol"
)

const (
	maxNotifyTitleRunes = 120
	maxNotifyBodyRunes  = 1000
)

// NotifyEvent is published on GET /api/events when a WSL client calls POST /api/v1/notify.
type NotifyEvent struct {
	ID             string    `json:"id"`
	ConnectionID   string    `json:"connectionId"`
	ConnectionName string    `json:"connectionName"`
	WSLInstance    string    `json:"wslInstance,omitempty"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	Level          string    `json:"level"`
	At             time.Time `json:"at"`
}

func trimRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return string([]rune(s)[:max])
	}
	return s
}

// handleNotify (sync API): a WSL client sends a notification to Windows
// (native WinRT toast + host SSE event).
func (s *Server) handleNotify(w http.ResponseWriter, r *http.Request) {
	dev, ok := device(w, r)
	if !ok {
		return
	}
	var req protocol.NotifyRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	title := trimRunes(strings.ReplaceAll(req.Title, "\n", " "), maxNotifyTitleRunes)
	body := trimRunes(req.Body, maxNotifyBodyRunes)
	if title == "" && body == "" {
		writeErr(w, http.StatusBadRequest, errors.New("title or body is required"))
		return
	}
	level := strings.ToLower(strings.TrimSpace(req.Level))
	switch level {
	case "", "info":
		level = "info"
	case "success", "warn", "error":
	default:
		writeErr(w, http.StatusBadRequest, errors.New("level must be info, success, warn or error"))
		return
	}

	connName := s.reg.name(dev)
	wslInst := s.reg.wslInstance(dev)
	if title == "" {
		if wslInst != "" {
			title = wslInst
		} else {
			title = connName
		}
	}

	ev := NotifyEvent{
		ID:             newID(),
		ConnectionID:   dev,
		ConnectionName: connName,
		WSLInstance:    wslInst,
		Title:          title,
		Body:           body,
		Level:          level,
		At:             time.Now().UTC(),
	}

	// Show native Windows toast (best-effort; never fails the API call).
	if s.clipWin != nil {
		go s.clipWin.onWSLNotify(title, body, s.log)
	}
	s.ev.add(Event{
		Kind:         "notify",
		Level:        map[string]string{"warn": "warn", "error": "error"}[level],
		ConnectionID: dev,
		Code:         "notify",
		Params:       map[string]any{"name": connName, "title": title, "body": body, "level": level},
	})
	s.events.publish("notify", ev)
	writeJSON(w, ev)
}
