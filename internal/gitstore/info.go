package gitstore

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fdsync/internal/protocol"
)

// Env is the environment for a git child working on repo: GIT_DIR and
// GIT_WORK_TREE are set for it alone (never inherited from the caller).
func Env(repo *Repo) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_DIR=") || strings.HasPrefix(kv, "GIT_WORK_TREE=") {
			continue
		}
		env = append(env, kv)
	}
	if repo != nil && repo.GitDir != "" {
		env = append(env, "GIT_DIR="+repo.GitDir, "GIT_WORK_TREE="+repo.WorkTree)
	}
	return append(WithConfig(env), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
}

// Git runs git for repo and returns its standard output.
func Git(repo Repo, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Env, cmd.Dir = Env(&repo), repo.WorkTree
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return out.String(), nil
}

// SetGitDir records where the repository of a taken-over project is now
// ("" after `fdsync repo drop`: taken over, but no repository).
func SetGitDir(workTree, gitDir string) error {
	repos, err := List()
	if err != nil {
		return err
	}
	for i := range repos {
		if repos[i].WorkTree == workTree {
			repos[i].GitDir = gitDir
			return save(repos)
		}
	}
	return fmt.Errorf("%s is not taken over", workTree)
}

// CleanURL drops user names, passwords and tokens from a remote URL
// (https://user:token@host/x → https://host/x).
func CleanURL(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" && u.Host != "" {
		u.User = nil
		return u.String()
	}
	return raw // scp-like (git@host:x) or a path: no secret in it
}

// Summary describes what `fdsync repo drop` would delete.
func Summary(repo Repo) (branch string, commits int, size int64) {
	if out, err := Git(repo, "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		branch = strings.TrimSpace(out)
	}
	if out, err := Git(repo, "rev-list", "--count", "--all"); err == nil {
		commits, _ = strconv.Atoi(strings.TrimSpace(out))
	}
	dir := repo.GitDir
	if dir == "" {
		dir = filepath.Join(repo.WorkTree, ".git")
	}
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				size += fi.Size()
			}
		}
		return nil
	})
	return branch, commits, size
}

// Info reads a taken-over project's repository for the panel.
func Info(repo Repo) (protocol.GitInfo, error) {
	info := protocol.GitInfo{Path: repo.WorkTree, Remotes: []protocol.GitRemote{}, Commits: []protocol.GitCommit{}}
	if repo.GitDir == "" {
		info.NoRepo = true
		return info, nil
	}
	if _, err := os.Stat(repo.GitDir); err != nil {
		return info, errors.New("the repository is missing")
	}
	if out, err := Git(repo, "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		info.Branch = strings.TrimSpace(out)
	}
	if out, err := Git(repo, "rev-parse", "-q", "--verify", "HEAD"); err == nil {
		info.Head = strings.TrimSpace(out)
	}
	if out, err := Git(repo, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		info.Upstream = strings.TrimSpace(out)
		if out, err := Git(repo, "rev-list", "--left-right", "--count", "HEAD...@{upstream}"); err == nil {
			if f := strings.Fields(out); len(f) == 2 {
				info.Ahead, _ = strconv.Atoi(f[0])
				info.Behind, _ = strconv.Atoi(f[1])
			}
		}
	}
	if out, err := Git(repo, "status", "--porcelain", "-z", "--untracked-files=normal"); err == nil {
		// -z: entries end in NUL; a rename adds its old path as one more field.
		f := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
		for i := 0; i < len(f); i++ {
			if f[i] == "" {
				continue
			}
			info.Changed++
			if len(f[i]) > 1 && (f[i][0] == 'R' || f[i][0] == 'C') {
				i++
			}
		}
	}
	if out, err := Git(repo, "remote", "-v"); err == nil {
		seen := map[string]bool{}
		for _, line := range strings.Split(out, "\n") {
			f := strings.Fields(line)
			if len(f) >= 2 && !seen[f[0]] {
				seen[f[0]] = true
				info.Remotes = append(info.Remotes, protocol.GitRemote{Name: f[0], URL: CleanURL(f[1])})
			}
		}
	}
	if info.Head != "" {
		const sep = "\x1f"
		out, err := Git(repo, "log", "-n", strconv.Itoa(protocol.GitInfoCommits), "--decorate=short",
			"--format=%H"+sep+"%an"+sep+"%aI"+sep+"%D"+sep+"%s")
		if err != nil {
			return info, err
		}
		for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			f := strings.SplitN(line, sep, 5)
			if len(f) != 5 {
				continue
			}
			when, _ := time.Parse(time.RFC3339, f[2])
			info.Commits = append(info.Commits, protocol.GitCommit{Hash: f[0], Author: f[1], Date: when, Refs: f[3], Subject: f[4]})
		}
	}
	return info, nil
}
