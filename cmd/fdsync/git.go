package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"fdsync/internal/client"
	"fdsync/internal/gitstore"
)

const gitHelpText = `fdsync git / gh / repo — keep a project's git data and gh token out of the project

Usage:
  fdsync git <git arguments>      run git; in a taken-over project it uses the repository
                                  fdsync keeps outside the folder (the folder has no .git).
                                  -C DIR works as in git. Outside taken-over projects it is
                                  plain git, still with fdsync's credentials (see below).
  fdsync gh  <gh arguments>       run gh with its token in fdsync's config, not ~/.config/gh;
                                  in a taken-over project gh finds its repository as usual

  fdsync git init [DIR]           new repository, kept outside DIR from the start
  fdsync git clone URL [DIR]      clone; DIR gets the files, the repository stays outside

  fdsync repo adopt   [DIR]       take over a project: move DIR/.git out of it. A running
                                  daemon finishes a sync round first, so the move is never
                                  taken for a deletion.
  fdsync repo release [DIR]       give it back: the repository becomes DIR/.git again
  fdsync repo drop    [DIR]       delete DIR's git history; the files stay. Prints a code and
                                  waits (10 minutes) until the admin approves it in the panel
                                  (dashboard or the connection's page); it cannot be approved
                                  from WSL. A plain DIR/.git is taken over first. Afterwards
                                  DIR stays taken over "without repository".
  fdsync repo attach  URL [REF]   give a taken-over project without repository (or a folder
                                  without .git) a new one: fetch URL and point HEAD at REF,
                                  a branch (tracked), tag or commit; default: the remote's
                                  default branch. Files are not touched: how they differ shows
                                  in fdsync git status. Refused if DIR already has a repository.
  fdsync repo list                taken-over projects, their binding, "no repository"; gh's state
  fdsync repo gh-install          download the newest gh for fdsync gh (checksum-verified;
                                  not put on PATH)

Options:
  adopt, release:  --data-dir DIR       fdsync state directory (to reach the daemon)
  drop:            --data-dir DIR       fdsync state directory (daemon socket)
                   --credentials FILE   pairing credentials, when no daemon runs
  attach:          --dir DIR            the project folder (default: the current folder)
                   --remote NAME        name for the remote (default: origin)
  list:            --json               machine-readable output
                   --data-dir DIR       fdsync state directory (bindings)

Everything after "git" or "gh" goes to git or gh unchanged.

Where things live:
  repositories   ~/.local/share/fdsync/git/repos   (registry.json next to them)
  gh             ~/.local/share/fdsync/git/bin/gh  (or $FDSYNC_GH)
  gh token       ~/.config/fdsync/gh/hosts.yml     (sign in with: fdsync gh auth login)
  git config     ~/.config/fdsync/git/config       (read only by git that fdsync runs)
  ($XDG_DATA_HOME and $XDG_CONFIG_HOME move these, as usual.)

Credentials:
  git run by fdsync reads ~/.gitconfig and the repository's config as usual,
  then fdsync's git config, so its values win, and uses fdsync gh as its only
  credential helper: helpers from anywhere else are dropped, and
  -c credential.* / url.* / include.* / http.*.extraHeader / core.askPass are
  refused. Plain git never reads fdsync's config or token.
  "fdsync gh auth ..." writes what gh would put in ~/.gitconfig (setup-git,
  login's "Authenticate Git with your GitHub credentials?") into fdsync's git
  config instead, and login / refresh keep the token in hosts.yml above,
  never a system keyring.

Sync:
  A taken-over project's .git never syncs from then on, in either direction
  (the panel shows it as "Managed by fdsync"); a copy already on Windows stays
  as it was. ` + "`fdsync repo release`" + ` makes .git sync again if the folder's
  rules include it.

Panel:
  The connection's page lists the taken-over projects and gh's version and
  accounts (never the token), shows drop requests to approve or deny, and,
  when a project is expanded, reads its repository on the client: branch,
  upstream ahead/behind, uncommitted changes, remotes (without credentials)
  and the last 50 commits. The AI skill for all this can be copied there.

GUIDE FOR AI ASSISTANTS
  - In a taken-over project there is no .git, so plain git and gh find
    nothing, and that is expected. Use "fdsync git ..." exactly as you would
    use "git ...", and "fdsync gh ..." exactly as you would use "gh ...";
    use "fdsync git init" / "fdsync git clone" for new repositories.
  - Don't run "fdsync repo adopt/release/drop/attach" unless the user asks.
    drop waits for the user's approval in the panel: tell them the code; don't
    try to approve it yourself. Ask before anything that overwrites files
    (checkout -- ., reset --hard).
  - Credentials stay with fdsync. Never write credential, url.*.insteadOf or
    http.*.extraHeader into the global or system git config, never run plain
    "gh auth login" or "gh auth setup-git", never use credential.helper
    store/cache or ~/.git-credentials, never put a token in a remote URL, a
    shell profile, .env, project files, other tools, or GH_TOKEN/GITHUB_TOKEN,
    and never read or print a token ("gh auth token", hosts.yml).
  - Not signed in: ask the user to run "fdsync gh auth login" themselves.
`

