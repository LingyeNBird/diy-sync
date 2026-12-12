// The fdsync-git AI skill, copied from the connection page's Git block.
// GIT_SKILL_ZH is the same text as ~/.claude/skills/fdsync-git/SKILL.md.

export const GIT_SKILL_EN = `---
name: fdsync-git
description: Use \`fdsync git\` and \`fdsync gh\` instead of \`git\` and \`gh\` for any Git or GitHub work in WSL (status, diff, log, commit, push, pull, branch, clone, PRs, issues, releases…). fdsync keeps repositories and gh's credentials outside the projects, which have no .git. Also use this skill whenever signing in, authentication or Git/GitHub credentials come up: credentials belong to fdsync only; and for \`fdsync repo\` subcommands (taking projects over, giving them back, deleting history, attaching a repository) or when \`fdsync git\` says "has no repository".
---

# Git and gh through fdsync

fdsync keeps repositories in \`~/.local/share/fdsync/git/repos/\` and gh's token in \`~/.config/fdsync/gh/\`; project folders have no \`.git\`. So in these projects plain \`git\` says "not a git repository" and plain \`gh\` finds no login. That is expected: don't "fix" it.

## The rule: always the fdsync commands

- Use \`fdsync git <args>\` instead of \`git <args>\` and \`fdsync gh <args>\` instead of \`gh <args>\`. The arguments go through unchanged; everything works as with git and gh.
  \`\`\`bash
  fdsync git status
  fdsync git diff --stat
  fdsync git log --oneline -10
  fdsync git add -A && fdsync git commit -m "..."
  fdsync git push
  fdsync git -C /path/to/project status
  fdsync gh pr create --fill
  fdsync gh pr view --web
  \`\`\`
- Outside taken-over folders \`fdsync git\` is plain git, so using it everywhere is safe. \`fdsync gh\` uses fdsync's account in any folder.
- New repositories: \`fdsync git init [DIR]\`; clones: \`fdsync git clone URL [DIR]\`. Never plain \`git init\` / \`git clone\`, which would put a \`.git\` into the project.
- A second working folder of the same project: not \`git worktree\` (its new folder gets a \`.git\`), but \`fdsync git clone PROJECT-FOLDER NEW-FOLDER\`: when the source is a taken-over project, fdsync clones from its repository, which becomes \`origin\`.
- Everything else: \`fdsync help git\`. Which projects are taken over: \`fdsync repo list\`, once the user agrees (see below).
- Other git tools (lazygit, tig, ...): run them with \`fdsync repo exec TOOL\` (again only once the user agrees), which gives them the repository, the proxy config and the credentials. \`fdsync repo path\` (\`--work-tree\` for the project folder) only prints where the repository is; a \`--git-dir\` built from it gets neither the proxy config nor the credentials.
- \`fdsync git\` (and the git that \`fdsync gh\` runs) has its own config, which plain \`git\` never reads:
  - Read, lowest first: what plain git reads (\`~/.gitconfig\` and the like), then the repository's, then fdsync's \`~/.config/fdsync/git/config\`, so fdsync's values win.
  - \`fdsync git config --global\` writes fdsync's config, not \`~/.gitconfig\`. Use it for what git under fdsync needs, such as \`user.name\` and \`user.email\`: \`fdsync git config --global user.name NAME\`. \`--system\` is not written.
- Credentials: the proxy drops the credential helpers from plain git's config and the repository's and uses only those in its own config. GitHub (github.com, gist.github.com) always goes through fdsync gh, so push and pull authenticate with fdsync gh's account, and gh's token is never handed to another helper. Credentials for GitLab and other hosts go into the proxy config: \`fdsync git config --global credential.https://gitlab.com.helper ...\`.
- Credential settings (\`credential.*\`, \`url.*\`, \`include.*\`, \`http.*.extraHeader\`, \`core.askPass\`) go into the proxy config only (\`--global\`): the repository's config, other files, the system config, \`-c\` and \`GIT_CONFIG_PARAMETERS\` are refused, and so is \`store\` without a \`--file\` in fdsync's folder. Don't try to get around that.
- gh's cache, state and data live in fdsync's folders (\`~/.cache/fdsync/gh\` and the like), not \`~/.cache/gh\` and the other defaults.

## fdsync repo: every subcommand needs the user's go-ahead

Run **any** \`fdsync repo\` subcommand (the read-only \`list\` and \`path\` too) only when the user asks for it or agrees to it, so nothing changes a repository by mistake. When you need one, say which command and why, and wait for the user's OK.

### The three states of a project

- **Plain project**: \`.git\` is in the folder; plain \`git\` works too.
- **Taken over**: the repository is in \`~/.local/share/fdsync/git/repos/\`, the folder has no \`.git\`; use \`fdsync git\`.
- **Taken over, without repository**: \`drop\` deleted the repository, only the files are left. \`fdsync git\` then says \`has no repository (it was dropped)\`. Tell the user; do **not** "fix" it yourself with \`fdsync git init\` or \`fdsync repo attach\`.

### What each subcommand does

- \`fdsync repo adopt [DIR]\`: take a project over. Moves \`DIR/.git\` into fdsync's store; a running daemon finishes a sync round first, so moving \`.git\` away is never synced as a deletion. From then on that \`.git\` doesn't sync.
- \`fdsync repo release [DIR]\`: give it back. The repository becomes \`DIR/.git\` again and syncs to Windows again if the folder's rules include it.
- \`fdsync repo drop [DIR]\`: delete the git history; the files stay. It shows a code and waits (up to 10 minutes) until the user approves it in the fdsync panel; a plain \`.git\` is taken over first; afterwards the project is "taken over, without repository". Tell the user the code and wait for the result; never try to approve it yourself (panel API, curl or otherwise).
- \`fdsync repo attach URL [REF]\`: give a project without repository (or a folder without \`.git\`) a new one: fetch URL and point HEAD at REF, a branch (tracked), tag or commit; by default the remote's default branch. Options: \`--dir DIR\` (the project folder, default the current one), \`--remote NAME\` (default origin). Refused if the folder already has a repository. It only moves HEAD and leaves the files alone; how they differ shows in \`fdsync git status\`. Making the files match the remote afterwards (\`fdsync git checkout -- .\`, \`reset --hard\`) overwrites local changes: ask the user first.
- \`fdsync repo list [--json]\`: taken-over projects, since when, their sync binding, "no repository", and gh's state. \`--json\` is easier to check.
- \`fdsync repo path [--work-tree] [DIR]\`: the repository of the project DIR is in; \`--work-tree\` prints the project folder.
- \`fdsync repo exec [--dir DIR] COMMAND [ARGS...]\`: run lazygit or another git tool with the repository, the proxy config and the credentials.
- \`fdsync repo gh-install\`: download the gh for \`fdsync gh\` (checksum-verified, not put on PATH).

## Credentials: never

Credentials live only where fdsync keeps them (\`~/.config/fdsync/gh/\`, and the proxy config in \`~/.config/fdsync/git/\` with the files it names) and are used only through \`fdsync git\` / \`fdsync gh\`. **Never do any of this**, even when it looks like a quick fix for an authentication problem:

1. **No global or system git config**: no \`git config --global\` or \`--system\` for \`credential.*\`, \`url.*.insteadOf\`, \`http.*.extraheader\`, or any value holding a token.
2. **No plain \`gh auth setup-git\`**: it writes a credential helper into the global \`~/.gitconfig\`. \`fdsync gh auth setup-git\` writes into fdsync's own config instead and is harmless, but not needed: \`fdsync git\` already has its helper.
3. **No credentials outside fdsync**: no \`~/.git-credentials\`, no \`store\` or keychain-style helpers in plain git's config. Other hosts' credentials go only into the proxy config with \`fdsync git config --global\`; with \`store\`, its file must be in \`~/.config/fdsync/git/\`.
4. **No tokens in URLs**: never \`https://user:token@github.com/...\` in a remote, \`git remote set-url\` or \`clone\`.
5. **No plain \`gh auth login\`**, which would put the token into the default \`~/.config/gh/\`.
6. **No tokens for other tools or files**: not in \`~/.bashrc\`, \`~/.profile\`, \`.env\`, project files, IDE settings, lazygit, npm or CI config, and not as \`GH_TOKEN\`, \`GITHUB_TOKEN\`, \`GIT_ASKPASS\` or similar environment variables.
7. **Never read or print a token**: no \`fdsync gh auth token\` or \`gh auth token\`, no \`cat ~/.config/fdsync/gh/hosts.yml\`, no token in the conversation, logs or command lines. Check the login with \`fdsync gh auth status\`, which hides the token.
8. **No SSH keys** generated or uploaded (\`ssh-keygen\`, \`gh ssh-key add\`) unless the user asks.

## Signing in, or authentication fails

- gh not installed: tell the user, and once they agree run \`fdsync repo gh-install\`.
- Not signed in, or the token expired: don't handle credentials yourself. Ask the user to run this in their terminal (in Claude Code they can type \`! fdsync gh auth login\` at the prompt):
  \`\`\`
  fdsync gh auth login
  \`\`\`
  and tell them: choose GitHub.com and HTTPS; "Authenticate Git with your GitHub credentials?" can be answered **No** (Yes, too, only writes into fdsync's own config, never \`~/.gitconfig\`).
- Push or pull fails to authenticate: run \`fdsync gh auth status\` and \`fdsync git config --get-all credential.helper\` (its last two lines should be an empty one and \`!'…/fdsync' gh auth git-credential\`). Report what you find; don't work around it with the global config or a token in a URL.
- Credentials found outside fdsync (\`~/.git-credentials\`, \`~/.config/gh/hosts.yml\`, credential settings in \`~/.gitconfig\`): tell the user and let them decide. Don't use, move or delete them.

## Also

- Files edited on the Windows side may turn CRLF; \`fdsync git status\` then shows them modified although the content may be the same. Before committing, check the real changes with \`fdsync git diff --ignore-cr-at-eol --stat\`.
- Never put \`Co-Authored-By:\` or similar attribution into a commit message. \`fdsync git commit\` removes that line and everything after it (the commit stays, only its message changes) and prints a warning: seeing it means you broke this rule.
- Commit and push only as the user wants: nothing unasked, and creating a branch needs the user's permission first.
`

