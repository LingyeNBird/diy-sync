package gitstore

import (
	"encoding/json"
	"os"
	"os/exec"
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

// Under fdsync, git reads fdsync's config after ~/.gitconfig and the
// repository's, and fdsync gh is its only credential helper; plain git
// reads none of it.
func TestWithConfigWins(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	helper := func(name string) string { // answers with its name as the user
		p := filepath.Join(home, "h-"+name)
		os.WriteFile(p, []byte("#!/bin/sh\necho username="+name+"\necho password=x\n"), 0o755)
		return p
	}
	testHelper = helper("fdsync-gh")
	t.Cleanup(func() { testHelper = "" })
	git := func(env []string, stdin string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env, cmd.Stdin = filepath.Join(home, "repo"), env, strings.NewReader(stdin)
		out, _ := cmd.Output()
		return strings.TrimSpace(string(out))
	}
	user := func(env []string) string { // the user the credential helpers give for github.com
		out := git(env, "protocol=https\nhost=github.com\npath=o/r\n\n", "credential", "fill")
		for _, l := range strings.Split(out, "\n") {
			if u, ok := strings.CutPrefix(l, "username="); ok {
				return u
			}
		}
		return ""
	}
	os.MkdirAll(filepath.Join(home, "repo"), 0o755)
	plain := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	git(plain, "", "init", "-q")
	git(plain, "", "config", "--global", "user.name", "GLOBAL")
	git(plain, "", "config", "--global", "credential.https://github.com.helper", helper("global-scoped"))
	git(plain, "", "config", "--global", "--add", "credential.helper", helper("global"))
	git(plain, "", "config", "user.email", "local@example.invalid")
	git(plain, "", "config", "credential.https://github.com.helper", helper("repo-scoped"))
	os.MkdirAll(filepath.Dir(GitConfigFile()), 0o700)
	os.WriteFile(GitConfigFile(), []byte("[user]\n\tname = FDSYNC\n[credential]\n\thelper = "+helper("file")+"\n"), 0o600)

	fd := WithConfig(append(plain, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.abbrev", "GIT_CONFIG_VALUE_0=9"))
	if got := git(fd, "", "config", "user.name"); got != "FDSYNC" {
		t.Errorf("user.name under fdsync = %q, want fdsync's", got)
	}
	if got := git(fd, "", "config", "user.email"); got != "local@example.invalid" {
		t.Errorf("user.email under fdsync = %q: the repository's should still apply", got)
	}
	if got := git(fd, "", "config", "core.abbrev"); got != "9" {
		t.Errorf("the caller's GIT_CONFIG_COUNT entry got lost: %q", got)
	}
	if got := user(fd); got != "fdsync-gh" {
		t.Errorf("credentials under fdsync came from %q, want only fdsync gh", got)
	}

	if got := git(plain, "", "config", "user.name"); got != "GLOBAL" {
		t.Errorf("plain git user.name = %q: it must not read fdsync's config", got)
	}
	if got := user(plain); got != "global-scoped" {
		t.Errorf("plain git credentials came from %q: it must not see fdsync's", got)
	}
}

func TestCredentialKey(t *testing.T) {
	for k, want := range map[string]bool{
		"credential.helper": true, "Credential.https://x.helper": true, "url.https://t@github.com/.insteadOf": true,
		"http.extraHeader": true, "http.https://github.com/.extraheader": true, "core.askPass": true,
		"include.path": true, "includeIf.gitdir:/x.path": true,
		"user.name": false, "core.autocrlf": false, "http.postBuffer": false,
	} {
		if CredentialKey(k) != want {
			t.Errorf("CredentialKey(%q) = %v", k, !want)
		}
	}
}
