package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"fdsync/internal/gitstore"
)

// fdsync spr ARGS runs `git spr ARGS` (github.com/ejoffe/spr) the way
// fdsync git runs git, plus what spr needs that it can't find on its own:
//
//   - a GitHub token: spr reads GITHUB_TOKEN, ~/.config/gh/hosts.yml or
//     ~/.config/hub, never fdsync gh's config, so it gets fdsync gh's token
//     as GITHUB_TOKEN, for this run only;
//   - spr_reword_helper on PATH (fdsync's bin folder);
//   - in a taken-over project, only while it runs: a .git pointer file (spr
//     opens the repository with go-git, which ignores GIT_DIR;
//     gitstore.PointGit) and its .spr.yml, which names the GitHub owner and
//     repository (gitstore.PlaceSPRConfig);
//   - its ~/.spr.yml and ~/.spr.state (whose state names the repository
//     after `spr check`) in the home folder only while it runs
//     (gitstore.PlaceSPRHome).
func sprCmd(args []string) {
	bin := gitstore.SPRBinary()
	if fi, err := os.Stat(bin); err != nil || fi.IsDir() {
		fatal(errors.New("spr is not installed for fdsync: run `fdsync repo spr-install`"))
	}
	cwd, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	code, err := runSPR(bin, args, cwd, ghToken)
	if err != nil {
		fatal(err)
	}
	os.Exit(code)
}

// runSPR runs spr in cwd and returns its exit code; token gives the GitHub
// token for a host.
func runSPR(bin string, args []string, cwd string, token func(host string) (string, error)) (int, error) {
	repo, err := repoTarget(cwd)
	if err != nil {
		return 0, err
	}
	taken, ok, _ := gitstore.Find(canonicalOr(cwd))
	takenOver := ok && taken.GitDir != ""

	done := func() error { return nil }
	// ~/.spr.yml and ~/.spr.state: in the home folder only while spr runs.
	homeDone, err := gitstore.PlaceSPRHome()
	if err != nil {
		return 0, fmt.Errorf("spr's files in the home folder: %w", err)
	}
	done = homeDone
	if takenOver {
		// spr opens the repository with go-git, which looks for .git in the
		// folder (GIT_DIR doesn't count): a pointer to it, for this run only.
		unpoint, err := gitstore.PointGit(*repo)
		if err != nil {
			_ = homeDone()
			return 0, err
		}
		putAway, err := gitstore.PlaceSPRConfig(*repo)
		if err != nil {
			_ = unpoint()
			_ = homeDone()
			return 0, fmt.Errorf("spr's config: %w", err)
		}
		done = func() error { return errors.Join(putAway(), unpoint(), homeDone()) }
	}
	host := sprHost(filepath.Join(repo.WorkTree, gitstore.SPRConfigName))
	tok, err := token(host)
	if err != nil {
		_ = done()
		return 0, err
	}

	env := gitEnv(repo)
	kept := env[:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "GITHUB_TOKEN=") && !strings.HasPrefix(kv, "PATH=") {
			kept = append(kept, kv)
		}
	}
	env = append(kept, "GITHUB_TOKEN="+tok, "PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))

	cmd := exec.Command(bin, args...)
	cmd.Dir, cmd.Env = cwd, env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Ctrl+C reaches spr (same terminal); fdsync stays to put .spr.yml away.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	runErr := cmd.Run()
	if err := done(); err != nil {
		fmt.Fprintf(os.Stderr, "fdsync: could not clean up after spr (%s, .git pointer, ~/.spr.*): %v\n", gitstore.SPRConfigName, err)
	}
	var ee *exec.ExitError
	if errors.As(runErr, &ee) {
		return ee.ExitCode(), nil
	}
	return 0, runErr
}

// sprHost is the GitHub host .spr.yml names (githubHost), by default github.com.
func sprHost(config string) string {
	f, err := os.Open(config)
	if err != nil {
		return "github.com"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "githubHost:"); ok {
			if v = strings.Trim(strings.TrimSpace(v), `"'`); v != "" {
				return v
			}
		}
	}
	return "github.com"
}

// ghToken asks fdsync gh for its token for host (never printed).
func ghToken(host string) (string, error) {
	bin := gitstore.GHBinary()
	if _, err := os.Stat(bin); err != nil {
		return "", errors.New("spr needs a GitHub login: run `fdsync repo gh-install`, then `fdsync gh auth login`")
	}
	env, args, err := ghEnv(os.Environ(), []string{"auth", "token", "--hostname", host}, nil)
	if err != nil {
		return "", err
	}
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil || strings.TrimSpace(out.String()) == "" {
		return "", fmt.Errorf("spr needs a GitHub login for %s: run `fdsync gh auth login` (%s)", host, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}