// ---------------------------------------------------------------- fdsync git

func gitCmd(args []string) {
	cwd, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	if key := credentialOverride(args); key != "" {
		fatal(fmt.Errorf("fdsync git does not take %s from the command line: credentials come only from fdsync gh (fdsync gh auth login)", key))
	}
	dir, sub, at, explicit := gitTarget(canonicalOr(cwd), args)
	if explicit {
		execGit(nil, args) // --git-dir / --work-tree given: the caller decides
	}
	switch sub {
	case "init":
		if gitInit(dir, args, at) {
			return
		}
	case "clone":
		gitClone(args, at, dir)
		return
	}
	repo, ok, err := gitstore.Find(dir)
	if err != nil {
		fatal(err)
	}
	if !ok {
		execGit(nil, args)
	}
	if repo.GitDir == "" {
		fatal(fmt.Errorf("%s has no repository (it was dropped): attach one with `fdsync repo attach URL [REF]`, or `fdsync git init`", repo.WorkTree))
	}
	execGit(&repo, args)
}

// credentialOverride finds a -c or --config-env option (before the
// subcommand) that would give git credentials other than fdsync gh's.
func credentialOverride(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		var kv string
		switch {
		case (a == "-c" || a == "--config-env") && i+1 < len(args):
			kv = args[i+1]
			i++
		case strings.HasPrefix(a, "--config-env="):
			kv = strings.TrimPrefix(a, "--config-env=")
		case strings.HasPrefix(a, "-c") && len(a) > 2 && a != "-C":
			kv = a[2:]
		case gitGlobalsWithValue[a] || a == "-C" || a == "--git-dir" || a == "--work-tree":
			i++
			continue
		case strings.HasPrefix(a, "-"):
			continue
		default:
			return "" // the subcommand: what follows is its own
		}
		key, _, _ := strings.Cut(kv, "=")
		if gitstore.CredentialKey(key) {
			return key
		}
	}
	return ""
}

// gitGlobalsWithValue are git options before the subcommand that take the
// next argument as their value.
var gitGlobalsWithValue = map[string]bool{"-c": true, "--namespace": true, "--config-env": true, "--super-prefix": true}

// gitTarget follows git's own -C options to the folder git will run in and
// finds the subcommand (its index in args). explicit reports --git-dir or
// --work-tree, which fdsync then leaves alone.
func gitTarget(cwd string, args []string) (dir, sub string, at int, explicit bool) {
	dir = cwd
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-C" && i+1 < len(args):
			dir = resolvePath(dir, args[i+1])
			i++
		case strings.HasPrefix(a, "-C") && len(a) > 2:
			dir = resolvePath(dir, a[2:])
		case a == "--git-dir" || a == "--work-tree" || strings.HasPrefix(a, "--git-dir=") || strings.HasPrefix(a, "--work-tree="):
			explicit = true
			if !strings.Contains(a, "=") {
				i++
			}
		case gitGlobalsWithValue[a]:
			i++
		case strings.HasPrefix(a, "-"):
		default:
			return dir, a, i, explicit
		}
	}
	return dir, "", len(args), explicit
}

