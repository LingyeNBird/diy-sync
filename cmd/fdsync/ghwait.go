package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"fdsync/internal/gitstore"
)

// fdsync gh spaces its calls to gh out: each one starts at least
// fdsync.ghInterval after the one before, across every process on this
// machine (several agents, terminals, the git credential helper). Too many
// calls in a short time can get a GitHub account flagged. A call that comes
// too early waits its turn; calls queue on a lock and go one by one.

// defaultGHInterval is the spacing when fdsync.ghInterval is not set.
const defaultGHInterval = 3 * time.Second

// ghIntervalKey is the setting in fdsync's git config (fdsync git config
// --global fdsync.ghInterval 5): seconds ("5", "1.5") or a duration
// ("500ms", "2s"); 0 turns the spacing off.
const ghIntervalKey = "fdsync.ghInterval"

// ghWaitFile holds the start time of the last call; it is the lock too.
func ghWaitFile() string { return filepath.Join(gitstore.Home(), "gh-wait") }

// ghInterval reads fdsync.ghInterval from fdsync's git config.
func ghInterval() (time.Duration, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return 0, err
	}
	out, err := exec.Command(git, "config", "--file", gitstore.GitConfigFile(), "--get", ghIntervalKey).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return defaultGHInterval, nil // not set (or no config file yet)
	}
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", ghIntervalKey, err)
	}
	return parseGHInterval(string(out))
}

// parseGHInterval reads a setting of fdsync.ghInterval: seconds or a Go duration.
func parseGHInterval(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	d, err := time.ParseDuration(s)
	if f, ferr := strconv.ParseFloat(s, 64); ferr == nil {
		d, err = time.Duration(f*float64(time.Second)), nil
	}
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%s = %q: want seconds (e.g. 3 or 1.5), a duration (e.g. 500ms), or 0 for no spacing", ghIntervalKey, s)
	}
	return d, nil
}

// ghDelay is how long a call at now waits when the last one began at last
// (zero: none yet). A clock set back never makes it wait more than interval.
func ghDelay(last, now time.Time, interval time.Duration) time.Duration {
	if last.IsZero() {
		return 0
	}
	elapsed := now.Sub(last)
	switch {
	case elapsed < 0:
		return interval
	case elapsed >= interval:
		return 0
	}
	return interval - elapsed
}

// ghWait waits until this call may go: it takes the lock in file (queueing
// behind other calls), sleeps out what is left of interval since the last
// call began, records this call's start and lets the lock go. It returns
// before gh runs, so a long-running gh (or the git credential helper that gh
// itself starts) never holds the others up for longer than interval.
// waiting, when not nil, is told how long the call will wait.
func ghWait(file string, interval time.Duration, waiting func(time.Duration)) error {
	if interval <= 0 {
		return nil
	}
	if err := gitstore.EnsureDir(filepath.Dir(file)); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close() // lets the lock go
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	var last time.Time
	if b, err := os.ReadFile(file); err == nil {
		if ns, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil && ns > 0 {
			last = time.Unix(0, ns)
		}
	}
	if d := ghDelay(last, time.Now(), interval); d > 0 {
		if waiting != nil {
			waiting(d)
		}
		time.Sleep(d)
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err = f.WriteAt([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)+"\n"), 0)
	return err
}

// ghPace spaces this fdsync gh call out from the others (see above).
func ghPace() error {
	interval, err := ghInterval()
	if err != nil {
		return err
	}
	return ghWait(ghWaitFile(), interval, func(d time.Duration) {
		fmt.Fprintf(os.Stderr, "fdsync gh: waiting %.1fs (calls to gh at least %s apart; %s)\n", d.Seconds(), interval, ghIntervalKey)
	})
}
