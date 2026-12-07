// Diagrams of the Docs page, drawn as SVG so they follow the theme and the
// language. Coordinates are in viewBox units; the SVG scales to its box.
import { useId, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import type { FigId } from './types'

type Tone = 'plain' | 'accent' | 'muted' | 'warn' | 'bad'
type Line = string | { m: string } // { m }: monospace (paths, commands)

const toneClass: Record<Tone, string> = {
  plain: 'fill-card stroke-border',
  accent: 'fill-primary/10 stroke-primary/60',
  muted: 'fill-muted stroke-border',
  warn: 'fill-amber-500/10 stroke-amber-500/60',
  bad: 'fill-red-500/5 stroke-red-500/50',
}

function Box({
  x,
  y,
  w,
  h,
  title,
  lines = [],
  tone = 'plain',
  dashed,
  strike,
}: {
  x: number
  y: number
  w: number
  h: number
  title?: Line
  lines?: Line[]
  tone?: Tone
  dashed?: boolean
  strike?: boolean
}) {
  const all: { l: Line; head: boolean }[] = [
    ...(title !== undefined ? [{ l: title, head: true }] : []),
    ...lines.map((l) => ({ l, head: false })),
  ]
  const lh = 17
  const top = y + h / 2 - (all.length * lh) / 2 + 12.5
  return (
    <g>
      <rect
        x={x}
        y={y}
        width={w}
        height={h}
        rx={8}
        className={toneClass[tone]}
        strokeWidth={1.25}
        strokeDasharray={dashed ? '5 4' : undefined}
      />
      {all.map(({ l, head }, i) => {
        const mono = typeof l !== 'string'
        return (
          <text
            key={i}
            x={x + w / 2}
            y={top + i * lh}
            textAnchor='middle'
            className={cn(
              head ? 'fill-foreground font-medium' : 'fill-muted-foreground',
              mono && 'font-mono',
              strike && 'line-through'
            )}
            fontSize={head ? 13 : mono ? 11 : 11.5}
          >
            {typeof l === 'string' ? l : l.m}
          </text>
        )
      })}
    </g>
  )
}

/** A group frame with a caption at its top left. */
function Frame({
  x,
  y,
  w,
  h,
  label,
}: {
  x: number
  y: number
  w: number
  h: number
  label: string
}) {
  return (
    <g>
      <rect
        x={x}
        y={y}
        width={w}
        height={h}
        rx={12}
        className='fill-muted/30 stroke-border'
        strokeDasharray='6 5'
      />
      <text
        x={x + 14}
        y={y + 20}
        fontSize={12}
        className='fill-muted-foreground font-semibold'
      >
        {label}
      </text>
    </g>
  )
}

type ArrowProps = {
  d: string
  label?: string
  lx?: number
  ly?: number
  anchor?: 'start' | 'middle' | 'end'
  both?: boolean
  dashed?: boolean
  accent?: boolean
  bad?: boolean
  mono?: boolean
}

function Text({
  x,
  y,
  children,
  anchor = 'middle',
  size = 11.5,
  mono,
  muted = true,
  className,
}: {
  x: number
  y: number
  children: ReactNode
  anchor?: 'start' | 'middle' | 'end'
  size?: number
  mono?: boolean
  muted?: boolean
  className?: string
}) {
  return (
    <text
      x={x}
      y={y}
      textAnchor={anchor}
      fontSize={size}
      className={cn(
        muted ? 'fill-muted-foreground' : 'fill-foreground',
        mono && 'font-mono',
        className
      )}
    >
      {children}
    </text>
  )
}

function Svg({
  w,
  h,
  label,
  children,
}: {
  w: number
  h: number
  label: string
  children: (arrow: (p: ArrowProps) => ReactNode) => ReactNode
}) {
  const id = useId().replace(/:/g, '')
  const arrow = ({
    d,
    label,
    lx,
    ly,
    anchor = 'middle',
    both,
    dashed,
    accent,
    bad,
    mono,
  }: ArrowProps) => {
    const kind = bad ? 'b' : accent ? 'p' : 'a'
    return (
      <g key={d}>
        <path
          d={d}
          fill='none'
          strokeWidth={1.5}
          strokeDasharray={dashed ? '5 4' : undefined}
          className={
            bad
              ? 'stroke-red-500/70'
              : accent
                ? 'stroke-primary'
                : 'stroke-muted-foreground/70'
          }
          markerEnd={`url(#${id}-${kind})`}
          markerStart={both ? `url(#${id}-${kind})` : undefined}
        />
        {label && lx !== undefined && ly !== undefined && (
          <Text
            x={lx}
            y={ly}
            anchor={anchor}
            mono={mono}
            muted={!accent}
            size={11}
          >
            {label}
          </Text>
        )}
      </g>
    )
  }
  return (
    <svg
      viewBox={`0 0 ${w} ${h}`}
      role='img'
      aria-label={label}
      className='mx-auto block h-auto w-full font-sans'
      style={{ minWidth: Math.min(w, 560), maxWidth: w }}
    >
      <defs>
        {(
          [
            ['a', 'fill-muted-foreground/70'],
            ['p', 'fill-primary'],
            ['b', 'fill-red-500/70'],
          ] as const
        ).map(([k, c]) => (
          <marker
            key={k}
            id={`${id}-${k}`}
            viewBox='0 0 10 10'
            refX={9}
            refY={5}
            markerWidth={7}
            markerHeight={7}
            orient='auto-start-reverse'
          >
            <path d='M0 0 L10 5 L0 10 z' className={c} />
          </marker>
        ))}
      </defs>
      {children(arrow)}
    </svg>
  )
}

// ------------------------------------------------------------------ labels

const zh = {
  architecture: {
    aria: 'fdsync 结构：Windows 上的服务端与 WSL 里的守护进程双向同步',
    windows: 'Windows',
    wsl: 'WSL',
    folder: '同步文件夹',
    server: 'fdsync-server',
    api: ':7443 同步接口',
    panel: ':7444 管理面板',
    browser: '浏览器',
    manage: '设置 · 冲突 · 批准',
    rw: '读写',
    daemon: 'fdsync 守护进程',
    bound: '绑定的目录',
    cli: 'fdsync 命令行',
    cliLine: 'status · clip · git · gh · repo',
    socket: '本机 socket',
    link: 'HTTPS · 双向同步',
    linkSub: '配对时确认证书指纹',
  },
  clip: {
    aria: '剪贴板：截图从 Windows 到 WSL，图片和文字从 WSL 到 Windows',
    lane1: 'Windows → WSL',
    lane2: 'WSL → Windows',
    shot: '截图 / 复制图片',
    shotSub: 'Windows 剪贴板',
    server: 'fdsync-server',
    serverSub: '内存里保留最近的',
    serverSub2: '面板可选中、加备注',
    get: 'fdsync clip',
    getSub: '选中的，或最新 1 张',
    files: '/tmp/fdsync-clip/',
    filesSub: 'PNG 文件',
    ai: '你 / AI 读取',
    aiSub: '直接读文件路径',
    push: 'fdsync clip push 图片',
    copy: 'fdsync clip copy 文字',
    win: 'Windows 剪贴板',
    winSub: '+ 通知（点开看图）',
  },
  adopt: {
    aria: '接管前后：.git 从项目里移到 fdsync 的存储目录',
    before: '接管前',
    after: '接管后',
    adopt: 'fdsync repo adopt',
    release: 'fdsync repo release',
    store: 'fdsync 的存储目录',
    registry: 'registry.json 记录对应关系',
    noGit: '项目里没有 .git：',
    noGit2: 'Claude Code、编辑器都认不出仓库',
    synced: '.git 不再参与同步',
  },
  howGit: {
    aria: '直接运行 git 找不到仓库；fdsync git 通过登记表找到仓库再运行 git',
    plain: 'git status / Claude Code',
    look: '在项目里找 .git',
    none: 'not a git repository',
    noneSub: '这是预期结果',
    fd: 'fdsync git status',
    reg: '查 registry.json',
    regSub: '找到项目对应的仓库',
    git: '运行真正的 git',
    gitSub1: '带上仓库位置',
    gitSub2: '和 fdsync 的配置、凭据',
    out: '正常输出',
  },
  lifecycle: {
    aria: '项目状态：普通、已接管、已接管但无仓库，以及它们之间的命令',
    plain: '普通项目',
    plainSub: '.git 在项目里',
    managed: '已接管',
    managedSub: '仓库在 fdsync 里',
    empty: '已接管 · 无仓库',
    emptySub: '只剩文件',
    fresh: '还没有仓库的目录',
    freshCmds: 'fdsync git init · fdsync git clone · fdsync repo attach',
    adopt: 'adopt',
    release: 'release',
    drop: 'drop（面板批准）',
    attach: 'attach URL [REF]',
  },
  drop: {
    aria: '删除仓库要在面板上批准',
    wsl: 'WSL：fdsync repo drop',
    server: '服务端',
    panel: '面板（管理员）',
    s1: '① 请求删除，显示一个代码',
    s2: '② 仪表盘和连接页出现请求',
    s3: '③ 核对代码，批准或拒绝',
    s4: '④ 结果返回（最多等 10 分钟）',
    s5: '⑤ 删除仓库，文件不动',
  },
  config: {
    aria: 'fdsync git 读取配置的顺序：普通 git 的配置、仓库配置、fdsync 的配置，后面的优先',
    l1: '普通 git 的配置',
    l1p: '/etc/gitconfig · ~/.config/git/config · ~/.gitconfig',
    l2: '仓库配置',
    l2p: '<仓库>/config',
    l3: 'fdsync 的配置',
    l3p: '~/.config/fdsync/git/config',
    order: '读取顺序',
    wins: '后读的优先',
    w3: 'fdsync git config --global 写这里',
    w1: '直接运行的 git 只读这一层',
    w1b: '看不到 fdsync 的配置',
  },
  cred: {
    aria: '凭据：GitHub 走 fdsync gh，其他主机走 fdsync 配置里的 helper，其他 helper 都被清掉',
    git: 'fdsync git push / fetch',
    gh: 'fdsync gh',
    ghSub: '凭据助手',
    token: 'token 在 fdsync 的目录',
    tokenP: '~/.config/fdsync/gh/hosts.yml',
    other: 'fdsync 配置里的 helper',
    otherSub: '用 fdsync git config --global 设置',
    otherR: 'GitLab 等其他平台',
    otherR2: '例如 credential-cache',
    dropped: '~/.gitconfig、仓库里的 helper',
    droppedSub: '全部清掉，不会被调用',
    github: 'github.com',
    hosts: '其他主机',
    cleared: '不用',
  },
  clone: {
    aria: '从本地接管项目克隆：从它的仓库克隆，新目录同样被接管',
    a: '~/app/sync',
    aSub: '已接管，没有 .git',
    as: 'repos/sync-….git',
    asSub: '它的仓库',
    b: '~/app/sync-b',
    bSub: '新目录，同样没有 .git',
    bs: 'repos/sync-b-….git',
    bsSub: '新仓库',
    reg: 'registry.json',
    cmd: '$ fdsync git clone ~/app/sync ~/app/sync-b',
    copy: '克隆：对象硬链接，几乎不占空间',
    origin: 'origin',
  },
}

type Labels = typeof zh

const en: Labels = {
  architecture: {
    aria: 'fdsync layout: the server on Windows and the daemon in WSL sync both ways',
    windows: 'Windows',
    wsl: 'WSL',
    folder: 'Sync folder',
    server: 'fdsync-server',
    api: ':7443 sync API',
    panel: ':7444 panel',
    browser: 'Browser',
    manage: 'settings · conflicts · approvals',
    rw: 'read/write',
    daemon: 'fdsync daemon',
    bound: 'Bound folder',
    cli: 'fdsync CLI',
    cliLine: 'status · clip · git · gh · repo',
    socket: 'local socket',
    link: 'HTTPS · two-way sync',
    linkSub: 'pinned certificate',
  },
  clip: {
    aria: 'Clipboard: screenshots from Windows to WSL, images and text from WSL to Windows',
    lane1: 'Windows → WSL',
    lane2: 'WSL → Windows',
    shot: 'Screenshot / copy',
    shotSub: 'Windows clipboard',
    server: 'fdsync-server',
    serverSub: 'latest kept in memory',
    serverSub2: 'select, add notes',
    get: 'fdsync clip',
    getSub: 'selected or newest',
    files: '/tmp/fdsync-clip/',
    filesSub: 'PNG files',
    ai: 'You / AI',
    aiSub: 'reads the files',
    push: 'fdsync clip push IMAGE',
    copy: 'fdsync clip copy TEXT',
    win: 'Windows clipboard',
    winSub: '+ notification',
  },
  adopt: {
    aria: 'Before and after adopt: .git moves from the project into fdsync’s store',
    before: 'Before',
    after: 'After',
    adopt: 'fdsync repo adopt',
    release: 'fdsync repo release',
    store: 'fdsync’s store',
    registry: 'registry.json links them',
    noGit: 'No .git in the project:',
    noGit2: 'Claude Code and editors see no repository',
    synced: '.git no longer syncs',
  },
  howGit: {
    aria: 'Plain git finds no repository; fdsync git looks the project up and runs git with it',
    plain: 'git status / Claude Code',
    look: 'look for .git',
    none: 'not a git repository',
    noneSub: 'expected',
    fd: 'fdsync git status',
    reg: 'read registry.json',
    regSub: 'find the repository',
    git: 'run the real git',
    gitSub1: 'with the repository',
    gitSub2: 'and fdsync’s config, credentials',
    out: 'normal output',
  },
  lifecycle: {
    aria: 'Project states: plain, taken over, taken over without repository, and the commands between them',
    plain: 'Plain project',
    plainSub: '.git in the folder',
    managed: 'Taken over',
    managedSub: 'repository in fdsync',
    empty: 'Without repository',
    emptySub: 'only the files',
    fresh: 'Folder without repository',
    freshCmds: 'fdsync git init · fdsync git clone · fdsync repo attach',
    adopt: 'adopt',
    release: 'release',
    drop: 'drop + approval',
    attach: 'attach URL [REF]',
  },
  drop: {
    aria: 'Deleting a repository needs approval in the panel',
    wsl: 'WSL: fdsync repo drop',
    server: 'Server',
    panel: 'Panel (admin)',
    s1: '① request, shows a code',
    s2: '② dashboard and connection page show it',
    s3: '③ compare the code, approve or deny',
    s4: '④ answer (waits up to 10 minutes)',
    s5: '⑤ repository deleted, files untouched',
  },
  config: {
    aria: 'Config read by fdsync git: plain git’s, the repository’s, then fdsync’s, later wins',
    l1: 'Plain git’s config',
    l1p: '/etc/gitconfig · ~/.config/git/config · ~/.gitconfig',
    l2: 'Repository config',
    l2p: '<repository>/config',
    l3: 'fdsync’s config',
    l3p: '~/.config/fdsync/git/config',
    order: 'read order',
    wins: 'later wins',
    w3: 'fdsync git config --global writes here',
    w1: 'plain git reads only this layer',
    w1b: 'and never sees fdsync’s',
  },
  cred: {
    aria: 'Credentials: GitHub through fdsync gh, other hosts through the helpers in fdsync’s config, all others dropped',
    git: 'fdsync git push / fetch',
    gh: 'fdsync gh',
    ghSub: 'credential helper',
    token: 'token in fdsync’s folder',
    tokenP: '~/.config/fdsync/gh/hosts.yml',
    other: 'helpers in fdsync’s config',
    otherSub: 'set with fdsync git config --global',
    otherR: 'GitLab and other hosts',
    otherR2: 'e.g. credential-cache',
    dropped: 'helpers in ~/.gitconfig, repo',
    droppedSub: 'dropped, never called',
    github: 'github.com',
    hosts: 'other hosts',
    cleared: 'unused',
  },
  clone: {
    aria: 'Cloning a taken-over project: from its repository, and the new folder is taken over too',
    a: '~/app/sync',
    aSub: 'taken over, no .git',
    as: 'repos/sync-….git',
    asSub: 'its repository',
    b: '~/app/sync-b',
    bSub: 'new folder, no .git either',
    bs: 'repos/sync-b-….git',
    bsSub: 'new repository',
    reg: 'registry.json',
    cmd: '$ fdsync git clone ~/app/sync ~/app/sync-b',
    copy: 'clone: objects hard-linked, almost no space',
    origin: 'origin',
  },
}

// ------------------------------------------------------------------ figures

function Architecture({ l }: { l: Labels['architecture'] }) {
  return (
    <Svg w={720} h={250} label={l.aria}>
      {(arrow) => (
        <>
          <Frame x={8} y={8} w={300} h={232} label={l.windows} />
          <Frame x={412} y={8} w={300} h={232} label={l.wsl} />
          <Box
            x={22}
            y={48}
            w={116}
            h={72}
            title={l.folder}
            lines={[{ m: 'C:\\…\\projects' }]}
          />
          <Box
            x={176}
            y={48}
            w={118}
            h={72}
            title={l.server}
            lines={[l.api, l.panel]}
            tone='accent'
          />
          <Box
            x={176}
            y={168}
            w={118}
            h={56}
            title={l.browser}
            lines={[l.panel]}
          />
          <Box
            x={426}
            y={48}
            w={124}
            h={72}
            title={l.daemon}
            lines={[{ m: 'fdsync start' }]}
            tone='accent'
          />
          <Box
            x={582}
            y={48}
            w={116}
            h={72}
            title={l.bound}
            lines={[{ m: '~/app/project' }]}
          />
          <Box
            x={426}
            y={168}
            w={272}
            h={56}
            title={l.cli}
            lines={[{ m: l.cliLine }]}
          />
          {arrow({
            d: 'M140 84 L174 84',
            both: true,
            label: l.rw,
            lx: 157,
            ly: 76,
          })}
          {arrow({
            d: 'M235 166 L235 122',
            label: l.manage,
            lx: 170,
            ly: 148,
            anchor: 'end',
          })}
          {arrow({
            d: 'M296 84 L424 84',
            both: true,
            accent: true,
            label: l.link,
            lx: 360,
            ly: 76,
          })}
          <Text x={360} y={100} size={10.5}>
            {l.linkSub}
          </Text>
          {arrow({ d: 'M552 84 L580 84', both: true })}
          {arrow({
            d: 'M488 166 L488 122',
            label: l.socket,
            lx: 496,
            ly: 148,
            anchor: 'start',
          })}
        </>
      )}
    </Svg>
  )
}

function Clip({ l }: { l: Labels['clip'] }) {
  const y1 = 34
  const y2 = 160
  return (
    <Svg w={760} h={240} label={l.aria}>
      {(arrow) => (
        <>
          <Text
            x={10}
            y={22}
            anchor='start'
            size={12}
            className='font-semibold'
          >
            {l.lane1}
          </Text>
          <Box
            x={10}
            y={y1}
            w={124}
            h={64}
            title={l.shot}
            lines={[l.shotSub]}
          />
          <Box
            x={160}
            y={y1}
            w={150}
            h={64}
            title={l.server}
            lines={[l.serverSub, l.serverSub2]}
            tone='accent'
          />
          <Box
            x={336}
            y={y1}
            w={124}
            h={64}
            title={{ m: l.get }}
            lines={[l.getSub]}
          />
          <Box
            x={486}
            y={y1}
            w={140}
            h={64}
            title={{ m: l.files }}
            lines={[l.filesSub]}
          />
          <Box x={652} y={y1} w={100} h={64} title={l.ai} lines={[l.aiSub]} />
          {arrow({ d: `M136 ${y1 + 32} L158 ${y1 + 32}` })}
          {arrow({ d: `M312 ${y1 + 32} L334 ${y1 + 32}` })}
          {arrow({ d: `M462 ${y1 + 32} L484 ${y1 + 32}` })}
          {arrow({ d: `M628 ${y1 + 32} L650 ${y1 + 32}` })}
          <Text
            x={10}
            y={y2 - 12}
            anchor='start'
            size={12}
            className='font-semibold'
          >
            {l.lane2}
          </Text>
          <Box
            x={486}
            y={y2}
            w={266}
            h={64}
            lines={[{ m: l.push }, { m: l.copy }]}
          />
          <Box x={236} y={y2} w={150} h={64} title={l.server} tone='accent' />
          <Box x={10} y={y2} w={150} h={64} title={l.win} lines={[l.winSub]} />
          {arrow({ d: `M484 ${y2 + 32} L388 ${y2 + 32}` })}
          {arrow({ d: `M234 ${y2 + 32} L162 ${y2 + 32}` })}
        </>
      )}
    </Svg>
  )
}

function Tree({
  x,
  y,
  rows,
}: {
  x: number
  y: number
  rows: { t: string; hl?: boolean; dim?: boolean }[]
}) {
  return (
    <g>
      {rows.map((r, i) => (
        <text
          key={i}
          x={x}
          y={y + i * 20}
          fontSize={12.5}
          className={cn(
            'font-mono',
            r.hl
              ? 'fill-amber-600 font-semibold dark:fill-amber-400'
              : r.dim
                ? 'fill-muted-foreground'
                : 'fill-foreground'
          )}
        >
          {r.t}
        </text>
      ))}
    </g>
  )
}

function Adopt({ l }: { l: Labels['adopt'] }) {
  return (
    <Svg w={720} h={250} label={l.aria}>
      {(arrow) => (
        <>
          <Frame x={8} y={8} w={210} h={232} label={l.before} />
          <Tree
            x={30}
            y={62}
            rows={[
              { t: 'project/' },
              { t: '├─ .git/', hl: true },
              { t: '├─ src/' },
              { t: '└─ README.md' },
            ]}
          />
          {arrow({
            d: 'M224 92 L330 92',
            accent: true,
            label: l.adopt,
            lx: 277,
            ly: 84,
            mono: true,
          })}
          {arrow({
            d: 'M330 150 L224 150',
            label: l.release,
            lx: 277,
            ly: 168,
            mono: true,
          })}
          <Frame x={336} y={8} w={376} h={232} label={l.after} />
          <Tree
            x={356}
            y={62}
            rows={[{ t: 'project/' }, { t: '├─ src/' }, { t: '└─ README.md' }]}
          />
          <Box
            x={526}
            y={40}
            w={174}
            h={96}
            title={l.store}
            lines={[
              { m: '~/.local/share/fdsync/' },
              { m: 'git/repos/' },
              { m: 'project-1a2b….git' },
            ]}
            tone='accent'
          />
          <path
            d='M450 78 L524 78'
            className='stroke-muted-foreground/60'
            strokeDasharray='4 4'
            fill='none'
          />
          <Text x={613} y={156} size={11}>
            {l.registry}
          </Text>
          <Text x={356} y={186} anchor='start' size={11.5} muted={false}>
            {l.noGit}
          </Text>
          <Text x={356} y={204} anchor='start' size={11.5}>
            {l.noGit2}
          </Text>
          <Text x={356} y={222} anchor='start' size={11.5}>
            {l.synced}
          </Text>
        </>
      )}
    </Svg>
  )
}

function HowGit({ l }: { l: Labels['howGit'] }) {
  const y1 = 20
  const y2 = 118
  return (
    <Svg w={720} h={200} label={l.aria}>
      {(arrow) => (
        <>
          <Box x={10} y={y1} w={210} h={56} title={{ m: l.plain }} />
          <Box
            x={256}
            y={y1}
            w={150}
            h={56}
            title={l.look}
            lines={[{ m: 'project/.git' }]}
            tone='muted'
          />
          <Box
            x={442}
            y={y1}
            w={200}
            h={56}
            title={{ m: l.none }}
            lines={[l.noneSub]}
            tone='bad'
          />
          {arrow({ d: `M222 ${y1 + 28} L254 ${y1 + 28}` })}
          {arrow({ d: `M408 ${y1 + 28} L440 ${y1 + 28}`, bad: true })}
          <Box x={10} y={y2} w={150} h={62} title={{ m: l.fd }} tone='accent' />
          <Box x={190} y={y2} w={150} h={62} title={l.reg} lines={[l.regSub]} />
          <Box
            x={370}
            y={y2}
            w={200}
            h={62}
            title={l.git}
            lines={[l.gitSub1, l.gitSub2]}
            tone='accent'
          />
          <Box x={600} y={y2} w={110} h={62} title={l.out} />
          {arrow({ d: `M162 ${y2 + 31} L188 ${y2 + 31}`, accent: true })}
          {arrow({ d: `M342 ${y2 + 31} L368 ${y2 + 31}`, accent: true })}
          {arrow({ d: `M572 ${y2 + 31} L598 ${y2 + 31}`, accent: true })}
        </>
      )}
    </Svg>
  )
}

function Lifecycle({ l }: { l: Labels['lifecycle'] }) {
  const y = 128
  const h = 62
  return (
    <Svg w={740} h={230} label={l.aria}>
      {(arrow) => (
        <>
          <Box
            x={200}
            y={14}
            w={320}
            h={56}
            title={l.fresh}
            lines={[{ m: l.freshCmds }]}
            tone='muted'
            dashed
          />
          <Box
            x={14}
            y={y}
            w={150}
            h={h}
            title={l.plain}
            lines={[l.plainSub]}
          />
          <Box
            x={285}
            y={y}
            w={150}
            h={h}
            title={l.managed}
            lines={[l.managedSub]}
            tone='accent'
          />
          <Box
            x={582}
            y={y}
            w={150}
            h={h}
            title={l.empty}
            lines={[l.emptySub]}
            tone='warn'
          />
          {arrow({ d: `M360 72 L360 ${y - 2}`, accent: true })}
          {arrow({
            d: `M166 ${y + 18} L283 ${y + 18}`,
            accent: true,
            label: l.adopt,
            lx: 224,
            ly: y + 10,
            mono: true,
          })}
          {arrow({
            d: `M283 ${y + 44} L166 ${y + 44}`,
            label: l.release,
            lx: 224,
            ly: y + 60,
            mono: true,
          })}
          {arrow({
            d: `M437 ${y + 18} L580 ${y + 18}`,
            label: l.drop,
            lx: 508,
            ly: y + 10,
          })}
          {arrow({
            d: `M580 ${y + 44} L437 ${y + 44}`,
            accent: true,
            label: l.attach,
            lx: 508,
            ly: y + 60,
            mono: true,
          })}
        </>
      )}
    </Svg>
  )
}

function Drop({ l }: { l: Labels['drop'] }) {
  const xs = [140, 380, 620]
  const top = 20
  const bottom = 236
  const steps: { from: number; to: number; y: number; t: string }[] = [
    { from: 0, to: 1, y: 76, t: l.s1 },
    { from: 1, to: 2, y: 112, t: l.s2 },
    { from: 2, to: 1, y: 148, t: l.s3 },
    { from: 1, to: 0, y: 184, t: l.s4 },
  ]
  return (
    <Svg w={740} h={250} label={l.aria}>
      {(arrow) => (
        <>
          {[l.wsl, l.server, l.panel].map((name, i) => (
            <g key={name}>
              <Box
                x={xs[i] - 95}
                y={top}
                w={190}
                h={34}
                title={name}
                tone={i === 1 ? 'accent' : 'plain'}
              />
              <path
                d={`M${xs[i]} ${top + 36} L${xs[i]} ${bottom}`}
                className='stroke-border'
                strokeDasharray='3 4'
                fill='none'
              />
            </g>
          ))}
          {steps.map((s) => {
            const right = s.to > s.from
            const x1 = xs[s.from] + (right ? 4 : -4)
            const x2 = xs[s.to] + (right ? -4 : 4)
            return arrow({
              d: `M${x1} ${s.y} L${x2} ${s.y}`,
              accent: s.from === 2,
              label: s.t,
              lx: (xs[s.from] + xs[s.to]) / 2,
              ly: s.y - 7,
            })
          })}
          <rect
            x={xs[0] - 125}
            y={200}
            width={250}
            height={30}
            rx={6}
            className='fill-amber-500/10 stroke-amber-500/60'
          />
          <Text x={xs[0]} y={219} size={11} muted={false}>
            {l.s5}
          </Text>
        </>
      )}
    </Svg>
  )
}

function Config({ l }: { l: Labels['config'] }) {
  const x = 110
  const w = 400
  const layers: { y: number; t: string; p: string; tone: Tone }[] = [
    { y: 20, t: l.l3, p: l.l3p, tone: 'accent' },
    { y: 84, t: l.l2, p: l.l2p, tone: 'plain' },
    { y: 148, t: l.l1, p: l.l1p, tone: 'muted' },
  ]
  return (
    <Svg w={780} h={214} label={l.aria}>
      {(arrow) => (
        <>
          {layers.map((k, i) => (
            <Box
              key={i}
              x={x}
              y={k.y}
              w={w}
              h={50}
              title={`${3 - i}. ${k.t}`}
              lines={[{ m: k.p }]}
              tone={k.tone}
            />
          ))}
          {arrow({ d: 'M78 196 L78 22', accent: true })}
          <Text x={68} y={110} anchor='end' size={11}>
            {l.order}
          </Text>
          <Text x={68} y={126} anchor='end' size={11} muted={false}>
            {l.wins}
          </Text>
          {arrow({ d: `M556 45 L${x + w + 4} 45`, accent: true })}
          <Text x={562} y={49} anchor='start' size={11.5} muted={false}>
            {l.w3}
          </Text>
          {arrow({ d: `M556 173 L${x + w + 4} 173` })}
          <Text x={562} y={168} anchor='start' size={11.5}>
            {l.w1}
          </Text>
          <Text x={562} y={184} anchor='start' size={11.5}>
            {l.w1b}
          </Text>
        </>
      )}
    </Svg>
  )
}

function Credentials({ l }: { l: Labels['cred'] }) {
  return (
    <Svg w={760} h={250} label={l.aria}>
      {(arrow) => (
        <>
          <Box
            x={10}
            y={98}
            w={196}
            h={54}
            title={{ m: l.git }}
            tone='accent'
          />
          <Box
            x={296}
            y={20}
            w={190}
            h={54}
            title={{ m: l.gh }}
            lines={[l.ghSub]}
            tone='accent'
          />
          <Box
            x={530}
            y={20}
            w={220}
            h={54}
            title={l.token}
            lines={[{ m: l.tokenP }]}
          />
          <Box
            x={296}
            y={104}
            w={190}
            h={54}
            title={l.other}
            lines={[l.otherR2]}
          />
          <Box
            x={530}
            y={104}
            w={220}
            h={54}
            title={l.otherR}
            lines={[{ m: 'fdsync git config --global' }]}
            tone='muted'
          />
          <Box
            x={296}
            y={188}
            w={236}
            h={50}
            title={l.dropped}
            lines={[l.droppedSub]}
            tone='bad'
            dashed
          />
          {arrow({
            d: 'M208 112 Q 251 47 294 47',
            accent: true,
            label: l.github,
            lx: 232,
            ly: 66,
            mono: true,
            anchor: 'end',
          })}
          {arrow({ d: 'M208 131 L294 131', label: l.hosts, lx: 251, ly: 124 })}
          {arrow({
            d: 'M208 142 Q 251 213 294 213',
            bad: true,
            dashed: true,
            label: l.cleared,
            lx: 236,
            ly: 196,
            anchor: 'end',
          })}
          {arrow({ d: 'M488 47 L528 47', both: true })}
          {arrow({ d: 'M528 131 L488 131' })}
        </>
      )}
    </Svg>
  )
}

function CloneLocal({ l }: { l: Labels['clone'] }) {
  const top = 40
  const bottom = 184
  return (
    <Svg w={720} h={252} label={l.aria}>
      {(arrow) => (
        <>
          <Text x={14} y={20} anchor='start' size={12} mono muted={false}>
            {l.cmd}
          </Text>
          <Box
            x={14}
            y={top}
            w={200}
            h={56}
            title={{ m: l.a }}
            lines={[l.aSub]}
          />
          <Box
            x={420}
            y={top}
            w={200}
            h={56}
            title={{ m: l.as }}
            lines={[l.asSub]}
            tone='accent'
          />
          <Box
            x={14}
            y={bottom}
            w={200}
            h={56}
            title={{ m: l.b }}
            lines={[l.bSub]}
          />
          <Box
            x={420}
            y={bottom}
            w={200}
            h={56}
            title={{ m: l.bs }}
            lines={[l.bsSub]}
            tone='accent'
          />
          {[top + 28, bottom + 28].map((y) => (
            <g key={y}>
              <path
                d={`M216 ${y} L418 ${y}`}
                className='stroke-muted-foreground/60'
                strokeDasharray='4 4'
                fill='none'
              />
              <Text x={317} y={y - 7} size={11} mono>
                {l.reg}
              </Text>
            </g>
          ))}
          {arrow({
            d: `M490 ${top + 58} L490 ${bottom - 2}`,
            accent: true,
            label: l.copy,
            lx: 482,
            ly: 145,
            anchor: 'end',
          })}
          {arrow({
            d: `M560 ${bottom - 2} L560 ${top + 58}`,
            dashed: true,
            label: l.origin,
            lx: 568,
            ly: 145,
            anchor: 'start',
            mono: true,
          })}
        </>
      )}
    </Svg>
  )
}

export function Figure({ id }: { id: FigId }) {
  const { i18n } = useTranslation()
  const L = i18n.language === 'zh-CN' ? zh : en
  switch (id) {
    case 'architecture':
      return <Architecture l={L.architecture} />
    case 'clip':
      return <Clip l={L.clip} />
    case 'adopt':
      return <Adopt l={L.adopt} />
    case 'how-git-runs':
      return <HowGit l={L.howGit} />
    case 'lifecycle':
      return <Lifecycle l={L.lifecycle} />
    case 'drop':
      return <Drop l={L.drop} />
    case 'config':
      return <Config l={L.config} />
    case 'credentials':
      return <Credentials l={L.cred} />
    case 'clone-local':
      return <CloneLocal l={L.clone} />
  }
}
