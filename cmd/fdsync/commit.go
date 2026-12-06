package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"fdsync/internal/gitstore"
)

// Commits made with fdsync git never keep a "Co-Authored-By:" line: the
// line and everything after it come out of the message, the commit stays,
// and a warning says so (AI assistants add such trailers on their own).

// coAuthored matches the first Co-Authored-By line, any case.
var coAuthored = regexp.MustCompile(`(?im)^[ \t]*co-authored-by[ \t]*:`)

// stripCoAuthors cuts msg at its first Co-Authored-By line. ok is false when
// there is none.
func stripCoAuthors(msg string) (clean string, ok bool) {
	loc := coAuthored.FindStringIndex(msg)
	if loc == nil {
		return msg, false
	}
	clean = strings.TrimRight(msg[:loc[0]], " \t\r\n")
	if clean != "" {
		clean += "\n"
	}
	return clean, true
}

const coAuthorWarning = "fdsync: 警告：永远禁止在提交信息中带上 Co-Authored-By 之类的信息。\n" +
	"fdsync: WARNING: never put Co-Authored-By (or anything like it) into a commit message.\n"

// gitCommit runs `git commit` (args: the whole command line, the subcommand
// at index at) and then takes any Co-Authored-By lines out of the commit it
// made. It does not return.
func gitCommit(repo *gitstore.Repo, args []string, at int) {
	git, err := exec.LookPath("git")
	if err != nil {
		fatal(errors.New("git is not installed"))
	}
	env := gitEnv(repo)
	global := args[:at] // -C and the like apply to the follow-up commands too
	before := revParse(git, env, global)

	cmd := exec.Command(git, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = os.Stdin, os.Stdout, os.Stderr, env
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			os.Exit(ee.ExitCode())
		}
		fatal(err)
	}
	after := revParse(git, env, global)
	if after == "" || after == before {
		os.Exit(0) // nothing committed (--dry-run, nothing to commit)
	}
	newHash, cut, err := cleanCommit(git, env, global, after)
	if err != nil {
		fmt.Fprint(os.Stderr, coAuthorWarning)
		fatal(fmt.Errorf("commit %s still has its Co-Authored-By lines: %w", short(after), err))
	}
	if cut {
		fmt.Fprintf(os.Stderr, "fdsync: removed the Co-Authored-By line and everything after it from the commit message: %s -> %s\n", short(after), short(newHash))
		fmt.Fprint(os.Stderr, coAuthorWarning)
	}
	os.Exit(0)
}

// cleanCommit rewrites the message of commit head (HEAD) without its
// Co-Authored-By lines, nothing else: --only leaves whatever else is staged
// out, and no hooks run (one could add the line again).
func cleanCommit(git string, env, global []string, head string) (newHash string, cut bool, err error) {
	msg, err := gitOut(git, env, global, nil, "log", "-1", "--format=%B", head)
	if err != nil {
		return "", false, err
	}
	clean, ok := stripCoAuthors(msg)
	if !ok {
		return head, false, nil
	}
	if strings.TrimSpace(clean) == "" {
		return "", false, errors.New("the message has nothing else: amend it with a real message")
	}
	if _, err := gitOut(git, env, append(append([]string{}, global...), "-c", "core.hooksPath=/dev/null"), strings.NewReader(clean),
		"commit", "--amend", "--only", "--allow-empty", "--no-verify", "--cleanup=verbatim", "--quiet", "-F", "-"); err != nil {
		return "", false, err
	}
	newHash = revParse(git, env, global)
	if msg, err := gitOut(git, env, global, nil, "log", "-1", "--format=%B", newHash); err != nil || coAuthored.MatchString(msg) {
		return "", false, errors.New("the amended message still has them")
	}
	return newHash, true, nil
}

func revParse(git string, env, global []string) string {
	out, err := gitOut(git, env, global, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func gitOut(git string, env, global []string, stdin *strings.Reader, args ...string) (string, error) {
	cmd := exec.Command(git, append(append([]string{}, global...), args...)...)
	cmd.Env = env
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if s := strings.TrimSpace(errb.String()); s != "" {
			return "", errors.New(s)
		}
		return "", err
	}
	return out.String(), nil
}

func short(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}
