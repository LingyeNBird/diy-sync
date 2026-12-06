package gitstore

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fdsync/internal/update"
)

// Git run by fdsync (fdsync git, the git that fdsync gh runs, the panel's
// repository reads) has its own config, and plain git never sees it:
//
//	read, lowest first:  what plain git reads (/etc/gitconfig, ~/.config/git/config,
//	                     ~/.gitconfig), then fdsync's git config (GitConfigFile),
//	                     then the repository's, then fdsync's git config again
//	credentials:         only the helpers in fdsync's git config, and for GitHub
//	                     only fdsync gh
//	written:             --global (and anything git writes there itself, e.g.
//	                     gh auth setup-git, git maintenance register) goes to
//	                     GitConfigFile, never ~/.gitconfig
//
// That works with git's own scopes: "system" is a small generated file that
// includes what plain git reads, "global" is GitConfigFile, and command-line
// config (GIT_CONFIG_COUNT), read last, includes GitConfigFile once more, so
// it wins over the repository's config too.

// GitConfigFile is fdsync's git config, $XDG_CONFIG_HOME/fdsync/git/config:
// "global" for git run by fdsync (fdsync git config --global writes here).
func GitConfigFile() string {
	return filepath.Join(filepath.Dir(GHConfigDir()), "git", "config")
}

// CredentialHelper is the one credential helper git uses under fdsync:
// fdsync gh, with its token in GHConfigDir.
func CredentialHelper() string {
	if testHelper != "" {
		return testHelper
	}
	self, err := update.Executable()
	if err != nil {
		return ""
	}
	return "!'" + strings.ReplaceAll(self, "'", `'\''`) + "' gh auth git-credential"
}

var testHelper string // tests: a helper instead of this executable

// ghHosts get their credentials from fdsync gh only.
var ghHosts = []string{"https://github.com", "https://gist.github.com"}

// plainPrefix and lastPrefix name the generated config files (one per content).
const (
	plainPrefix = "plain-"
	lastPrefix  = "last-"
)

// WithConfig is env for git run by fdsync (see above). Entries env already
// has in GIT_CONFIG_COUNT stay, before fdsync's. Calling it again on its own
// result (git under fdsync running fdsync, e.g. as the credential helper)
// changes nothing.
func WithConfig(env []string) []string {
	get := func(k string) (string, bool) {
		for i := len(env) - 1; i >= 0; i-- {
			if v, ok := strings.CutPrefix(env[i], k+"="); ok {
				return v, true
			}
		}
		return "", false
	}
	mine := GitConfigFile()
	plain := plainFile(env, get, mine)

	n := 0
	out := make([]string, 0, len(env)+12)
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "GIT_CONFIG_COUNT":
			n, _ = strconv.Atoi(v)
			n = max(n, 0)
			continue
		case "GH_CONFIG_DIR":
			continue
		case "GIT_CONFIG_SYSTEM", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM":
			if plain != "" {
				continue
			}
		}
		out = append(out, kv)
	}
	if plain != "" {
		out = append(out, "GIT_CONFIG_SYSTEM="+plain, "GIT_CONFIG_GLOBAL="+mine)
	}
	set := func(key, value string) {
		i := strconv.Itoa(n)
		out = append(out, "GIT_CONFIG_KEY_"+i+"="+key, "GIT_CONFIG_VALUE_"+i+"="+value)
		n++
	}
	// Credentials: drop every helper read so far (system, ~/.gitconfig,
	// the repository's), then fdsync's git config again with its own
	// (GitLab and the like), then GitHub only through fdsync gh: an empty
	// helper for a URL drops the ones before it for that URL, so gh's token
	// never reaches another helper (e.g. store). Those lines live in a
	// generated file, included as the one command-line entry: an empty
	// GIT_CONFIG_VALUE_n would be lost by tools that drop empty environment
	// variables (spr does), and git then refuses to run.
	if f := lastFile(filepath.Dir(mine)); f != "" {
		if v, _ := get("GIT_CONFIG_VALUE_" + strconv.Itoa(n-1)); n == 0 || v != f {
			set("include.path", f)
		}
	} else if v, _ := get("GIT_CONFIG_VALUE_" + strconv.Itoa(n-1)); n == 0 || v != mine {
		set("include.path", mine) // can't write the file: fdsync's values still win
	}
	return append(out, "GIT_CONFIG_COUNT="+strconv.Itoa(n), "GH_CONFIG_DIR="+GHConfigDir())
}

// lastFile returns the generated config git under fdsync reads last (see
// WithConfig), writing it into dir if needed; "" if it can't be written.
func lastFile(dir string) string {
	mine := GitConfigFile()
	var b strings.Builder
	b.WriteString("# Written by fdsync: read last by git run through fdsync. Not for editing;\n" +
		"# fdsync's own settings are in " + mine + ".\n" +
		"[credential]\n\thelper =\n[include]\n\tpath = " + quote(mine) + "\n")
	if h := CredentialHelper(); h != "" {
		for _, host := range ghHosts {
			b.WriteString("[credential " + quote(host) + "]\n\thelper =\n\thelper = " + quote(h) + "\n")
		}
	}
	return writeGenerated(dir, lastPrefix, b.String())
}

