package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fdsync/internal/gitstore"
)

func TestGitTarget(t *testing.T) {
	cases := []struct {
		args     []string
		dir, sub string
		at       int
		explicit bool
	}{
		{[]string{"status"}, "/w", "status", 0, false},
		{[]string{"-C", "/tmp", "log", "-1"}, "/tmp", "log", 2, false},
		{[]string{"-C/tmp", "-c", "user.name=x", "commit"}, "/tmp", "commit", 3, false},
		{[]string{"--no-pager", "-c", "a=b", "diff"}, "/w", "diff", 3, false},
		{[]string{"--git-dir=/x", "status"}, "/w", "status", 1, true},
		{[]string{"--work-tree", "/y", "status"}, "/w", "status", 2, true},
		{[]string{"--version"}, "/w", "", 1, false},
	}
	for _, c := range cases {
		dir, sub, at, explicit := gitTarget("/w", c.args)
		if dir != c.dir || sub != c.sub || at != c.at || explicit != c.explicit {
			t.Errorf("gitTarget(%q) = %q %q %d %v, want %q %q %d %v", c.args, dir, sub, at, explicit, c.dir, c.sub, c.at, c.explicit)
		}
	}
}

func TestSplitArgs(t *testing.T) {
	opts, pos, has := splitArgs([]string{"--depth", "1", "-b", "dev", "--filter=blob:none", "https://h/o/r.git", "dir"}, cloneWithValue)
	if !reflect.DeepEqual(pos, []string{"https://h/o/r.git", "dir"}) || !has["--filter"] || !has["-b"] || len(opts) != 5 {
		t.Fatalf("opts=%q pos=%q has=%v", opts, pos, has)
	}
	_, pos, has = splitArgs([]string{"-b", "main", "--bare", "--", "-weird"}, initWithValue)
	if !reflect.DeepEqual(pos, []string{"-weird"}) || !has["--bare"] {
		t.Fatalf("pos=%q has=%v", pos, has)
	}
}

