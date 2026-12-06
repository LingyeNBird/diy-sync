package gitstore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fdsync/internal/protocol"
)

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("FDSYNC_GH", "")
}

func TestRegistryFindAndManaged(t *testing.T) {
	isolate(t)
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	nested := filepath.Join(proj, "libs", "inner")
	other := filepath.Join(base, "projX") // a prefix of nothing: not inside proj
	for _, d := range []string{nested, other} {
		os.MkdirAll(d, 0o755)
	}
	proj, _ = Canonical(proj)
	nested, _ = Canonical(nested)
	other, _ = Canonical(other)
	for _, wt := range []string{proj, nested, other} {
		if err := Register(Repo{WorkTree: wt, GitDir: GitDirFor(wt)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := Register(Repo{WorkTree: proj, GitDir: "x"}); err == nil {
		t.Fatal("registered the same folder twice")
	}
	if r, ok, _ := Find(filepath.Join(nested, "src")); !ok || r.WorkTree != nested {
		t.Fatalf("deepest match: %+v %v", r, ok)
	}
	if r, ok, _ := Find(filepath.Join(proj, "a")); !ok || r.WorkTree != proj {
		t.Fatalf("find in proj: %+v %v", r, ok)
	}
	if _, ok, _ := Find(base); ok {
		t.Fatal("found a project above every work tree")
	}
	got, err := Managed(proj)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".git", "libs/inner/.git"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Managed(proj) = %v, want %v", got, want)
	}
	if got, _ := Managed(base); len(got) != 3 {
		t.Fatalf("Managed(base) = %v", got)
	}
	if err := Unregister(nested); err != nil {
		t.Fatal(err)
	}
	if got, _ := Managed(proj); !reflect.DeepEqual(got, []string{".git"}) {
		t.Fatalf("after unregister: %v", got)
	}
	if !strings.HasPrefix(GitDirFor(proj), filepath.Join(Home(), "repos", "proj-")) {
		t.Fatalf("GitDirFor = %s", GitDirFor(proj))
	}
}

func TestGHAccountsNeverReadsTheToken(t *testing.T) {
	isolate(t)
	dir := GHConfigDir()
	os.MkdirAll(dir, 0o700)
	hosts := `github.com:
    users:
        alice:
            oauth_token: gho_SECRET1
        bob:
            oauth_token: gho_SECRET2
    git_protocol: https
    user: alice
    oauth_token: gho_SECRET1
ghe.example.com:
    user: carol
    oauth_token: gho_SECRET3
`
	os.WriteFile(filepath.Join(dir, "hosts.yml"), []byte(hosts), 0o600)
	bin := filepath.Join(Home(), "bin")
	os.MkdirAll(bin, 0o700)
	os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(bin, "gh.json"), []byte(`{"version":"2.99.0"}`), 0o600)

	st := Status()
	want := protocol.GHStatus{Installed: true, Version: "2.99.0", Accounts: []protocol.GHAccount{
		{Host: "ghe.example.com", User: "carol"}, {Host: "github.com", User: "alice"}, {Host: "github.com", User: "bob"}}}
	if !reflect.DeepEqual(st.GH, want) {
		t.Fatalf("gh status = %+v, want %+v", st.GH, want)
	}
	b, _ := json.Marshal(st)
	if strings.Contains(string(b), "SECRET") {
		t.Fatalf("the status leaks a token: %s", b)
	}
}

func TestStatusWithoutAnything(t *testing.T) {
	isolate(t)
	st := Status()
	if st.GH.Installed || len(st.Repos) != 0 || st.Repos == nil {
		t.Fatalf("empty status = %+v", st)
	}
}
