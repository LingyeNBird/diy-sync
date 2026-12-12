import { useMemo } from 'react'
import { ChevronRight, File, Folder, FolderSync } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { ago } from '@/lib/format'
import { usePageState } from '@/lib/page-state'
import { buildPathTree, type PathDir } from '@/lib/path-tree'
import type { Conflict } from '@/lib/types'
import { cn } from '@/lib/utils'
import { Checkbox } from '@/components/ui/checkbox'
import { Hint } from '@/components/hint'

// The conflicts queue as a tree: binding (folder ↔ client), then the
// directories inside it, then the files.

type Dir = PathDir<Conflict>
const idsOf = (d: Dir) => d.items.map((c) => c.id)

const indent = (depth: number) => ({ paddingInlineStart: 12 + depth * 16 })

export function ConflictQueue({
  conflicts,
  folderName,
  connName,
  activeId,
  onOpen,
  checked,
  setChecked,
}: {
  conflicts: Conflict[]
  folderName: (id: string) => string
  connName: (id: string) => string
  activeId?: string
  onOpen: (id: string) => void
  checked: Set<string>
  setChecked: (fn: (s: Set<string>) => Set<string>) => void
}) {
  const { t } = useTranslation()
  const [collapsed, setCollapsed] = usePageState<Set<string>>(
    'conflicts/collapsed',
    () => new Set()
  )

  const groups = useMemo(() => {
    const m = new Map<string, Conflict[]>()
    for (const c of conflicts) {
      const k = `${c.folderId}|${c.connectionId}`
      m.set(k, [...(m.get(k) ?? []), c])
    }
    return [...m.entries()].map(([k, items]) => buildPathTree(k, items))
  }, [conflicts])

  const toggle = (key: string) =>
    setCollapsed((s) => {
      const n = new Set(s)
      if (n.has(key)) n.delete(key)
      else n.add(key)
      return n
    })

  const checkAll = (ids: string[], on: boolean) =>
    setChecked((s) => {
      const n = new Set(s)
      for (const id of ids) {
        if (on) n.add(id)
        else n.delete(id)
      }
      return n
    })

  const stateOf = (ids: string[]) => {
    const n = ids.filter((id) => checked.has(id)).length
    return n === 0 ? false : n === ids.length ? true : 'indeterminate'
  }

  // A row that opens or closes a branch, with a checkbox for everything under it.
  const branchRow = (
    d: Dir,
    depth: number,
    label: React.ReactNode,
    top: boolean
  ) => {
    const open = !collapsed.has(d.key)
    return (
      <div
        role='button'
        tabIndex={0}
        aria-expanded={open}
        onClick={() => toggle(d.key)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault()
            toggle(d.key)
          }
        }}
        style={indent(depth)}
        className={cn(
          'flex h-8 cursor-pointer items-center gap-1.5 pe-3 text-sm select-none hover:bg-muted/50',
          top && 'sticky top-0 z-10 h-9 border-b bg-card font-medium'
        )}
      >
        <Checkbox
          checked={stateOf(idsOf(d))}
          onClick={(e) => e.stopPropagation()}
          onCheckedChange={(v) => checkAll(idsOf(d), v === true)}
          aria-label={t('conflicts.selectAll')}
          className='me-1'
        />
        <ChevronRight
          className={cn(
            'size-3.5 shrink-0 text-muted-foreground transition-transform',
            open && 'rotate-90'
          )}
        />
        {label}
        <span className='ms-auto ps-2 text-xs text-muted-foreground tabular-nums'>
          {d.items.length}
        </span>
      </div>
    )
  }

  const renderDir = (d: Dir, depth: number): React.ReactNode => (
    <>
      {d.dirs.map((x) => (
        <div key={x.key}>
          {branchRow(
            x,
            depth,
            <>
              <Folder className='size-4 shrink-0 fill-sky-500/15 text-sky-500' />
              <Hint text={x.name} delay={500}>
                <span className='truncate font-mono text-[13px]'>{x.name}</span>
              </Hint>
            </>,
            false
          )}
          {!collapsed.has(x.key) && renderDir(x, depth + 1)}
        </div>
      ))}
      {d.files.map((c) => (
        <div
          key={c.id}
          onClick={() => onOpen(c.id)}
          style={indent(depth)}
          className={cn(
            'flex h-8 cursor-pointer items-center gap-1.5 pe-3 text-sm hover:bg-muted/50',
            activeId === c.id && 'bg-accent hover:bg-accent'
          )}
        >
          <Checkbox
            checked={checked.has(c.id)}
            onClick={(e) => e.stopPropagation()}
            onCheckedChange={(v) => checkAll([c.id], v === true)}
            aria-label={c.path}
            className='me-1'
          />
          {/* lines the file up under its directory's name, past the chevron */}
          <span className='w-3.5 shrink-0' />
          <File className='size-4 shrink-0 text-muted-foreground' />
          <Hint text={c.path} delay={500}>
            <span
              className={cn(
                'min-w-0 truncate',
                activeId === c.id && 'font-medium'
              )}
            >
              {c.path.split('/').pop()}
            </span>
          </Hint>
          <Hint text={ago(c.detectedAt)} delay={500}>
            <span className='ms-auto shrink-0 ps-2 text-[11px] whitespace-nowrap text-muted-foreground'>
              {t(`conflicts.kinds.${c.kind}.label`)}
            </span>
          </Hint>
        </div>
      ))}
    </>
  )

  return (
    <div className='min-h-0 flex-1 overflow-y-auto py-1'>
      {groups.map((g) => {
        const [folderId, connId] = g.key.split('|')
        return (
          <div key={g.key} className='pb-1'>
            {branchRow(
              g,
              0,
              <>
                <FolderSync className='size-4 shrink-0 text-muted-foreground' />
                <span className='min-w-0 truncate'>
                  {folderName(folderId)}{' '}
                  <span className='text-muted-foreground'>
                    ↔ {connName(connId)}
                  </span>
                </span>
              </>,
              true
            )}
            {!collapsed.has(g.key) && renderDir(g, 1)}
          </div>
        )
      })}
    </div>
  )
}
