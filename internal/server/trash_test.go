package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fdsync/internal/protocol"
)

func TestTrashEmpty(t *testing.T) {
	const tok = "host-secret-token-123"
	srv, panel, _ := newHostTestServer(t, tok)
	auth := map[string]string{hostTokenHeader: tok}
	post := func(body any) (int, string) {
		rec := doReq(panel, "POST", "/api/trash/empty", body, auth, "")
		return rec.Code, rec.Body.String()
	}

	// Windows: everything in the server's trash goes, of every folder.
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644)
		if err := srv.trash.For("f1").Put(root, name); err != nil {
			t.Fatal(err)
		}
	}
	code, body := post(map[string]any{"side": "windows"})
	var res protocol.TrashEmptied
	if code != http.StatusOK || json.Unmarshal([]byte(body), &res) != nil || res.Files != 2 || res.Bytes == 0 {
		t.Fatalf("windows: %d %s", code, body)
	}
	if srv.trash.Size() != 0 || len(srv.trash.For("f1").List()) != 0 {
		t.Fatal("the Windows trash was not emptied")
	}

	if code, body := post(map[string]any{"side": "mars"}); code != http.StatusBadRequest {
		t.Errorf("bad side: %d %s", code, body)
	}
	if code, body := post(map[string]any{"side": "wsl", "connection": "nope"}); code != http.StatusNotFound {
		t.Errorf("unknown connection: %d %s", code, body)
	}
	if _, ok := srv.reg.devs["nope"]; ok {
		t.Error("looking a connection up created it")
	}

	// A connection online but without CapTrashEmpty (an older fdsync), then offline.
	srv.reg.mu.Lock()
	d := srv.reg.get("c1")
	d.LastSeen = time.Now()
	d.Caps = []string{protocol.CapUpgrade}
	srv.reg.mu.Unlock()
	if code, body := post(map[string]any{"side": "wsl", "connection": "c1"}); code != http.StatusBadRequest {
		t.Errorf("old client: %d %s", code, body)
	}
	srv.reg.mu.Lock()
	d.LastSeen = time.Now().Add(-2 * onlineWindow)
	d.Caps = []string{protocol.CapTrashEmpty}
	srv.reg.mu.Unlock()
	if code, body := post(map[string]any{"side": "wsl", "connection": "c1"}); code != http.StatusConflict {
		t.Errorf("offline client: %d %s", code, body)
	}

	// Without the host token: refused.
	if rec := doReq(panel, "POST", "/api/trash/empty", map[string]any{"side": "windows"}, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d", rec.Code)
	}
}
