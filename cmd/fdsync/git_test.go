package main

import (
	"reflect"
	"testing"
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
