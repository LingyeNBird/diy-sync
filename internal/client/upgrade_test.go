package client

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"fdsync/internal/protocol"
	"fdsync/internal/update"
)

// The panel's Update button: the server asks the daemon to install the
// server's version; the daemon restarts only after its answer went out.
func TestPanelUpgradesClient(t *testing.T) {
	old := update.Version
	update.Version = "1.5.0" // the server's version
	t.Cleanup(func() { update.Version = old })

	e := newEnv(t, "a/")
	p := newPanel(t, e)
	p.login()
	c := e.client().c
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.ServeRequests(ctx)
	upgrade := func() (int, string) {
		t.Helper()
		code, _, b := p.call("POST", "/api/connections/"+c.Device+"/upgrade", nil, nil)
		return code, string(b)
	}
	conn := func() (canUpgrade bool) {
		t.Helper()
		var ov struct {
			Connections []struct {
				ID         string
				CanUpgrade bool `json:"canUpgrade"`
			} `json:"connections"`
		}
		p.call("GET", "/api/overview", nil, &ov)
		for _, x := range ov.Connections {
			if x.ID == c.Device {
				return x.CanUpgrade
			}
		}
		t.Fatal("connection not listed")
		return false
	}

	// An older client (no CapUpgrade) keeps the copy-the-command button.
	c.Info.Version = "1.4.0"
	if err := c.Hello(ctx); err != nil {
		t.Fatal(err)
	}
	if conn() {
		t.Fatal("canUpgrade without the capability")
	}
	if code, b := upgrade(); code != 400 {
		t.Fatalf("without the capability: %d %s", code, b)
	}

	var asked []string
	restarted := make(chan struct{})
	fail := errors.New("cannot replace /usr/bin/fdsync: permission denied")
	c.OnUpgrade = func(_ context.Context, v string) (string, func(), error) {
		asked = append(asked, v)
		if len(asked) == 1 {
			return "", nil, fail
		}
		return c.Info.Version, func() { close(restarted) }, nil
	}
	c.Info.Caps = []string{protocol.CapUpgrade}
	c.Hello(ctx)
	if !conn() {
		t.Fatal("canUpgrade false with the capability")
	}

	if code, b := upgrade(); code != 502 || !strings.Contains(b, "permission denied") {
		t.Fatalf("failed upgrade: %d %s", code, b)
	}
	select {
	case <-restarted:
		t.Fatal("restarted after a failed upgrade")
	default:
	}

	code, _, b := p.call("POST", "/api/connections/"+c.Device+"/upgrade", nil, nil)
	var res protocol.UpgradeResult
	json.Unmarshal(b, &res)
	if code != 200 || res.From != "1.4.0" || res.To != "1.5.0" {
		t.Fatalf("upgrade: %d %s", code, b)
	}
	select {
	case <-restarted:
	case <-time.After(5 * time.Second):
		t.Fatal("not restarted")
	}
	if len(asked) != 2 || asked[1] != "1.5.0" {
		t.Fatalf("asked for %v", asked)
	}

	var act []struct{ Code string }
	p.call("GET", "/api/activity", nil, &act)
	var codes []string
	for _, ev := range act {
		codes = append(codes, ev.Code)
	}
	all := strings.Join(codes, " ")
	if !strings.Contains(all, "clientUpgraded") || !strings.Contains(all, "clientUpgradeFailed") {
		t.Fatalf("events: %v", codes)
	}

	// Up to date (or newer): nothing to do.
	c.Info.Version = "1.5.0"
	c.Hello(ctx)
	if code, b := upgrade(); code != 400 {
		t.Fatalf("same version: %d %s", code, b)
	}
	if code, _, _ := p.call("POST", "/api/connections/nobody/upgrade", nil, nil); code != 404 {
		t.Fatalf("unknown connection: %d", code)
	}
}
