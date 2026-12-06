package main

import (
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
	base := []string{"PATH=/bin", "GH_CONFIG_DIR=/elsewhere", "GIT_CONFIG_GLOBAL=/x"}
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
	if g := get(env, "GIT_CONFIG_GLOBAL"); len(g) != 1 || g[0] != "/x" {
		t.Errorf("not an auth command: GIT_CONFIG_GLOBAL = %q, want the caller's", g)
	}

	env, args, _ = ghEnv(base, []string{"auth", "login", "-h", "github.com"}, nil)
	if g := get(env, "GIT_CONFIG_GLOBAL"); len(g) != 1 || g[0] != filepath.Join(home, "fdsync", "git", "config") {
		t.Errorf("auth: GIT_CONFIG_GLOBAL = %q", g)
	}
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
