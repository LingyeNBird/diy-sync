import type { Doc } from './types'

export const docEn: Doc = {
  sections: [
    {
      id: 'overview',
      title: 'What fdsync is',
      intro:
        'Rule-based two-way sync between Windows folders and WSL folders, instead of the slow `/mnt/c`. It also brings two sets of tools: screenshots and clipboard between Windows and WSL (`fdsync clip`), and keeping a project’s `.git` outside the project (`fdsync git` / `fdsync gh` / `fdsync repo`).',
      blocks: [
        {
          t: 'fig',
          fig: 'architecture',
          caption:
            'The server and this panel run on Windows; the daemon and the CLI run in WSL',
        },
        {
          t: 'table',
          head: ['Part', 'Where', 'What it does'],
          rows: [
            [
              '`fdsync-server.exe`',
              'Windows, tray icon',
              'Keeps the sync folders and their rules; serves the sync API (`:7443`) and this panel (`:7444`)',
            ],
            [
              '`fdsync` daemon',
              'WSL',
              'Syncs the bound folders both ways, watches for changes, rescans periodically',
            ],
            [
              '`fdsync` CLI',
              'WSL',
              'Pairing, starting/stopping the daemon, clipboard, git, upgrades',
            ],
            [
              'Panel',
              'Browser',
              'Sync folders and rules, connections and bindings, conflicts, trash, clipboard, pairing, settings',
            ],
          ],
        },
        {
          t: 'list',
          items: [
            '**Sync folder**: a Windows folder plus a list of rules choosing which paths take part.',
            '**Connection**: a paired WSL client.',
            '**Binding**: a sync folder mapped to a folder of one connection. A sync folder can be bound in several WSL instances.',
            '**Conflict**: both sides changed the same file. Settle it on the Conflicts page: use Windows’, use WSL’s, or keep both.',
            '**Trash**: files deleted or overwritten by sync go to a trash first, at most 50 MB per side.',
          ],
        },
      ],
    },
    {
      id: 'quickstart',
      title: 'Quick start',
      blocks: [
        { t: 'h3', text: '1. Windows: run the server' },
        {
          t: 'p',
          text: 'Download `fdsync-server-windows-amd64.exe` from the releases and run it. It has no window, only an icon in the notification area. On the first start it opens the panel (http://127.0.0.1:7444) so you can set its password.',
        },
        { t: 'h3', text: '2. WSL: install and pair' },
        {
          t: 'code',
          code: '# install into ~/.local/bin (and add it to PATH)\ncurl -fsSL https://raw.githubusercontent.com/LingyeNBird/diy-sync/HEAD/install.sh | bash\n\n# connect to the Windows host: check the fingerprint, then approve the code on the Pairing page\nfdsync connect\n\n# sync in the background\nfdsync start',
        },
        { t: 'h3', text: '3. Panel: add a folder and bind it' },
        {
          t: 'list',
          ordered: true,
          items: [
            'Sync folders: add a Windows folder and write its rules (matching paths are previewed as you type).',
            'Connections: open the client you just paired, New binding, pick the sync folder and a folder in WSL.',
            'Back in WSL, `fdsync status` lists the binding.',
          ],
        },
        {
          t: 'note',
          text: 'Rules are matched in order and **the last matching rule wins** (as in gitignore): `a/` includes, a leading `!` excludes, and `*`, `**`, `?`, `[abc]` work. For example `"a/" "c/" "!c/**/node_modules/"` syncs `a` and `c`, but no `node_modules` at any depth under `c`.',
        },
      ],
    },
    {
      id: 'sync',
      title: 'Sync: pairing and the daemon',
      intro:
        'These commands run in WSL. After pairing, the daemon and one-off syncs need no server options.',
      blocks: [
        {
          t: 'cmd',
          usage: 'fdsync connect [https://SERVER:7443]',
          text: [
            'Pair with a server. Without an address it connects to the Windows host (WSL’s default gateway) and follows it when the address changes after a restart.',
            'It first shows the server certificate’s fingerprint for you to confirm, then a code: approve it on the panel’s Pairing page and pairing is done. The credentials are saved in `~/.config/fdsync/credentials.json`.',
          ],
          flags: [
            [
              '--fingerprint SHA256:…',
              'the expected fingerprint (no question)',
            ],
            ['--yes', 'trust the fingerprint shown'],
            ['--credentials FILE', 'where to save the credentials'],
            [
              '--data-dir DIR',
              'state directory (device id), default `~/.local/state/fdsync`',
            ],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync start [daemon options]',
          text: [
            'Start the daemon in the background. It does nothing if it already runs, so it can go into `~/.profile`: `fdsync start >/dev/null`. The log is `~/.local/state/fdsync/fdsync.log`.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync stop',
          text: ['Stop the background daemon.'],
        },
        {
          t: 'cmd',
          usage: 'fdsync daemon [--bind FOLDER=PATH ...]',
          text: [
            'Run the daemon in this terminal (foreground); Ctrl+C stops it. `--bind` is optional: bindings can also be made in the panel, and the daemon remembers them.',
          ],
          flags: [
            [
              '--bind FOLDER=PATH',
              'bind sync folder FOLDER (its ID) to PATH; repeatable',
            ],
            ['--delay 1s', 'how long local changes are batched before syncing'],
            ['--rescan 1h', 'how often to rescan everything'],
            [
              '--trash-mb 50',
              'trash size for all bindings together (MB, at most 50; 0 = off)',
            ],
            [
              '--browse-root DIR',
              'the panel may browse and bind only under this folder, default `$HOME`',
            ],
            [
              '--server URL --token T',
              'without pairing, with the server’s shared token (`$FDSYNC_TOKEN`); add `--fingerprint` for an https server',
            ],
            ['-v', 'debug logging'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync sync [--bind FOLDER=PATH ...]',
          text: ['One round of sync, then exit. Same options as `daemon`.'],
        },
        {
          t: 'cmd',
          usage: 'fdsync status',
          text: [
            'Shows whether the daemon runs, the server address, this connection’s name and device id, the certificate fingerprint, whether the server is reachable, and every binding.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync install-service',
          text: [
            'Writes a systemd user unit (`~/.config/systemd/user/fdsync.service`) and prints the commands that enable it. WSL needs systemd enabled (`/etc/wsl.conf`).',
          ],
        },
        {
          t: 'code',
          code: 'systemctl --user daemon-reload\nsystemctl --user enable --now fdsync\njournalctl --user -u fdsync -f',
        },
      ],
    },
    {
      id: 'upgrade',
      title: 'Upgrades and version',
      blocks: [
        {
          t: 'cmd',
          usage: 'fdsync upgrade   (or fdsync update)',
          text: [
            'Looks for a newer release on GitHub, checks it against `SHA256SUMS`, replaces `fdsync` in place and restarts the daemon if it runs. `update` and `upgrade` are the same command.',
          ],
          flags: [
            ['--check', 'only check for a newer release'],
            ['--version 1.2.3', 'install that version'],
            ['--force', 'install even on the same version'],
            ['--no-restart', 'don’t restart the daemon afterwards'],
          ],
        },
        {
          t: 'list',
          items: [
            '**Upgrading a client from the panel**: when a connection’s fdsync is older than the server, the Connections page shows “vX available”. Click and confirm: that client’s daemon downloads the server’s version, checks the checksum, replaces itself and restarts in place (same pid, so `fdsync stop` and systemd keep working).',
            '**Upgrading the server**: Settings → Check for updates → Upgrade. It downloads the new version, checks its checksum, swaps the exe and restarts.',
            '`fdsync version` prints the version.',
          ],
        },
      ],
    },
    {
      id: 'clip',
      title: 'Clipboard: fdsync clip',
      intro:
        'When you take a screenshot or copy an image on Windows, the server keeps the latest ones in memory and `fdsync clip` fetches them in WSL; the other way round, images and text from WSL go to the Windows clipboard. The Clipboard page shows them and lets you delete, select (for AI) and annotate them.',
      blocks: [
        { t: 'fig', fig: 'clip' },
        {
          t: 'cmd',
          usage: 'fdsync clip [get] [ID...]',
          text: [
            'Download screenshots as PNG, by default into `/tmp/fdsync-clip/`. Without arguments: the images selected in the panel if there are any, otherwise the newest one. IDs (such as `clip-0003`) can be given too.',
          ],
          flags: [
            [
              '--latest N, -n N',
              'the newest N (ignores the panel’s selection)',
            ],
            ['--selected', 'only the ones selected in the panel'],
            ['--all', 'all of them'],
            ['--out DIR, -o DIR', 'where to save'],
            ['--keep', 'keep earlier files in the output folder'],
            ['--json', 'structured output (scripts and AI)'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync clip list [--json]',
          text: [
            'Lists the screenshots on the server: ID, selected, time, dimensions, size, source, note.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync clip push <FILE | ->',
          text: [
            'Sends a PNG/JPEG/GIF to Windows: onto the clipboard, with a notification that opens the image. `-` reads standard input.',
          ],
          flags: [
            [
              '--note TEXT',
              'a short label shown in the notification and the panel',
            ],
            [
              '--no-copy',
              'don’t overwrite the Windows clipboard; only add it to the panel and notify',
            ],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync clip copy [TEXT...]',
          text: [
            'Copies text (arguments or standard input) to the Windows clipboard.',
          ],
        },
        {
          t: 'note',
          text: 'For an AI to look at screenshots, tell it (in a skill) to fetch them with `fdsync clip --json` and read the returned paths. The Clipboard page has a ready-made skill to copy, and `fdsync clip help` the full guide.',
        },
      ],
    },
    {
      id: 'git-intro',
      title: 'Git without .git: why and how',
      intro:
        'Claude Code and other AI tools and editors look for `.git` in a project; when they find it they read the repository (branch, status, recent commits), and some send that to the model. fdsync keeps `.git` outside the project, where only `fdsync git` / `fdsync gh` use it.',
      blocks: [
        {
          t: 'fig',
          fig: 'adopt',
          caption:
            '`fdsync repo adopt` moves `.git` out of the project; `fdsync repo release` puts it back',
        },
        {
          t: 'p',
          text: 'Once taken over, the project folder has no `.git`, and plain `git` says “not a git repository”: that is expected. `fdsync git` looks the project up and runs the real git with its repository:',
        },
        { t: 'fig', fig: 'how-git-runs' },
        {
          t: 'list',
          items: [
            'Repositories live in `~/.local/share/fdsync/git/repos/`; `registry.json` next to them records which project has which.',
            'A taken-over project’s `.git` never syncs from then on, in either direction; the panel shows it as “Managed by fdsync”. A copy already on Windows stays as it was.',
            'Outside taken-over projects `fdsync git` is plain git (still with fdsync’s config and credentials), so it is safe to use everywhere.',
            'gh’s sign-in also stays in fdsync’s folder (`~/.config/fdsync/gh`), not `~/.config/gh` or a system keyring.',
          ],
        },
      ],
    },
    {
      id: 'git',
      title: 'fdsync git and fdsync gh',
      intro:
        'Everything after `fdsync git` / `fdsync gh` goes to git / gh unchanged, so you use them as always. Below is only what fdsync adds.',
      blocks: [
        {
          t: 'cmd',
          usage: 'fdsync git <git arguments>',
          text: [
            'In a taken-over project, uses the repository fdsync keeps; `-C DIR` works as in git, and so does any subfolder of the project.',
          ],
        },
        {
          t: 'code',
          code: 'fdsync git status\nfdsync git add -A\nfdsync git commit -m "Fix sync"\nfdsync git push',
        },
        {
          t: 'cmd',
          usage: 'fdsync git commit ...',
          text: [
            'As `git commit`, but a `Co-Authored-By:` line and everything after it are taken out of the message (the commit’s content stays), with a warning.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync git init [DIR]',
          text: [
            'A new repository, kept outside the project from the start; DIR is registered as taken over.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync git clone URL [DIR]',
          text: [
            'Clone: the files go to DIR, the repository stays outside, and DIR is taken over.',
            'URL may also be **the folder of a taken-over project on this machine**: the clone then comes from that project’s repository, which becomes the new project’s `origin`. Use this for a second working folder of a project, instead of `git worktree` (which puts a `.git` into the new folder).',
          ],
        },
        {
          t: 'fig',
          fig: 'clone-local',
          caption:
            'Cloning a local project: objects are hard-linked, and the new folder has no `.git` either',
        },
        {
          t: 'cmd',
          usage: 'fdsync gh <gh arguments>',
          text: [
            'Runs gh with its token in `~/.config/fdsync/gh/hosts.yml`. In a taken-over project gh finds the repository as usual (e.g. `fdsync gh pr create`). gh’s cache and state go to fdsync’s folders too.',
            'Before the first use, install gh and sign in:',
          ],
        },
        {
          t: 'code',
          code: 'fdsync repo gh-install\nfdsync gh auth login\nfdsync gh auth status',
        },
        {
          t: 'p',
          text: 'gh extensions work as well and are installed into fdsync’s folders, e.g. `fdsync gh extension install github/gh-stack`, then `fdsync gh stack ...`.',
        },
      ],
    },
    {
      id: 'repo',
      title: 'fdsync repo: taken-over projects',
      intro:
        'A folder is in one of three states; these commands move it between them:',
      blocks: [
        { t: 'fig', fig: 'lifecycle' },
        {
          t: 'cmd',
          usage: 'fdsync repo adopt [DIR]',
          text: [
            'Take a project over: move `DIR/.git` into fdsync’s store. A running daemon finishes a sync round first, so moving `.git` away is never synced as a deletion.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo release [DIR]',
          text: [
            'Give it back: the repository becomes `DIR/.git` again, and syncs again if the folder’s rules include it.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo drop [DIR]',
          text: [
            'Delete DIR’s git history; the files stay. It prints a code and waits (up to 10 minutes) until the admin approves it in the panel (dashboard or the connection’s page); **it cannot be approved from WSL**.',
            'A plain `.git` is taken over first. Afterwards the project stays taken over “without repository”, and `.git` still doesn’t sync.',
          ],
        },
        { t: 'fig', fig: 'drop' },
        {
          t: 'cmd',
          usage: 'fdsync repo attach URL [REF]',
          text: [
            'Give a project without repository (or a folder without `.git`) a new one: fetch URL and point HEAD at REF, a branch (tracked), tag or commit; by default the remote’s default branch.',
            '**The files are not touched**: how they differ from REF shows in `fdsync git status`. Refused if DIR already has a repository.',
          ],
          flags: [
            ['--dir DIR', 'the project folder (default: the current folder)'],
            ['--remote NAME', 'name of the remote (default: origin)'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo list [--json]',
          text: [
            'Taken-over projects, since when, their binding, “no repository”, and gh’s state.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo path [--work-tree] [DIR]',
          text: [
            'Prints the repository (git dir) of the project DIR is in; `--work-tree` prints the project folder. For tools that take `--git-dir`.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo exec [--dir DIR] COMMAND [ARGS...]',
          text: [
            'Runs another git tool (lazygit, tig, ...) in the project with its repository, fdsync’s git config and credentials. See [Other git tools](#tools).',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo gh-install',
          text: [
            'Downloads the newest gh for `fdsync gh` (checksum-verified). It is not put on PATH, so plain `gh` never uses it.',
          ],
        },
        {
          t: 'note',
          tone: 'warn',
          text: '`drop` deletes the whole commit history and only you can approve it, in the panel. AI assistants are told to run no `fdsync repo` subcommand (`list` and `path` included) before explaining it and getting your OK, and to only report a “no repository” error, not fix it.',
        },
      ],
    },
    {
      id: 'git-config',
      title: 'Config and credentials',
      intro:
        'Git run through fdsync has a config of its own, which plain git never reads.',
      blocks: [
        { t: 'fig', fig: 'config' },
        {
          t: 'list',
          items: [
            '**Read order**: what plain git reads, then the repository’s config, then fdsync’s `~/.config/fdsync/git/config`, so fdsync’s values win.',
            '**Written**: `fdsync git config --global` writes fdsync’s config, not `~/.gitconfig`; so does whatever git or gh would write into the global config themselves (such as gh’s “Authenticate Git with your GitHub credentials?”). `--system` is not written.',
          ],
        },
        {
          t: 'code',
          code: '# the commit identity for git under fdsync\nfdsync git config --global user.name "Your Name"\nfdsync git config --global user.email you@example.com',
        },
        { t: 'fig', fig: 'credentials' },
        {
          t: 'list',
          items: [
            'Under fdsync, the credential helpers from plain git’s config and the repository’s are dropped; only those in fdsync’s config count.',
            '**GitHub** (github.com, gist.github.com) always goes through fdsync gh: push and pull use the account from `fdsync gh auth login`, and gh’s token is never handed to another helper.',
            '**GitLab and other hosts**: put their helper into fdsync’s config, e.g. `fdsync git config --global credential.https://gitlab.com.helper cache`.',
            '**Refused**: `credential.*`, `url.*`, `include.*`, `http.*.extraHeader` and `core.askPass` anywhere but fdsync’s config (the repository’s, another `--file`, the system config, `-c`, `GIT_CONFIG_PARAMETERS`), and the `store` helper without a `--file` in fdsync’s folder (it would keep passwords in plain text in `~/.git-credentials`).',
            'Plain git and plain gh never see fdsync’s token or config.',
          ],
        },
      ],
    },
    {
      id: 'tools',
      title: 'Other git tools (lazygit and the like)',
      blocks: [
        {
          t: 'p',
          text: 'With no `.git` in the project, tools like lazygit and tig find no repository on their own. Run them with `fdsync repo exec`:',
        },
        {
          t: 'code',
          code: 'fdsync repo exec lazygit\nfdsync repo exec --dir ~/app/project tig',
        },
        {
          t: 'p',
          text: 'A tool that only takes the repository as an option can get it from `fdsync repo path`, but the git it runs then reads only plain git’s config, without fdsync’s settings and credentials:',
        },
        {
          t: 'code',
          code: 'lazygit --git-dir="$(fdsync repo path)" --work-tree="$(fdsync repo path --work-tree)"',
        },
        {
          t: 'note',
          text: 'Only `fdsync git commit` takes `Co-Authored-By` lines out of commit messages; commits made in other tools keep them.',
        },
      ],
    },
    {
      id: 'server',
      title: 'Windows server commands',
      intro:
        'Usually you just start it. These subcommands are for the command line and print to the terminal they run in.',
      blocks: [
        {
          t: 'cmd',
          usage: 'fdsync-server.exe [options]',
          text: [
            'Run the server. Its tray icon opens the panel, pauses everything, starts it with Windows, and quits. Started again while it runs, it just opens the panel. The log is `%LOCALAPPDATA%\\fdsync\\server.log`.',
          ],
          flags: [
            [
              '--data-dir DIR',
              'data directory (config, indexes), default `%LOCALAPPDATA%\\fdsync`',
            ],
            ['--listen ADDR', 'the sync API address, e.g. `0.0.0.0:7443`'],
            ['--panel ADDR', 'the panel address (default `127.0.0.1:7444`)'],
            ['--open', 'open the panel in the browser after starting'],
            ['--no-tray', 'no tray icon; stop with Ctrl+C'],
            ['-v', 'debug logging'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe add-folder ID PATH [RULE...]',
          text: [
            'Add a sync folder, e.g. `add-folder projects C:\\Users\\me\\projects "a/" "c/" "!c/**/node_modules/"`.',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe set-rules ID [RULE...]',
          text: ['Replace a sync folder’s rules.'],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe show-config',
          text: ['Print where the config file is, and its contents.'],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe set-password',
          text: ['Set the panel password (asks for it).'],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe version',
          text: ['Print the version.'],
        },
      ],
    },
    {
      id: 'files',
      title: 'Where things are',
      blocks: [
        {
          t: 'table',
          head: ['What', 'Where'],
          rows: [
            ['WSL pairing credentials', '`~/.config/fdsync/credentials.json`'],
            [
              'WSL state, indexes, log',
              '`~/.local/state/fdsync/` (log: `fdsync.log`)',
            ],
            [
              'Repositories of taken-over projects',
              '`~/.local/share/fdsync/git/repos/`, with `registry.json` next to them',
            ],
            ['fdsync’s git config', '`~/.config/fdsync/git/config`'],
            ['gh', '`~/.local/share/fdsync/git/bin/gh` (or `$FDSYNC_GH`)'],
            ['gh’s token', '`~/.config/fdsync/gh/hosts.yml`'],
            [
              'gh’s cache, state, extensions',
              '`~/.cache/fdsync/gh`, `~/.local/state/fdsync/gh`, `~/.local/share/fdsync/gh`',
            ],
            ['Downloaded screenshots', '`/tmp/fdsync-clip/`'],
            [
              'Windows server data and log',
              '`%LOCALAPPDATA%\\fdsync\\` (log: `server.log`)',
            ],
          ],
        },
        {
          t: 'p',
          text: '`$XDG_CONFIG_HOME`, `$XDG_DATA_HOME`, `$XDG_STATE_HOME` and `$XDG_CACHE_HOME` move the WSL locations above, as usual.',
        },
      ],
    },
    {
      id: 'faq',
      title: 'FAQ',
      blocks: [
        { t: 'h3', text: 'Plain git says “not a git repository”' },
        {
          t: 'p',
          text: 'The project is taken over; that is expected. Use `fdsync git`. Which projects are taken over: `fdsync repo list`.',
        },
        { t: 'h3', text: 'Can I use git worktree?' },
        {
          t: 'p',
          text: 'Better not: `git worktree add` writes a `.git` file pointing at the repository into the new folder. For a second working folder use `fdsync git clone PROJECT-FOLDER NEW-FOLDER`; see [fdsync git and fdsync gh](#git).',
        },
        { t: 'h3', text: 'Pushing asks me to sign in to GitHub' },
        {
          t: 'p',
          text: 'Run `fdsync gh auth login` in a terminal. Don’t run plain `gh auth login` or `gh auth setup-git`: they put credentials outside fdsync.',
        },
        { t: 'h3', text: 'Which name and email do commits use?' },
        {
          t: 'p',
          text: 'Set them once with `fdsync git config --global user.name ...` and `user.email ...`. They go into fdsync’s config and don’t affect plain git.',
        },
        { t: 'h3', text: 'Where are the instructions for AI assistants?' },
        {
          t: 'p',
          text: 'The Connections page’s “Commands & AI skill” has the git skill to copy, and the Clipboard page the clipboard skill. On the command line, `fdsync help git` and `fdsync help clip` include guides for AI.',
        },
      ],
    },
  ],
}