export const GIT_SKILL_ZH = `---
name: fdsync-git
description: 在 WSL 中做任何 Git 或 GitHub 操作（status、diff、log、commit、push、pull、branch、clone、PR、issue、release 等）时，用 \`fdsync git\` 和 \`fdsync gh\` 代替 \`git\` 和 \`gh\`。仓库和 gh 凭据由 fdsync 保存在项目外，项目里没有 .git。需要登录、认证或配置 Git/GitHub 凭据时也使用本 skill：凭据只能交给 fdsync 管理。涉及 \`fdsync repo\` 的子命令（接管、交还、删除历史、接上仓库等），或 \`fdsync git\` 报 “has no repository” 时，也使用本 skill。
---

# 用 fdsync 代理 Git 和 gh

fdsync 把仓库放在 \`~/.local/share/fdsync/git/repos/\`，把 gh 的 token 放在 \`~/.config/fdsync/gh/\`，项目文件夹里不放 \`.git\`。所以在这些项目里，直接运行 \`git\` 会报 not a git repository，直接运行 \`gh\` 也找不到登录状态。这是正常的，不要去“修复”它。

## 基本规则：一律用代理命令

- 用 \`fdsync git <参数>\` 代替 \`git <参数>\`，用 \`fdsync gh <参数>\` 代替 \`gh <参数>\`。参数原样传过去，用法和 git、gh 完全一样。
  \`\`\`bash
  fdsync git status
  fdsync git diff --stat
  fdsync git log --oneline -10
  fdsync git add -A && fdsync git commit -m "..."
  fdsync git push
  fdsync git -C /path/to/project status
  fdsync gh pr create --fill
  fdsync gh pr view --web
  \`\`\`
- 在没有被接管的目录里，\`fdsync git\` 就是普通的 git，所以统一使用不会出错。\`fdsync gh\` 在任何目录都用 fdsync 保存的账号。
- 新建仓库用 \`fdsync git init [DIR]\`，克隆用 \`fdsync git clone URL [DIR]\`。不要用裸 \`git init\` 或 \`git clone\`，否则会在项目里生成 \`.git\`。
- 需要同一项目的第二个工作目录时，不要用 \`git worktree\`（新目录里会生成 \`.git\`），用 \`fdsync git clone 项目目录 新目录\`：来源是被接管的项目时，fdsync 从它的仓库克隆，\`origin\` 指向那个仓库。
- 完整说明：\`fdsync help git\`。哪些项目被接管了，可以在用户同意后用 \`fdsync repo list\` 查看（见下文）。
- 其他 git 工具（lazygit、tig 等）要通过 \`fdsync repo exec 工具名\` 运行（同样要先征得用户同意）：它会带上仓库位置、代理配置和凭据。\`fdsync repo path\`（加 \`--work-tree\` 输出项目目录）只输出仓库位置，用它拼出来的 \`--git-dir\` 拿不到代理配置和凭据。
- \`fdsync git\`（以及 \`fdsync gh\` 内部调用的 git）有自己的配置，直接运行的 \`git\` 读不到：
  - 读取顺序：先读普通 git 会读的配置（\`~/.gitconfig\` 等），再读仓库配置，最后读 fdsync 的 \`~/.config/fdsync/git/config\`，所以 fdsync 的值优先。
  - \`fdsync git config --global\` 写的是 fdsync 的配置，不是 \`~/.gitconfig\`。需要给代理设置 \`user.name\`、\`user.email\` 等时就用它，例如 \`fdsync git config --global user.name 名字\`。\`--system\` 不允许写。
- 凭据：代理会先清掉普通 git 配置和仓库配置里的凭据助手，只用代理配置里的。GitHub（github.com、gist.github.com）固定走 fdsync gh，push 和 pull 自动用 fdsync gh 的账号认证，gh 的 token 不会交给其他 helper。GitLab 等其他平台的凭据写进代理配置：\`fdsync git config --global credential.https://gitlab.com.helper ...\`。
- 凭据类配置项（\`credential.*\`、\`url.*\`、\`include.*\`、\`http.*.extraHeader\`、\`core.askPass\`）只能写进代理配置（\`--global\`）。写到仓库配置、其他文件、系统配置，或通过 \`-c\`、\`GIT_CONFIG_PARAMETERS\` 传入，都会被拒绝。\`store\` 必须带上 fdsync 目录里的 \`--file\`，否则也会被拒绝。不要尝试用别的方式绕过。
- gh 的缓存、状态和数据放在 fdsync 的目录里（\`~/.cache/fdsync/gh\` 等），不放在 \`~/.cache/gh\` 这类默认位置。

## fdsync repo：每个子命令都要用户同意

\`fdsync repo\` 的**每一个**子命令（包括只读的 \`list\`、\`path\`）都只在用户明确要求或同意后运行，防止误改仓库。需要用到时，先说明要运行什么命令、为什么，等用户说可以再运行。

### 项目的三种状态

- **普通项目**：\`.git\` 在项目里，直接运行的 \`git\` 也能用。
- **已接管**：仓库在 \`~/.local/share/fdsync/git/repos/\`，项目里没有 \`.git\`，用 \`fdsync git\`。
- **已接管 · 无仓库**：仓库被 \`drop\` 删掉了，只剩文件。这时 \`fdsync git\` 会报 \`has no repository (it was dropped)\`。遇到这个报错就告诉用户，**不要**自己运行 \`fdsync git init\` 或 \`fdsync repo attach\` 去“修复”。

### 各子命令的作用

- \`fdsync repo adopt [DIR]\`：接管项目。把 \`DIR/.git\` 移到 fdsync 的存储目录；守护进程在运行时会先等它完成一轮同步，所以移走 \`.git\` 不会被当成删除同步出去。之后这个 \`.git\` 不再参与同步。
- \`fdsync repo release [DIR]\`：交还项目。仓库移回 \`DIR/.git\`；如果文件夹的同步规则包含 \`.git\`，它会重新同步到 Windows。
- \`fdsync repo drop [DIR]\`：删除 Git 历史，文件保留。命令会显示验证码，然后等待（最多 10 分钟），直到用户在 fdsync 面板上批准；普通的 \`.git\` 会先被接管再删除；删除后项目变成“已接管 · 无仓库”。把验证码告诉用户，等结果出来；不要试图通过面板 API、curl 或其他方式替用户批准。
- \`fdsync repo attach URL [REF]\`：给“无仓库”的项目（或没有 \`.git\` 的目录）接上新仓库：从 URL 拉取，把 HEAD 指向 REF。REF 可以是分支（会跟踪远程）、标签或提交，默认是远程的默认分支。参数：\`--dir DIR\`（项目目录，默认当前目录）、\`--remote NAME\`（默认 origin）。目录已有仓库时会被拒绝。它只移动 HEAD，不改文件，差异会出现在 \`fdsync git status\` 里；之后如果要让文件和远程一致（\`fdsync git checkout -- .\`、\`reset --hard\`），会覆盖本地改动，必须先征得用户同意。
- \`fdsync repo list [--json]\`：列出被接管的项目、接管时间、对应的同步绑定、是否“无仓库”，以及 gh 的状态。\`--json\` 输出便于判断。
- \`fdsync repo path [--work-tree] [DIR]\`：输出 DIR 所在项目的仓库位置；加 \`--work-tree\` 输出项目目录。
- \`fdsync repo exec [--dir DIR] 命令 [参数...]\`：带着仓库位置、代理配置和凭据运行 lazygit 等其他 git 工具。
- \`fdsync repo gh-install\`：下载 \`fdsync gh\` 专用的 gh（校验过，不放进 PATH）。

## 凭据：禁止的操作

凭据只能存在 fdsync 管理的位置（\`~/.config/fdsync/gh/\`、\`~/.config/fdsync/git/\` 里的代理配置及其指定的文件），只能通过 \`fdsync git\` / \`fdsync gh\` 使用。**以下操作一律不做**，即使看起来能更快解决认证问题：

1. **不写入全局或系统 Git 配置**：不运行 \`git config --global\` 或 \`--system\` 去设置 \`credential.*\`、\`url.*.insteadOf\`、\`http.*.extraheader\`，也不设置任何带 token 的值。
2. **不运行裸 \`gh auth setup-git\`**：它会把凭据助手写进全局 \`~/.gitconfig\`。\`fdsync gh auth setup-git\` 会改写到 fdsync 自己的配置，不会出问题，但也没必要运行，因为 \`fdsync git\` 已经自带凭据助手。
3. **不把凭据存到 fdsync 之外**：不写 \`~/.git-credentials\`，不在普通 git 配置里配 \`store\` 或系统钥匙串类的 helper。其他平台需要凭据时，只能用 \`fdsync git config --global\` 写进代理配置；用 \`store\` 时文件必须放在 \`~/.config/fdsync/git/\` 里。
4. **不把 token 写进 URL**：remote 地址里不能出现 \`https://user:token@github.com/...\` 这类写法，\`git remote set-url\` 和 \`clone\` 时也一样。
5. **不用裸 \`gh auth login\`**，也就是不让 gh 把 token 写进默认的 \`~/.config/gh/\`。
6. **不把 token 交给非代理的工具或文件**：不写进 \`~/.bashrc\`、\`~/.profile\`、\`.env\`、项目文件、IDE 设置、lazygit、npm 或 CI 配置，也不写成 \`GH_TOKEN\`、\`GITHUB_TOKEN\`、\`GIT_ASKPASS\` 等环境变量。
7. **不读取、不输出 token**：不运行 \`fdsync gh auth token\` 或 \`gh auth token\`，不 cat \`~/.config/fdsync/gh/hosts.yml\`，不把 token 粘贴到对话、日志或命令行参数里。查看登录状态只用 \`fdsync gh auth status\`，它会遮住 token。
8. **不擅自生成或上传 SSH 密钥**，比如 \`ssh-keygen\` 加 \`gh ssh-key add\`，除非用户明确要求。

## 需要登录或认证失败时

- 还没装 gh：告诉用户，经同意后运行 \`fdsync repo gh-install\`。
- 没有登录，或者 token 失效：不要自己处理凭据。请用户自己在终端运行下面的命令（在 Claude Code 里可以在提示符输入 \`! fdsync gh auth login\`）：
  \`\`\`
  fdsync gh auth login
  \`\`\`
  并提醒用户：选 GitHub.com 和 HTTPS；问到 “Authenticate Git with your GitHub credentials?” 时选 **No** 就行（选 Yes 也只会写进 fdsync 自己的配置，不会进 \`~/.gitconfig\`）。
- push 或 pull 认证失败：先运行 \`fdsync gh auth status\` 和 \`fdsync git config --get-all credential.helper\`（最后两行应该是一个空值和 \`!'…/fdsync' gh auth git-credential\`）。把问题报告给用户，不要改用全局配置或 URL 里的 token 来绕过。
- 如果发现全局已经存在凭据，比如 \`~/.git-credentials\`、\`~/.config/gh/hosts.yml\`，或 \`~/.gitconfig\` 里有 credential 配置，告诉用户，由用户决定怎么处理。不要使用、移动或删除它们。

## 其他注意事项

- 在 Windows 那边编辑过的文件可能变成 CRLF，\`fdsync git status\` 会显示它们被修改了，但内容可能没变。提交前用 \`fdsync git diff --ignore-cr-at-eol --stat\` 确认实际改动。
- 提交信息里永远不要带 \`Co-Authored-By:\` 之类的署名。\`fdsync git commit\` 会自动删掉这一行及之后的所有内容（提交本身保留，只改信息），并输出警告；看到警告说明你违反了这条规则。
- 提交和推送照常遵守用户的要求：用户没要求就不提交、不推送；建立分支必须先获得用户许可。
`
