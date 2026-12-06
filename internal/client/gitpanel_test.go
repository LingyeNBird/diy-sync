package client

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fdsync/internal/gitstore"
	"fdsync/internal/protocol"
)

// `fdsync repo drop` waits for the admin: approve wakes the waiting client,
// deny ends it, and other connections can't read someone else's request.
func TestGitDropNeedsApproval(t *testing.T) {
	e := newEnv(t, "a/")
	p := newPanel(t, e)
	p.login()
	c1, c2 := e.client().c, e.client().c
	ctx := context.Background()

	t1, err := c1.GitDropStart(ctx, protocol.GitDropRequest{Path: "/home/u/proj", Managed: true, Branch: "main", Commits: 17, Bytes: 4 << 20})
	if err != nil || t1.State != "pending" || t1.Code == "" {
		t.Fatalf("start: %+v %v", t1, err)
	}
	var ov struct {
		GitDrops []struct{ ID, Code, ConnectionID, Path string } `json:"gitDrops"`
	}
	p.call("GET", "/api/overview", nil, &ov)
	if len(ov.GitDrops) != 1 || ov.GitDrops[0].ID != t1.ID || ov.GitDrops[0].ConnectionID != c1.Device || ov.GitDrops[0].Code != t1.Code {
		t.Fatalf("panel sees %+v", ov.GitDrops)
	}
	if _, err := c2.GitDropWait(ctx, t1.ID); err == nil {
		t.Fatal("another connection read the request")
	}

	got := make(chan protocol.GitDropTicket, 1)
	go func() {
		w, err := c1.GitDropWait(ctx, t1.ID) // long poll: returns when answered
		if err != nil {
			t.Error(err)
		}
		got <- w
	}()
	time.Sleep(200 * time.Millisecond)
	if code, _, b := p.call("POST", "/api/git-drops/"+t1.ID+"/approve", nil, nil); code != 204 {
		t.Fatalf("approve: %d %s", code, b)
	}
	select {
	case w := <-got:
		if w.State != "approved" {
			t.Fatalf("after approve: %+v", w)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting client was not woken")
	}
	if code, _, _ := p.call("POST", "/api/git-drops/"+t1.ID+"/approve", nil, nil); code != 404 {
		t.Fatalf("approved twice: %d", code)
	}
	p.call("GET", "/api/overview", nil, &ov)
	if len(ov.GitDrops) != 0 {
		t.Fatalf("still pending: %+v", ov.GitDrops)
	}

	t2, _ := c1.GitDropStart(ctx, protocol.GitDropRequest{Path: "/home/u/other", Commits: 1})
	p.call("POST", "/api/git-drops/"+t2.ID+"/deny", nil, nil)
	if w, err := c1.GitDropWait(ctx, t2.ID); err != nil || w.State != "denied" {
		t.Fatalf("after deny: %+v %v", w, err)
	}
	if _, err := c1.GitDropStart(ctx, protocol.GitDropRequest{Path: "relative/path"}); err == nil {
		t.Fatal("accepted a relative path")
	}
}

// The panel reads a taken-over project's repository on demand, and only
// for projects in the registry.
func TestGitInfoOnDemand(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // not the user's fdsync git config (its user.name would win)
	e := newEnv(t, "a/")
	p := newPanel(t, e)
	p.login()
	c := e.client().c
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.ServeRequests(ctx)

	wt, _ := gitstore.Canonical(t.TempDir())
	repo := gitstore.Repo{WorkTree: wt, GitDir: filepath.Join(t.TempDir(), "r.git")}
	run := func(args ...string) {
		t.Helper()
		if _, err := gitstore.Git(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Info Tester")
	run("config", "user.email", "t@example.invalid")
	run("remote", "add", "origin", "https://someone:ghp_SECRET@github.com/o/r.git")
	os.WriteFile(filepath.Join(wt, "a.txt"), []byte("x"), 0o644)
	run("add", "a.txt")
	run("commit", "-qm", "first commit")
	os.WriteFile(filepath.Join(wt, "b.txt"), []byte("y"), 0o644)
	if err := gitstore.Register(repo); err != nil {
		t.Fatal(err)
	}

	code, _, b := p.call("GET", "/api/connections/"+c.Device+"/git?path="+wt, nil, nil)
	if code != 200 {
		t.Fatalf("git info: %d %s", code, b)
	}
	var info protocol.GitInfo
	json.Unmarshal(b, &info)
	if info.Branch != "main" || len(info.Commits) != 1 || info.Commits[0].Subject != "first commit" ||
		info.Commits[0].Author != "Info Tester" || info.Changed != 1 {
		t.Fatalf("info = %+v", info)
	}
	if len(info.Remotes) != 1 || info.Remotes[0].URL != "https://github.com/o/r.git" || strings.Contains(string(b), "SECRET") {
		t.Fatalf("remote not cleaned: %s", b)
	}
	if code, _, _ := p.call("GET", "/api/connections/"+c.Device+"/git?path="+filepath.Dir(wt), nil, nil); code == 200 {
		t.Fatal("answered for a folder that is not taken over")
	}
}