func resolvePath(base, p string) string {
	if p == "" {
		return base
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	return canonicalOr(p)
}

// canonicalOr resolves symlinks in p as far as it exists (a folder about
// to be created keeps its unresolved tail).
func canonicalOr(p string) string {
	p = filepath.Clean(p)
	if c, err := gitstore.Canonical(p); err == nil {
		return c
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p
	}
	return filepath.Join(canonicalOr(parent), filepath.Base(p))
}

// gitEnv is the environment for a git child: GIT_DIR and GIT_WORK_TREE are
// set here only, for a taken-over project, and never inherited otherwise.
func gitEnv(repo *gitstore.Repo) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_DIR=") || strings.HasPrefix(kv, "GIT_WORK_TREE=") {
			continue
		}
		env = append(env, kv)
	}
	if repo != nil {
		env = append(env, "GIT_DIR="+repo.GitDir, "GIT_WORK_TREE="+repo.WorkTree)
	}
	return gitstore.WithConfig(env) // fdsync's own git config (gh's credential helper) on top
}

// execGit replaces this process with git, so input, output, signals and the
// exit code are git's own. It does not return.
func execGit(repo *gitstore.Repo, args []string) {
	git, err := exec.LookPath("git")
	if err != nil {
		fatal(errors.New("git is not installed"))
	}
	fatal(syscall.Exec(git, append([]string{"git"}, args...), gitEnv(repo)))
}

// runGit runs git as a child (for setup steps), output to stderr.
func runGit(repo *gitstore.Repo, dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Env, cmd.Dir = gitEnv(repo), dir
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

// gitExit ends fdsync with git's exit code after a failed child run.
func gitExit(err error) {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		os.Exit(ee.ExitCode())
	}
	fatal(err)
}

// credentialHelper makes git fetch and push to GitHub use fdsync gh's token.
func credentialHelper() []string {
	h := gitstore.CredentialHelper()
	if h == "" {
		return nil
	}
	return []string{"", h}
}

const credentialKey = "credential.https://github.com.helper"

// setupRepo points a taken-over repository at its folder and at fdsync gh.
func setupRepo(repo gitstore.Repo) error {
	if err := runGit(&repo, repo.WorkTree, "config", "core.worktree", repo.WorkTree); err != nil {
		return err
	}
	if err := runGit(&repo, repo.WorkTree, "config", "core.bare", "false"); err != nil {
		return err
	}
	_ = runGit(&repo, repo.WorkTree, "config", "--unset-all", credentialKey)
	for _, h := range credentialHelper() {
		if err := runGit(&repo, repo.WorkTree, "config", "--add", credentialKey, h); err != nil {
			return err
		}
	}
	return nil
}

// Options of git init and git clone that take the next argument as a value.
var (
	initWithValue  = map[string]bool{"-b": true, "--initial-branch": true, "--template": true, "--object-format": true, "--ref-format": true, "--separate-git-dir": true}
	cloneWithValue = map[string]bool{"-o": true, "--origin": true, "-b": true, "--branch": true, "-u": true, "--upload-pack": true,
		"--reference": true, "--reference-if-able": true, "--separate-git-dir": true, "--depth": true, "--shallow-since": true,
		"--shallow-exclude": true, "-c": true, "--config": true, "--server-option": true, "-j": true, "--jobs": true,
		"--template": true, "--filter": true, "--bundle-uri": true, "--ref-format": true, "--revision": true}
)

// splitArgs separates the positional arguments of a subcommand from its
// options (withValue: options whose value is the next argument).
func splitArgs(args []string, withValue map[string]bool) (opts, pos []string, has map[string]bool) {
	has = map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			name, _, _ := strings.Cut(a, "=")
			has[name] = true
			opts = append(opts, a)
			if withValue[a] && i+1 < len(args) {
				opts = append(opts, args[i+1])
				i++
			}
			continue
		}
		pos = append(pos, a)
	}
	return opts, pos, has
}

