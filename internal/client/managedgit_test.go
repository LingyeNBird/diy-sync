package client

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"fdsync/internal/gitstore"
	"fdsync/internal/protocol"
	"fdsync/internal/scan"
)

// A project taken over by `fdsync repo adopt`: its .git moves out of the
// folder. That must not reach Windows as a deletion, .git must stop syncing
// both ways, and everything else must keep syncing.
func TestManagedGitStaysOut(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir()) // the gitstore registry
	e := newEnv(t, ".git/", "a/")
	c := e.client()
	put(t, c.root, ".git/HEAD", "ref: refs/heads/main")
	put(t, c.root, ".git/config", "[core]")
	put(t, c.root, "a/f.txt", "one")
	c.sync()
	e.want(e.win, ".git/HEAD", "ref: refs/heads/main")

	// Take it over: registered first, then .git moves out.
	root, err := gitstore.Canonical(c.root)
	if err != nil {
		t.Fatal(err)
	}
	repo := gitstore.Repo{WorkTree: root, GitDir: filepath.Join(t.TempDir(), "proj.git")}
	if err := gitstore.Register(repo); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(c.root, ".git"), repo.GitDir); err != nil {
		t.Fatal(err)
	}
	st := c.sync()
	if !slices.ContainsFunc(st.Scanned.Excluded, func(x scan.Excluded) bool { return x.Path == ".git" && x.Reason == gitstore.Reason }) {
		t.Fatalf("scan exclusions lack .git: %+v", st.Scanned.Excluded)
	}
	c.sync()                                           // the server asks for the tree report and learns the exclusion
	e.want(e.win, ".git/HEAD", "ref: refs/heads/main") // not deleted on Windows
	var info protocol.Folder
	e.api("GET", "/folders/proj", nil, &info)
	if !slices.Contains(info.Excluded, ".git") {
		t.Fatalf("server scope does not exclude .git: %v", info.Excluded)
	}

	// Windows edits its old copy: it is not written into the WSL folder.
	put(t, e.win, ".git/HEAD", "ref: refs/heads/other")
	put(t, e.win, ".git/new", "x")
	c.sync()
	e.absent(c.root, ".git")

	// Everything else still syncs both ways.
	put(t, c.root, "a/g.txt", "two")
	put(t, e.win, "a/h.txt", "three")
	c.sync()
	e.want(e.win, "a/g.txt", "two")
	e.want(c.root, "a/h.txt", "three")
	e.want(e.win, ".git/HEAD", "ref: refs/heads/other") // Windows keeps its own

	// Released again: .git syncs again (the WSL side has changed nothing).
	if err := os.Rename(repo.GitDir, filepath.Join(c.root, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := gitstore.Unregister(root); err != nil {
		t.Fatal(err)
	}
	c.sync()
	c.sync()
	e.api("GET", "/folders/proj", nil, &info)
	if slices.Contains(info.Excluded, ".git") {
		t.Fatalf("still excluded after release: %v", info.Excluded)
	}
}
