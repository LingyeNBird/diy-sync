package gitstore

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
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
	if want := []string{".git", ".spr.yml", "libs/inner/.git", "libs/inner/.spr.yml"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Managed(proj) = %v, want %v", got, want)
	}
	if got, _ := Managed(base); len(got) != 6 {
		t.Fatalf("Managed(base) = %v", got)
	}
	if err := Unregister(nested); err != nil {
		t.Fatal(err)
	}
	if got, _ := Managed(proj); !reflect.DeepEqual(got, []string{".git", ".spr.yml"}) {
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
		t.Errorf("credentials for github.com under fdsync came from %q, want only fdsync gh", got)
	}
	// Tools like spr pass git their environment without the empty variables:
	// git under fdsync must not depend on any.
	var noEmpty []string
	for _, kv := range fd {
		if k, v, _ := strings.Cut(kv, "="); v != "" {
			noEmpty = append(noEmpty, kv)
		} else if strings.HasPrefix(k, "GIT_CONFIG") {
			t.Errorf("empty %s under fdsync", k)
		}
	}
	if got := user(noEmpty); got != "fdsync-gh" {
		t.Errorf("without empty variables, github.com credentials came from %q", got)
	}
	// Other hosts: the helpers in fdsync's git config, and only those.
	gitlab := func(env []string) string {
		out := git(env, "protocol=https\nhost=gitlab.com\npath=o/r\n\n", "credential", "fill")
		for _, l := range strings.Split(out, "\n") {
			if u, ok := strings.CutPrefix(l, "username="); ok {
				return u
			}
		}
		return ""
	}
	if got := gitlab(fd); got != "file" {
		t.Errorf("credentials for gitlab.com under fdsync came from %q, want fdsync's git config's helper", got)
	}
	if got := gitlab(plain); got != "global" {
		t.Errorf("plain git for gitlab.com used %q, want ~/.gitconfig's helper", got)
	}
	// fdsync's config wins over the repository's too; what only ~/.gitconfig
	// has still applies.
	git(plain, "", "config", "user.name", "LOCAL")
	git(plain, "", "config", "--global", "alias.st", "status")
	if got := git(fd, "", "config", "user.name"); got != "FDSYNC" {
		t.Errorf("user.name under fdsync = %q, want fdsync's over the repository's", got)
	}
	if got := git(fd, "", "config", "alias.st"); got != "status" {
		t.Errorf("alias.st under fdsync = %q: ~/.gitconfig should still apply", got)
	}
	// --global under fdsync is fdsync's git config; ~/.gitconfig stays as it was.
	before, _ := os.ReadFile(filepath.Join(home, ".gitconfig"))
	git(fd, "", "config", "--global", "core.editor", "nano")
	git(fd, "", "config", "--global", "--add", "maintenance.repo", "/r") // like git maintenance register
	after, _ := os.ReadFile(filepath.Join(home, ".gitconfig"))
	mine, _ := os.ReadFile(GitConfigFile())
	if string(before) != string(after) {
		t.Errorf("--global under fdsync changed ~/.gitconfig:\n%s", after)
	}
	if !strings.Contains(string(mine), "editor = nano") || !strings.Contains(string(mine), "repo = /r") {
		t.Errorf("--global under fdsync did not write fdsync's git config:\n%s", mine)
	}
	if got := git(fd, "", "config", "--global", "user.name"); got != "FDSYNC" {
		t.Errorf("--global user.name under fdsync = %q, want fdsync's", got)
	}
	if got := git(plain, "", "config", "core.editor"); got != "" {
		t.Errorf("plain git sees fdsync's core.editor %q", got)
	}
	// git under fdsync starting fdsync again (the credential helper) ends up
	// with the same config.
	sorted := func(env []string) string {
		e := append([]string(nil), env...)
		sort.Strings(e)
		return strings.Join(e, "\n")
	}
	if again := WithConfig(fd); sorted(again) != sorted(fd) {
		t.Errorf("WithConfig twice differs:\n%q\n%q", fd, again)
	}

	if got := git(plain, "", "config", "user.name"); got != "LOCAL" {
		t.Errorf("plain git user.name = %q, want the repository's: it must not read fdsync's config", got)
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

func TestCredentialParams(t *testing.T) {
	for v, want := range map[string]string{
		"'credential.helper'='store'":                  "credential.helper",
		"'user.name'='x' 'url.https://t@h/.insteadof'": "url.https://t@h/.insteadof",
		"'http.extraheader=Authorization: x'":          "http.extraheader",
		"'user.name'='x' 'core.editor'='vi'":           "",
	} {
		if got := CredentialParams([]string{"GIT_CONFIG_PARAMETERS=" + v}); got != want {
			t.Errorf("CredentialParams(%q) = %q, want %q", v, got, want)
		}
	}
}

func TestRestoreXDG(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/c/fdsync")
	t.Setenv("FDSYNC_XDG_CACHE_HOME", "/c")
	t.Setenv("XDG_STATE_HOME", "/s/fdsync")
	t.Setenv("FDSYNC_XDG_STATE_HOME", "-")
	RestoreXDG()
	if v := os.Getenv("XDG_CACHE_HOME"); v != "/c" {
		t.Errorf("XDG_CACHE_HOME = %q", v)
	}
	if _, ok := os.LookupEnv("XDG_STATE_HOME"); ok {
		t.Error("XDG_STATE_HOME was unset before fdsync gh and should be again")
	}
	if _, ok := os.LookupEnv("FDSYNC_XDG_CACHE_HOME"); ok {
		t.Error("the marker stayed")
	}
}

// .spr.yml is in a taken-over project's folder only while spr runs, git
// ignores it, and one the repository tracks is left alone.
func TestPlaceSPRConfig(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	wt := t.TempDir()
	repo := Repo{WorkTree: wt, GitDir: filepath.Join(t.TempDir(), "proj-123.git")}
	if _, err := Git(repo, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	inProject := filepath.Join(wt, SPRConfigName)
	stored := SPRConfigStore(repo)

	// First run: nothing stored; spr writes one; it moves out afterwards.
	done, err := PlaceSPRConfig(repo)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(inProject, []byte("githubRepoOwner: o\ngithubRepoName: r\n"), 0o644)
	if out, _ := Git(repo, "status", "--porcelain"); strings.Contains(out, SPRConfigName) {
		t.Errorf("git status shows it: %q", out)
	}
	if err := done(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(inProject); err == nil {
		t.Error("still in the project after the run")
	}
	if b, _ := os.ReadFile(stored); !strings.Contains(string(b), "githubRepoName: r") {
		t.Errorf("stored = %q", b)
	}

	// Next run: it comes back for spr, changes are kept.
	done, _ = PlaceSPRConfig(repo)
	if b, _ := os.ReadFile(inProject); !strings.Contains(string(b), "githubRepoName: r") {
		t.Fatalf("not back for the run: %q", b)
	}
	os.WriteFile(inProject, []byte("githubRepoName: r2\n"), 0o644)
	done()
	if b, _ := os.ReadFile(stored); string(b) != "githubRepoName: r2\n" {
		t.Errorf("change lost: %q", b)
	}
	excl, _ := os.ReadFile(filepath.Join(repo.GitDir, "info", "exclude"))
	if strings.Count(string(excl), "/"+SPRConfigName) != 1 {
		t.Errorf("info/exclude = %q", excl)
	}

	// Tracked by the repository: the project's own, never moved.
	os.Remove(filepath.Join(repo.GitDir, "info", "exclude"))
	os.WriteFile(inProject, []byte("team: config\n"), 0o644)
	Git(repo, "add", "-f", SPRConfigName)
	done, _ = PlaceSPRConfig(repo)
	done()
	if b, _ := os.ReadFile(inProject); string(b) != "team: config\n" {
		t.Errorf("tracked .spr.yml moved: %q", b)
	}
}

func TestPointGit(t *testing.T) {
	wt := t.TempDir()
	repo := Repo{WorkTree: wt, GitDir: "/store/p.git"}
	p := filepath.Join(wt, ".git")
	done, err := PointGit(repo)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "gitdir: /store/p.git\n" {
		t.Fatalf(".git = %q", b)
	}
	// A pointer left by an interrupted run is reused, then removed.
	done2, err := PointGit(repo)
	if err != nil {
		t.Fatal(err)
	}
	done2()
	done()
	if _, err := os.Lstat(p); err == nil {
		t.Fatal("pointer not removed")
	}
	// Anything else there is not fdsync's: refused, left alone.
	os.Mkdir(p, 0o755)
	if _, err := PointGit(repo); err == nil {
		t.Error("took over a real .git")
	}
	if fi, err := os.Lstat(p); err != nil || !fi.IsDir() {
		t.Error("touched a real .git")
	}
}

// ~/.spr.yml and ~/.spr.state are in the home folder only while spr runs;
// the user's own (spr without fdsync) stay where they are.
func TestPlaceSPRHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	h := func(n string) string { return filepath.Join(home, n) }
	st := func(n string) string { return filepath.Join(Home(), "spr", "home", n) }

	done, err := PlaceSPRHome()
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(h(".spr.state"), []byte("runcount: 1\n"), 0o644) // spr writes it
	done()
	if _, err := os.Stat(h(".spr.state")); err == nil {
		t.Error(".spr.state left in the home folder")
	}
	if b, _ := os.ReadFile(st(".spr.state")); string(b) != "runcount: 1\n" {
		t.Errorf("stored = %q", b)
	}

	done, _ = PlaceSPRHome() // back for the next run, changes kept
	if b, _ := os.ReadFile(h(".spr.state")); string(b) != "runcount: 1\n" {
		t.Fatalf("not back: %q", b)
	}
	os.WriteFile(h(".spr.state"), []byte("runcount: 2\n"), 0o644)
	done()
	if b, _ := os.ReadFile(st(".spr.state")); string(b) != "runcount: 2\n" {
		t.Errorf("change lost: %q", b)
	}

	// The user's own .spr.yml (fdsync keeps none): untouched.
	os.WriteFile(h(".spr.yml"), []byte("mine: true\n"), 0o644)
	done, _ = PlaceSPRHome()
	done()
	if b, _ := os.ReadFile(h(".spr.yml")); string(b) != "mine: true\n" {
		t.Errorf("the user's .spr.yml = %q", b)
	}
	if _, err := os.Stat(st(".spr.yml")); err == nil {
		t.Error("took the user's .spr.yml")
	}

	// Left by an interrupted run (fdsync keeps one too): goes back.
	os.WriteFile(h(".spr.state"), []byte("runcount: 3\n"), 0o644)
	done, _ = PlaceSPRHome()
	done()
	if _, err := os.Stat(h(".spr.state")); err == nil {
		t.Error("leftover .spr.state stayed")
	}
	if b, _ := os.ReadFile(st(".spr.state")); string(b) != "runcount: 3\n" {
		t.Errorf("leftover not kept: %q", b)
	}
}
