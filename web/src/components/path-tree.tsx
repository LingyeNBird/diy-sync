import { useMemo, useState } from 'react'
import { ChevronRight, File, Folder } from 'lucide-react'
import { buildPathTree, baseName, type PathDir } from '@/lib/path-tree'
import { cn } from '@/lib/utils'
import { Hint } from '@/components/hint'

/**
 * A list of paths shown as a collapsible directory tree, each directory with
 * the number of items under it. `trailing` adds something at the end of a
 * file row (a tag, a size); with `onSelect` the file rows are clickable and
 * `isActive` marks the open one.
 */
export function PathTree<T extends { path: string }>({
  items,
  trailing,
  onSelect,
  isActive,
  className,
}: {
  items: T[]
  trailing?: (item: T) => React.ReactNode
  onSelect?: (item: T) => void
  isActive?: (item: T) => boolean
  className?: string
}) {
  const tree = useMemo(() => buildPathTree('', items), [items])
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set())
  const toggle = (key: string) =>
    setCollapsed((s) => {
      const n = new Set(s)
      if (n.has(key)) n.delete(key)
      else n.add(key)
      return n
    })
  const pad = (depth: number) => ({ paddingInlineStart: 12 + depth * 16 })

  const render = (d: PathDir<T>, depth: number): React.ReactNode => (
    <>
      {d.dirs.map((x) => {
        const open = !collapsed.has(x.key)
        return (
          <div key={x.key}>
            <button
              type='button'
              aria-expanded={open}
              onClick={() => toggle(x.key)}
              style={pad(depth)}
              className='flex h-7 w-full items-center gap-1.5 pe-4 text-start text-xs hover:bg-muted/50'
            >
              <ChevronRight
                className={cn(
                  'size-3.5 shrink-0 text-muted-foreground transition-transform',
                  open && 'rotate-90'
                )}
              />
              <Folder className='size-3.5 shrink-0 fill-sky-500/15 text-sky-500' />
              <Hint text={x.name} delay={500}>
                <span className='min-w-0 truncate font-mono'>{x.name}</span>
              </Hint>
              <span className='ms-auto ps-2 text-muted-foreground tabular-nums'>
                {x.items.length}
              </span>
            </button>
            {open && render(x, depth + 1)}
          </div>
        )
      })}
      {d.files.map((it) => {
        const active = isActive?.(it)
        const body = (
          <>
            <span className='w-3.5 shrink-0' />
            <File className='size-3.5 shrink-0 text-muted-foreground' />
            <Hint text={it.path} delay={500}>
              <span
                className={cn(
                  'min-w-0 truncate font-mono',
                  active && 'font-medium'
                )}
              >
                {baseName(it.path)}
              </span>
            </Hint>
            {trailing && (
              <span className='ms-auto shrink-0 ps-2'>{trailing(it)}</span>
            )}
          </>
        )
        const row =
          'flex h-7 w-full items-center gap-1.5 pe-4 text-start text-xs'
        return onSelect ? (
          <button
            key={it.path}
            type='button'
            style={pad(depth)}
            aria-current={active || undefined}
            onClick={() => onSelect(it)}
            className={cn(
              row,
              'hover:bg-muted/50',
              active && 'bg-accent hover:bg-accent'
            )}
          >
            {body}
          </button>
        ) : (
          <div key={it.path} style={pad(depth)} className={row}>
            {body}
          </div>
        )
      })}
    </>
  )

  return <div className={cn('py-1', className)}>{render(tree, 0)}</div>
}