// plainFile returns the generated "system" config that includes what plain
// git would read with env, writing it if needed; "" if it can't be written
// (git then keeps its own system and global config: reads still work, but
// --global would write ~/.gitconfig).
func plainFile(env []string, get func(string) (string, bool), mine string) string {
	dir := filepath.Dir(mine)
	if p, ok := get("GIT_CONFIG_SYSTEM"); ok && filepath.Dir(p) == dir && strings.HasPrefix(filepath.Base(p), plainPrefix) {
		return p // env is already fdsync's
	}
	var files []string
	if v, _ := get("GIT_CONFIG_NOSYSTEM"); !truthy(v) {
		if p, ok := get("GIT_CONFIG_SYSTEM"); ok {
			files = append(files, p)
		} else {
			files = append(files, "/etc/gitconfig")
		}
	}
	if p, ok := get("GIT_CONFIG_GLOBAL"); ok {
		if p != mine {
			files = append(files, p)
		}
	} else {
		home, _ := get("HOME")
		if home == "" {
			home, _ = os.UserHomeDir()
		}
		xdg, _ := get("XDG_CONFIG_HOME")
		if xdg == "" {
			xdg = filepath.Join(home, ".config")
		}
		files = append(files, filepath.Join(xdg, "git", "config"), filepath.Join(home, ".gitconfig"))
	}
	var b strings.Builder
	b.WriteString("# Written by fdsync: what plain git reads as its system and global config.\n" +
		"# Git run by fdsync reads it first, so everything else wins. Not for editing;\n" +
		"# fdsync's own settings are in " + mine + ".\n[include]\n")
	for _, f := range files {
		b.WriteString("\tpath = " + quote(f) + "\n")
	}
	return writeGenerated(dir, plainPrefix, b.String())
}

// writeGenerated writes content to dir/<prefix><hash>.config unless it is
// already there, and returns that path ("" on failure).
func writeGenerated(dir, prefix, content string) string {
	sum := sha256.Sum256([]byte(content))
	p := filepath.Join(dir, prefix+hex.EncodeToString(sum[:4])+".config")
	if old, err := os.ReadFile(p); err == nil && string(old) == content {
		return p
	}
	if err := EnsureDir(dir); err != nil {
		return ""
	}
	tmp, err := os.CreateTemp(dir, "."+prefix+"*")
	if err != nil {
		return ""
	}
	_, err = tmp.WriteString(content)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return ""
	}
	return p
}

func truthy(v string) bool {
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// quote writes a git config value that keeps every character.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// CredentialKey reports whether a git config key can carry or fetch
// credentials. Under fdsync they belong in fdsync's git config only
// (fdsync git config --global): other files, -c and GIT_CONFIG_PARAMETERS
// are refused.
func CredentialKey(key string) bool {
	k := strings.ToLower(key)
	return strings.HasPrefix(k, "credential.") || strings.HasPrefix(k, "url.") ||
		strings.HasPrefix(k, "include.") || strings.HasPrefix(k, "includeif.") ||
		(strings.HasPrefix(k, "http.") && strings.HasSuffix(k, ".extraheader")) ||
		k == "core.askpass"
}

// CredentialSection reports whether a whole section (git config
// --remove-section / --rename-section) is about credentials.
func CredentialSection(name string) bool {
	k := strings.ToLower(name)
	for _, s := range []string{"credential", "url", "include", "includeif"} {
		if k == s || strings.HasPrefix(k, s+".") {
			return true
		}
	}
	return false
}

// CredentialParams finds a credential key in GIT_CONFIG_PARAMETERS, the -c
// options an outer git passes on (they would win over fdsync's helper).
func CredentialParams(env []string) string {
	for _, kv := range env {
		v, ok := strings.CutPrefix(kv, "GIT_CONFIG_PARAMETERS=")
		if !ok {
			continue
		}
		// 'key'='value' or 'key=value', separated by spaces.
		for _, part := range strings.Split(v, "'") {
			key, _, _ := strings.Cut(strings.TrimSpace(part), "=")
			if key != "" && !strings.ContainsAny(key, " \t") && CredentialKey(key) {
				return key
			}
		}
	}
	return ""
}

// gh keeps its cache (API responses), state and data in the XDG folders;
// under fdsync they go to fdsync's own, and a fdsync that gh starts (the
// credential helper, an alias) gets the user's folders back (RestoreXDG).
var ghXDG = []struct{ env, mark, dflt string }{
	{"XDG_CACHE_HOME", "FDSYNC_XDG_CACHE_HOME", ".cache"},
	{"XDG_STATE_HOME", "FDSYNC_XDG_STATE_HOME", ".local/state"},
	{"XDG_DATA_HOME", "FDSYNC_XDG_DATA_HOME", ".local/share"},
}

// GHDirs points gh's cache, state and data into fdsync's folders
// (…/fdsync/gh under each), remembering the user's for RestoreXDG.
func GHDirs(env []string) []string {
	home, _ := os.UserHomeDir()
	vals := map[string]string{}
	var out []string
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		skip := false
		for _, x := range ghXDG {
			if k == x.env || k == x.mark {
				vals[k], skip = v, true
			}
		}
		if !skip {
			out = append(out, kv)
		}
	}
	for _, x := range ghXDG {
		orig, set := vals[x.env]
		if m, ok := vals[x.mark]; ok { // already fdsync's: keep the user's
			orig, set = m, m != "-"
		}
		root := orig
		if !set || root == "" {
			root = filepath.Join(home, x.dflt)
		}
		mark := "-"
		if set {
			mark = orig
		}
		out = append(out, x.env+"="+filepath.Join(root, "fdsync"), x.mark+"="+mark)
	}
	return out
}

// RestoreXDG undoes GHDirs for this process (call first thing in main).
func RestoreXDG() {
	for _, x := range ghXDG {
		v, ok := os.LookupEnv(x.mark)
		if !ok {
			continue
		}
		if v == "-" {
			os.Unsetenv(x.env)
		} else {
			os.Setenv(x.env, v)
		}
		os.Unsetenv(x.mark)
	}
}
