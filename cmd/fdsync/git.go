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
                                  in a taken-over project gh finds its repository as usual.
                                  Calls start at least fdsync.ghInterval apart (default 3s),
                                  across all processes, git's credential helper included:
                                  one that comes too early waits. Too many calls in a short
                                  time can get a GitHub account flagged. Set it with
                                  fdsync git config --global fdsync.ghInterval 5 (seconds,
                                  or e.g. 500ms; 0: no spacing)

  fdsync git commit ...           as git commit, but a "Co-Authored-By:" line and everything
                                  after it are taken out of the message (the commit's content
                                  stays), with a warning
  fdsync git init [DIR]           new repository, kept outside DIR from the start
  fdsync git clone URL [DIR]      clone; DIR gets the files, the repository stays outside.
                                  URL may be a project fdsync took over (its folder): the
                                  clone comes from fdsync's repository for it, which becomes
                                  origin. Use this instead of "git worktree", whose new folder
                                  would get a .git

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
  fdsync repo path [--work-tree] [DIR]
                                  print the repository (git dir) of the project DIR is in,
                                  or its folder: for tools that take --git-dir / --work-tree
  fdsync repo exec [--dir DIR] COMMAND [ARGS...]
                                  run COMMAND (lazygit, tig, ...) with the project's
                                  repository and fdsync's git config and credentials
  fdsync repo gh-install          download the newest gh for fdsync gh (checksum-verified;
                                  not put on PATH)

Options:
  adopt, release:  --data-dir DIR       fdsync state directory (to reach the daemon)
  drop:            --data-dir DIR       fdsync state directory (daemon socket)
                   --credentials FILE   pairing credentials, when no daemon runs
  attach:          --dir DIR            the project folder (default: the current folder)
                   --remote NAME        name for the remote (default: origin)
  path:            --work-tree          the project folder instead of the repository
  exec:            --dir DIR            the project folder (default: the current folder)
  list:            --json               machine-readable output
                   --data-dir DIR       fdsync state directory (bindings)

Everything after "git" or "gh" goes to git or gh unchanged.

Where things live:
  repositories   ~/.local/share/fdsync/git/repos   (registry.json next to them)
  gh             ~/.local/share/fdsync/git/bin/gh  (or $FDSYNC_GH)
  gh token       ~/.config/fdsync/gh/hosts.yml     (sign in with: fdsync gh auth login)
  git config     ~/.config/fdsync/git/config       ("global" for git run by fdsync)
  gh's cache, state and data   ~/.cache/fdsync/gh, ~/.local/state/fdsync/gh,
                 ~/.local/share/fdsync/gh          (not ~/.cache/gh and the like)
  gh call spacing  ~/.local/share/fdsync/git/gh-wait (when the last call began)
  ($XDG_DATA_HOME, $XDG_CONFIG_HOME, $XDG_STATE_HOME and $XDG_CACHE_HOME move
  these, as usual.)

Configuration under fdsync:
  Git run by fdsync (fdsync git, the git that fdsync gh runs) has its own
  config; plain git never reads it.
  - Read, lowest first: what plain git reads (/etc/gitconfig,
    ~/.config/git/config, ~/.gitconfig), then the repository's, then
    fdsync's git config: its values win.
  - Written: "fdsync git config --global" (and anything git writes to its
    global config itself, such as "gh auth setup-git" or "git maintenance
    register") goes to fdsync's git config, never ~/.gitconfig.
    "--system" is not written.

Credentials:
  - Under fdsync, the credential helpers from plain git's config and the
    repository's are dropped; only those in fdsync's git config count, set
    with "fdsync git config --global credential...." (GitLab and the like).
    GitHub (github.com, gist.github.com) always uses fdsync gh, and gh's
    token is never handed to another helper.
  - Refused: credential.*, url.*, include.*, http.*.extraHeader and
    core.askPass set anywhere but fdsync's git config (the repository's,
    another --file, the system config, -c, GIT_CONFIG_PARAMETERS), and
    credential.helper "store" without a --file in fdsync's folder (it would
    keep passwords in ~/.git-credentials).
  - "fdsync gh auth login" / "refresh" keep the token in hosts.yml above,
    never a system keyring; what login writes into git's config
    ("Authenticate Git with your GitHub credentials?") goes to fdsync's.
  - Plain git and plain gh never see fdsync's token or config.

