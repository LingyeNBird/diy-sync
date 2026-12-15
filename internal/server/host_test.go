package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fdsync/internal/protocol"
)

func newHostTestServer(t *testing.T, hostToken string) (*Server, http.Handler, http.Handler) {
	t.Helper()
	dir := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv, err := New(Config{
		Listen:      "127.0.0.1:7443",
		PanelListen: "127.0.0.1:7444",
		Token:       "shared-secret",
		PlainHTTP:   true,
		DataDir:     dir,
		HostToken:   hostToken,
	}, log)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv, srv.PanelHandler(), srv.Handler()
}

func doReq(h http.Handler, method, target string, body any, headers map[string]string, remoteAddr string) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, target, rd)
	req.Host = "127.0.0.1:7444"
	if remoteAddr != "" {
		req.RemoteAddr = remoteAddr
	} else {
		req.RemoteAddr = "127.0.0.1:54321"
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHostTokenAuthAndIssueCredentials(t *testing.T) {
	const tok = "host-secret-token-123"
	_, panel, syncAPI := newHostTestServer(t, tok)

	// Without token -> 401 on /api/overview, 403 on /api/host/*
	if rec := doReq(panel, "GET", "/api/overview", nil, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without host token, got %d", rec.Code)
	}
	if rec := doReq(panel, "POST", "/api/host/issue-credentials", map[string]any{"name": "Ubuntu"}, nil, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without host token, got %d", rec.Code)
	}
	// Non-loopback even with valid token -> rejected
	if rec := doReq(panel, "GET", "/api/overview", nil, map[string]string{hostTokenHeader: tok}, "192.168.1.50:54321"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 from non-loopback, got %d", rec.Code)
	}
	// Valid loopback + host token -> 200 without cookie/CSRF
	if rec := doReq(panel, "GET", "/api/overview", nil, map[string]string{hostTokenHeader: tok}, ""); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with host token, got %d: %s", rec.Code, rec.Body.String())
	}

	// Issue credentials for Ubuntu-24.04
	rec := doReq(panel, "POST", "/api/host/issue-credentials", map[string]any{
		"name":        "Ubuntu Work",
		"wslInstance": "Ubuntu-24.04",
		"distro":      "Ubuntu 24.04 LTS",
	}, map[string]string{hostTokenHeader: tok}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("issue-credentials failed: %d %s", rec.Code, rec.Body.String())
	}
	var issued struct {
		Device       string `json:"device"`
		RefreshToken string `json:"refreshToken"`
		WSLInstance  string `json:"wslInstance"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &issued); err != nil {
		t.Fatalf("decode issued: %v", err)
	}
	if issued.Device == "" || issued.RefreshToken == "" || issued.WSLInstance != "Ubuntu-24.04" {
		t.Fatalf("unexpected issued payload: %+v", issued)
	}

	// Re-issuing for the same wslInstance reuses the same device ID
	rec2 := doReq(panel, "POST", "/api/host/issue-credentials", map[string]any{
		"name":        "Ubuntu Work",
		"wslInstance": "Ubuntu-24.04",
	}, map[string]string{hostTokenHeader: tok}, "")
	if rec2.Code != http.StatusOK {
		t.Fatalf("re-issue failed: %d", rec2.Code)
	}
	var issued2 struct {
		Device       string `json:"device"`
		RefreshToken string `json:"refreshToken"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &issued2)
	if issued2.Device != issued.Device {
		t.Fatalf("expected same device ID %q, got %q", issued.Device, issued2.Device)
	}

	// Refresh token works against sync API /api/v1/token
	tokRec := doReq(syncAPI, "POST", protocol.APIPrefix+"/token", protocol.RefreshRequest{RefreshToken: issued2.RefreshToken}, nil, "")
	if tokRec.Code != http.StatusOK {
		t.Fatalf("token exchange failed: %d %s", tokRec.Code, tokRec.Body.String())
	}
	var toks protocol.Tokens
	_ = json.Unmarshal(tokRec.Body.Bytes(), &toks)
	if toks.AccessToken == "" || toks.Device != issued.Device {
		t.Fatalf("unexpected tokens: %+v", toks)
	}

	// Overview exposes wslInstance
	ov := doReq(panel, "GET", "/api/overview", nil, map[string]string{hostTokenHeader: tok}, "")
	if !strings.Contains(ov.Body.String(), `"wslInstance":"Ubuntu-24.04"`) {
		t.Fatalf("overview missing wslInstance: %s", ov.Body.String())
	}
}

