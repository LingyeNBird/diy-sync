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
	"strconv"
	"strings"
	"time"

	"fdsync/internal/protocol"
	"fdsync/internal/update"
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

// GitConfigFile is fdsync's own git config, $XDG_CONFIG_HOME/fdsync/git/config.
// Only git run by fdsync reads it (plain git never does), and `fdsync gh
// auth ...` writes there what gh would put in ~/.gitconfig.
func GitConfigFile() string {
	return filepath.Join(filepath.Dir(GHConfigDir()), "git", "config")
}

// CredentialHelper is the one credential helper git uses under fdsync:
// fdsync gh, with its token in GHConfigDir.
func CredentialHelper() string {
	if testHelper != "" {
		return testHelper
	}
	self, err := update.Executable()
	if err != nil {
		return ""
	}
	return "!'" + strings.ReplaceAll(self, "'", `'\''`) + "' gh auth git-credential"
}

var testHelper string // tests: a helper instead of this executable

// WithConfig is env for git run by fdsync. On top of the usual files
// (system, ~/.gitconfig, the repository's) git reads, as command-line config
// and so after all of them:
//
//  1. fdsync's git config (GitConfigFile), so its values win;
//  2. an empty credential.helper, which drops every helper read before
//     (global, repository, or that file), then CredentialHelper as the only one.
//
// GIT_CONFIG_COUNT entries env already has stay, before these.
func WithConfig(env []string) []string {
	n := 0
	out := make([]string, 0, len(env)+8)
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "GIT_CONFIG_COUNT":
			n, _ = strconv.Atoi(v)
			n = max(n, 0)
			continue
		case "GH_CONFIG_DIR":
			continue
		}
		out = append(out, kv)
	}
	set := func(key, value string) {
		i := strconv.Itoa(n)
		out = append(out, "GIT_CONFIG_KEY_"+i+"="+key, "GIT_CONFIG_VALUE_"+i+"="+value)
		n++
	}
	set("include.path", GitConfigFile())
	set("credential.helper", "")
	if h := CredentialHelper(); h != "" {
		set("credential.helper", h)
	}
	return append(out, "GIT_CONFIG_COUNT="+strconv.Itoa(n), "GH_CONFIG_DIR="+GHConfigDir())
}

// CredentialKey reports whether a git config key can carry or fetch
// credentials, so fdsync git refuses it as -c: credentials come only from
// WithConfig's helper.
func CredentialKey(key string) bool {
	k := strings.ToLower(key)
	return strings.HasPrefix(k, "credential.") || strings.HasPrefix(k, "url.") ||
		strings.HasPrefix(k, "include.") || strings.HasPrefix(k, "includeif.") ||
		(strings.HasPrefix(k, "http.") && strings.HasSuffix(k, ".extraheader")) ||
		k == "core.askpass"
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

// Managed returns, as slash paths relative to root, the `.git` of every
// taken-over project inside root ("." becomes ".git"). They never sync.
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
		out = append(out, path.Join(filepath.ToSlash(rel), ".git"))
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
