package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"fdsync/internal/gitstore"
)

func TestParseGHInterval(t *testing.T) {
	good := map[string]time.Duration{
		"5": 5 * time.Second, " 3\n": 3 * time.Second, "1.5": 1500 * time.Millisecond,
		"0": 0, "500ms": 500 * time.Millisecond, "2s": 2 * time.Second,
	}
	for s, want := range good {
		if d, err := parseGHInterval(s); err != nil || d != want {
			t.Errorf("parseGHInterval(%q) = %v, %v; want %v", s, d, err, want)
		}
	}
	for _, s := range []string{"", "fast", "-1", "-2s"} {
		if d, err := parseGHInterval(s); err == nil {
			t.Errorf("parseGHInterval(%q) = %v, want an error", s, d)
		}
	}
}

func TestGHDelay(t *testing.T) {
	now := time.Unix(1000, 0)
	cases := []struct {
		last time.Time
		want time.Duration
	}{
		{time.Time{}, 0},                // first call
		{now.Add(-10 * time.Second), 0}, // long ago
		{now.Add(-3 * time.Second), 0},  // exactly interval ago
		{now.Add(-1 * time.Second), 2 * time.Second},
		{now, 3 * time.Second},                // same instant
		{now.Add(time.Hour), 3 * time.Second}, // clock set back: no more than interval
	}
	for _, c := range cases {
		if got := ghDelay(c.last, now, 3*time.Second); got != c.want {
			t.Errorf("ghDelay(last %v) = %v, want %v", now.Sub(c.last), got, c.want)
		}
	}
}

func TestGHWait(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "gh-wait")
	if err := ghWait(file, 0, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("interval 0 should not touch the file")
	}
	const interval = 300 * time.Millisecond
	var waited []time.Duration
	note := func(d time.Duration) { waited = append(waited, d) }
	start := time.Now()
	if err := ghWait(file, interval, note); err != nil {
		t.Fatal(err)
	}
	if len(waited) != 0 || time.Since(start) > interval/2 {
		t.Errorf("first call waited: %v", waited)
	}
	if err := ghWait(file, interval, note); err != nil {
		t.Fatal(err)
	}
	if len(waited) != 1 || waited[0] <= 0 || waited[0] > interval {
		t.Errorf("second call: waited %v", waited)
	}
	if e := time.Since(start); e < interval {
		t.Errorf("two calls took %v, want at least %v", e, interval)
	}
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("gh-wait: %v %v", fi, err)
	}
}

// Calls at the same time queue: each starts at least interval after the last.
func TestGHWaitQueues(t *testing.T) {
	file := filepath.Join(t.TempDir(), "gh-wait")
	const interval = 150 * time.Millisecond
	const n = 4
	var mu sync.Mutex
	var starts []time.Time
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := ghWait(file, interval, nil); err != nil {
				t.Error(err)
			}
			mu.Lock()
			starts = append(starts, time.Now())
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Slice(starts, func(i, j int) bool { return starts[i].Before(starts[j]) })
	for i := 1; i < len(starts); i++ {
		// a little slack: the start is recorded just before the lock goes
		if gap := starts[i].Sub(starts[i-1]); gap < interval-20*time.Millisecond {
			t.Errorf("calls %d and %d only %v apart", i-1, i, gap)
		}
	}
}

func TestGHInterval(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if d, err := ghInterval(); err != nil || d != defaultGHInterval {
		t.Errorf("unset: %v, %v; want %v", d, err, defaultGHInterval)
	}
	set := func(v string) {
		t.Helper()
		f := gitstore.GitConfigFile()
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("git", "config", "--file", f, ghIntervalKey, v).CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	set("5")
	if d, err := ghInterval(); err != nil || d != 5*time.Second {
		t.Errorf("5: %v, %v", d, err)
	}
	set("0")
	if d, err := ghInterval(); err != nil || d != 0 {
		t.Errorf("0: %v, %v", d, err)
	}
	set("soon")
	if _, err := ghInterval(); err == nil {
		t.Error("soon: want an error")
	}
}
