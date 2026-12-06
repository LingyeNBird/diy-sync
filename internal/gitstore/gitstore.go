// Package gitstore keeps the git data of projects outside the project
// folders, for `fdsync git`, `fdsync gh` and `fdsync repo`.
//
// A taken-over project has no `.git` of its own: its repository lives in
// Home()/repos and only the git that `fdsync git` starts is told where
// (GIT_DIR and GIT_WORK_TREE in that process alone). Tools that look for
// `.git` in a project, or for a token in gh's default config, find nothing.
//
// The registry (Home()/registry.json) maps each project folder to its
// repository. The sync client reads it every round: a taken-over project's
// `.git` path never syncs (reason "managed-git"), whether or not it exists.
package gitstore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fdsync/internal/protocol"
)

// Reason is the auto-exclusion reason of a taken-over project's `.git`.
const Reason = "managed-git"

// Repo is a project folder (work tree) and the repository fdsync keeps for it.
type Repo struct {
	WorkTree string    `json:"worktree"`
	GitDir   string    `json:"gitdir"`
	Since    time.Time `json:"since"`
}

type registry struct {
	Repos []Repo `json:"repos"`
}

// Home is where repositories and the managed gh live:
// $XDG_DATA_HOME/fdsync/git, by default ~/.local/share/fdsync/git.
func Home() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "fdsync", "git")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "fdsync", "git")
}

// GHConfigDir is gh's config folder (its hosts.yml holds the token):
// $XDG_CONFIG_HOME/fdsync/gh, by default ~/.config/fdsync/gh.
func GHConfigDir() string {
	d := os.Getenv("XDG_CONFIG_HOME")
	if d == "" {
		home, _ := os.UserHomeDir()
		d = filepath.Join(home, ".config")
	}
	return filepath.Join(d, "fdsync", "gh")
}

// EnsureDir creates dir and its parents, owner-only.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

// Canonical returns p absolute with symlinks resolved.
func Canonical(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// GitDirFor is where the repository of workTree goes.
func GitDirFor(workTree string) string {
	sum := sha256.Sum256([]byte(workTree))
	name := filepath.Base(workTree) + "-" + hex.EncodeToString(sum[:])[:12] + ".git"
	return filepath.Join(Home(), "repos", name)
}

func registryPath() string { return filepath.Join(Home(), "registry.json") }

// List returns the taken-over projects, sorted by folder.
func List() ([]Repo, error) {
	b, err := os.ReadFile(registryPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r registry
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", registryPath(), err)
	}
	return r.Repos, nil
}

func save(repos []Repo) error {
	if err := EnsureDir(Home()); err != nil {
		return err
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].WorkTree < repos[j].WorkTree })
	b, err := json.MarshalIndent(registry{Repos: repos}, "", "  ")
	if err != nil {
		return err
	}
	tmp := registryPath() + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, registryPath())
}

func within(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, root+string(filepath.Separator))
}

// Find returns the taken-over project that contains dir (a canonical path);
// the deepest one wins.
func Find(dir string) (Repo, bool, error) {
	repos, err := List()
	if err != nil {
		return Repo{}, false, err
	}
	var best Repo
	found := false
	for _, r := range repos {
		if within(dir, r.WorkTree) && (!found || len(r.WorkTree) > len(best.WorkTree)) {
			best, found = r, true
		}
	}
	return best, found, nil
}

// Register records a taken-over project.
func Register(r Repo) error {
	repos, err := List()
	if err != nil {
		return err
	}
	for _, x := range repos {
		if x.WorkTree == r.WorkTree {
			return fmt.Errorf("%s is already taken over (repository %s)", r.WorkTree, x.GitDir)
		}
	}
	if r.Since.IsZero() {
		r.Since = time.Now().UTC().Truncate(time.Second)
	}
	return save(append(repos, r))
}

// Unregister forgets the project at workTree.
func Unregister(workTree string) error {
	repos, err := List()
	if err != nil {
		return err
	}
	kept := repos[:0]
	for _, x := range repos {
		if x.WorkTree != workTree {
			kept = append(kept, x)
		}
	}
	return save(kept)
}

// Managed returns, as slash paths relative to root, the `.git` (and spr's
// .spr.yml) of every taken-over project inside root ("." becomes ".git").
// They never sync.
func Managed(root string) ([]string, error) {
	repos, err := List()
	if err != nil || len(repos) == 0 {
		return nil, err
	}
	if c, err := Canonical(root); err == nil {
		root = c
	}
	var out []string
	for _, r := range repos {
		if !within(r.WorkTree, root) {
			continue
		}
		rel, err := filepath.Rel(root, r.WorkTree)
		if err != nil {
			continue
		}
		// .git, and spr's config while fdsync spr has it in the folder.
		out = append(out, path.Join(filepath.ToSlash(rel), ".git"), path.Join(filepath.ToSlash(rel), SPRConfigName))
	}
	sort.Strings(out)
	return out, nil
}

// Status is what the panel shows for this client (no token, no git data).
func Status() *protocol.GitStatus {
	st := &protocol.GitStatus{Repos: []protocol.GitRepo{}}
	repos, _ := List()
	for _, r := range repos {
		st.Repos = append(st.Repos, protocol.GitRepo{Path: r.WorkTree, Since: r.Since, NoRepo: r.GitDir == ""})
	}
	st.GH = ghStatus()
	return st
}