// gitInit makes a new repository outside the folder. It returns false when
// plain handling should go on (inside a taken-over project, or the caller
// chose --separate-git-dir / --bare).
func gitInit(dir string, args []string, at int) bool {
	opts, pos, has := splitArgs(args[at+1:], initWithValue)
	if has["--separate-git-dir"] || has["--bare"] {
		return false
	}
	target := dir
	if len(pos) > 0 {
		target = resolvePath(dir, pos[0])
	}
	dropped := false // a taken-over project without repository gets a new one
	if r, ok, err := gitstore.Find(canonicalOr(target)); err != nil {
		fatal(err)
	} else if ok && r.GitDir == "" && r.WorkTree == canonicalOr(target) {
		dropped = true
	} else if ok {
		return false // git init in a taken-over project: re-initializes it
	}
	if _, err := os.Lstat(filepath.Join(target, ".git")); err == nil {
		fatal(fmt.Errorf("%s is already a git repository; take it over with `fdsync repo adopt`", target))
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		fatal(err)
	}
	target = canonicalOr(target)
	repo := gitstore.Repo{WorkTree: target, GitDir: gitstore.GitDirFor(target)}
	if _, err := os.Stat(repo.GitDir); err == nil {
		fatal(fmt.Errorf("%s already exists", repo.GitDir))
	}
	if err := gitstore.EnsureDir(filepath.Dir(repo.GitDir)); err != nil {
		fatal(err)
	}
	// -C is already applied (target); the other global options stay.
	var globals []string
	for i := 0; i < at; i++ {
		switch a := args[i]; {
		case a == "-C":
			i++
		case strings.HasPrefix(a, "-C"):
		default:
			globals = append(globals, a)
		}
	}
	cmd := exec.Command("git", append(append(globals, "init"), opts...)...)
	cmd.Env, cmd.Dir = gitEnv(&repo), target
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		gitExit(err)
	}
	if err := setupRepo(repo); err != nil {
		fatal(err)
	}
	var err error
	if dropped {
		err = gitstore.SetGitDir(repo.WorkTree, repo.GitDir)
	} else {
		err = gitstore.Register(repo)
	}
	if err != nil {
		fatal(err)
	}
	return true
}

// gitClone clones with the repository outside the new folder.
func gitClone(args []string, at int, dir string) {
	_, pos, has := splitArgs(args[at+1:], cloneWithValue)
	if has["--separate-git-dir"] || has["--bare"] || has["--mirror"] || len(pos) == 0 {
		execGit(nil, args) // no work tree, or the caller decides: plain git
	}
	target := ""
	if len(pos) > 1 {
		target = resolvePath(dir, pos[1])
	} else {
		target = resolvePath(dir, humanish(pos[0]))
	}
	repo := gitstore.Repo{WorkTree: target, GitDir: gitstore.GitDirFor(target)}
	if _, err := os.Stat(repo.GitDir); err == nil {
		fatal(fmt.Errorf("%s already exists", repo.GitDir))
	}
	if err := gitstore.EnsureDir(filepath.Dir(repo.GitDir)); err != nil {
		fatal(err)
	}
	// The clone itself may need fdsync gh's token (a private GitHub repository).
	var cred []string
	for i, h := range credentialHelper() {
		if i == 0 {
			cred = append(cred, "-c", credentialKey+"=")
			continue
		}
		cred = append(cred, "-c", credentialKey+"="+h)
	}
	full := append(append(append([]string{}, cred...), args[:at+1]...), "--separate-git-dir="+repo.GitDir)
	full = append(full, args[at+1:]...)
	cmd := exec.Command("git", full...)
	cmd.Env = gitEnv(nil)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(repo.GitDir)
		gitExit(err)
	}
	// git left a ".git" file pointing at the repository: the folder must have none.
	repo.WorkTree = canonicalOr(target)
	if err := os.Remove(filepath.Join(repo.WorkTree, ".git")); err != nil {
		fatal(err)
	}
	if err := setupRepo(repo); err != nil {
		fatal(err)
	}
	if err := gitstore.Register(repo); err != nil {
		fatal(err)
	}
}

// humanish is the folder git clone would make for url
// ("https://x/y/repo.git" → "repo").
func humanish(url string) string {
	u := strings.TrimRight(url, "/")
	u = strings.TrimSuffix(u, "/.git")
	u = strings.TrimSuffix(u, ".git")
	if i := strings.LastIndexAny(u, "/:"); i >= 0 {
		u = u[i+1:]
	}
	if u == "" {
		u = "repo"
	}
	return u
}

// ---------------------------------------------------------------- fdsync gh