func TestHumanish(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/repo.git": "repo",
		"https://github.com/o/repo/":    "repo",
		"git@github.com:o/repo.git":     "repo",
		"/srv/git/thing/.git":           "thing",
		"../local":                      "local",
	} {
		if got := humanish(in); got != want {
			t.Errorf("humanish(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCredentialOverride(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-c", "credential.helper=store", "push"}, "credential.helper"},
		{[]string{"-C", "x", "-c", "url.https://t@github.com/.insteadOf=https://github.com/", "fetch"}, "url.https://t@github.com/.insteadOf"},
		{[]string{"--config-env=http.extraHeader=TOKEN", "push"}, "http.extraHeader"},
		{[]string{"--config-env", "core.askpass=X", "push"}, "core.askpass"},
		{[]string{"-c", "user.name=x", "commit", "-m", "m"}, ""},
		{[]string{"log", "-c"}, ""},                            // a log option, not git's
		{[]string{"config", "credential.helper", "store"}, ""}, // writes the repository's config: no effect under fdsync
		{[]string{"-C", "-c", "status"}, ""},                   // -C takes a value
	} {
		if got := credentialOverride(c.args); got != c.want {
			t.Errorf("credentialOverride(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestGHEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("HOME", home)
	base := []string{"PATH=/bin", "HOME=" + home, "GH_CONFIG_DIR=/elsewhere", "GIT_CONFIG_GLOBAL=/x", "XDG_CACHE_HOME=/c"}
	get := func(env []string, k string) (vals []string) {
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, k+"="); ok {
				vals = append(vals, v)
			}
		}
		return vals
	}
	env, args, err := ghEnv(base, []string{"pr", "list"}, nil)
	if err != nil || len(args) != 2 {
		t.Fatal(args, err)
	}
	if g := get(env, "GH_CONFIG_DIR"); len(g) != 1 || g[0] != filepath.Join(home, "fdsync", "gh") {
		t.Errorf("GH_CONFIG_DIR = %q", g)
	}
	// The git gh runs writes "global" config into fdsync's (gh auth setup-git).
	if g := get(env, "GIT_CONFIG_GLOBAL"); len(g) != 1 || g[0] != filepath.Join(home, "fdsync", "git", "config") {
		t.Errorf("GIT_CONFIG_GLOBAL = %q, want fdsync's git config", g)
	}
	// gh's cache, state and data go to fdsync's folders; a fdsync gh starts
	// gets the user's back.
	for k, want := range map[string]string{
		"XDG_CACHE_HOME": "/c/fdsync", "FDSYNC_XDG_CACHE_HOME": "/c",
		"XDG_STATE_HOME": filepath.Join(home, ".local/state/fdsync"), "FDSYNC_XDG_STATE_HOME": "-",
		"XDG_DATA_HOME": filepath.Join(home, ".local/share/fdsync"), "FDSYNC_XDG_DATA_HOME": "-",
	} {
		if g := get(env, k); len(g) != 1 || g[0] != want {
			t.Errorf("%s = %q, want %q", k, g, want)
		}
	}
	again, _, _ := ghEnv(env, []string{"pr", "list"}, nil) // gh → git → fdsync gh
	if g := get(again, "XDG_CACHE_HOME"); len(g) != 1 || g[0] != "/c/fdsync" {
		t.Errorf("nested: XDG_CACHE_HOME = %q", g)
	}
	if g := get(again, "FDSYNC_XDG_CACHE_HOME"); len(g) != 1 || g[0] != "/c" {
		t.Errorf("nested: the user's cache folder got lost: %q", g)
	}
	if _, _, err := ghEnv(append(base, "GIT_CONFIG_PARAMETERS='credential.helper'='store'"), []string{"pr", "list"}, nil); err == nil {
		t.Error("took credential.helper from GIT_CONFIG_PARAMETERS")
	}

	env, args, _ = ghEnv(base, []string{"auth", "login", "-h", "github.com"}, nil)
	if args[len(args)-1] != "--insecure-storage" {
		t.Errorf("login args = %q: the token must stay in GH_CONFIG_DIR", args)
	}
	_, args, _ = ghEnv(base, []string{"auth", "refresh", "--insecure-storage=true"}, nil)
	if len(args) != 3 {
		t.Errorf("refresh args = %q: --insecure-storage was already given", args)
	}
	_, args, _ = ghEnv(base, []string{"auth", "status"}, nil)
	if len(args) != 2 {
		t.Errorf("status args = %q", args)
	}

	// In a taken-over project gh's git finds the repository there, whatever
	// GIT_DIR the caller had; elsewhere the caller's is left alone.
	repo := &gitstore.Repo{WorkTree: "/w/proj", GitDir: "/store/proj.git"}
	env, _, _ = ghEnv(append(base, "GIT_DIR=/other.git"), []string{"pr", "list"}, repo)
	if g := get(env, "GIT_DIR"); len(g) != 1 || g[0] != "/store/proj.git" {
		t.Errorf("taken-over project: GIT_DIR = %q", g)
	}
	if g := get(env, "GIT_WORK_TREE"); len(g) != 1 || g[0] != "/w/proj" {
		t.Errorf("taken-over project: GIT_WORK_TREE = %q", g)
	}
	env, _, _ = ghEnv(append(base, "GIT_DIR=/other.git"), []string{"pr", "list"}, nil)
	if g := get(env, "GIT_DIR"); len(g) != 1 || g[0] != "/other.git" {
		t.Errorf("elsewhere: GIT_DIR = %q, want the caller's", g)
	}
}

func TestConfigRefusal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	mine := filepath.Join(home, ".config", "fdsync", "git", "config")
	creds := filepath.Join(home, ".config", "fdsync", "git", "credentials")
	for _, c := range []struct {
		args   []string
		refuse bool
	}{
		{[]string{"--global", "user.name", "x"}, false}, // fdsync's own git config
		{[]string{"user.name", "x"}, false},
		{[]string{"--global", "--get", "credential.helper"}, false},
		{[]string{"--get-all", "credential.helper"}, false},
		{[]string{"credential.helper"}, false}, // a read
		{[]string{"get", "credential.helper"}, false},
		{[]string{"--list", "--show-origin"}, false},
		{[]string{"--global", "-e"}, false},
		{[]string{"--system", "user.name", "x"}, true},
		{[]string{"--system", "--list"}, false},
		// Credentials: fdsync's git config only.
		{[]string{"--global", "credential.https://gitlab.com.helper", "cache --timeout=3600"}, false},
		{[]string{"--global", "credential.https://gitlab.com.username", "me"}, false},
		{[]string{"--file", mine, "credential.helper", "cache"}, false},
		{[]string{"--global", "--add", "url.https://gitlab.example/.insteadOf", "gl:"}, false},
		{[]string{"credential.helper", "cache"}, true}, // the repository's: not used under fdsync
		{[]string{"credential.https://github.com.helper", "x"}, true},
		{[]string{"--unset", "credential.helper"}, true},
		{[]string{"--global", "--unset", "credential.helper"}, false},
		{[]string{"set", "http.extraHeader", "Authorization: x"}, true},
		{[]string{"--file", "/tmp/x", "core.askPass", "/bin/x"}, true},
		{[]string{"--remove-section", "credential.https://github.com"}, true},
		{[]string{"--global", "--remove-section", "credential.https://gitlab.com"}, false},
		{[]string{"rename-section", "include", "x"}, true},
		{[]string{"--remove-section", "alias"}, false},
		{[]string{"--type=bool", "core.bare", "false"}, false},
		// store: plain-text passwords, only in fdsync's folder.
		{[]string{"--global", "credential.helper", "store"}, true},
		{[]string{"--global", "credential.helper", "store --file ~/.git-credentials"}, true},
		{[]string{"--global", "credential.https://gitlab.com.helper", "store --file " + creds}, false},
		{[]string{"--global", "credential.helper", "store --file=" + creds}, false},
		{[]string{"--global", "credential.helper", "store --file ~/.config/fdsync/git/credentials"}, false},
	} {
		if got := configRefusal(c.args) != ""; got != c.refuse {
			t.Errorf("configRefusal(%q) refuses = %v, want %v (%s)", c.args, got, c.refuse, configRefusal(c.args))
		}
	}
}

