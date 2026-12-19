# fdsync

Selective two-way sync between Windows folders and WSL folders over HTTP,
instead of the slow `/mnt/c` 9P mount. Design: [docs/requirements.md](docs/requirements.md).

| Part | Where |
|---|---|
| `fdsync-server.exe` (Windows) | `cmd/fdsync-server`, `internal/server` |
| `fdsync` daemon + CLI (WSL) | `cmd/fdsync`, `internal/client` |
| Shared: rules, index, scanner, watcher, file ops | `internal/{rules,index,scan,watch,fsx,syncer,vv,protocol}` |
| Management panel (React, embedded into the server via `internal/panel`) | `web/` |
| Windows behaviour check | `cmd/fdsync-wintest` |

## Status

Working: two-way sync between the server and any number of WSL clients
(scope rules, exclusions, version vectors, tombstones, conflicts with
"use Windows / use WSL / keep both", a trash of at most 50 MB per side,
watchers and rescans), and the management panel on live data: two-sided
file browser with previews and diffs (the WSL side is read on demand),
rule editor, conflicts, bindings and folders created from the panel,
activity, settings, English and Simplified Chinese. Clients pair with
`fdsync connect` (OAuth device flow) over TLS with a pinned certificate.
Large files move block by block (only changed blocks travel); names that
differ only in case are resolved as the spec says.

Also: rename and move detection (files are moved, not sent again), HTTP/2
with parallel transfers, a per-folder "newest wins" conflict policy and
pause, "pause all" for a while, a trash page (search, compare versions,
restore), log files capped at 2 × 5 MB. On Windows the server runs in the
background with a tray icon and can start at login.

## Sticky notes

The tray menu's "New sticky note" puts a note on the Windows desktop: a small
borderless window, pinned on top unless you unpin it. A text note is edited
right in it as plain text, or shown rendered as Markdown or HTML (the HTML
runs in a sandbox without scripts). An image note holds one or more images
(paste or drop them; the clipboard page's preview has "Add to sticky notes"),
and a group holds several notes as tabs in one window. Every note has a +
(a new note beside it) top left and, top right, assign (clients may write
it), ⋯ (colour, keep on top, hide from clients, delete) and close. Closing
only hides a note; the panel's Sticky notes page (the tray's "Sticky note
settings") shows them all, shows or hides them all, deletes them for good,
and sets fonts (text, title, code), colours, defaults and what clients may
do. Notes live in `notes/` in the data directory.

The windows are WebView2 (Microsoft Edge WebView2 Runtime, part of Windows
11 and current Windows 10) showing the panel's `note.html`; all share one
WebView2 profile in `webview2/` in the data directory.

```sh
fdsync note list [--open]                # notes and groups (no content); --open: only those shown on the desktop
fdsync note get ID...                    # read them (a group: all its notes); images go to /tmp/fdsync-note,
                                         # emptied of earlier images first unless --keep
fdsync note get --open                   # every note shown on the desktop, not the ones closed there
printf '%s' "$text" | fdsync note new --md --title "Steps" -
fdsync note new --image a.png --image b.png
fdsync note write --append ID "done"     # own notes and notes the user assigned
fdsync note delete ID                    # own notes only
```

Like the clipboard, clients read notes only when asked; `fdsync help note`
has a guide for AI assistants. Replacing a note's text or deleting a note
needs its latest content: the server refuses unless the client read it (or
wrote it) since its last change, so it can't overwrite what you typed
without having seen it. Appending needs no read.

## Git and gh without a .git in the project

`fdsync git` and `fdsync gh` keep a project's git data and the gh token out
of the project folder, so tools that look for `.git` (or for gh's default
config) find nothing. Everything after `git` / `gh` goes to git / gh as is.

```sh
fdsync repo adopt            # in a project: move its .git to ~/.local/share/fdsync/git/repos
fdsync git status            # git, using that repository (plain git outside taken-over projects)
fdsync git init [DIR]        # a new repository, kept outside DIR from the start
fdsync git clone URL [DIR]   # the same for a clone
fdsync repo gh-install       # the newest gh (checksum-verified), not on PATH
fdsync gh auth login         # gh's token goes to ~/.config/fdsync/gh, not ~/.config/gh or a keyring
fdsync repo list             # taken-over projects; fdsync repo release gives one back
fdsync git commit ...        # as git commit; a Co-Authored-By line and all after it are removed, with a warning
fdsync repo exec lazygit     # another git tool, with the repository, fdsync's git config and credentials
fdsync repo path             # where the repository is (--work-tree: the project folder), for --git-dir options
fdsync repo drop             # delete the git history (the files stay) — only after approval in the panel
fdsync repo attach URL [REF] # a new repository from URL, HEAD at a branch, tag or commit; files untouched
```

A taken-over project's `.git` never syncs from then on, in either direction
(the panel shows it as "Managed by fdsync"); a copy already on Windows stays
as it was. `fdsync repo adopt` lets a running daemon finish a round first, so
moving `.git` away is never taken for a deletion.

Git run by fdsync has its own config, which plain git never reads: it
reads what plain git reads first, then the repository's, then
~/.config/fdsync/git/config, whose values win; `fdsync git config --global`
(and whatever git or gh would write into ~/.gitconfig) writes that file.
Credentials stay inside fdsync: under fdsync the credential helpers from
plain git's config and the repository's are dropped and only those in
fdsync's git config count (`fdsync git config --global credential....`, for
GitLab and the like); GitHub always goes through fdsync gh, whose token no
other helper ever sees. Credential settings anywhere else (the repository,
another file, `-c`, the system config) are refused, and so is `store`
without a file in fdsync's folder. The token never goes to a system keyring,
and gh's cache and state go to fdsync's folders, not ~/.cache/gh and the like.

