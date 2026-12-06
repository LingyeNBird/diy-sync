package gitstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"fdsync/internal/update"
)

// spr (github.com/ejoffe/spr, stacked pull requests) as fdsync runs it:
// its binaries next to gh's, and its repository config (.spr.yml, which
// names the GitHub owner and repository) kept out of the project folder
// except while spr runs.

const sprRepo = "ejoffe/spr"

// SPRConfigName is spr's repository config, at the root of the work tree.
const SPRConfigName = ".spr.yml"

// sprFiles are what spr-install puts into Home()/bin.
var sprFiles = []string{"git-spr", "git-amend", "spr_reword_helper"}

// SPRBinary is fdsync's git-spr.
func SPRBinary() string { return filepath.Join(Home(), "bin", "git-spr") }

func sprInfoPath() string { return filepath.Join(Home(), "spr.json") }

// SPRVersion is the installed spr's version ("" if none).
func SPRVersion() string {
	var info struct{ Version string }
	if b, err := os.ReadFile(sprInfoPath()); err == nil && json.Unmarshal(b, &info) == nil {
		if _, err := os.Stat(SPRBinary()); err == nil {
			return info.Version
		}
	}
	return ""
}

// InstallSPR downloads the newest spr release for this machine, checks it
// against the release's checksums.txt and puts git-spr, git-amend and
// spr_reword_helper into Home()/bin.
func InstallSPR(ctx context.Context) (string, error) {
	if runtime.GOOS != "linux" {
		return "", errors.New("spr-install is for the WSL client (linux) only")
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "arm64", "386": "i386"}[runtime.GOARCH]
	if arch == "" {
		return "", fmt.Errorf("no spr release for linux/%s", runtime.GOARCH)
	}
	rel, err := update.LatestOf(ctx, sprRepo)
	if err != nil {
		return "", fmt.Errorf("find the newest spr: %w", err)
	}
	tarName := "spr_linux_" + arch + ".tar.gz"
	tarURL, sumsURL := rel.Assets[tarName], rel.Assets["checksums.txt"]
	if tarURL == "" || sumsURL == "" {
		return "", fmt.Errorf("spr %s has no %s or checksums.txt", rel.Version, tarName)
	}
	bin := filepath.Join(Home(), "bin")
	if err := EnsureDir(bin); err != nil {
		return "", err
	}
	tgz := filepath.Join(bin, ".spr-download.tar.gz")
	defer os.Remove(tgz)
	if err := update.DownloadChecked(ctx, tarURL, sumsURL, tarName, tgz); err != nil {
		return "", err
	}
	for _, name := range sprFiles {
		staged := filepath.Join(bin, "."+name+".new")
		if err := extractFile(tgz, name, staged); err != nil {
			os.Remove(staged)
			return "", err
		}
		if err := os.Rename(staged, filepath.Join(bin, name)); err != nil {
			os.Remove(staged)
			return "", err
		}
	}
	b, _ := json.Marshal(ghInfo{Version: rel.Version, InstalledAt: time.Now().UTC().Truncate(time.Second)})
	if err := os.WriteFile(sprInfoPath(), b, 0o600); err != nil {
		return "", err
	}
	return rel.Version, nil
}

// SPRConfigStore is where a taken-over project's .spr.yml stays between
// runs: Home()/spr/<repository name>.yml.
func SPRConfigStore(repo Repo) string {
	return filepath.Join(Home(), "spr", strings.TrimSuffix(filepath.Base(repo.GitDir), ".git")+".yml")
}

