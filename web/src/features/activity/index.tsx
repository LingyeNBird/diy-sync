import { useMemo } from 'react'
import { Link } from '@tanstack/react-router'
import { Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { tx } from '@/i18n'
import { cn } from '@/lib/utils'
import { usePageState } from '@/lib/page-state'
import { clock, dayKey, dayLabel, timestamp } from '@/lib/format'
import type { ActivityEvent } from '@/lib/types'
import { useData } from '@/api/data'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { PageShell } from '@/components/page-shell'
import { ActivityIcon, EventText } from './activity-icon'

export function Activity() {
  const { t } = useTranslation()
  const { activity, folders, connections } = useData()
  const [view, setView] = usePageState<'all' | 'audit' | 'problems'>('activity/view', 'all')
  const [q, setQ] = usePageState('activity/q', '')

  const rows = useMemo(() => {
    const ql = q.toLowerCase()
    return activity.filter(
      (e: ActivityEvent) =>
        (view === 'all' || (view === 'audit' ? e.admin : e.level !== 'info')) &&
        (!ql || `${tx(`activity.events.${e.code}`, e.params)} ${e.path ?? ''}`.toLowerCase().includes(ql))
    )
  }, [activity, view, q])
  // Newest first, under one heading per day.
  const days = useMemo(() => {
    const m = new Map<string, ActivityEvent[]>()
    for (const e of rows) m.set(dayKey(e.time), [...(m.get(dayKey(e.time)) ?? []), e])
    return [...m.entries()]
  }, [rows])

  return (
    <PageShell
      title={t('activity.title')}
      description={t('activity.description')}
      breadcrumb={`${t('nav.overview')} / ${t('nav.activity')}`}
    >
      <div className='flex flex-wrap items-center gap-3'>
        <Tabs value={view} onValueChange={(v) => setView(v as typeof view)}>
          <TabsList>
            <TabsTrigger value='all'>{t('activity.all')}</TabsTrigger>
            <TabsTrigger value='problems'>{t('activity.problems')}</TabsTrigger>
            <TabsTrigger value='audit'>{t('activity.audit')}</TabsTrigger>
          </TabsList>
        </Tabs>
        <div className='relative w-full sm:w-72'>
          <Search className='absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground' />
          <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('activity.search')} className='h-9 ps-8' />
        </div>
      </div>
      <div className='overflow-hidden rounded-lg border bg-card'>
        {days.map(([day, events]) => (
          <section key={day}>
            <h2 className='sticky top-0 z-10 border-b bg-muted/60 px-4 py-2 text-xs font-medium text-muted-foreground backdrop-blur'>
              {dayLabel(events[0].time)}
            </h2>
            <ul className='divide-y'>
              {events.map((e) => {
                const folder = folders.find((f) => f.id === e.folderId)
                const conn = connections.find((c) => c.id === e.connectionId)
                return (
                  <li key={e.id} className='flex gap-3 px-4 py-2.5'>
                    <time
                      dateTime={e.time}
                      title={timestamp(e.time)}
                      className='w-16 shrink-0 pt-0.5 font-mono text-xs text-muted-foreground'
                    >
                      {clock(e.time)}
                    </time>
                    <ActivityIcon event={e} />
                    <div className='min-w-0 flex-1'>
                      <div className={cn('text-sm', e.level === 'error' && 'text-rose-600 dark:text-rose-400')}>
                        <EventText event={e} />
                        {e.admin && (
                          <Badge variant='outline' className='ms-2 h-5 px-1.5 text-xs font-normal'>
                            {t('activity.admin')}
                          </Badge>
                        )}
                      </div>
                      {(e.path || folder || conn) && (
                        <div className='flex min-w-0 flex-wrap items-center gap-x-2 text-xs text-muted-foreground'>
                          {e.path && <span className='truncate font-mono'>{e.path}</span>}
                          {e.path && (folder || conn) && <span aria-hidden>·</span>}
                          {folder && (
                            <Link to='/folders/$folderId' params={{ folderId: folder.id }} className='hover:text-foreground hover:underline'>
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
        {rows.length === 0 && <div className='py-10 text-center text-sm text-muted-foreground'>{t('activity.noMatch')}</div>}
      </div>
    </PageShell>
  )
}
