import { useDeferredValue, useMemo, useState } from 'react'
import { Link, useNavigate } from '@tanstack/react-router'
import {
  ArrowUpCircle,
  Ban,
  ChevronRight,
  ChevronsUpDown,
  Columns2,
  FolderPlus,
  GitBranch,
  GitCompareArrows,
  Link2Off,
  ListMinus,
  ListPlus,
  MoreHorizontal,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  Undo2,
  Unplug,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { usePageState } from '@/lib/page-state'
import { ago, formatBytes, isNewerVersion } from '@/lib/format'
import { annotate, type AnnotatedNode } from '@/lib/status'
import type { Binding, Connection, GitDrop, ItemStatus, SyncFolder } from '@/lib/types'
import { api } from '@/api/client'
import { useGitInfo, useTree, useData } from '@/api/data'
import { copyText } from '@/features/browser/rows'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { FileTree } from '@/components/file-tree'
import { PageShell } from '@/components/page-shell'
import { OnlineDot } from '@/components/status'
import { can, ItemDetails, useItemActions, type ItemActions } from './item-actions'
import { NewBindingDialog } from './new-binding-dialog'
import { NameFilter, StatusFilter } from './tree-filters'

export function ConnectionDetail({ connectionId }: { connectionId: string }) {
  const { t } = useTranslation()
  const { server, connections, folders, bindings, gitDrops, revoke: revokeConn, unbind } = useData()
  const navigate = useNavigate()
  const conn = connections.find((c) => c.id === connectionId)
  const bs = bindings.filter((b) => b.connectionId === connectionId)
  const [active, setActive] = usePageState<string | undefined>(`conn/${connectionId}/tab`, () => bs[0]?.id)
  const [revoke, setRevoke] = useState(false)
  const [unbinding, setUnbinding] = useState<'confirm' | 'busy'>()

  if (!conn) return <div className='p-10'>{t('common.unknownConnection')}</div>
  const binding = bs.find((b) => b.id === active)
  const bindingFolder = binding && folders.find((f) => f.id === binding.folderId)

  return (
    <PageShell
      fixed
      fluid
      breadcrumb={
        <span className='flex items-center gap-1'>
          <Link to='/connections' className='hover:text-foreground'>
            {t('nav.connections')}
          </Link>
          <ChevronRight className='size-3.5' />
          <span className='text-foreground'>{conn.name}</span>
        </span>
      }
      title={
        <span className='flex items-center gap-2.5'>
          {conn.name} <OnlineDot online={conn.online} />
        </span>
      }
      description={
        <>
          {conn.hostname && conn.hostname !== conn.name && (
            <>
              <span className='font-mono'>{conn.hostname}</span> ·{' '}
            </>
          )}
          {conn.distro} · <span className='font-mono'>{conn.address}</span> ·{' '}
          {t('connection.networking', { mode: conn.networkMode })} · {t('connection.client', { version: conn.version })} ·{' '}
          {conn.online ? t('connection.online') : t('connection.lastSeen', { ago: ago(conn.lastSeen) })}
        </>
      }
      actions={
        <>
          {isNewerVersion(server?.version, conn.version) && server?.version && (
            <Button
              variant='outline'
              size='sm'
              className='border-sky-500/40 text-sky-600 hover:bg-sky-500/10 dark:text-sky-400'
              onClick={() => void copyText('fdsync upgrade').then(() => toast.success(t('connections.upgradeCopied')))}
              title={t('connections.upgradeCopy')}
            >
              <ArrowUpCircle /> {t('connections.updateAvailable', { version: server.version })}
            </Button>
          )}
          <RenameDialog conn={conn} />
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant='outline' size='sm' className='size-8 p-0' aria-label={t('connection.more')}>
                <MoreHorizontal />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align='end'>
              <DropdownMenuItem variant='destructive' onClick={() => setRevoke(true)}>
                <Unplug /> {t('common.revoke')}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </>
      }
    >
      {conn.warnings?.includes('watch-limit') && (
        <div className='rounded-md border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-800 dark:text-amber-300'>
          <div className='font-medium'>{t('connection.watchLimit')}</div>
          <div className='mt-1'>{t('connection.watchLimitFix')}</div>
          <code className='mt-2 block rounded bg-background/60 px-2 py-1 font-mono text-xs'>
            echo fs.inotify.max_user_watches=1048576 | sudo tee /etc/sysctl.d/90-fdsync.conf && sudo sysctl --system
          </code>
        </div>
      )}
      {(conn.git?.repos.length || conn.git?.gh.installed || gitDrops.some((d) => d.connectionId === conn.id)) && (
        <GitBlock conn={conn} bindings={bs} />
      )}
      {binding ? (
        <BindingView
          key={binding.id}
          binding={binding}
          folder={folders.find((f) => f.id === binding.folderId)!}
          conn={conn}
          selector={
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant='outline' size='sm' className='max-w-full font-medium'>
                  <span className='truncate'>{bindingFolder?.name ?? binding.folderId}</span>
                  <ChevronsUpDown className='text-muted-foreground' />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align='start' className='min-w-72 max-w-[min(40rem,90vw)]'>
                <DropdownMenuRadioGroup value={binding.id} onValueChange={setActive}>
                  {bs.map((b) => {
                    const f = folders.find((x) => x.id === b.folderId)
                    return (
                      <DropdownMenuRadioItem key={b.id} value={b.id}>
                        <div className='flex min-w-0 flex-col'>
                          <span className='font-medium'>{f?.name ?? b.folderId}</span>
                          <span className='truncate font-mono text-xs text-muted-foreground'>{b.localPath}</span>
                        </div>
                      </DropdownMenuRadioItem>
                    )
                  })}
                </DropdownMenuRadioGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          }
          actions={
            <>
              <Button variant='outline' size='sm' asChild>
                <Link to='/browse' search={{ connection: conn.id, binding: binding.id }}>
                  <Columns2 /> {t('connection.openBrowser')}
                </Link>
              </Button>
              <NewBindingDialog
                connection={conn}
                trigger={
                  <Button variant='ghost' size='sm'>
                    <Plus /> {t('connection.newBinding')}
                  </Button>
                }
              />
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant='ghost' size='sm' className='size-8 p-0' aria-label={t('connection.bindingMore')}>
                    <MoreHorizontal />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align='start'>
                  <DropdownMenuItem variant='destructive' disabled={!conn.online} onClick={() => setUnbinding('confirm')}>
                    <Link2Off /> {t('connection.unbind')}
                  </DropdownMenuItem>
                  {!conn.online && (
                    <DropdownMenuLabel className='max-w-64 text-xs font-normal text-muted-foreground'>
                      {t('connection.unbindOffline')}
                    </DropdownMenuLabel>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            </>
          }
        />
      ) : (
        <div className='flex flex-1 flex-col items-center justify-center gap-3 rounded-lg border border-dashed text-muted-foreground'>
          <FolderPlus className='size-8' />
          <p>{t('connection.noBinding')}</p>
          <NewBindingDialog connection={conn} trigger={<Button>{t('connection.createBinding')}</Button>} />
        </div>
      )}

      {binding && (
        <ConfirmDialog
          open={!!unbinding}
          onOpenChange={(o) => !o && unbinding !== 'busy' && setUnbinding(undefined)}
          destructive
          isLoading={unbinding === 'busy'}
          title={t('connection.unbindTitle', { folder: bindingFolder?.name ?? binding.folderId, name: conn.name })}
          desc={t('connection.unbindDesc', { path: binding.localPath })}
          confirmText={t('connection.unbindConfirm')}
          handleConfirm={() => {
            setUnbinding('busy')
            unbind(conn.id, binding.folderId).then(
              () => {
                setUnbinding(undefined)
                setActive(bs.find((b) => b.id !== binding.id)?.id)
                toast.success(t('connection.unbound', { path: binding.localPath }))
              },
              () => setUnbinding(undefined)
            )
          }}
        />
      )}

      <ConfirmDialog
        open={revoke}
        onOpenChange={setRevoke}
        destructive
        title={t('connection.revokeTitle', { name: conn.name })}
        desc={t('connection.revokeDesc')}
        confirmText={t('connection.revokeConfirm')}
        handleConfirm={() => {
          setRevoke(false)
          revokeConn(conn.id).then(() => {
            toast.success(t('connection.revoked', { name: conn.name }))
            void navigate({ to: '/connections' })
          }, () => {})
        }}
      />
    </PageShell>
  )
}

// Annotated trees, kept while their tree data is (React Query keeps an
// unchanged tree as the same object): coming back to a page doesn't redo
// the work. One entry per tree, for the rules and conflicts it was made with.
const annotated = new WeakMap<object, { key: string; value: ReturnType<typeof annotate> }>()
const emptyTree = annotate([], [], [], new Set())

export function useBindingTree(binding: Binding, folder: SyncFolder, conn: Connection) {
  const { conflicts } = useData()
  const { data: tree } = useTree(binding.folderId, binding.connectionId)
  // Keyed by the paths themselves, so an equal list never re-annotates the tree.
  const pathsKey = conflicts
    .filter((c) => c.connectionId === conn.id && c.folderId === folder.id)
    .map((c) => c.path)
    .join('\n')
  const key = JSON.stringify([folder.rules, folder.autoExcluded, pathsKey])
  const cached = tree ? annotated.get(tree) : undefined
  // A tree not prepared yet is prepared after the page has been drawn (with
  // a loading state), not while the old page is still on screen.
  const shown = useDeferredValue(tree, cached?.key === key ? tree : undefined)
  const value = useMemo(() => {
    if (!shown) return emptyTree
    const hit = annotated.get(shown)
    if (hit?.key === key) return hit.value
    const v = annotate(shown, folder.rules, folder.autoExcluded, new Set(pathsKey ? pathsKey.split('\n') : []))
    annotated.set(shown, { key, value: v })
    return v
    // key covers folder.rules, folder.autoExcluded and pathsKey.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shown, key])
  return { ...value, loading: !shown || shown !== tree }
}

/** Finds the current version of a node after the tree was rebuilt. */
export function findNode(nodes: AnnotatedNode[], path: string): AnnotatedNode | undefined {
  for (const n of nodes) {
    if (n.path === path) return n
    if (n.children && path.startsWith(n.path + '/')) return findNode(n.children, path)
  }
  return undefined
}

function BindingView({
  binding,
  folder,
  conn,
  selector,
  actions: bindingActions,
}: {
  binding: Binding
  folder: SyncFolder
  conn: Connection
  selector: React.ReactNode
  actions: React.ReactNode
}) {
  const { t } = useTranslation()
  const [query, setQuery] = usePageState(`conn/${binding.id}/query`, '')
  const [statuses, setStatuses] = usePageState<Set<ItemStatus>>(`conn/${binding.id}/statuses`, () => new Set())
  const [selected, setSelected] = usePageState<string | undefined>(`conn/${binding.id}/selected`, undefined)
  const { nodes, totals } = useBindingTree(binding, folder, conn)
  const { actions, dialog } = useItemActions(folder, conn)
  const current = selected ? findNode(nodes, selected) : undefined

  // Files per status, for the counts on the status filter.
  const counts = useMemo(() => {
    const c = new Map<ItemStatus, number>()
    const walk = (n: AnnotatedNode) => {
      if (n.children) return n.children.forEach(walk)
      c.set(n.status, (c.get(n.status) ?? 0) + 1)
    }
    nodes.forEach(walk)
    return { of: (s: ItemStatus) => c.get(s) ?? 0 }
  }, [nodes])

  const ruleCount = folder.rules.filter((r) => r.trim() && !r.trim().startsWith('#')).length

  return (
    <div className='flex min-h-0 flex-1 flex-col gap-4'>
      <div className='space-y-1.5'>
        <div className='flex flex-wrap items-center gap-x-3 gap-y-2'>
          {selector}
          <BindingHealth conn={conn} folder={folder} conflicts={totals.conflicts} syncing={totals.syncing} />
          <div className='ms-auto flex items-center gap-2'>{bindingActions}</div>
        </div>
        <div className='flex min-w-0 items-center gap-x-2 text-xs whitespace-nowrap text-muted-foreground'>
          <span>{t('connection.mWindows')}</span>
          <span className='min-w-0 truncate font-mono' title={folder.winPath}>
            {folder.winPath}
          </span>
          <span>({t('common.files', { count: totals.win })})</span>
          <span aria-hidden>↔</span>
          <span>{t('connection.mWsl')}</span>
          <span className='min-w-0 truncate font-mono' title={binding.localPath}>
            {binding.localPath}
          </span>
          <span>({t('common.files', { count: totals.wsl })})</span>
          <span aria-hidden>·</span>
          <Link
            to='/folders/$folderId'
            params={{ folderId: folder.id }}
            className='underline underline-offset-2 hover:text-foreground'
          >
            {t('common.rules', { count: ruleCount })}
          </Link>
        </div>
      </div>

      <div className='flex min-h-0 flex-1 gap-4'>
        <FileTree
          nodes={nodes}
          query={query}
          statuses={statuses}
          selected={current?.path}
          onSelect={(n) => setSelected(n.path)}
          renderActions={(n) => <RowMenu node={n} actions={actions} />}
          nameFilter={<NameFilter query={query} onChange={setQuery} />}
          statusFilter={<StatusFilter statuses={statuses} onChange={setStatuses} count={counts.of} />}
        />
        {current && (
          <aside className='relative hidden w-80 shrink-0 overflow-y-auto rounded-lg border bg-card xl:block'>
            <Button
              variant='ghost'
              size='icon'
              className='absolute end-2 top-2 size-7'
              aria-label={t('common.close')}
              onClick={() => setSelected(undefined)}
            >
              <X />
            </Button>
            <div className='[&>div>div:first-child]:pe-8'>
              <ItemDetails node={current} conn={conn} folder={folder} actions={actions} />
            </div>
          </aside>
        )}
      </div>
      {dialog}
    </div>
  )
}

// One line on how the binding is doing, most urgent state first.
function BindingHealth({
  conn,
  folder,
  conflicts,
  syncing,
}: {
  conn: Connection
  folder: SyncFolder
  conflicts: number
  syncing: number
}) {
  const { t } = useTranslation()
  let dot = 'bg-emerald-500'
  let text: React.ReactNode = t('syncState.idle')
  if (!conn.online) {
    dot = 'bg-zinc-400'
    text = t('syncState.offline')
  } else if (conflicts) {
    dot = 'bg-amber-500'
    text = (
      <>
        <span className='text-amber-700 dark:text-amber-400'>{t('dashboard.conflictsWaiting', { count: conflicts })}</span>
        <Link to='/conflicts' className='underline underline-offset-2 hover:text-foreground'>
          {t('common.resolve')}
        </Link>
      </>
    )
  } else if (folder.paused) {
    dot = 'bg-zinc-400'
    text = t('syncState.paused')
  } else if (syncing) {
    dot = 'bg-sky-500'
    text = t('connection.pendingCount', { count: syncing })
  }
  return (
    <span className='inline-flex items-center gap-2 text-sm text-muted-foreground'>
      <span className={cn('size-2 shrink-0 rounded-full', dot)} />
      {text}
    </span>
  )
}

function RowMenu({ node, actions }: { node: AnnotatedNode; actions: ItemActions }) {
  const { t } = useTranslation()
  const list = [node]
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button variant='ghost' size='icon' className='size-7 opacity-0 group-hover:opacity-100 data-[state=open]:opacity-100'>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end' className='w-56'>
        <DropdownMenuLabel className='truncate font-mono text-xs font-normal text-muted-foreground'>
          {node.path}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        {node.status === 'conflict' && node.kind !== 'dir' && (
          <DropdownMenuItem asChild>
            <Link to='/conflicts' search={{ path: node.path }}>
              <GitCompareArrows /> {t('actions.resolveConflict')}
            </Link>
          </DropdownMenuItem>
        )}
        {can.addToScope(node) && (
          <DropdownMenuItem onClick={() => actions.addToScope(list)}>
            <ListPlus /> {t('actions.addToScope')}
          </DropdownMenuItem>
        )}
        {can.cancelSync(node) && (
          <DropdownMenuItem onClick={() => actions.cancelSync(list)}>
            <ListMinus /> {t('actions.cancelSync')}
          </DropdownMenuItem>
        )}
        {can.exclude(node) && (
          <DropdownMenuItem onClick={() => actions.exclude(list)}>
            <Ban /> {t('actions.exclude')}
          </DropdownMenuItem>
        )}
        {can.cancelExclusion(node) && (
          <DropdownMenuItem onClick={() => actions.cancelExclusion(list)}>
            <Undo2 /> {t('actions.cancelExclusion')}
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem variant='destructive' onClick={() => actions.requestDelete(list)}>
          <Trash2 /> {t('actions.deleteOnSide')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

// RenameDialog gives a connection an alias instead of its hostname.
function RenameDialog({ conn }: { conn: Connection }) {
  const { t } = useTranslation()
  const { refresh } = useData()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState(conn.name)
  const save = () => {
    const n = name.trim()
    if (!n) return
    api('PUT', `/api/connections/${encodeURIComponent(conn.id)}/name`, { name: n }).then(
      () => {
        setOpen(false)
        refresh()
        toast.success(t('connection.renamed', { name: n }))
      },
      (e: Error) => toast.error(t('errors.actionFailed'), { description: e.message })
    )
  }
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        if (o) setName(conn.name)
      }}
    >
      <DialogTrigger asChild>
        <Button variant='outline' size='sm'>
          <Pencil /> {t('common.rename')}
        </Button>
      </DialogTrigger>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{t('connection.renameTitle')}</DialogTitle>
          <DialogDescription>{t('connection.renameDesc', { host: conn.hostname || conn.id })}</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => {
            e.preventDefault()
            save()
          }}
        >
          <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={64} autoFocus />
          <DialogFooter className='mt-4'>
            <Button type='button' variant='outline' onClick={() => setOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button type='submit' disabled={!name.trim() || name.trim() === conn.name}>
              {t('common.save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function GitBlock({ conn, bindings }: { conn: Connection; bindings: Binding[] }) {
  const { t } = useTranslation()
  const { folders, gitDrops } = useData()
  const [open, setOpen] = useState<string>()
  const git = conn.git ?? { repos: [], gh: { installed: false } }
  const drops = gitDrops.filter((d) => d.connectionId === conn.id)
  // The binding (by folder name) a taken-over project lies in, if any.
  const folderOf = (p: string) => {
    let best: Binding | undefined
    for (const b of bindings) {
      const root = b.localPath.replace(/\/+$/, '')
      if ((p === root || p.startsWith(root + '/')) && (!best || root.length > best.localPath.length)) best = b
    }
    return best && folders.find((f) => f.id === best.folderId)?.name
  }
  const { gh } = git
  const label = gh.version ? `gh ${gh.version}` : 'gh'
  const accounts = (gh.accounts ?? []).map((a) => (a.host === 'github.com' ? a.user : `${a.user}@${a.host}`)).join(', ')
  return (
    <div className='rounded-md border px-4 py-3 text-sm'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <span className='font-medium'>{t('connection.git')}</span>
        <span className='text-muted-foreground'>
          {!gh.installed
            ? t('connection.ghMissing')
            : accounts
              ? t('connection.ghSignedIn', { gh: label, accounts })
              : t('connection.ghSignedOut', { gh: label })}
        </span>
      </div>
      {drops.map((d) => (
        <DropRequest key={d.id} drop={d} />
      ))}
      {git.repos.length > 0 && (
        <>
          <div className='mt-1 text-muted-foreground'>{t('connection.gitRepos', { count: git.repos.length })}</div>
          <ul className='mt-2 space-y-1'>
            {git.repos.map((r) => {
              const folder = folderOf(r.path)
              const isOpen = open === r.path
              return (
                <li key={r.path}>
                  <button
                    type='button'
                    className='flex w-full flex-wrap items-baseline gap-x-2 rounded text-start hover:bg-muted/50'
                    onClick={() => setOpen(isOpen ? undefined : r.path)}
                    aria-expanded={isOpen}
                  >
                    <ChevronRight className={cn('size-3.5 self-center transition-transform', isOpen && 'rotate-90')} />
                    <span className='font-mono text-xs'>{r.path}</span>
                    {folder && (
                      <Badge variant='outline' className='text-muted-foreground'>
                        {folder}
                      </Badge>
                    )}
                    {r.noRepo && (
                      <Badge variant='outline' className='text-amber-600 dark:text-amber-400'>
                        {t('connection.gitNoRepo')}
                      </Badge>
                    )}
                    <span className='text-xs text-muted-foreground'>{t('connection.gitSince', { ago: ago(r.since) })}</span>
                  </button>
                  {isOpen && <RepoDetails connectionId={conn.id} path={r.path} online={conn.online} />}
                </li>
              )
            })}
          </ul>
        </>
      )}
    </div>
  )
}

function DropRequest({ drop }: { drop: GitDrop }) {
  const { t } = useTranslation()
  const { approveDrop, denyDrop } = useData()
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const act = (p: Promise<unknown>) => {
    setBusy(true)
    void p.finally(() => setBusy(false))
  }
  return (
    <div className='mt-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-amber-900 dark:text-amber-200'>
      <div className='font-medium'>{t('connection.dropTitle', { path: drop.path })}</div>
      <div className='mt-0.5 text-xs'>
        {t('connection.dropDetail', {
          count: drop.commits,
          branch: drop.branch || '—',
          size: formatBytes(drop.bytes),
          code: drop.code,
          ago: ago(drop.expiresAt),
        })}
      </div>
      <div className='mt-2 flex gap-2'>
        <Button size='sm' variant='destructive' disabled={busy} onClick={() => setConfirm(true)}>
          <Trash2 /> {t('connection.dropApprove')}
        </Button>
        <Button size='sm' variant='outline' disabled={busy} onClick={() => act(denyDrop(drop.id))}>
          {t('connection.dropDeny')}
        </Button>
      </div>
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        destructive
        title={t('connection.dropConfirmTitle', { code: drop.code })}
        desc={t('connection.dropConfirmDesc', { path: drop.path, count: drop.commits })}
        confirmText={t('connection.dropApprove')}
        handleConfirm={() => {
          setConfirm(false)
          act(approveDrop(drop.id))
        }}
      />
    </div>
  )
}

function RepoDetails({ connectionId, path, online }: { connectionId: string; path: string; online: boolean }) {
  const { t } = useTranslation()
  const q = useGitInfo(connectionId, path)
  if (!online && !q.data) return <div className='ms-5 mt-1 text-xs text-muted-foreground'>{t('connection.gitOffline')}</div>
  if (q.isPending) return <div className='ms-5 mt-1 text-xs text-muted-foreground'>{t('connection.gitLoading')}</div>
  if (q.isError)
    return <div className='ms-5 mt-1 text-xs text-rose-600 dark:text-rose-400'>{String(q.error.message)}</div>
  const g = q.data
  if (g.noRepo) return <div className='ms-5 mt-1 text-xs text-muted-foreground'>{t('connection.gitNoRepoHint')}</div>
  const head = g.branch ?? (g.head ? t('connection.gitDetached', { hash: g.head.slice(0, 12) }) : t('connection.gitEmpty'))
  return (
    <div className='ms-5 mt-1 mb-2 space-y-2'>
      <div className='flex flex-wrap items-center gap-x-3 gap-y-1 text-xs'>
        <span className='flex items-center gap-1 font-medium'>
          <GitBranch className='size-3.5' /> {head}
        </span>
        {g.upstream && (
          <span className='text-muted-foreground'>
            {t('connection.gitUpstream', { upstream: g.upstream, ahead: g.ahead, behind: g.behind })}
          </span>
        )}
        <span className='text-muted-foreground'>{t('connection.gitChanged', { count: g.changed })}</span>
        <Button size='sm' variant='ghost' className='h-6 px-2' onClick={() => void q.refetch()} disabled={q.isFetching}>
          <RefreshCw className={cn('size-3.5', q.isFetching && 'animate-spin')} /> {t('connection.gitRefresh')}
        </Button>
      </div>
      {g.remotes.length > 0 && (
        <div className='text-xs text-muted-foreground'>
          {g.remotes.map((r) => (
            <div key={r.name}>
              <span className='font-medium text-foreground'>{r.name}</span> <span className='font-mono'>{r.url}</span>
            </div>
          ))}
        </div>
      )}
      {g.commits.length > 0 && (
        <div className='max-h-80 overflow-auto rounded border'>
          <table className='w-full text-xs'>
            <tbody>
              {g.commits.map((c) => (
                <tr key={c.hash} className='border-b last:border-0'>
                  <td className='px-2 py-1 font-mono text-muted-foreground' title={c.hash}>
                    {c.hash.slice(0, 7)}
                  </td>
                  <td className='px-2 py-1'>
                    {c.refs && (
                      <span className='me-1.5 rounded bg-sky-500/10 px-1 text-sky-700 dark:text-sky-300'>{c.refs}</span>
                    )}
                    {c.subject}
                  </td>
                  <td className='px-2 py-1 whitespace-nowrap text-muted-foreground'>{c.author}</td>
                  <td className='px-2 py-1 whitespace-nowrap text-muted-foreground' title={c.date}>
                    {ago(c.date)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
