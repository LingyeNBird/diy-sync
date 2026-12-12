import { ListFilter, Search, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatCount } from '@/lib/format'
import type { ItemStatus } from '@/lib/types'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Hint } from '@/components/hint'
import { statusMeta } from '@/components/status'

// What needs attention first.
const filterable: ItemStatus[] = [
  'conflict',
  'syncing',
  'synced',
  'excluded',
  'private-win',
  'private-wsl',
  'private-both',
]

const headerButton = (active: boolean) =>
  cn(
    'size-6 text-xs text-muted-foreground',
    active && 'bg-accent text-foreground'
  )

// Path filter, opened from the name column header.
export function NameFilter({
  query,
  onChange,
}: {
  query: string
  onChange: (q: string) => void
}) {
  const { t } = useTranslation()
  const active = query.trim() !== ''
  return (
    <>
      <Popover>
        <PopoverTrigger asChild>
          <Button
            variant='ghost'
            size='icon'
            className={headerButton(active)}
            aria-label={t('connection.filter')}
          >
            <Search className='size-3.5' />
          </Button>
        </PopoverTrigger>
        <PopoverContent align='start' className='w-72 p-2'>
          <Input
            value={query}
            onChange={(e) => onChange(e.target.value)}
            placeholder={t('connection.filter')}
            className='h-8'
            autoFocus
          />
        </PopoverContent>
      </Popover>
      {active && (
        <span className='inline-flex min-w-0 items-center gap-0.5 rounded bg-accent ps-1.5 font-normal text-foreground'>
          <span className='truncate'>{query}</span>
          <button
            type='button'
            className='rounded p-0.5 hover:bg-muted'
            aria-label={t('common.clear')}
            onClick={() => onChange('')}
          >
            <X className='size-3' />
          </button>
        </span>
      )}
    </>
  )
}

// Status filter, opened from the status column header. Several can be picked.
export function StatusFilter({
  statuses,
  onChange,
  count,
}: {
  statuses: Set<ItemStatus>
  onChange: (s: Set<ItemStatus>) => void
  count: (s: ItemStatus) => number
}) {
  const { t } = useTranslation()
  const toggle = (s: ItemStatus) => {
    const next = new Set(statuses)
    if (next.has(s)) next.delete(s)
    else next.add(s)
    onChange(next)
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant='ghost'
          size='icon'
          className={cn(
            headerButton(statuses.size > 0),
            statuses.size > 0 && 'w-auto gap-1 px-1.5'
          )}
          aria-label={t('tree.filterStatus')}
        >
          <ListFilter className='size-3.5' />
          {statuses.size > 0 && (
            <span className='tabular-nums'>{statuses.size}</span>
          )}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align='start' className='w-52'>
        {filterable.map((s) => {
          const n = count(s)
          return (
            <Hint key={s} text={t(`status.${s}.hint`)} side='right' delay={500}>
              <DropdownMenuCheckboxItem
                checked={statuses.has(s)}
                onCheckedChange={() => toggle(s)}
                onSelect={(e) => e.preventDefault()}
              >
                <span
                  className={cn('size-2 rounded-full', statusMeta[s].dot)}
                />
                {t(`status.${s}.label`)}
                <span
                  className={cn(
                    'ms-auto text-xs tabular-nums',
                    s === 'conflict' && n > 0
                      ? 'text-amber-600 dark:text-amber-400'
                      : 'text-muted-foreground'
                  )}
                >
                  {formatCount(n)}
                </span>
              </DropdownMenuCheckboxItem>
            </Hint>
          )
        })}
        {statuses.size > 0 && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => onChange(new Set())}>
              {t('common.clear')}
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