func TestInstanceNoteIsolationAndLifecycle(t *testing.T) {
	const tok = "host-secret-notes"
	srv, panel, syncAPI := newHostTestServer(t, tok)
	hostHdr := map[string]string{hostTokenHeader: tok}

	// Register two WSL instances A and B
	issue := func(inst string) (devID, accessTok string) {
		r := doReq(panel, "POST", "/api/host/issue-credentials", map[string]any{"name": inst, "wslInstance": inst}, hostHdr, "")
		if r.Code != http.StatusOK {
			t.Fatalf("issue %s: %d", inst, r.Code)
		}
		var out struct {
			Device       string `json:"device"`
			RefreshToken string `json:"refreshToken"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		tr := doReq(syncAPI, "POST", protocol.APIPrefix+"/token", protocol.RefreshRequest{RefreshToken: out.RefreshToken}, nil, "")
		var toks protocol.Tokens
		_ = json.Unmarshal(tr.Body.Bytes(), &toks)
		return out.Device, toks.AccessToken
	}
	devA, tokA := issue("Ubuntu-A")
	devB, tokB := issue("Ubuntu-B")
	hdrA := map[string]string{"Authorization": "Bearer " + tokA}
	hdrB := map[string]string{"Authorization": "Bearer " + tokB}

	// Client A creates default note -> instance-scoped to devA
	rA := doReq(syncAPI, "POST", protocol.APIPrefix+"/notes", protocol.NoteCreate{Title: "A-Private", Text: "secret A"}, hdrA, "")
	if rA.Code != http.StatusOK {
		t.Fatalf("create note A: %d %s", rA.Code, rA.Body.String())
	}
	var noteA protocol.Note
	_ = json.Unmarshal(rA.Body.Bytes(), &noteA)
	if noteA.Scope != protocol.NoteScopeInstance || noteA.OwnerDevice != devA {
		t.Fatalf("expected instance scope owned by %s, got scope=%q owner=%q", devA, noteA.Scope, noteA.OwnerDevice)
	}

	// Client A creates a global note -> visible to both A and B
	rG := doReq(syncAPI, "POST", protocol.APIPrefix+"/notes", protocol.NoteCreate{Title: "Shared", Text: "shared", Scope: protocol.NoteScopeGlobal}, hdrA, "")
	if rG.Code != http.StatusOK {
		t.Fatalf("create global note: %d %s", rG.Code, rG.Body.String())
	}
	var noteG protocol.Note
	_ = json.Unmarshal(rG.Body.Bytes(), &noteG)
	if noteG.Scope != protocol.NoteScopeGlobal || noteG.OwnerDevice != "" {
		t.Fatalf("expected global scope, got %+v", noteG)
	}

	// Client B creates its own instance note
	rB := doReq(syncAPI, "POST", protocol.APIPrefix+"/notes", protocol.NoteCreate{Title: "B-Private", Text: "secret B"}, hdrB, "")
	if rB.Code != http.StatusOK {
		t.Fatalf("create note B: %d", rB.Code)
	}
	var noteB protocol.Note
	_ = json.Unmarshal(rB.Body.Bytes(), &noteB)

	// Client B lists notes: sees Shared + B-Private, NEVER A-Private
	listB := doReq(syncAPI, "GET", protocol.APIPrefix+"/notes", nil, hdrB, "")
	var nlB protocol.NoteList
	_ = json.Unmarshal(listB.Body.Bytes(), &nlB)
	for _, n := range nlB.Notes {
		if n.ID == noteA.ID {
			t.Fatalf("client B leaked client A's instance note %s", noteA.ID)
		}
	}
	if len(nlB.Notes) != 2 {
		t.Fatalf("expected 2 notes for B (global + own), got %d", len(nlB.Notes))
	}

	// Client B trying to GET/PATCH/DELETE A's note -> 404
	if rec := doReq(syncAPI, "GET", protocol.APIPrefix+"/notes/"+noteA.ID, nil, hdrB, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-instance GET, got %d", rec.Code)
	}
	txt := "hacked"
	if rec := doReq(syncAPI, "PATCH", protocol.APIPrefix+"/notes/"+noteA.ID, protocol.NoteUpdate{Append: &txt}, hdrB, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-instance PATCH, got %d", rec.Code)
	}
	if rec := doReq(syncAPI, "DELETE", protocol.APIPrefix+"/notes/"+noteA.ID, nil, hdrB, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-instance DELETE, got %d", rec.Code)
	}

	// Client A filter ?scope=instance sees only A-Private
	listAInst := doReq(syncAPI, "GET", protocol.APIPrefix+"/notes?scope=instance", nil, hdrA, "")
	var nlAInst protocol.NoteList
	_ = json.Unmarshal(listAInst.Body.Bytes(), &nlAInst)
	if len(nlAInst.Notes) != 1 || nlAInst.Notes[0].ID != noteA.ID {
		t.Fatalf("expected only noteA for ?scope=instance, got %+v", nlAInst.Notes)
	}

	// Panel filter ?wslInstance=Ubuntu-A sees only A-Private
	pList := doReq(panel, "GET", "/api/notes?wslInstance=Ubuntu-A", nil, hostHdr, "")
	var pRes struct {
		Notes []panelNote `json:"notes"`
	}
	_ = json.Unmarshal(pList.Body.Bytes(), &pRes)
	if len(pRes.Notes) != 1 || pRes.Notes[0].ID != noteA.ID {
		t.Fatalf("expected only noteA for panel ?wslInstance=Ubuntu-A, got %+v", pRes.Notes)
	}

	// Desktop windows: all 3 open initially; stopping Ubuntu-A hides noteA without losing Open=true
	if got := len(srv.NoteWindows()); got != 3 {
		t.Fatalf("expected 3 desktop windows, got %d", got)
	}
	stStop := doReq(panel, "POST", "/api/host/instance-state", map[string]any{"wslInstance": "Ubuntu-A", "running": false}, hostHdr, "")
	if stStop.Code != http.StatusOK {
		t.Fatalf("instance-state stop failed: %d %s", stStop.Code, stStop.Body.String())
	}
	wins := srv.NoteWindows()
	if len(wins) != 2 {
		t.Fatalf("expected 2 desktop windows after stopping Ubuntu-A, got %d", len(wins))
	}
	for _, w := range wins {
		if w.ID == noteA.ID {
			t.Fatalf("noteA window should be hidden while Ubuntu-A is stopped")
		}
	}
	// Starting Ubuntu-A restores noteA window automatically
	_ = doReq(panel, "POST", "/api/host/instance-state", map[string]any{"wslInstance": "Ubuntu-A", "running": true}, hostHdr, "")
	if got := len(srv.NoteWindows()); got != 3 {
		t.Fatalf("expected 3 desktop windows after starting Ubuntu-A, got %d", got)
	}
	_ = devB
}

func TestGlobalSSEAndNotify(t *testing.T) {
	const tok = "host-secret-sse"
	srv, panel, syncAPI := newHostTestServer(t, tok)
	hostHdr := map[string]string{hostTokenHeader: tok}

	// Pair a client
	r := doReq(panel, "POST", "/api/host/issue-credentials", map[string]any{"name": "DevBox", "wslInstance": "Ubuntu-Dev"}, hostHdr, "")
	var issued struct {
		RefreshToken string `json:"refreshToken"`
	}
	_ = json.Unmarshal(r.Body.Bytes(), &issued)
	tr := doReq(syncAPI, "POST", protocol.APIPrefix+"/token", protocol.RefreshRequest{RefreshToken: issued.RefreshToken}, nil, "")
	var toks protocol.Tokens
	_ = json.Unmarshal(tr.Body.Bytes(), &toks)

	// Connect to GET /api/events via live httptest.Server
	ts := httptest.NewServer(panel)
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/events", nil)
	req.Header.Set(hostTokenHeader, tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE connect: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status: %d", resp.StatusCode)
	}

	gotEvent := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") || strings.HasPrefix(line, "data: ") {
				gotEvent <- line
			}
		}
	}()

	// Wait for ready
	select {
	case line := <-gotEvent:
		if line != "event: ready" {
			t.Fatalf("expected event: ready, got %q", line)
		}
	case <-ctx.Done():
		t.Fatalf("timed out waiting for SSE ready")
	}

	// Send notification via POST /api/v1/notify
	nRec := doReq(syncAPI, "POST", protocol.APIPrefix+"/notify", protocol.NotifyRequest{
		Title: "Build Done",
		Body:  "All 154 tests passed",
		Level: "success",
	}, map[string]string{"Authorization": "Bearer " + toks.AccessToken}, "")
	if nRec.Code != http.StatusOK {
		t.Fatalf("notify failed: %d %s", nRec.Code, nRec.Body.String())
	}

	// Expect notify event on SSE stream
	seenNotify := false
	for !seenNotify {
		select {
		case line := <-gotEvent:
			if strings.Contains(line, `"type":"notify"`) && strings.Contains(line, "All 154 tests passed") && strings.Contains(line, "Ubuntu-Dev") {
				seenNotify = true
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for notify SSE event")
		}
	}

	// Empty notify rejected
	if bad := doReq(syncAPI, "POST", protocol.APIPrefix+"/notify", protocol.NotifyRequest{}, map[string]string{"Authorization": "Bearer " + toks.AccessToken}, ""); bad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty notify, got %d", bad.Code)
	}
	_ = srv
}