func TestStripCoAuthors(t *testing.T) {
	for in, want := range map[string]string{
		"fix: x\n\nbody\n\nCo-Authored-By: Claude <noreply@anthropic.com>\n": "fix: x\n\nbody\n",
		"fix: x\n\nco-authored-by: a <a@x>\nSigned-off-by: b\nmore\n":        "fix: x\n",
		"fix: x\n\n  CO-AUTHORED-BY : a\n":                                   "fix: x\n",
		"fix: x\n\nGenerated with AI\n\nCo-Authored-By: a\n":                 "fix: x\n\nGenerated with AI\n",
		"Co-Authored-By: a\n": "",
	} {
		got, ok := stripCoAuthors(in)
		if !ok || got != want {
			t.Errorf("stripCoAuthors(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := stripCoAuthors("fix: mention co-authored-by in docs\n"); ok {
		t.Error("cut a line that only mentions it")
	}
}

// A commit that ends up with Co-Authored-By lines gets them taken out, and
// only its message changes: other staged changes stay staged.
func TestCleanCommit(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	env := append(os.Environ(), "HOME="+dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@x",
		"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@x")
	global := []string{"-C", dir}
	run := func(args ...string) string {
		t.Helper()
		out, err := gitOut(git, env, global, nil, args...)
		if err != nil {
			t.Fatal(args, err)
		}
		return out
	}
	run("init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "a"), []byte("1"), 0o644)
	os.WriteFile(filepath.Join(dir, "b"), []byte("1"), 0o644)
	run("add", "a", "b")
	run("commit", "-q", "-m", "first")
	os.WriteFile(filepath.Join(dir, "a"), []byte("2"), 0o644)
	os.WriteFile(filepath.Join(dir, "b"), []byte("2"), 0o644)
	run("add", "b") // staged, not part of the next commit
	// A hook that would add the line again must not run on the rewrite.
	hook := filepath.Join(dir, ".git", "hooks", "commit-msg")
	os.WriteFile(hook, []byte("#!/bin/sh\necho 'Co-Authored-By: hook <h@x>' >> \"$1\"\n"), 0o755)
	run("commit", "-q", "-m", "second\n\nbody\n\nCo-Authored-By: Claude <noreply@anthropic.com>", "--", "a")
	head := revParse(git, env, global)
	tree := run("rev-parse", "HEAD^{tree}")

	newHash, cut, err := cleanCommit(git, env, global, head)
	if err != nil || !cut || newHash == head {
		t.Fatalf("cleanCommit = %q, %v, %v", newHash, cut, err)
	}
	if msg := run("log", "-1", "--format=%B"); strings.TrimSpace(msg) != "second\n\nbody" {
		t.Errorf("message = %q", msg)
	}
	if got := run("rev-parse", "HEAD^{tree}"); got != tree {
		t.Error("the commit's content changed")
	}
	if got := run("diff", "--cached", "--name-only"); strings.TrimSpace(got) != "b" {
		t.Errorf("staged after the rewrite: %q, want b still staged", got)
	}
	if n := strings.TrimSpace(run("rev-list", "--count", "HEAD")); n != "2" {
		t.Errorf("%s commits, want 2 (amended, not added)", n)
	}
	if _, cut, _ := cleanCommit(git, env, global, newHash); cut {
		t.Error("cut a clean message")
	}
}

// fdsync repo path / exec find a taken-over project's repository from any
// folder inside it, a normal repository through git, and refuse the rest.
func TestRepoTarget(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	wt := canonicalOr(t.TempDir())
	repo := gitstore.Repo{WorkTree: wt, GitDir: filepath.Join(t.TempDir(), "r.git")}
	if _, err := gitstore.Git(repo, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	if err := gitstore.Register(repo); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(wt, "sub", "deeper"), 0o755)
	got, err := repoTarget(filepath.Join(wt, "sub", "deeper"))
	if err != nil || got.GitDir != repo.GitDir || got.WorkTree != wt {
		t.Fatalf("taken-over: %+v %v", got, err)
	}

	plain := canonicalOr(t.TempDir())
	if out, err := exec.Command("git", "-C", plain, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	os.MkdirAll(filepath.Join(plain, "x"), 0o755)
	got, err = repoTarget(filepath.Join(plain, "x"))
	if err != nil || got.GitDir != filepath.Join(plain, ".git") || got.WorkTree != plain {
		t.Fatalf("normal repository: %+v %v", got, err)
	}

	if _, err := repoTarget(t.TempDir()); err == nil {
		t.Error("found a repository in an empty folder")
	}
	if err := gitstore.SetGitDir(wt, ""); err != nil { // dropped: no repository
		t.Fatal(err)
	}
	if _, err := repoTarget(wt); err == nil || !strings.Contains(err.Error(), "dropped") {
		t.Errorf("dropped project: %v", err)
	}
}

func TestFirstPos(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int
	}{
		{[]string{"clone", "src", "dst"}, 1},
		{[]string{"clone", "-b", "main", "--depth=1", "src"}, 4},
		{[]string{"clone", "--origin", "up", "-q", "--", "-src"}, 5},
		{[]string{"clone", "-q"}, -1},
		{[]string{"clone", "--"}, -1},
	} {
		if got := firstPos(c.args, 1, cloneWithValue); got != c.want {
			t.Errorf("firstPos(%q) = %d, want %d", c.args, got, c.want)
		}
	}
}

func TestLocalSource(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	base := canonicalOr(t.TempDir())
	wt := filepath.Join(base, "proj")
	os.MkdirAll(filepath.Join(wt, "sub"), 0o755)
	os.MkdirAll(wt+"-b", 0o755)
	repo := gitstore.Repo{WorkTree: wt, GitDir: filepath.Join(base, "store", "r.git")}
	if err := gitstore.Register(repo); err != nil {
		t.Fatal(err)
	}
	for src, want := range map[string]string{
		wt:                              repo.GitDir,
		wt + "/":                        repo.GitDir,
		"proj":                          repo.GitDir,
		"./proj/":                       repo.GitDir,
		"file://" + wt:                  "file://" + repo.GitDir,
		wt + "/sub":                     "", // inside, not the project: git's own error
		wt + "-b":                       "", // a sibling with the same prefix
		"https://github.com/o/proj.git": "",
		"git@github.com:o/proj.git":     "",
		"proj:x":                        "", // host:path
	} {
		got, err := localSource(base, src)
		if err != nil || got != want {
			t.Errorf("localSource(%q) = %q, %v; want %q", src, got, err, want)
		}
	}
	if err := gitstore.SetGitDir(wt, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := localSource(base, wt); err == nil || !strings.Contains(err.Error(), "dropped") {
		t.Errorf("dropped project: %v", err)
	}
}

// The clone runs without credential settings on its command line: git would
// hand them to fdsync gh (its credential helper) in GIT_CONFIG_PARAMETERS,
// which fdsync gh refuses, and a private repository could not be cloned.
func TestCloneArgs(t *testing.T) {
	args := []string{"-C", "/w", "clone", "--depth", "1", "https://github.com/o/r", "dir"}
	got := cloneArgs(args, 2, "/repos/r")
	want := []string{"-C", "/w", "clone", "--separate-git-dir=/repos/r", "--depth", "1", "https://github.com/o/r", "dir"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("cloneArgs = %q, want %q", got, want)
	}
	if key := credentialOverride(got); key != "" {
		t.Errorf("clone command line sets %s", key)
	}
	if args[3] != "--depth" {
		t.Error("cloneArgs changed its argument")
	}
}