func ghCmd(args []string) {
	bin := gitstore.GHBinary()
	if fi, err := os.Stat(bin); err != nil || fi.IsDir() {
		fatal(fmt.Errorf("gh is not installed for fdsync: run `fdsync repo gh-install` (or set FDSYNC_GH)"))
	}
	cfg := gitstore.GHConfigDir()
	if err := gitstore.EnsureDir(cfg); err != nil {
		fatal(err)
	}
	// In a taken-over project gh (like git) must find the repository: it
	// runs git to learn the current repository and branch.
	var repo *gitstore.Repo
	if cwd, err := os.Getwd(); err == nil {
		if r, ok, err := gitstore.Find(canonicalOr(cwd)); err == nil && ok && r.GitDir != "" {
			repo = &r
		}
	}
	env, args, err := ghEnv(os.Environ(), args, repo)
	if err != nil {
		fatal(err)
	}
	fatal(syscall.Exec(bin, append([]string{"gh"}, args...), env))
}

// ghEnv is the environment (and arguments) fdsync gh runs gh with: the token
// in fdsync's GH_CONFIG_DIR, git reading fdsync's git config on top of the
// usual files. For `auth` commands git's global config is fdsync's file, so
// what gh writes there (login's "Authenticate Git with your GitHub
// credentials?", setup-git) never reaches ~/.gitconfig, and login and refresh
// keep the token in GH_CONFIG_DIR rather than a system keyring.
//
// repo is the taken-over project gh runs in (nil: none): GIT_DIR and
// GIT_WORK_TREE point the git gh runs at its repository.
func ghEnv(environ, args []string, repo *gitstore.Repo) ([]string, []string, error) {
	if repo != nil {
		var kept []string
		for _, kv := range environ {
			if !strings.HasPrefix(kv, "GIT_DIR=") && !strings.HasPrefix(kv, "GIT_WORK_TREE=") {
				kept = append(kept, kv)
			}
		}
		environ = append(kept, "GIT_DIR="+repo.GitDir, "GIT_WORK_TREE="+repo.WorkTree)
	}
	env := gitstore.WithConfig(environ)
	if len(args) == 0 || args[0] != "auth" {
		return env, args, nil
	}
	file := gitstore.GitConfigFile()
	if err := gitstore.EnsureDir(filepath.Dir(file)); err != nil {
		return nil, nil, err
	}
	kept := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "GIT_CONFIG_GLOBAL=") {
			kept = append(kept, kv)
		}
	}
	env = append(kept, "GIT_CONFIG_GLOBAL="+file)
	if len(args) > 1 && (args[1] == "login" || args[1] == "refresh") && !hasFlag(args[2:], "--insecure-storage") {
		args = append(append([]string{}, args...), "--insecure-storage")
	}
	return env, args, nil
}

func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == name || strings.HasPrefix(a, name+"=") {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- fdsync repo

func repoCmd(args []string) {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, _ = io.WriteString(os.Stdout, gitHelpText)
		return
	}
	switch args[0] {
	case "adopt":
		repoAdopt(args[1:])
	case "release":
		repoRelease(args[1:])
	case "drop":
		repoDrop(args[1:])
	case "attach":
		repoAttach(args[1:])
	case "list", "ls":
		repoList(args[1:])
	case "gh-install":
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		v, err := gitstore.InstallGH(ctx)
		if err != nil {
			fatal(err)
		}
		fmt.Printf("gh %s installed for fdsync gh (%s).\nSign in with: fdsync gh auth login\n", v, gitstore.GHBinary())
	default:
		fmt.Fprint(os.Stderr, gitHelpText)
		os.Exit(2)
	}
}

// repoFlags parses [--data-dir DIR] [DIR] for adopt and release.
func repoFlags(name string, args []string) (dir, dataDir string) {
	fs := flag.NewFlagSet("repo "+name, flag.ExitOnError)
	dd := fs.String("data-dir", defaultDataDir(), "fdsync state directory (bindings, daemon socket)")
	fs.Usage = func() { fmt.Fprint(os.Stderr, gitHelpText); fs.PrintDefaults() }
	_ = fs.Parse(args)
	dir = "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fatal(err)
	}
	return canonicalOr(abs), *dd
}

// bindingOf returns the binding whose folder contains dir, if any.
func bindingOf(dir, dataDir string) *client.Binding {
	var best *client.Binding
	for _, b := range loadBindings(dataDir) {
		root := canonicalOr(b.Root)
		if dir == root || strings.HasPrefix(dir, root+string(filepath.Separator)) {
			if best == nil || len(root) > len(best.Root) {
				bb := b
				bb.Root = root
				best = &bb
			}
		}
	}
	return best
}