Calls to `fdsync gh` are spaced out: each starts at least `fdsync.ghInterval`
(default 3 seconds) after the one before, across every process on the
machine — several agents, terminals, and git's credential helper during a
push or pull. One that comes too early waits its turn, with a line on
stderr. Too many calls in a short time can get a GitHub account flagged.
`fdsync git config --global fdsync.ghInterval 5` changes the spacing
(seconds, or e.g. `500ms`); `0` turns it off.

`fdsync repo drop` asks the server and waits (10 minutes): the dashboard and
the connection page show the request with a code, and nothing is deleted
until the admin approves it there — it cannot be approved from WSL. A plain
`.git` is taken over before it goes. Afterwards the project stays taken over
"without repository" (its `.git` stays out of sync) until `fdsync repo attach`
fetches a remote and points HEAD at the remote's default branch, a branch
(tracked), a tag or a commit, leaving the files as they are: how they differ
shows in `fdsync git status`.

The connection page shows the taken-over projects and gh's version and
accounts (never the token); expanding a project reads its repository on the
client right then: branch, upstream ahead/behind, uncommitted changes,
remotes (without credentials) and the last 50 commits.
`fdsync help git` has the details and a short guide for AI assistants.

## Install

In WSL (puts `fdsync` in `~/.local/bin` and adds that folder to `PATH` in `~/.bashrc`):

```sh
curl -fsSL https://raw.githubusercontent.com/LingyeNBird/diy-sync/HEAD/install.sh | bash
```

Run it again to upgrade (or just run `fdsync upgrade` once installed — it
checks for newer releases, verifies `SHA256SUMS`, swaps the binary and restarts
the daemon if it was running). `FDSYNC_VERSION=1.2.3` installs a given version
and `FDSYNC_BIN_DIR=DIR` picks another folder, e.g.
`curl -fsSL …/install.sh | FDSYNC_VERSION=1.2.3 bash`.

On Windows, download `fdsync-server-windows-amd64.exe` from the
[releases](https://github.com/LingyeNBird/diy-sync/releases) and run it. After that,
the panel's Settings → Check for updates finds new versions; Upgrade downloads
one, checks its checksum, swaps the exe and restarts it.
A connection whose fdsync is older than the server shows "vX available" in
the panel: clicking it (and confirming) has that client's daemon download the
server's version, check it against `SHA256SUMS`, replace itself and restart in
place (same pid, so `fdsync start`, systemd and `fdsync stop` keep working).
Clients from before this feature only get `fdsync upgrade` copied instead.

## Release

Actions → **Build and release** → Run workflow: give the version as `1.2.3`
(no `v`). With "Publish a GitHub release" off it only builds (the files are
the run's artifact); on, it also tags the built commit `v1.2.3`, pushes
the tag, and creates the release with notes, the commits since the previous
release (or since the first commit) and a Full Changelog link.

- The release or the tag (at another commit) already exists: the run stops
  before building. A tag already at the built commit is reused (a re-run).
- The tag push fails: tried 3 times, then the run stops without a release.
- The release fails after the tag was pushed: the tag (and a half-made
  draft) is deleted again, so the run can simply be repeated.

- "Previous release" and "Latest" go by version, not date: 1.4.3 after
  2.0.0 lists the changes since 1.4.2 and doesn't become Latest (which the
  upgrade check and `install.sh` download).

The tag logic is `.github/scripts/tag.sh`, the notes `.github/scripts/notes.sh`.
`bash .github/test-release/scenarios.sh` runs the whole workflow locally
against a fake GitHub (every path: first release, re-runs, existing tags,
an older-line fix, a failed upload) before you change it.
The upgrade check and `install.sh` read the releases without a token, so they
need a public repository. Files: `fdsync-server-windows-{amd64,arm64}.exe`,
`fdsync-server-linux-amd64`, `fdsync-linux-{amd64,arm64}`, `SHA256SUMS`.

## Build

```sh
export PATH=$HOME/.local/go/bin:$PATH
cd web && pnpm build && cd ..   # the panel, embedded into the server
go test ./...
./build.sh                      # the panel and every exe into dist/ (the server exe without a console window)
cd web && pnpm test:rules && pnpm test:events   # shared rule cases; every server event has a message
```

## Try it

On Windows:

```bat
fdsync-server.exe add-folder projects C:\Users\me\projects "a/" "c/" "!c/**/node_modules/"
fdsync-server.exe
```

The server has no window: it shows an icon in the notification area (open
panel, pause all, start with Windows, quit). On the first start it opens the
panel at http://127.0.0.1:7444 so you can set its password; starting it again
while it runs just opens the panel. The log is `%LOCALAPPDATA%\fdsync\server.log`.
Subcommands such as `show-config` still print to the terminal they're run
from; `--no-tray` runs it without the icon.
fdsync keeps its index, staging folder and trash in that data directory, never inside the synced folders.

In WSL:

```sh
cp dist/fdsync ~/.local/bin/             # any folder on PATH
fdsync connect                           # the Windows host; check the fingerprint, approve the code in the panel
fdsync start                             # sync in the background (fdsync stop; fdsync status shows it)
```

`connect` without an address uses the Windows host (WSL's default gateway)
and follows it when it changes after a restart. To start the daemon with
the first shell, add `fdsync start >/dev/null` to `~/.profile` (it does nothing
when the daemon already runs; the log is `~/.local/state/fdsync/fdsync.log`).
`fdsync daemon` runs it in the terminal instead.
With systemd enabled in WSL, `fdsync install-service` sets up a user service instead.

`--bind` is optional: bindings can also be created in the panel
(Connections → the client → New binding); the daemon remembers them.
