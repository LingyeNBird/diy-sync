package gitstore

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"fdsync/internal/protocol"
	"fdsync/internal/update"
)

// ghRepo is where gh releases come from.
const ghRepo = "cli/cli"

// GHBinary is the gh that `fdsync gh` runs: $FDSYNC_GH, or the one
// `fdsync repo gh-install` put in Home()/bin (not on PATH).
func GHBinary() string {
	if p := os.Getenv("FDSYNC_GH"); p != "" {
		return p
	}
	return filepath.Join(Home(), "bin", "gh")
}

type ghInfo struct {
	Version     string    `json:"version"`
	InstalledAt time.Time `json:"installedAt"`
}

func ghInfoPath() string { return filepath.Join(Home(), "bin", "gh.json") }

func ghStatus() protocol.GHStatus {
	var st protocol.GHStatus
	if fi, err := os.Stat(GHBinary()); err != nil || fi.IsDir() {
		return st
	}
	st.Installed = true
	if b, err := os.ReadFile(ghInfoPath()); err == nil && os.Getenv("FDSYNC_GH") == "" {
		var info ghInfo
		if json.Unmarshal(b, &info) == nil {
			st.Version = info.Version
		}
	}
	st.Accounts = ghAccounts(filepath.Join(GHConfigDir(), "hosts.yml"))
	return st
}

// ghAccounts reads host and user names from gh's hosts.yml (never the
// token). The file is plain two-space-indented YAML that gh writes itself:
//
//	github.com:
//	    users:
//	        alice:
//	            oauth_token: ...
//	    user: alice
func ghAccounts(file string) []protocol.GHAccount {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	seen := map[protocol.GHAccount]bool{}
	host, inUsers := "", false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \t")
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(trimmed)
		key, val, _ := strings.Cut(trimmed, ":")
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		switch {
		case indent == 0:
			host, inUsers = key, false
		case host == "":
		case key == "users" && val == "":
			inUsers = true
		case key == "user" && val != "":
			seen[protocol.GHAccount{Host: host, User: val}] = true
			inUsers = false
		case inUsers && val == "" && indent > 0 && !strings.Contains(key, " "):
			// A key directly under users: is a user name; deeper keys
			// (oauth_token and so on) have values and are skipped.
			seen[protocol.GHAccount{Host: host, User: key}] = true
		}
	}
	out := make([]protocol.GHAccount, 0, len(seen))
	for a := range seen {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Host != out[j].Host {
			return out[i].Host < out[j].Host
		}
		return out[i].User < out[j].User
	})
	return out
}

// InstallGH downloads the newest gh release for this platform, checks it
// against the release's checksum list and puts it at Home()/bin/gh.
func InstallGH(ctx context.Context) (string, error) {
	if runtime.GOOS != "linux" {
		return "", errors.New("gh-install is for the WSL client (linux) only")
	}
	arch := map[string]string{"amd64": "amd64", "arm64": "arm64", "386": "386", "arm": "armv6"}[runtime.GOARCH]
	if arch == "" {
		return "", fmt.Errorf("no gh release for linux/%s", runtime.GOARCH)
	}
	rel, err := update.LatestOf(ctx, ghRepo)
	if err != nil {
		return "", fmt.Errorf("find the newest gh: %w", err)
	}
	base := fmt.Sprintf("gh_%s_linux_%s", rel.Version, arch)
	tarName, sumsName := base+".tar.gz", fmt.Sprintf("gh_%s_checksums.txt", rel.Version)
	tarURL, sumsURL := rel.Assets[tarName], rel.Assets[sumsName]
	if tarURL == "" || sumsURL == "" {
		return "", fmt.Errorf("gh %s has no %s or %s", rel.Version, tarName, sumsName)
	}
	bin := filepath.Join(Home(), "bin")
	if err := EnsureDir(bin); err != nil {
		return "", err
	}
	tgz := filepath.Join(bin, ".gh-download.tar.gz")
	defer os.Remove(tgz)
	if err := update.DownloadChecked(ctx, tarURL, sumsURL, tarName, tgz); err != nil {
		return "", err
	}
	staged := filepath.Join(bin, ".gh.new")
	defer os.Remove(staged)
	if err := extractFile(tgz, base+"/bin/gh", staged); err != nil {
		return "", err
	}
	if err := os.Rename(staged, filepath.Join(bin, "gh")); err != nil {
		return "", err
	}
	b, _ := json.Marshal(ghInfo{Version: rel.Version, InstalledAt: time.Now().UTC().Truncate(time.Second)})
	if err := os.WriteFile(ghInfoPath(), b, 0o600); err != nil {
		return "", err
	}
	return rel.Version, nil
}

// extractFile copies one regular file out of a .tar.gz archive.
func extractFile(archive, member, dst string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s is not in the gh archive", member)
		}
		if err != nil {
			return err
		}
		if h.Name != member && h.Name != "./"+member {
			continue
		}
		if h.Typeflag != tar.TypeReg {
			return fmt.Errorf("%s in the gh archive is not a regular file", member)
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		const limit = 200 << 20
		n, err := io.Copy(out, io.LimitReader(tr, limit+1))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil && n > limit {
			err = errors.New("gh binary in the archive is larger than expected")
		}
		return err
	}
}
