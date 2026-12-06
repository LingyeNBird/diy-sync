package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"fdsync/internal/client"
	"fdsync/internal/gitstore"
	"fdsync/internal/protocol"
)

// ---------------------------------------------------------------- fdsync repo drop

// gitDropper talks to the server through a running daemon, or directly with
// the saved credentials (holding daemon.lock, so no refresh token rotates twice).
func gitDropper(ctx context.Context, dataDir, credPath string) (client.GitDropper, func(), error) {
	noop := func() {}
	if ipc, err := client.DialLocalIPC(ctx, filepath.Join(dataDir, "daemon.sock")); err == nil {
		return ipc, noop, nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, noop, err
	}
	lock, other, err := lockDaemon(dataDir)
	if err != nil {
		return nil, noop, err
	}
	if lock == nil {
		return nil, noop, fmt.Errorf("fdsync daemon%s is running but did not answer; restart it with: fdsync stop && fdsync start", pidNote(other))
	}
	creds, err := client.LoadCredentials(credPath)
	if err != nil {
		lock.Close()
		return nil, noop, fmt.Errorf("not connected: run `fdsync connect` first (%v)", err)
	}
	base := strings.TrimRight(creds.ServerURL(), "/")
	hc := &http.Client{Transport: client.PinnedTransport(creds.Fingerprint), Timeout: 60 * time.Second}
	c := &client.Client{BaseURL: base, Device: creds.Device, HTTP: hc,
		Tokens: &client.TokenSource{Creds: creds, Path: credPath, HTTP: hc, BaseURL: base},
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil))}
	return c, func() { lock.Close() }, nil
}

// waitForApproval asks the panel and blocks until the admin answers or the
// request expires. Nothing is deleted before it returns true.
func waitForApproval(d client.GitDropper, req protocol.GitDropRequest) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 11*time.Minute)
	defer cancel()
	t, err := d.GitDropStart(ctx, req)
	if err != nil {
		return false, fmt.Errorf("ask the server: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Approve this in the fdsync panel (dashboard or the connection's page). Code: %s\n", t.Code)
	fmt.Fprintf(os.Stderr, "Waiting until %s; Ctrl+C cancels. Nothing is deleted before you approve.\n", t.Expires.Local().Format("15:04"))
	fails := 0
	for t.State == "pending" {
		next, err := d.GitDropWait(ctx, t.ID)
		if err != nil {
			fails++
			if ctx.Err() != nil || fails > 5 {
				return false, fmt.Errorf("lost the server while waiting: %w", err)
			}
			time.Sleep(2 * time.Second)
			continue
		}
		fails, t = 0, next
	}
	switch t.State {
	case "approved":
		return true, nil
	case "denied":
		return false, errors.New("denied in the panel; nothing was deleted")
	default:
		return false, errors.New("nobody answered in time; nothing was deleted")
	}
}

// insideStore reports whether a registered git dir lies in fdsync's store,
// so a damaged registry can't make drop delete anything else.
func insideStore(gitDir string) bool {
	repos := filepath.Join(gitstore.Home(), "repos") + string(filepath.Separator)
	return gitDir != "" && strings.HasPrefix(filepath.Clean(gitDir)+string(filepath.Separator), repos) &&
		filepath.Clean(gitDir)+string(filepath.Separator) != repos
}

func repoDrop(args []string) {
	fs := flag.NewFlagSet("repo drop", flag.ExitOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "fdsync state directory (daemon socket)")
	credPath := fs.String("credentials", defaultCredentials(), "credentials saved by connect (when no daemon runs)")
	fs.Usage = func() { fmt.Fprint(os.Stderr, gitHelpText); fs.PrintDefaults() }
	_ = fs.Parse(args)
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fatal(err)
	}
	wt := canonicalOr(abs)

	repo, ok, err := gitstore.Find(wt)
	if err != nil {
		fatal(err)
	}
	managed := ok
	switch {
	case ok && repo.WorkTree != wt:
		fatal(fmt.Errorf("%s is inside %s, which fdsync took over; drop that one", wt, repo.WorkTree))
	case ok && repo.GitDir == "":
		fatal(fmt.Errorf("%s has no repository already", wt))
	case ok && !insideStore(repo.GitDir):
		fatal(fmt.Errorf("the registry names %s, which is outside %s; not deleting it", repo.GitDir, gitstore.Home()))
	case !ok:
		fi, err := os.Lstat(filepath.Join(wt, ".git"))
		if err != nil || !fi.IsDir() {
			fatal(fmt.Errorf("%s has no .git folder to drop", wt))
		}
		repo = gitstore.Repo{WorkTree: wt}
	}
	branch, commits, size := gitstore.Summary(repo)
	what := fmt.Sprintf("%d commits, %s", commits, humanBytes(size))
	if branch != "" {
		what = "branch " + branch + ", " + what
	}
	fmt.Fprintf(os.Stderr, "Dropping deletes the git history of %s (%s). The files stay.\n", wt, what)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	d, done, err := gitDropper(ctx, *dataDir, *credPath)
	cancel()
	if err != nil {
		fatal(err)
	}
	approved, err := waitForApproval(d, protocol.GitDropRequest{Path: wt, Managed: managed, Branch: branch, Commits: commits, Bytes: size})
	done()
	if !approved {
		fatal(err)
	}

	if managed {
		if err := os.RemoveAll(repo.GitDir); err != nil {
			fatal(err)
		}
		if err := gitstore.SetGitDir(wt, ""); err != nil {
			fatal(err)
		}
	} else {
		// A plain .git: taken over first (registered without repository, the
		// daemon settled), so deleting it is not synced as a deletion.
		if err := gitstore.Register(gitstore.Repo{WorkTree: wt}); err != nil {
			fatal(err)
		}
		settleDaemon(wt, *dataDir)
		if err := os.RemoveAll(filepath.Join(wt, ".git")); err != nil {
			fatal(err)
		}
	}
	fmt.Printf("Dropped the git history of %s. It stays taken over without a repository (its .git keeps out of sync).\n", wt)
	fmt.Println("Attach a repository with: fdsync repo attach URL [BRANCH|TAG|COMMIT]")
}

