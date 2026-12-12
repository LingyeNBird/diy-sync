import { useMemo, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { tx } from '@/i18n'
import { Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useData } from '@/api/data'
import { clock, dayKey, dayLabel, timestamp } from '@/lib/format'
import { usePageState } from '@/lib/page-state'
import type { ActivityEvent } from '@/lib/types'
import { cn } from '@/lib/utils'
import { useSize } from '@/hooks/use-size'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Hint } from '@/components/hint'
import { PageShell } from '@/components/page-shell'
import { Pager } from '@/components/pager'
import { ActivityIcon, EventText } from './activity-icon'

// Fixed heights (h-8 / h-13 below), so a page can be cut to fit the list box.
const HEADER = 32
const ROW = 52

/** Split events into pages that fit `height`, repeating the day heading at the top of each page. */
function paginate(rows: ActivityEvent[], height: number) {
  const pages: ActivityEvent[][] = []
  let cur: ActivityEvent[] = []
  let used = 0
  for (const e of rows) {
    const prev = cur[cur.length - 1]
    let need = ROW + (prev && dayKey(prev.time) === dayKey(e.time) ? 0 : HEADER)
    if (cur.length && used + need > height) {
      pages.push(cur)
      cur = []
      used = 0
      need = ROW + HEADER
    }
    cur.push(e)
    used += need
  }
  if (cur.length) pages.push(cur)
  return pages
}

export function Activity() {
  const { t } = useTranslation()
  const { activity, folders, connections } = useData()
  const [view, setView] = usePageState<'all' | 'audit' | 'problems'>(
    'activity/view',
    'all'
  )
  const [q, setQ] = usePageState('activity/q', '')

  const rows = useMemo(() => {
    const ql = q.toLowerCase()
    return activity.filter(
      (e: ActivityEvent) =>
        (view === 'all' || (view === 'audit' ? e.admin : e.level !== 'info')) &&
        (!ql ||
          `${tx(`activity.events.${e.code}`, e.params)} ${e.path ?? ''}`
            .toLowerCase()
            .includes(ql))
    )
  }, [activity, view, q])
  const [box, setBox] = useState<HTMLDivElement | null>(null)
  const { height } = useSize(box)
  const pages = useMemo(
    () => (height ? paginate(rows, height) : [rows]),
    [rows, height]
  )
  const [pageAt, setPage] = usePageState('activity/page', 0)
  const page = Math.min(pageAt, Math.max(0, pages.length - 1))
  const shown = useMemo(() => pages[page] ?? [], [pages, page])
  const from = pages.slice(0, page).reduce((n, p) => n + p.length, 0)
  // Newest first, under one heading per day.
  const days = useMemo(() => {
    const m = new Map<string, ActivityEvent[]>()
    for (const e of shown)
      m.set(dayKey(e.time), [...(m.get(dayKey(e.time)) ?? []), e])
    return [...m.entries()]
  }, [shown])

  return (
    <PageShell
      fixed
      title={t('activity.title')}
      description={t('activity.description')}
      breadcrumb={`${t('nav.overview')} / ${t('nav.activity')}`}
    >
      <div className='flex flex-wrap items-center gap-3'>
        <Tabs
          value={view}
          onValueChange={(v) => {
            setView(v as typeof view)
            setPage(0)
          }}
        >
          <TabsList>
            <TabsTrigger value='all'>{t('activity.all')}</TabsTrigger>
            <TabsTrigger value='problems'>{t('activity.problems')}</TabsTrigger>
            <TabsTrigger value='audit'>{t('activity.audit')}</TabsTrigger>
          </TabsList>
        </Tabs>
        <div className='relative w-full sm:w-72'>
          <Search className='absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground' />
          <Input
            value={q}
            onChange={(e) => {
              setQ(e.target.value)
              setPage(0)
            }}
            placeholder={t('activity.search')}
            className='h-9 ps-8'
          />
        </div>
        <div className='ms-auto'>
          <Pager
            page={page}
            pages={pages.length}
            from={from + 1}
            to={from + shown.length}
            total={rows.length}
            onPage={setPage}
          />
        </div>
      </div>
      <div
        ref={setBox}
        className='min-h-0 flex-1 overflow-hidden rounded-lg border bg-card'
      >
        {days.map(([day, events]) => (
          <section key={day}>
            <h2 className='flex h-8 items-center border-b bg-muted/60 px-4 text-xs font-medium text-muted-foreground'>
              {dayLabel(events[0].time)}
            </h2>
            <ul>
              {events.map((e) => {
                const folder = folders.find((f) => f.id === e.folderId)
                const conn = connections.find((c) => c.id === e.connectionId)
                return (
                  <li
                    key={e.id}
                    className='flex h-13 items-center gap-3 border-b border-border/60 px-4'
                  >
                    <Hint text={timestamp(e.time)} delay={500}>
                      <time
                        dateTime={e.time}
                        className='w-16 shrink-0 font-mono text-xs text-muted-foreground'
                      >
                        {clock(e.time)}
                      </time>
                    </Hint>
                    <ActivityIcon event={e} />
                    <div className='min-w-0 flex-1'>
                      <div
                        className={cn(
                          'flex min-w-0 items-center gap-2 text-sm',
                          e.level === 'error' &&
                            'text-rose-600 dark:text-rose-400'
                        )}
                      >
                        <span className='truncate'>
                          <EventText event={e} />
                        </span>
                        {e.admin && (
                          <Badge
                            variant='outline'
                            className='h-5 shrink-0 px-1.5 text-xs font-normal'
                          >
                            {t('activity.admin')}
                          </Badge>
                        )}
                      </div>
                      {(e.path || folder || conn) && (
                        <div className='flex min-w-0 items-center gap-x-2 text-xs whitespace-nowrap text-muted-foreground'>
                          {e.path && (
                            <span className='truncate font-mono'>{e.path}</span>
                          )}
                          {e.path && (folder || conn) && (
                            <span aria-hidden>·</span>
                          )}
                          {folder && (
                            <Link
                              to='/folders/$folderId'
                              params={{ folderId: folder.id }}
                              className='hover:text-foreground hover:underline'
                            >
                              {folder.name}
                            </Link>
                          )}
                          {folder && conn && <span aria-hidden>↔</span>}
                          {conn && (
                            <Link
                              to='/connections/$connectionId'
                              params={{ connectionId: conn.id }}
                              className='hover:text-foreground hover:underline'
                            >
                              {conn.name}
                            </Link>
                          )}
                        </div>
                      )}
                    </div>
                  </li>
                )
              })}
            </ul>
          </section>
        ))}
        {rows.length === 0 && (
          <div className='py-10 text-center text-sm text-muted-foreground'>
            {t('activity.noMatch')}
          </div>
        )}
      </div>
    </PageShell>
  )
}