Sync:
  A taken-over project's .git never syncs from then on, in either direction
  (the panel shows it as "Managed by fdsync"); a copy already on Windows stays
  as it was. ` + "`fdsync repo release`" + ` makes .git sync again if the folder's
  rules include it.

Other git tools:
  "fdsync repo exec lazygit" runs a tool in the project with everything
  fdsync git has: the repository, fdsync's git config (user.name, ...) and
  its credentials. "fdsync repo path" only prints where the repository is,
  for tools that take it as an option:
    lazygit --git-dir="$(fdsync repo path)" --work-tree="$(fdsync repo path --work-tree)"
  (fish: --git-dir=(fdsync repo path)); the git such a tool runs then reads
  only plain git's config, without fdsync's settings or credentials.
  Neither takes Co-Authored-By lines out of commits: only fdsync git commit does.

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
  - Never put "Co-Authored-By:" (or similar attribution) into a commit
    message: fdsync git commit takes it out, with everything after it, and
    warns.
  - Run no "fdsync repo" subcommand (adopt, release, drop, attach, and also
    list, path, exec, gh-install) until the user asks for it or says yes:
    say which command and why, then wait. What they do is under "Usage"
    above. drop waits for the user's approval in the panel: tell them the
    code; don't try to approve it yourself. Ask before anything that
    overwrites files (checkout -- ., reset --hard).
  - "has no repository (it was dropped)" from fdsync git: the project's
    history was deleted on purpose. Tell the user; don't "fix" it with
    "fdsync git init" or "fdsync repo attach".
  - "fdsync git config --global" writes fdsync's own git config: use it for
    settings git under fdsync needs (user.name, user.email, ...).
  - Credentials stay with fdsync: credentials for other hosts (GitLab and
    the like) only with "fdsync git config --global credential....".
    Never write credential, url.*.insteadOf or
    http.*.extraHeader into plain git's global or system config, never run plain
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
		fatal(fmt.Errorf("fdsync git does not take %s from the command line: put credential settings in fdsync's git config (fdsync git config --global ...)", key))
	}
	if key := gitstore.CredentialParams(os.Environ()); key != "" {
		fatal(fmt.Errorf("fdsync git does not take %s from GIT_CONFIG_PARAMETERS: put credential settings in fdsync's git config (fdsync git config --global ...)", key))
	}
	dir, sub, at, explicit := gitTarget(canonicalOr(cwd), args)
	if sub == "config" {
		if why := configRefusal(args[at+1:]); why != "" {
			fatal(errors.New(why))
		}
	}
	run := func(repo *gitstore.Repo) {
		if sub == "commit" {
			gitCommit(repo, args, at) // no Co-Authored-By lines
		}
		execGit(repo, args)
	}
	if explicit {
		run(nil) // --git-dir / --work-tree given: the caller decides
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
		run(nil)
	}
	if repo.GitDir == "" {
		fatal(fmt.Errorf("%s has no repository (it was dropped): attach one with `fdsync repo attach URL [REF]`, or `fdsync git init`", repo.WorkTree))
	}
	run(&repo)
}

// credentialOverride finds a -c or --config-env option (before the
// subcommand) that sets credentials: they belong in fdsync's git config.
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