// ---------------------------------------------------------------- fdsync repo attach

func repoAttach(args []string) {
	fs := flag.NewFlagSet("repo attach", flag.ExitOnError)
	dirFlag := fs.String("dir", ".", "the project folder")
	remote := fs.String("remote", "origin", "name for the remote")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, "Usage: fdsync repo attach [--dir DIR] [--remote NAME] URL [BRANCH|TAG|COMMIT]\n\n")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)
	if fs.NArg() < 1 || fs.NArg() > 2 {
		fs.Usage()
		os.Exit(2)
	}
	url, ref := fs.Arg(0), fs.Arg(1)
	abs, err := filepath.Abs(*dirFlag)
	if err != nil {
		fatal(err)
	}
	wt := canonicalOr(abs)
	if fi, err := os.Stat(wt); err != nil || !fi.IsDir() {
		fatal(fmt.Errorf("%s is not a folder", wt))
	}

	old, ok, err := gitstore.Find(wt)
	if err != nil {
		fatal(err)
	}
	switch {
	case ok && old.WorkTree != wt:
		fatal(fmt.Errorf("%s is inside %s, which fdsync took over", wt, old.WorkTree))
	case ok && old.GitDir != "":
		fatal(fmt.Errorf("%s already has a repository; drop it first (fdsync repo drop)", wt))
	case !ok:
		if _, err := os.Lstat(filepath.Join(wt, ".git")); err == nil {
			fatal(fmt.Errorf("%s has its own .git; take it over (fdsync repo adopt) or drop it first", wt))
		}
	}
	repo := gitstore.Repo{WorkTree: wt, GitDir: gitstore.GitDirFor(wt)}
	if _, err := os.Stat(repo.GitDir); err == nil {
		fatal(fmt.Errorf("%s already exists (left over?); remove it first", repo.GitDir))
	}
	if !ok { // registered (without repository) first: its .git is out of sync from now on
		if err := gitstore.Register(gitstore.Repo{WorkTree: wt}); err != nil {
			fatal(err)
		}
	}
	fail := func(err error) {
		_ = os.RemoveAll(repo.GitDir)
		if !ok {
			_ = gitstore.Unregister(wt)
		}
		fatal(err)
	}
	if err := gitstore.EnsureDir(filepath.Dir(repo.GitDir)); err != nil {
		fail(err)
	}
	git := func(args ...string) (string, error) { return gitstore.Git(repo, args...) }
	if _, err := git("init", "-q"); err != nil {
		fail(err)
	}
	if err := setupRepo(repo); err != nil {
		fail(err)
	}
	if _, err := git("remote", "add", *remote, url); err != nil {
		fail(err)
	}
	fetch := exec.Command("git", "fetch", "--tags", *remote)
	fetch.Env, fetch.Dir = gitstore.Env(&repo), wt
	fetch.Stdout, fetch.Stderr = os.Stderr, os.Stderr
	if err := fetch.Run(); err != nil {
		fail(fmt.Errorf("git fetch %s failed (for a private GitHub repository: fdsync gh auth login)", url))
	}

	if ref == "" { // the remote's default branch
		_, _ = git("remote", "set-head", *remote, "--auto")
		out, err := git("symbolic-ref", "-q", "--short", "refs/remotes/"+*remote+"/HEAD")
		if err != nil {
			fail(fmt.Errorf("%s has no default branch; give a branch, tag or commit", url))
		}
		ref = strings.TrimPrefix(strings.TrimSpace(out), *remote+"/")
	}
	var where string
	if _, err := git("rev-parse", "-q", "--verify", "refs/remotes/"+*remote+"/"+ref); err == nil {
		// A branch: a local branch of the same name, tracking it.
		for _, step := range [][]string{
			{"symbolic-ref", "HEAD", "refs/heads/" + ref},
			{"reset", "-q", "--mixed", *remote + "/" + ref}, // the files stay as they are
			{"branch", "-q", "--set-upstream-to=" + *remote + "/" + ref, ref},
		} {
			if _, err := git(step...); err != nil {
				fail(err)
			}
		}
		where = "branch " + ref + " (tracking " + *remote + "/" + ref + ")"
	} else {
		sha, err := git("rev-parse", "-q", "--verify", ref+"^{commit}")
		if err != nil { // a commit no ref points at: fetch it by name
			if _, ferr := git("fetch", "-q", *remote, ref); ferr == nil {
				sha, err = git("rev-parse", "-q", "--verify", "FETCH_HEAD^{commit}")
			}
		}
		if err != nil {
			fail(fmt.Errorf("%s has no branch, tag or commit %q", url, ref))
		}
		sha = strings.TrimSpace(sha)
		if _, err := git("update-ref", "--no-deref", "HEAD", sha); err != nil {
			fail(err)
		}
		if _, err := git("reset", "-q", "--mixed", "HEAD"); err != nil {
			fail(err)
		}
		where = ref + " (detached at " + sha[:12] + ")"
	}
	if err := gitstore.SetGitDir(wt, repo.GitDir); err != nil {
		fail(err)
	}
	changed := 0
	if out, err := git("status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
		changed = len(strings.Split(strings.TrimSpace(out), "\n"))
	}
	fmt.Printf("Attached %s to %s at %s.\n", wt, gitstore.CleanURL(url), where)
	fmt.Printf("The files were not changed: %d paths differ from it (fdsync git status).\n", changed)
}
