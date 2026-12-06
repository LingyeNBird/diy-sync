package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"fdsync/internal/gitstore"
)

// repoTarget finds the repository for dir: a taken-over project's (outside
// the folder), or else what plain git finds there (a normal .git).
func repoTarget(dir string) (*gitstore.Repo, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	abs = canonicalOr(abs)
	repo, ok, err := gitstore.Find(abs)
	if err != nil {
		return nil, err
	}
	if ok {
		if repo.GitDir == "" {
			return nil, fmt.Errorf("%s has no repository (it was dropped): attach one with `fdsync repo attach URL [REF]`", repo.WorkTree)
		}
		return &repo, nil
	}
	// Not taken over: a normal repository, if git finds one.
	out := func(arg string) (string, error) {
		cmd := exec.Command("git", "-C", abs, "rev-parse", arg)
		cmd.Env = gitEnv(nil)
		b, err := cmd.Output()
		return strings.TrimSpace(string(b)), err
	}
	gitDir, err := out("--absolute-git-dir")
	if err != nil {
		return nil, fmt.Errorf("%s is not in a git repository", abs)
	}
	top, _ := out("--show-toplevel") // "" in a bare repository
	return &gitstore.Repo{WorkTree: top, GitDir: gitDir}, nil
}

// repoPath prints where a project's repository is, for other tools:
//
//	lazygit --git-dir="$(fdsync repo path)" --work-tree="$(fdsync repo path --work-tree)"
func repoPath(args []string) {
	fs := flag.NewFlagSet("repo path", flag.ExitOnError)
	workTree := fs.Bool("work-tree", false, "print the project folder (the work tree) instead of the repository")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, "Usage: fdsync repo path [--work-tree] [DIR]\n\n"+
			"Prints the repository (git dir) of the project DIR (default: the current folder)\n"+
			"is in, or with --work-tree its folder. Tools run this way don't get fdsync's git\n"+
			"config or credentials: prefer \"fdsync repo exec TOOL\".\n\n")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)
	if fs.NArg() > 1 {
		fs.Usage()
		os.Exit(2)
	}
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	repo, err := repoTarget(dir)
	if err != nil {
		fatal(err)
	}
	if *workTree {
		if repo.WorkTree == "" {
			fatal(errors.New("a bare repository has no work tree"))
		}
		fmt.Println(repo.WorkTree)
		return
	}
	fmt.Println(repo.GitDir)
}

// repoExec runs a command (lazygit, tig, an editor…) the way fdsync git
// runs git: GIT_DIR and GIT_WORK_TREE point at the project's repository, and
// the git it runs gets fdsync's git config and credentials.
func repoExec(args []string) {
	fs := flag.NewFlagSet("repo exec", flag.ExitOnError)
	dirFlag := fs.String("dir", ".", "the project folder")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, "Usage: fdsync repo exec [--dir DIR] COMMAND [ARGS...]\n\n"+
			"Runs COMMAND with the project's repository (GIT_DIR, GIT_WORK_TREE) and fdsync's\n"+
			"git config and credentials, e.g. fdsync repo exec lazygit.\n\n")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args) // stops at COMMAND: its own flags are left alone
	if fs.NArg() == 0 {
		fs.Usage()
		os.Exit(2)
	}
	repo, err := repoTarget(*dirFlag)
	if err != nil {
		fatal(err)
	}
	bin, err := exec.LookPath(fs.Arg(0))
	if err != nil {
		fatal(err)
	}
	env := gitEnv(repo)
	if repo.WorkTree == "" { // bare: GIT_WORK_TREE="" would mean the current folder
		kept := env[:0]
		for _, kv := range env {
			if !strings.HasPrefix(kv, "GIT_WORK_TREE=") {
				kept = append(kept, kv)
			}
		}
		env = kept
	}
	fatal(syscall.Exec(bin, fs.Args(), env))
}
