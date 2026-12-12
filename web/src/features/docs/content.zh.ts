import type { Doc } from './types'

export const docZh: Doc = {
  sections: [
    {
      id: 'overview',
      title: 'fdsync 是什么',
      intro:
        '在 Windows 文件夹和 WSL 目录之间按规则双向同步，代替很慢的 `/mnt/c`。另外附带两组工具：在 Windows 和 WSL 之间传截图和剪贴板（`fdsync clip`），以及把项目的 `.git` 放到项目外面（`fdsync git` / `fdsync gh` / `fdsync repo`）。',
      blocks: [
        {
          t: 'fig',
          fig: 'architecture',
          caption: 'Windows 上运行服务端和面板，WSL 里运行守护进程和命令行',
        },
        {
          t: 'table',
          head: ['部分', '在哪里', '做什么'],
          rows: [
            [
              '`fdsync-server.exe`',
              'Windows，托盘图标',
              '保存同步文件夹和规则，提供同步接口（`:7443`）和这个管理面板（`:7444`）',
            ],
            [
              '`fdsync` 守护进程',
              'WSL',
              '和服务端双向同步绑定的目录，监视文件变化，定时全量扫描',
            ],
            [
              '`fdsync` 命令行',
              'WSL',
              '配对、启停守护进程、剪贴板、Git 托管、升级',
            ],
            [
              '管理面板',
              '浏览器',
              '同步文件夹和规则、连接与绑定、冲突、回收站、剪贴板、配对、设置',
            ],
          ],
        },
        {
          t: 'list',
          items: [
            '**同步文件夹**：Windows 上的一个文件夹，加上一组规则，决定哪些路径参与同步。',
            '**连接**：一个配对过的 WSL 客户端。',
            '**绑定**：把某个同步文件夹对应到某个连接里的一个目录。一个同步文件夹可以绑定到多个 WSL。',
            '**冲突**：两边同时改了同一个文件。在面板的“冲突”页选择用 Windows 的、用 WSL 的，或者两份都留。',
            '**回收站**：被同步删掉或覆盖的文件先进回收站，每边最多 50 MB。',
          ],
        },
      ],
    },
    {
      id: 'quickstart',
      title: '快速开始',
      blocks: [
        { t: 'h3', text: '1. Windows：运行服务端' },
        {
          t: 'p',
          text: '从 Releases 下载 `fdsync-server-windows-amd64.exe` 并运行。它没有窗口，只在通知区域显示图标。第一次启动会打开面板（http://127.0.0.1:7444）让你设置密码。',
        },
        { t: 'h3', text: '2. WSL：安装并配对' },
        {
          t: 'code',
          code: '# 安装到 ~/.local/bin（并把它加进 PATH）\ncurl -fsSL https://raw.githubusercontent.com/LingyeNBird/diy-sync/HEAD/install.sh | bash\n\n# 连接 Windows 主机：核对指纹，然后在面板的“配对”页批准代码\nfdsync connect\n\n# 在后台开始同步\nfdsync start',
        },
        { t: 'h3', text: '3. 面板：添加文件夹并绑定' },
        {
          t: 'list',
          ordered: true,
          items: [
            '“同步文件夹”页：添加一个 Windows 文件夹，编写规则（输入时会实时预览哪些路径被选中）。',
            '“连接”页：打开刚配对的客户端，“新建绑定”，选择同步文件夹和 WSL 里的目录。',
            '回到 WSL 运行 `fdsync status`，能看到这条绑定。',
          ],
        },
        {
          t: 'note',
          text: '规则按顺序匹配，**最后匹配的那条生效**（和 gitignore 一样）：`a/` 表示包含，`!` 开头表示排除，支持 `*`、`**`、`?`、`[abc]`。例如 `"a/" "c/" "!c/**/node_modules/"`：同步 `a` 和 `c`，但不要 `c` 下面任何一层的 `node_modules`。',
        },
      ],
    },
    {
      id: 'sync',
      title: '同步：配对与守护进程',
      intro:
        '这些命令都在 WSL 里运行。配对之后，守护进程和单次同步都不需要再带服务端参数。',
      blocks: [
        {
          t: 'cmd',
          usage: 'fdsync connect [https://SERVER:7443]',
          text: [
            '和服务端配对。不带地址时连接 Windows 主机（WSL 的默认网关），主机地址在重启后变化时会自动跟上。',
            '先显示服务端证书的指纹让你确认，然后显示一个代码：在面板的“配对”页批准它，配对就完成了，凭据保存在 `~/.config/fdsync/credentials.json`。',
          ],
          flags: [
            ['--fingerprint SHA256:…', '预先给出期望的指纹，不再询问'],
            ['--yes', '直接信任显示的指纹'],
            ['--credentials FILE', '凭据保存位置'],
            [
              '--data-dir DIR',
              '状态目录（设备 ID），默认 `~/.local/state/fdsync`',
            ],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync start [守护进程参数]',
          text: [
            '在后台启动守护进程。已经在运行时什么也不做，所以可以放进 `~/.profile`：`fdsync start >/dev/null`。日志在 `~/.local/state/fdsync/fdsync.log`。',
          ],
        },
        { t: 'cmd', usage: 'fdsync stop', text: ['停止后台守护进程。'] },
        {
          t: 'cmd',
          usage: 'fdsync daemon [--bind FOLDER=PATH ...]',
          text: [
            '在当前终端里运行守护进程（前台），Ctrl+C 停止。`--bind` 可选：绑定也可以在面板上建立，守护进程会记住。',
          ],
          flags: [
            [
              '--bind FOLDER=PATH',
              '把同步文件夹 FOLDER（它的 ID）绑定到 PATH，可重复',
            ],
            ['--delay 1s', '本地改动攒多久再同步'],
            ['--rescan 1h', '多久做一次全量扫描'],
            [
              '--trash-mb 50',
              '所有绑定共用的回收站大小（MB，最多 50，0 为关闭）',
            ],
            [
              '--browse-root DIR',
              '面板只能在这个目录下浏览和建立绑定，默认 `$HOME`',
            ],
            [
              '--server URL --token T',
              '不配对、用服务端的共享令牌时使用（`$FDSYNC_TOKEN`）；https 服务端再加 `--fingerprint`',
            ],
            ['-v', '调试日志'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync sync [--bind FOLDER=PATH ...]',
          text: ['只同步一轮然后退出，参数和 `daemon` 相同。'],
        },
        {
          t: 'cmd',
          usage: 'fdsync status',
          text: [
            '显示守护进程是否在运行、服务端地址、这个连接的名字和设备 ID、证书指纹、服务端是否可达，以及所有绑定。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync install-service',
          text: [
            '写一个 systemd 用户服务（`~/.config/systemd/user/fdsync.service`），并打印启用它的命令。需要 WSL 开启了 systemd（`/etc/wsl.conf`）。',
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
      title: '升级与版本',
      blocks: [
        {
          t: 'cmd',
          usage: 'fdsync upgrade   （或 fdsync update）',
          text: [
            '从 GitHub Releases 查找新版本，核对 `SHA256SUMS` 后原地替换 `fdsync`，守护进程在运行时会重启它。`update` 和 `upgrade` 是同一个命令。',
          ],
          flags: [
            ['--check', '只检查有没有新版本，不安装'],
            ['--version 1.2.3', '安装指定版本'],
            ['--force', '版本相同也重新安装'],
            ['--no-restart', '升级后不重启守护进程'],
          ],
        },
        {
          t: 'list',
          items: [
            '**从面板升级客户端**：某个连接的 fdsync 比服务端旧时，“连接”页会显示“可升级到 vX”。点击并确认后，那个客户端的守护进程会下载服务端的版本、核对校验和、替换自己并原地重启（pid 不变，`fdsync stop` 和 systemd 照常可用）。',
            '**升级服务端**：面板的“设置” → 检查更新 → 升级。会下载新版本、核对校验和、替换 exe 并重启。',
            '`fdsync version` 显示当前版本。',
          ],
        },
      ],
    },
    {
      id: 'clip',
      title: '剪贴板：fdsync clip',
      intro:
        '在 Windows 上截图或复制图片后，服务端在内存里保留最近的若干张，WSL 里用 `fdsync clip` 取下来；反过来也能把 WSL 里的图片或文字送到 Windows 剪贴板。面板的“剪贴板”页可以查看、删除、选中（给 AI 用）和加备注。',
      blocks: [
        { t: 'fig', fig: 'clip' },
        {
          t: 'cmd',
          usage: 'fdsync clip [get] [ID...]',
          text: [
            '把截图下载成 PNG，默认放在 `/tmp/fdsync-clip/`。不带参数时：面板上选中了图片就取选中的，否则取最新 1 张。也可以直接给出 ID（如 `clip-0003`）。',
          ],
          flags: [
            ['--latest N, -n N', '取最新的 N 张（忽略面板上的选中）'],
            ['--selected', '只取面板上选中的'],
            ['--all', '全部取下'],
            ['--out DIR, -o DIR', '保存位置'],
            ['--keep', '保留输出目录里之前的文件'],
            ['--json', '输出结构化结果（脚本和 AI 用）'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync clip list [--json]',
          text: [
            '列出服务端上的截图：ID、是否选中、时间、尺寸、大小、来源、备注。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync clip push <FILE | ->',
          text: [
            '把一张 PNG/JPEG/GIF 发到 Windows：放进剪贴板，并弹出通知，点击可以打开看图。`-` 表示从标准输入读。',
          ],
          flags: [
            ['--note TEXT', '附一段简短备注，显示在通知和面板上'],
            ['--no-copy', '不覆盖 Windows 剪贴板，只加到面板并通知'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync clip copy [TEXT...]',
          text: ['把文字（参数或标准输入）复制到 Windows 剪贴板。'],
        },
        {
          t: 'note',
          text: '让 AI 看截图：在 AI 的 skill 里写明用 `fdsync clip --json` 取图并读取返回的文件路径。面板“剪贴板”页可以复制现成的 skill，`fdsync clip help` 有完整说明。',
        },
      ],
    },
    {
      id: 'git-intro',
      title: 'Git 托管：为什么、怎么做',
      intro:
        'Claude Code 等 AI 工具和编辑器会在项目里找 `.git`，找到后会自动读取仓库信息（分支、状态、最近提交），有的还会发给模型。fdsync 把 `.git` 移到项目外面保存，只有通过 `fdsync git` / `fdsync gh` 才能用到它。',
      blocks: [
        {
          t: 'fig',
          fig: 'adopt',
          caption:
            '`fdsync repo adopt` 把 `.git` 移出项目；`fdsync repo release` 把它放回来',
        },
        {
          t: 'p',
          text: '接管之后，项目目录里没有 `.git`，直接运行 `git` 会报 “not a git repository”，这是预期的。`fdsync git` 会查登记表，找到项目对应的仓库，再带着仓库位置运行真正的 git：',
        },
        { t: 'fig', fig: 'how-git-runs' },
        {
          t: 'list',
          items: [
            '仓库保存在 `~/.local/share/fdsync/git/repos/`，项目与仓库的对应关系记在旁边的 `registry.json`。',
            '被接管项目的 `.git` 从此不再参与同步，两个方向都不会；面板上显示为“已由 fdsync 接管”。Windows 上已有的副本保持原样。',
            '不在被接管项目里时，`fdsync git` 就是普通的 git（仍然使用 fdsync 的配置和凭据），所以可以统一用它。',
            'gh 的登录也一样放在 fdsync 自己的目录里（`~/.config/fdsync/gh`），不用 `~/.config/gh`，也不用系统钥匙串。',
          ],
        },
      ],
    },
    {
      id: 'git',
      title: 'fdsync git 与 fdsync gh',
      intro:
        '`fdsync git` / `fdsync gh` 后面的参数原样交给 git / gh，用法和平时完全一样。下面只列出 fdsync 额外做的事。',
      blocks: [
        {
          t: 'cmd',
          usage: 'fdsync git <git 参数>',
          text: [
            '在被接管的项目里使用 fdsync 保存的仓库；`-C DIR` 和 git 一样可用。也可以在项目的任何子目录里运行。',
          ],
        },
        {
          t: 'code',
          code: 'fdsync git status\nfdsync git add -A\nfdsync git commit -m "修复同步"\nfdsync git push',
        },
        {
          t: 'cmd',
          usage: 'fdsync git commit ...',
          text: [
            '和 `git commit` 一样，但提交信息里从 `Co-Authored-By:` 那一行开始（含）之后的内容都会被删掉，提交内容不变，并给出警告。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync git init [DIR]',
          text: [
            '新建仓库，从一开始就放在项目外面，并登记 DIR 为被接管的项目。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync git clone URL [DIR]',
          text: [
            '克隆：文件放进 DIR，仓库放在项目外面，DIR 自动被接管。',
            'URL 也可以是**本机上被接管的项目目录**：这时从那个项目的仓库克隆，新项目的 `origin` 指向那个仓库。需要同一项目的第二个工作目录时，用它代替 `git worktree`（`git worktree` 会在新目录里放一个 `.git`）。',
          ],
        },
        {
          t: 'fig',
          fig: 'clone-local',
          caption: '克隆本机项目：对象是硬链接，新目录同样没有 `.git`',
        },
        {
          t: 'cmd',
          usage: 'fdsync gh <gh 参数>',
          text: [
            '运行 gh，token 保存在 `~/.config/fdsync/gh/hosts.yml`。在被接管的项目里，gh 能像平常一样找到仓库（例如 `fdsync gh pr create`）。gh 的缓存和状态也放在 fdsync 的目录里。',
            '第一次使用前先安装 gh 并登录：',
          ],
        },
        {
          t: 'code',
          code: 'fdsync repo gh-install\nfdsync gh auth login\nfdsync gh auth status',
        },
        {
          t: 'p',
          text: 'gh 扩展同样可用，装在 fdsync 的目录里，例如 `fdsync gh extension install github/gh-stack`，然后 `fdsync gh stack ...`。',
        },
      ],
    },
    {
      id: 'repo',
      title: 'fdsync repo：管理被接管的项目',
      intro: '一个目录有三种状态，下面这些命令在它们之间切换：',
      blocks: [
        { t: 'fig', fig: 'lifecycle' },
        {
          t: 'cmd',
          usage: 'fdsync repo adopt [DIR]',
          text: [
            '接管项目：把 `DIR/.git` 移到 fdsync 的存储目录。守护进程在运行时会先等它完成一轮同步，所以移走 `.git` 不会被当成删除同步出去。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo release [DIR]',
          text: [
            '交还项目：仓库重新变成 `DIR/.git`。如果文件夹的规则包含 `.git`，它会重新参与同步。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo drop [DIR]',
          text: [
            '删除 DIR 的 Git 历史，文件保留。命令会显示一个代码并等待（最多 10 分钟），直到管理员在面板（仪表盘或该连接的页面）上批准；**无法在 WSL 里批准**。',
            '如果 DIR 还是普通的 `.git`，会先接管再删除。删除后，项目仍处于“已接管 · 无仓库”状态，`.git` 依旧不参与同步。',
          ],
        },
        { t: 'fig', fig: 'drop' },
        {
          t: 'cmd',
          usage: 'fdsync repo attach URL [REF]',
          text: [
            '给“无仓库”的项目（或没有 `.git` 的目录）接上一个新仓库：从 URL 拉取，把 HEAD 指向 REF。REF 可以是分支（会跟踪远程）、标签或提交，默认是远程的默认分支。',
            '**文件不会被改动**：它们和 REF 的差别会出现在 `fdsync git status` 里。DIR 已经有仓库时会拒绝。',
          ],
          flags: [
            ['--dir DIR', '项目目录（默认当前目录）'],
            ['--remote NAME', '远程的名字（默认 origin）'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo list [--json]',
          text: [
            '列出被接管的项目、接管时间、对应的绑定、是否“无仓库”，以及 gh 的状态。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo path [--work-tree] [DIR]',
          text: [
            '输出 DIR 所在项目的仓库位置（git dir）；加 `--work-tree` 输出项目目录。给需要 `--git-dir` 参数的工具用。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo exec [--dir DIR] 命令 [参数...]',
          text: [
            '在项目里运行其他 git 工具（lazygit、tig……），带上仓库位置、fdsync 的 git 配置和凭据。见[其他 Git 工具](#tools)。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync repo gh-install',
          text: [
            '下载最新的 gh 给 `fdsync gh` 用（核对校验和），不放进 PATH，所以直接输入 `gh` 不会用到它。',
          ],
        },
        {
          t: 'note',
          tone: 'warn',
          text: '`drop` 会删除全部提交历史，只能由你在面板上批准。AI 助手得到的指导是：`fdsync repo` 的每一个子命令（包括 `list`、`path`）都要先说明并等你同意才运行；遇到“无仓库”的报错只告诉你，不自己修。',
        },
      ],
    },
    {
      id: 'git-config',
      title: '配置与凭据',
      intro:
        '通过 fdsync 运行的 git 有一份自己的配置，直接运行的 git 读不到它。',
      blocks: [
        { t: 'fig', fig: 'config' },
        {
          t: 'list',
          items: [
            '**读取顺序**：先读普通 git 会读的配置，再读仓库配置，最后读 fdsync 的配置 `~/.config/fdsync/git/config`，所以 fdsync 的值优先。',
            '**写入**：`fdsync git config --global` 写的是 fdsync 的配置，不是 `~/.gitconfig`。git 或 gh 自己想写全局配置时（比如 gh 登录时的“用 GitHub 凭据认证 Git”）也写到这里。`--system` 不允许写。',
          ],
        },
        {
          t: 'code',
          code: '# 给 fdsync 的 git 设置提交身份\nfdsync git config --global user.name "你的名字"\nfdsync git config --global user.email you@example.com',
        },
        { t: 'fig', fig: 'credentials' },
        {
          t: 'list',
          items: [
            '通过 fdsync 运行时，普通 git 配置和仓库配置里的凭据助手全部被清掉，只用 fdsync 配置里的。',
            '**GitHub**（github.com、gist.github.com）固定走 fdsync gh，push / pull 自动用 `fdsync gh auth login` 登录的账号。gh 的 token 不会交给其他凭据助手。',
            '**GitLab 等其他平台**：把凭据助手写进 fdsync 的配置，例如 `fdsync git config --global credential.https://gitlab.com.helper cache`。',
            '**会被拒绝的写法**：在 fdsync 配置以外的地方（仓库配置、其他 `--file`、系统配置、`-c`、`GIT_CONFIG_PARAMETERS`）设置 `credential.*`、`url.*`、`include.*`、`http.*.extraHeader`、`core.askPass`；以及不带 fdsync 目录内 `--file` 的 `store` 助手（它会把密码明文存进 `~/.git-credentials`）。',
            '直接运行的 git 和 gh 永远看不到 fdsync 的 token 和配置。',
          ],
        },
      ],
    },
    {
      id: 'tools',
      title: '其他 Git 工具（lazygit 等）',
      blocks: [
        {
          t: 'p',
          text: '项目里没有 `.git`，lazygit、tig 这类工具直接运行找不到仓库。用 `fdsync repo exec` 运行它们：',
        },
        {
          t: 'code',
          code: 'fdsync repo exec lazygit\nfdsync repo exec --dir ~/app/project tig',
        },
        {
          t: 'p',
          text: '如果工具只接受参数形式的仓库位置，也可以用 `fdsync repo path` 拼出来，但这样它运行的 git 只读普通 git 的配置，没有 fdsync 的设置和凭据：',
        },
        {
          t: 'code',
          code: 'lazygit --git-dir="$(fdsync repo path)" --work-tree="$(fdsync repo path --work-tree)"',
        },
        {
          t: 'note',
          text: '只有 `fdsync git commit` 会删掉提交信息里的 `Co-Authored-By`；在其他工具里提交不会。',
        },
      ],
    },
    {
      id: 'server',
      title: 'Windows 服务端命令',
      intro:
        '一般只需要双击运行。下面的子命令在命令行里使用，会把结果打印到当前终端。',
      blocks: [
        {
          t: 'cmd',
          usage: 'fdsync-server.exe [参数]',
          text: [
            '运行服务端：托盘图标里可以打开面板、全部暂停、开机启动、退出。再次运行时，如果已经在运行，就只打开面板。日志在 `%LOCALAPPDATA%\\fdsync\\server.log`。',
          ],
          flags: [
            [
              '--data-dir DIR',
              '数据目录（配置、索引），默认 `%LOCALAPPDATA%\\fdsync`',
            ],
            ['--listen ADDR', '覆盖同步接口地址，例如 `0.0.0.0:7443`'],
            ['--panel ADDR', '覆盖面板地址（默认 `127.0.0.1:7444`）'],
            ['--open', '启动后在浏览器打开面板'],
            ['--no-tray', '不显示托盘图标，Ctrl+C 停止'],
            ['-v', '调试日志'],
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe add-folder ID PATH [RULE...]',
          text: [
            '添加同步文件夹，例如 `add-folder projects C:\\Users\\me\\projects "a/" "c/" "!c/**/node_modules/"`。',
          ],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe set-rules ID [RULE...]',
          text: ['替换一个同步文件夹的全部规则。'],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe show-config',
          text: ['打印配置文件的位置和内容。'],
        },
        {
          t: 'cmd',
          usage: 'fdsync-server.exe set-password',
          text: ['设置面板密码（会提示输入）。'],
        },
        { t: 'cmd', usage: 'fdsync-server.exe version', text: ['显示版本。'] },
      ],
    },
    {
      id: 'files',
      title: '文件位置',
      blocks: [
        {
          t: 'table',
          head: ['内容', '位置'],
          rows: [
            ['WSL 配对凭据', '`~/.config/fdsync/credentials.json`'],
            [
              'WSL 状态、索引、日志',
              '`~/.local/state/fdsync/`（日志 `fdsync.log`）',
            ],
            [
              '被接管项目的仓库',
              '`~/.local/share/fdsync/git/repos/`，登记表 `registry.json` 在旁边',
            ],
            ['fdsync 的 git 配置', '`~/.config/fdsync/git/config`'],
            [
              'gh 程序',
              '`~/.local/share/fdsync/git/bin/gh`（或 `$FDSYNC_GH`）',
            ],
            ['gh 的 token', '`~/.config/fdsync/gh/hosts.yml`'],
            [
              'gh 的缓存、状态、扩展',
              '`~/.cache/fdsync/gh`、`~/.local/state/fdsync/gh`、`~/.local/share/fdsync/gh`',
            ],
            ['截图下载', '`/tmp/fdsync-clip/`'],
            [
              'Windows 服务端数据和日志',
              '`%LOCALAPPDATA%\\fdsync\\`（日志 `server.log`）',
            ],
          ],
        },
        {
          t: 'p',
          text: '设置了 `$XDG_CONFIG_HOME`、`$XDG_DATA_HOME`、`$XDG_STATE_HOME`、`$XDG_CACHE_HOME` 时，上面 WSL 的位置会跟着移动。',
        },
      ],
    },
    {
      id: 'faq',
      title: '常见问题',
      blocks: [
        { t: 'h3', text: '直接运行 git 提示 “not a git repository”' },
        {
          t: 'p',
          text: '项目被接管了，这是预期的。用 `fdsync git`。想知道哪些项目被接管：`fdsync repo list`。',
        },
        { t: 'h3', text: '能用 git worktree 吗？' },
        {
          t: 'p',
          text: '不建议：`git worktree add` 会在新目录里写一个指向仓库的 `.git` 文件。需要第二个工作目录时，用 `fdsync git clone 项目目录 新目录`，见 [fdsync git 与 fdsync gh](#git)。',
        },
        { t: 'h3', text: '推送时提示需要登录 GitHub' },
        {
          t: 'p',
          text: '在终端里运行 `fdsync gh auth login`。不要运行普通的 `gh auth login` 或 `gh auth setup-git`，它们会把凭据写到 fdsync 之外。',
        },
        { t: 'h3', text: '提交时要用什么名字和邮箱？' },
        {
          t: 'p',
          text: '用 `fdsync git config --global user.name ...` 和 `user.email ...` 设置一次即可，写在 fdsync 的配置里，不影响普通 git。',
        },
        { t: 'h3', text: '给 AI 助手的说明在哪里？' },
        {
          t: 'p',
          text: '“连接”页的“命令与 AI Skill”可以复制 Git 的 skill，“剪贴板”页可以复制剪贴板的 skill。命令行里 `fdsync help git` 和 `fdsync help clip` 也有给 AI 的指南。',
        },
      ],
    },
  ],
}