// configRefusal checks a git config command line (what follows "config").
// Under fdsync --global is fdsync's own git config; the system config is
// not written; and credential settings go to fdsync's git config only
// (--global), since the helpers from every other file are dropped anyway,
// and "store" only with a --file in fdsync's folder (its default is
// ~/.git-credentials).
func configRefusal(args []string) string {
	valued := map[string]bool{"-f": true, "--file": true, "--blob": true, "--type": true, "--default": true, "--comment": true, "--value": true, "--url": true}
	writes := map[string]bool{"--add": true, "--replace-all": true, "--unset": true, "--unset-all": true, "--rename-section": true, "--remove-section": true, "-e": true, "--edit": true}
	reads := map[string]bool{"--get": true, "--get-all": true, "--get-regexp": true, "--get-urlmatch": true, "-l": true, "--list": true, "--get-color": true, "--get-colorbool": true}
	verbs := map[string]bool{"list": false, "get": false, "set": true, "unset": true, "rename-section": true, "remove-section": true, "edit": true}
	var pos []string
	verb, file := "", ""
	system, global, write, read, section := false, false, false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, hasValue := strings.Cut(a, "=")
		switch {
		case a == "--":
			pos = append(pos, args[i+1:]...)
			i = len(args)
		case a == "--system":
			system = true
		case a == "--global":
			global = true
		case valued[name]:
			if !hasValue && i+1 < len(args) {
				i++
				value = args[i]
			}
			if name == "-f" || name == "--file" {
				file = value
			}
		case writes[a]:
			write = true
			section = section || a == "--rename-section" || a == "--remove-section"
		case reads[a]:
			read = true
		case strings.HasPrefix(a, "-"):
		case verb == "" && len(pos) == 0 && isVerb(verbs, a):
			verb = a
			write = write || verbs[a]
			read = read || !verbs[a]
			section = section || a == "rename-section" || a == "remove-section"
		default:
			pos = append(pos, a)
		}
	}
	if !write && !read && len(pos) >= 2 {
		write = true // git config KEY VALUE
	}
	if !write {
		return ""
	}
	if system {
		return "fdsync git does not write the system config (--global is fdsync's own git config)"
	}
	if len(pos) == 0 || !(section && gitstore.CredentialSection(pos[0]) || !section && gitstore.CredentialKey(pos[0])) {
		return ""
	}
	mine := gitstore.GitConfigFile()
	if !global && (file == "" || absPath(file) != absPath(mine)) {
		return "fdsync git config sets " + pos[0] + " only in fdsync's own git config: add --global (helpers from other files are not used under fdsync)"
	}
	key := strings.ToLower(pos[0])
	if strings.HasPrefix(key, "credential.") && strings.HasSuffix(key, ".helper") && len(pos) > 1 {
		h := strings.Fields(pos[1])
		if len(h) > 0 && (h[0] == "store" || strings.HasSuffix(h[0], "git-credential-store")) {
			dir := filepath.Dir(mine)
			f := ""
			for k, w := range h[1:] {
				if v, ok := strings.CutPrefix(w, "--file="); ok {
					f = v
				} else if w == "--file" && k+2 < len(h) {
					f = h[k+2]
				}
			}
			if f == "" || !strings.HasPrefix(absPath(f), absPath(dir)+string(filepath.Separator)) {
				return "credential.helper store keeps passwords in plain text, by default in ~/.git-credentials: under fdsync give it a file in fdsync's folder, e.g. \"store --file " + filepath.Join(dir, "credentials") + "\""
			}
		}
	}
	return ""
}

// absPath resolves p (with a leading ~/) as fdsync and git would.
func absPath(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		home, _ := os.UserHomeDir()
		p = filepath.Join(home, rest)
	}
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return canonicalOr(a)
}