// settleDaemon makes a running daemon finish a round of every binding that
// contains dir (bindings from the panel and from --bind alike). Those rounds
// read the registry as it is now, so no scan still running from before can
// take a moved .git for a deletion. It returns the folders; without a
// daemon there is nothing to wait for. A daemon that can't be asked stops
// the adoption: guessing would risk the Windows copy.
func settleDaemon(dir, dataDir string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	ipc, err := client.DialLocalIPC(ctx, filepath.Join(dataDir, "daemon.sock"))
	if err != nil {
		return nil // no daemon running
	}
	fmt.Fprintln(os.Stderr, "Letting the daemon finish a sync round of this folder first...")
	res, err := ipc.SyncPath(ctx, dir)
	if err != nil {
		_ = gitstore.Unregister(dir)
		fatal(fmt.Errorf("the daemon did not answer (%v); nothing was moved. Try again, or stop the daemon first", err))
	}
	if res.Error != "" {
		// The rounds still started after the registry changed: safe to go on.
		fmt.Fprintf(os.Stderr, "fdsync: note: the round did not finish cleanly (%s); continuing\n", res.Error)
	}
	return res.Folders
}

func sameDevice(a, b string) bool {
	var sa, sb syscall.Stat_t
	if syscall.Stat(a, &sa) != nil || syscall.Stat(b, &sb) != nil {
		return false
	}
	return sa.Dev == sb.Dev
}

func repoAdopt(args []string) {
	wt, dataDir := repoFlags("adopt", args)
	if r, ok, err := gitstore.Find(wt); err != nil {
		fatal(err)
	} else if ok && r.WorkTree == wt {
		fatal(fmt.Errorf("%s is already taken over", wt))
	} else if ok {
		fatal(fmt.Errorf("%s is inside %s, which fdsync already took over", wt, r.WorkTree))
	}
	dotGit := filepath.Join(wt, ".git")
	fi, err := os.Lstat(dotGit)
	switch {
	case errors.Is(err, os.ErrNotExist):
		fatal(fmt.Errorf("%s has no .git (for a new repository use `fdsync git init`)", wt))
	case err != nil:
		fatal(err)
	case !fi.IsDir():
		fatal(fmt.Errorf("%s is not a folder (a linked worktree or submodule): not supported", dotGit))
	}
	repo := gitstore.Repo{WorkTree: wt, GitDir: gitstore.GitDirFor(wt)}
	if _, err := os.Stat(repo.GitDir); err == nil {
		fatal(fmt.Errorf("%s already exists", repo.GitDir))
	}
	if err := gitstore.EnsureDir(filepath.Dir(repo.GitDir)); err != nil {
		fatal(err)
	}
	if !sameDevice(dotGit, filepath.Dir(repo.GitDir)) {
		fatal(fmt.Errorf("%s and %s are on different filesystems: moving between them is not supported", wt, gitstore.Home()))
	}
	// Registered first: from the next round on the daemon keeps .git out of
	// sync, so moving it away is not seen as deleting it.
	if err := gitstore.Register(repo); err != nil {
		fatal(err)
	}
	folders := settleDaemon(wt, dataDir)
	if err := os.Rename(dotGit, repo.GitDir); err != nil {
		_ = gitstore.Unregister(wt)
		fatal(fmt.Errorf("move %s: %w", dotGit, err))
	}
	if err := setupRepo(repo); err != nil {
		fatal(fmt.Errorf("moved, but configuring it failed (fix with `fdsync git config core.worktree %s`): %w", wt, err))
	}
	fmt.Printf("Took over %s: it has no .git now. Use `fdsync git ...` there.\n", wt)
	if len(folders) == 0 {
		if b := bindingOf(wt, dataDir); b != nil {
			folders = []string{b.Folder} // the daemon isn't running; it reads the registry when it starts
		}
	}
	if len(folders) > 0 {
		fmt.Printf("Its .git no longer syncs (%s); a copy already on Windows stays as it was.\n", strings.Join(folders, ", "))
	}
}

