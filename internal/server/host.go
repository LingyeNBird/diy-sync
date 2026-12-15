package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
)

// Host-only API endpoints (require loopback + X-Host-Token matching Config.HostToken).
// Used by trusted local host applications such as wsl-coding-env-manager.

type hostIssueCredentialsReq struct {
	DeviceID    string `json:"deviceId,omitempty"`
	Name        string `json:"name"`
	WSLInstance string `json:"wslInstance,omitempty"`
	Distro      string `json:"distro,omitempty"`
	ViaGateway  *bool  `json:"viaGateway,omitempty"`
	ServerURL   string `json:"serverUrl,omitempty"`
}

type hostCredentials struct {
	Server       string `json:"server"`
	Fingerprint  string `json:"fingerprint"`
	Device       string `json:"device"`
	Name         string `json:"name"`
	RefreshToken string `json:"refreshToken"`
	ViaGateway   bool   `json:"viaGateway,omitempty"`
}

func randomDeviceID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "wsl-" + hex.EncodeToString(b)
}

func (s *Server) syncListenPort() string {
	s.cfgMu.Lock()
	listen := s.cfg.Listen
	s.cfgMu.Unlock()
	if listen == "" {
		return "7443"
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		return "7443"
	}
	return port
}

// apiHostIssueCredentials issues paired credentials directly for a local WSL
// instance without requiring manual user-code entry.
func (s *Server) apiHostIssueCredentials(w http.ResponseWriter, r *http.Request) {
	var req hostIssueCredentialsReq
	if !decode(w, r, &req) {
		return
	}
	wslInst := strings.TrimSpace(req.WSLInstance)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = wslInst
	}
	if name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name or wslInstance is required"))
		return
	}
	if len(name) > 80 {
		writeErr(w, http.StatusBadRequest, errors.New("name is too long"))
		return
	}

	devID := strings.TrimSpace(req.DeviceID)
	if devID == "" && wslInst != "" {
		if existing, ok := s.reg.findByWSLInstance(wslInst); ok {
			devID = existing.ID
		}
	}
	if devID == "" {
		devID = randomDeviceID()
	}
	if !validDevice.MatchString(devID) || devID == s.device {
		writeErr(w, http.StatusBadRequest, errors.New("invalid deviceId"))
		return
	}

	refresh := secret()
	distro := strings.TrimSpace(req.Distro)
	s.reg.pairWithInstance(devID, name, distro, wslInst, "127.0.0.1", hashToken(refresh))
	s.ev.add(Event{Kind: "pair", Admin: true, ConnectionID: devID, Code: "pairApproved",
		Params: map[string]any{"name": name}})

	viaGateway := true
	if req.ViaGateway != nil {
		viaGateway = *req.ViaGateway
	}
	serverURL := strings.TrimRight(strings.TrimSpace(req.ServerURL), "/")
	if serverURL == "" {
		scheme := "https"
		if s.fp == "" {
			scheme = "http"
		}
		serverURL = scheme + "://127.0.0.1:" + s.syncListenPort()
	}

	creds := hostCredentials{
		Server:       serverURL,
		Fingerprint:  s.fp,
		Device:       devID,
		Name:         name,
		RefreshToken: refresh,
		ViaGateway:   viaGateway,
	}
	s.events.publish("overview", map[string]any{"reason": "host-pair", "deviceId": devID})
	writeJSON(w, map[string]any{
		"device":       devID,
		"name":         name,
		"wslInstance":  wslInst,
		"fingerprint":  s.fp,
		"server":       serverURL,
		"refreshToken": refresh,
		"viaGateway":   viaGateway,
		"credentials":  creds,
	})
}

type hostInstanceStateReq struct {
	WSLInstance string `json:"wslInstance,omitempty"`
	DeviceID    string `json:"deviceId,omitempty"`
	Running     bool   `json:"running"`
}

// apiHostInstanceState tells fdsync-server when a WSL instance starts or stops
// so instance-scoped desktop sticky notes are hidden/restored and offline
// status updates immediately.
func (s *Server) apiHostInstanceState(w http.ResponseWriter, r *http.Request) {
	var req hostInstanceStateReq
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.WSLInstance) == "" && strings.TrimSpace(req.DeviceID) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("wslInstance or deviceId is required"))
		return
	}
	ids := s.reg.resolveDevices(strings.TrimSpace(req.DeviceID), strings.TrimSpace(req.WSLInstance))
	changed := 0
	for _, id := range ids {
		if s.notes.setDeviceSuspended(id, !req.Running) {
			changed++
		}
		if !req.Running {
			s.reg.markOffline(id)
		}
	}
	s.events.publish("overview", map[string]any{
		"reason":      "instance-state",
		"wslInstance": req.WSLInstance,
		"running":     req.Running,
	})
	writeJSON(w, map[string]any{
		"devices": ids,
		"running": req.Running,
		"changed": changed,
	})
}

// apiHostShutdown asks the server to shut down gracefully.
func (s *Server) apiHostShutdown(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
	if s.cfg.Shutdown != nil {
		go s.cfg.Shutdown()
	}
}