// PlaceSPRConfig puts a taken-over project's .spr.yml into its folder for
// a spr run; done moves it (as spr left it) back to SPRConfigStore. A
// .spr.yml the repository tracks is the project's own and stays. It also
// makes git ignore .spr.yml (in the repository's info/exclude, outside the
// project).
func PlaceSPRConfig(repo Repo) (done func() error, err error) {
	if err := excludeInRepo(repo, "/"+SPRConfigName); err != nil {
		return nil, err
	}
	if _, err := Git(repo, "ls-files", "--error-unmatch", "--", SPRConfigName); err == nil {
		return func() error { return nil }, nil // tracked: not ours to move
	}
	inProject := filepath.Join(repo.WorkTree, SPRConfigName)
	stored := SPRConfigStore(repo)
	if _, err := os.Lstat(inProject); errors.Is(err, os.ErrNotExist) {
		if b, err := os.ReadFile(stored); err == nil {
			if err := os.WriteFile(inProject, b, 0o644); err != nil {
				return nil, err
			}
		}
	} // else: one is already there (an earlier run was cut short): spr uses it, done keeps it
	return func() error {
		if _, err := os.Lstat(inProject); err != nil {
			return nil // spr didn't write one
		}
		if err := EnsureDir(filepath.Dir(stored)); err != nil {
			return err
		}
		return moveFile(inProject, stored)
	}, nil
}

// excludeInRepo adds pattern to the repository's info/exclude once.
func excludeInRepo(repo Repo, pattern string) error {
	p := filepath.Join(repo.GitDir, "info", "exclude")
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) == pattern {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		b = append(b, '\n')
	}
	b = append(b, []byte("# spr's config, kept outside the project by fdsync\n"+pattern+"\n")...)
	return os.WriteFile(p, b, 0o644)
}

// moveFile renames src to dst, copying when they are on different file systems.
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Remove(src)
}

// PointGit puts a ".git" file ("gitdir: <repository>", which git and go-git
// follow) into a taken-over project for a tool that opens the repository
// from the folder and ignores GIT_DIR (spr uses go-git's PlainOpen). done
// removes it again. .git never syncs (Managed), so it stays on this side.
// A pointer an interrupted run left behind is taken over and removed.
func PointGit(repo Repo) (done func() error, err error) {
	p := filepath.Join(repo.WorkTree, ".git")
	want := "gitdir: " + repo.GitDir + "\n"
	ours := func() bool {
		fi, err := os.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() {
			return false
		}
		b, err := os.ReadFile(p)
		return err == nil && string(b) == want
	}
	if _, err := os.Lstat(p); err == nil && !ours() {
		return nil, fmt.Errorf("%s already exists: not fdsync's, left alone", p)
	}
	if err := os.WriteFile(p, []byte(want), 0o644); err != nil {
		return nil, err
	}
	return func() error {
		if !ours() {
			return nil // replaced meanwhile: not ours to remove
		}
		return os.Remove(p)
	}, nil
}

// sprHomeFiles are what spr keeps in the home folder: user settings, and
// state that, after `spr check`, names the repository (by its GitHub ID).
var sprHomeFiles = []string{".spr.yml", ".spr.state"}

// PlaceSPRHome puts spr's home-folder files there for a spr run; done moves
// them (as spr left them) back to Home()/spr/home. Files already there that
// fdsync doesn't keep are the user's own (spr used without fdsync) and stay
// as they are; one fdsync keeps that is also there was left by an
// interrupted run and goes back afterwards.
func PlaceSPRHome() (done func() error, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	store := filepath.Join(Home(), "spr", "home")
	var managed []string
	for _, name := range sprHomeFiles {
		h, st := filepath.Join(home, name), filepath.Join(store, name)
		_, herr := os.Lstat(h)
		_, serr := os.Stat(st)
		switch {
		case herr == nil && serr != nil:
			continue // the user's own
		case herr != nil && serr == nil:
			b, err := os.ReadFile(st)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(h, b, 0o644); err != nil {
				return nil, err
			}
		}
		managed = append(managed, name)
	}
	return func() error {
		var errs []error
		for _, name := range managed {
			h := filepath.Join(home, name)
			if _, err := os.Lstat(h); err != nil {
				continue
			}
			if err := EnsureDir(store); err != nil {
				return err
			}
			errs = append(errs, moveFile(h, filepath.Join(store, name)))
		}
		return errors.Join(errs...)
	}, nil
}