func repoRelease(args []string) {
	wt, dataDir := repoFlags("release", args)
	repo, ok, err := gitstore.Find(wt)
	if err != nil {
		fatal(err)
	}
	if !ok || repo.WorkTree != wt {
		fatal(fmt.Errorf("%s is not a taken-over project (see `fdsync repo list`)", wt))
	}
	dotGit := filepath.Join(wt, ".git")
	if _, err := os.Lstat(dotGit); err == nil {
		fatal(fmt.Errorf("%s exists; move it away first", dotGit))
	}
	if repo.GitDir == "" { // dropped: nothing to move back, only the exclusion ends
		if err := gitstore.Unregister(wt); err != nil {
			fatal(err)
		}
		fmt.Printf("Released %s (it had no repository).\n", wt)
		if b := bindingOf(wt, dataDir); b != nil {
			fmt.Printf("If the rules of %s include .git and Windows still has one, it syncs back into this folder.\n", b.Folder)
		}
		return
	}
	_ = runGit(&repo, wt, "config", "--unset", "core.worktree")
	_ = runGit(&repo, wt, "config", "--unset-all", credentialKey)
	if err := os.Rename(repo.GitDir, dotGit); err != nil {
		fatal(fmt.Errorf("move %s: %w", repo.GitDir, err))
	}
	if err := gitstore.Unregister(wt); err != nil {
		fatal(err)
	}
	fmt.Printf("Released %s: its repository is back in %s.\n", wt, dotGit)
	if b := bindingOf(wt, dataDir); b != nil {
		fmt.Printf("If the rules of %s include it, .git syncs again; a Windows copy from before %s may conflict.\n",
			b.Folder, repo.Since.Local().Format("2006-01-02 15:04"))
	}
}

func repoList(args []string) {
	fs := flag.NewFlagSet("repo list", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "machine-readable output")
	dataDir := fs.String("data-dir", defaultDataDir(), "fdsync state directory (bindings)")
	_ = fs.Parse(args)
	repos, err := gitstore.List()
	if err != nil {
		fatal(err)
	}
	type item struct {
		Path     string    `json:"path"`
		GitDir   string    `json:"gitDir"`
		Since    time.Time `json:"since"`
		Binding  string    `json:"binding,omitempty"`
		NoRepo   bool      `json:"noRepo,omitempty"`
		Problems []string  `json:"problems,omitempty"`
	}
	out := []item{}
	for _, r := range repos {
		it := item{Path: r.WorkTree, GitDir: r.GitDir, Since: r.Since, NoRepo: r.GitDir == ""}
		if b := bindingOf(r.WorkTree, *dataDir); b != nil {
			it.Binding = b.Folder
		}
		if _, err := os.Stat(r.WorkTree); err != nil {
			it.Problems = append(it.Problems, "the project folder is missing")
		}
		if _, err := os.Stat(r.GitDir); err != nil && r.GitDir != "" {
			it.Problems = append(it.Problems, "the repository is missing")
		}
		if _, err := os.Lstat(filepath.Join(r.WorkTree, ".git")); err == nil {
			it.Problems = append(it.Problems, "a new .git appeared in the project folder")
		}
		out = append(out, it)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		return
	}
	if len(out) == 0 {
		fmt.Println("No taken-over projects. Take one over with `fdsync repo adopt` in its folder.")
		return
	}
	for _, it := range out {
		fmt.Printf("%s\n  since %s", it.Path, it.Since.Local().Format("2006-01-02 15:04"))
		if it.Binding != "" {
			fmt.Printf(" · binding %s", it.Binding)
		}
		if it.NoRepo {
			fmt.Print(" · no repository (fdsync repo attach URL [REF])")
		}
		fmt.Println()
		for _, p := range it.Problems {
			fmt.Printf("  ! %s\n", p)
		}
	}
	st := gitstore.Status().GH
	switch {
	case !st.Installed:
		fmt.Println("\ngh: not installed (fdsync repo gh-install)")
	case len(st.Accounts) == 0:
		fmt.Printf("\ngh %s: not signed in (fdsync gh auth login)\n", st.Version)
	default:
		for _, a := range st.Accounts {
			fmt.Printf("\ngh %s: %s on %s", st.Version, a.User, a.Host)
		}
		fmt.Println()
	}
}