func isVerb(verbs map[string]bool, a string) bool {
	_, ok := verbs[a]
	return ok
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

// gitClone clones with the repository outside the new folder. A source that
// is a project fdsync took over (it has no .git) is cloned from fdsync's
// repository for it, which also becomes origin.
func gitClone(args []string, at int, dir string) {
	_, pos, has := splitArgs(args[at+1:], cloneWithValue)
	if i := firstPos(args, at+1, cloneWithValue); i >= 0 {
		src, err := localSource(dir, args[i])
		if err != nil {
			fatal(err)
		}
		if src != "" {
			args = append([]string{}, args...)
			args[i] = src
		}
	}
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
	cmd := exec.Command("git", cloneArgs(args, at, repo.GitDir)...)
	cmd.Env = gitEnv(nil) // fdsync gh's token for a private GitHub repository comes from here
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

// cloneArgs is the git command line for gitClone: args (at is "clone") with
// the repository put in gitDir. No credential settings: gitEnv already gives
// GitHub to fdsync gh alone, and a -c here would reach fdsync gh in
// GIT_CONFIG_PARAMETERS, which it refuses, so the clone of a private
// repository would fail.
func cloneArgs(args []string, at int, gitDir string) []string {
	full := append(append([]string{}, args[:at+1]...), "--separate-git-dir="+gitDir)
	return append(full, args[at+1:]...)
}

// firstPos is the index in args of the first positional argument from
// args[from] on (see splitArgs), or -1.
func firstPos(args []string, from int, withValue map[string]bool) int {
	for i := from; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			if i+1 < len(args) {
				return i + 1
			}
			return -1
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			if withValue[a] {
				i++
			}
			continue
		}
		return i
	}
	return -1
}

// localSource returns fdsync's repository for a clone source that is the
// folder of a project fdsync took over (a path or a file:// URL, as git
// reads them), keeping the file:// form; "" for any other source.
func localSource(dir, src string) (string, error) {
	p, scheme := src, ""
	if rest, ok := strings.CutPrefix(src, "file://"); ok {
		p, scheme = rest, "file://"
	} else if c := strings.IndexByte(src, ':'); c >= 0 {
		if s := strings.IndexByte(src, '/'); s < 0 || c < s {
			return "", nil // a URL or host:path
		}
	}
	if p == "" {
		return "", nil
	}
	p = resolvePath(dir, p)
	repo, ok, err := gitstore.Find(p)
	if err != nil || !ok || repo.WorkTree != p {
		return "", err
	}
	if repo.GitDir == "" {
		return "", fmt.Errorf("%s has no repository (it was dropped): nothing to clone", repo.WorkTree)
	}
	return scheme + repo.GitDir, nil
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
	// Every call, the git credential helper's too, waits its turn.
	if err := ghPace(); err != nil {
		fatal(fmt.Errorf("gh call spacing: %w (fdsync git config --global %s 0 turns it off)", err, ghIntervalKey))
	}
	fatal(syscall.Exec(bin, append([]string{"gh"}, args...), env))
}

// ghEnv is the environment (and arguments) fdsync gh runs gh with: the token
// in fdsync's GH_CONFIG_DIR; gh's cache, state and data in fdsync's folders,
// not ~/.cache/gh and the like; and for the git that gh runs, git's config
// under fdsync (gitstore.WithConfig), so what gh writes into git's global
// config (setup-git, login's "Authenticate Git with your GitHub
// credentials?") goes to fdsync's git config, never ~/.gitconfig. Login and
// refresh keep the token in GH_CONFIG_DIR rather than a system keyring.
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
	if key := gitstore.CredentialParams(environ); key != "" {
		return nil, nil, fmt.Errorf("fdsync gh does not take %s from GIT_CONFIG_PARAMETERS: put credential settings in fdsync's git config (fdsync git config --global ...)", key)
	}
	env := gitstore.GHDirs(gitstore.WithConfig(environ))
	if len(args) > 1 && args[0] == "auth" && (args[1] == "login" || args[1] == "refresh") && !hasFlag(args[2:], "--insecure-storage") {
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
	case "path":
		repoPath(args[1:])
	case "exec":
		repoExec(args[1:])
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
