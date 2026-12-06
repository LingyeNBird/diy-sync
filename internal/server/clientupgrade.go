package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"fdsync/internal/protocol"
	"fdsync/internal/update"
)

// clientUpgradeTimeout covers the client's download from GitHub.
const clientUpgradeTimeout = 5 * time.Minute

// clientUpgrades are the connections upgrading right now (one at a time each).
type clientUpgrades struct {
	mu  sync.Mutex
	ids map[string]bool
}

func (u *clientUpgrades) running(id string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.ids[id]
}

func (u *clientUpgrades) begin(id string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.ids[id] {
		return false
	}
	if u.ids == nil {
		u.ids = map[string]bool{}
	}
	u.ids[id] = true
	return true
}

func (u *clientUpgrades) end(id string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.ids, id)
}

// apiClientUpgrade (panel) has a connection's daemon install this server's
// version and restart. The client downloads the release itself and checks
// it against SHA256SUMS, like `fdsync upgrade`.
func (s *Server) apiClientUpgrade(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var d *Device
	for _, x := range s.reg.list() {
		if x.ID == id && !x.Revoked {
			d = &x
			break
		}
	}
	switch {
	case d == nil:
		writeErr(w, http.StatusNotFound, errors.New("no such connection"))
		return
	case time.Since(d.LastSeen) >= onlineWindow:
		writeErr(w, http.StatusConflict, errors.New("the client is offline"))
		return
	case !slices.Contains(d.Caps, protocol.CapUpgrade):
		writeErr(w, http.StatusBadRequest, errors.New("this client can't upgrade from the panel: run `fdsync upgrade` on it"))
		return
	case !update.Newer(update.Version, d.Version):
		writeErr(w, http.StatusBadRequest, fmt.Errorf("the client (%s) is not older than the server (%s)", d.Version, update.Version))
		return
	}
	if !s.upgs.begin(id) {
		writeErr(w, http.StatusConflict, errors.New("an upgrade of this client is already running"))
		return
	}
	defer s.upgs.end(id)

	s.log.Info("upgrading a client", "connection", id, "from", d.Version, "to", update.Version)
	a, err := s.broker.askWait(r.Context(), id, protocol.Request{Kind: protocol.ReqUpgrade, Version: update.Version}, clientUpgradeTimeout)
	if err != nil {
		s.ev.add(Event{Kind: "pair", Admin: true, Level: "warn", ConnectionID: id, Code: "clientUpgradeFailed",
			Params: map[string]any{"name": d.Name, "to": update.Version, "error": err.Error()}})
		code := http.StatusBadGateway
		if errors.Is(err, errNoAnswer) {
			code = http.StatusGatewayTimeout
		}
		writeErr(w, code, err)
		return
	}
	var res protocol.UpgradeResult
	if err := json.Unmarshal(a.body, &res); err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("bad answer from the client: %w", err))
		return
	}
	s.ev.add(Event{Kind: "pair", Admin: true, ConnectionID: id, Code: "clientUpgraded",
		Params: map[string]any{"name": d.Name, "from": res.From, "to": res.To}})
	writeJSON(w, res)
}
