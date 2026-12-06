import { useEffect, useMemo, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import {
  AlertTriangle,
  ArrowDown,
  ArrowRight,
  ArrowUp,
  CheckCircle2,
  FolderSync,
  FolderX,
  GitBranch,
  GitCompareArrows,
  PauseCircle,
  RefreshCw,
  ShieldCheck,
  Unplug,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { remember } from '@/lib/page-state'
import { ago, clock, formatBytes, formatCount, formatRate } from '@/lib/format'
import { rates as rateHistory, type RatePoint, useData } from '@/api/data'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { PageShell } from '@/components/page-shell'
import { OnlineDot, SyncState } from '@/components/status'
import { ActivityIcon, EventText } from '@/features/activity/activity-icon'

export function Dashboard() {
  const { t } = useTranslation()
  const { folders, connections, conflicts, pairing, gitDrops, activity, bindings, pause } = useData()
  const rates = useLiveRates()
  const last = rates[rates.length - 1]
  const online = connections.filter((c) => c.online).length
  const idle = rates.every((p) => p.up === 0 && p.down === 0)

  // Everything that needs the admin, most urgent first.
  const attention: AttentionItem[] = [
    ...(conflicts.length
      ? [
          {
            key: 'conflicts',
            tone: 'amber' as const,
            icon: GitCompareArrows,
            title: t('dashboard.conflictsWaiting', { count: conflicts.length }),
            text: t('dashboard.conflictsWaitingText'),
            link: <Link to='/conflicts'>{t('common.resolve')}</Link>,
          },
        ]
      : []),
    ...gitDrops.map((d) => ({
      key: `drop-${d.id}`,
      tone: 'amber' as const,
      icon: GitBranch,
      title: t('dashboard.gitDrop', { name: connections.find((c) => c.id === d.connectionId)?.name ?? d.connectionId }),
      text: t('dashboard.gitDropDetail', { path: d.path, count: d.commits, code: d.code }),
      link: (
        <Link to='/connections/$connectionId' params={{ connectionId: d.connectionId }}>
          {t('common.review')}
        </Link>
      ),
    })),
    ...pairing.map((p) => ({
      key: `pair-${p.code}`,
      tone: 'sky' as const,
      icon: ShieldCheck,
      title: t('dashboard.wantsToConnect', { host: p.hostname }),
      text: t('dashboard.pairDetail', { distro: p.distro, address: p.address, code: p.code }),
      link: <Link to='/pair'>{t('common.review')}</Link>,
    })),
    ...connections
      .filter((c) => !c.online)
      .map((c) => ({
        key: `off-${c.id}`,
        tone: 'muted' as const,
        icon: Unplug,
        title: t('dashboard.offline', { name: c.name }),
        text: t('dashboard.offlineText', { ago: ago(c.lastSeen) }),
        link: (
          <Link to='/connections/$connectionId' params={{ connectionId: c.id }}>
            {t('common.open')}
          </Link>
        ),
      })),
    ...folders
      .filter((f) => !bindings.some((b) => b.folderId === f.id))
      .map((f) => ({
        key: `unbound-${f.id}`,
        tone: 'muted' as const,
        icon: FolderX,
        title: t('dashboard.unbound', { name: f.name }),
        text: t('dashboard.unboundText'),
        link: (
          <Link
            to='/folders/$folderId'
            params={{ folderId: f.id }}
            onClick={() => remember(`folder/${f.id}/tab`, 'bindings')}
          >
            {t('folder.bindAction')}
          </Link>
        ),
      })),
  ]
  const syncing = folders.filter((f) => f.state === 'syncing').length
  const health: { tone: 'emerald' | 'amber' | 'sky' | 'muted'; icon: React.ElementType; title: string; text: string } =
    attention.length
      ? {
          tone: attention[0].tone === 'amber' ? 'amber' : attention[0].tone === 'sky' ? 'sky' : 'muted',
          icon: AlertTriangle,
          title: t('dashboard.needsAttention', { count: attention.length }),
          text: t('dashboard.needsAttentionText'),
        }
      : pause.paused
        ? { tone: 'muted', icon: PauseCircle, title: t('dashboard.paused'), text: t('dashboard.pausedText') }
        : syncing
          ? {
              tone: 'sky',
              icon: RefreshCw,
              title: t('dashboard.syncing'),
              text: t('dashboard.syncingText', { count: syncing }),
            }
          : { tone: 'emerald', icon: CheckCircle2, title: t('dashboard.healthy'), text: t('dashboard.healthyText') }

  return (
    <PageShell
      title={t('dashboard.title')}
      description={t('dashboard.description')}
      breadcrumb={t('nav.overview')}
    >
      <Card className='gap-0 py-0'>
        <div className='flex items-center gap-4 p-5'>
          <div className={cn('flex size-10 shrink-0 items-center justify-center rounded-full', toneBg[health.tone])}>
            <health.icon className='size-5' />
          </div>
          <div className='min-w-0'>
            <div className='font-semibold'>{health.title}</div>
            <div className='text-sm text-muted-foreground'>{health.text}</div>
          </div>
        </div>
        {attention.length > 0 && (
          <div className='divide-y border-t'>
            {attention.map((a) => (
              <div key={a.key} className='flex items-center gap-3 px-5 py-3'>
                <a.icon className={cn('size-4 shrink-0', toneText[a.tone])} />
                <div className='min-w-0 flex-1'>
                  <div className='text-sm font-medium'>{a.title}</div>
                  <div className='truncate text-xs text-muted-foreground'>{a.text}</div>
                </div>
                <Button size='sm' variant='outline' asChild>
                  {a.link}
                </Button>
              </div>
            ))}
          </div>
        )}
        <div className='grid divide-y border-t sm:grid-cols-3 sm:divide-x sm:divide-y-0'>
          <Metric
            label={t('dashboard.statFolders')}
            value={folders.length}
            sub={t('dashboard.filesSize', {
              files: formatCount(folders.reduce((n, f) => n + f.fileCount, 0)),
              size: formatBytes(folders.reduce((n, f) => n + f.totalBytes, 0)),
            })}
          />
          <Metric
            label={t('dashboard.statConnections')}
            value={
              <>
                {online}
                <span className='text-sm font-normal text-muted-foreground'>
                  {t('dashboard.ofOnline', { total: connections.length })}
                </span>
              </>
            }
            sub={t('common.bindings', { count: bindings.length })}
          />
          <Metric
            label={t('dashboard.statConflicts')}
            value={
              <span className={conflicts.length ? 'text-amber-600 dark:text-amber-400' : undefined}>
                {conflicts.length}
              </span>
            }
            sub={
              conflicts.length
                ? t('dashboard.oldest', { ago: ago(conflicts.map((c) => c.detectedAt).sort()[0]) })
                : t('dashboard.allClear')
            }
          />
        </div>
      </Card>

      <div className='grid gap-4 lg:grid-cols-7'>
        <Card className='lg:col-span-4'>
          <CardHeader className='flex flex-row items-start justify-between'>
            <div className='space-y-1.5'>
              <CardTitle>{t('dashboard.transferRate')}</CardTitle>
              <CardDescription>{t('dashboard.last5')}</CardDescription>
            </div>
            <div className={cn('text-end', idle && 'hidden')}>
              <div className='text-lg font-semibold tabular-nums'>{formatRate(last.up + last.down)}</div>
              <div className='flex gap-3 text-xs text-muted-foreground tabular-nums'>
                <span className='inline-flex items-center gap-0.5'>
                  <ArrowUp className='size-3' /> {t('dashboard.toWsl', { rate: formatRate(last.up) })}
                </span>
                <span className='inline-flex items-center gap-0.5'>
                  <ArrowDown className='size-3' /> {t('dashboard.toWindows', { rate: formatRate(last.down) })}
                </span>
              </div>
            </div>
          </CardHeader>
          {idle ? (
            <CardContent>
              <Empty>{t('dashboard.noTransfers')}</Empty>
            </CardContent>
          ) : (
            <CardContent className='h-64 ps-0'>
              <RateChart data={rates} />
            </CardContent>
          )}
        </Card>

        <Card className='lg:col-span-3'>
          <CardHeader className='flex flex-row items-center justify-between'>
            <div className='space-y-1.5'>
              <CardTitle>{t('nav.connections')}</CardTitle>
              <CardDescription>{t('dashboard.connectionsDesc')}</CardDescription>
            </div>
            <Button variant='ghost' size='sm' asChild>
              <Link to='/connections'>
                {t('common.all')} <ArrowRight />
              </Link>
            </Button>
          </CardHeader>
          <CardContent className='space-y-1'>
            {connections.map((c) => {
              const bs = bindings.filter((b) => b.connectionId === c.id)
              return (
                <Link
                  key={c.id}
                  to='/connections/$connectionId'
                  params={{ connectionId: c.id }}
                  className='-mx-2 flex items-center gap-3 rounded-md px-2 py-2 hover:bg-muted/60'
                >
                  <OnlineDot online={c.online} />
                  <div className='min-w-0 flex-1'>
                    <div className='truncate text-sm font-medium'>{c.name}</div>
                    <div className='truncate text-xs text-muted-foreground'>
                      {c.address} · {c.networkMode} · {t('common.bindings', { count: bs.length })}
                    </div>
                  </div>
                  <div className='text-end text-xs text-muted-foreground tabular-nums'>
                    {c.online ? (
                      <>
                        <div>↑ {formatRate(c.upBps)}</div>
                        <div>↓ {formatRate(c.downBps)}</div>
                      </>
                    ) : (
                      <span>{t('dashboard.seen', { ago: ago(c.lastSeen) })}</span>
                    )}
                  </div>
                </Link>
              )
            })}
          </CardContent>
        </Card>
      </div>

      <div className='grid gap-4 lg:grid-cols-7'>
        <Card className='lg:col-span-4'>
          <CardHeader className='flex flex-row items-center justify-between'>
            <div className='space-y-1.5'>
              <CardTitle>{t('nav.folders')}</CardTitle>
              <CardDescription>{t('dashboard.foldersDesc')}</CardDescription>
            </div>
            <Button variant='ghost' size='sm' asChild>
              <Link to='/folders'>
                {t('common.manage')} <ArrowRight />
              </Link>
            </Button>
          </CardHeader>
          <CardContent className='divide-y'>
            {folders.map((f) => {
              const fc = conflicts.filter((c) => c.folderId === f.id).length
              const bs = bindings.filter((b) => b.folderId === f.id)
              return (
                <Link
                  key={f.id}
                  to='/folders/$folderId'
                  params={{ folderId: f.id }}
                  className='-mx-2 flex items-center gap-4 rounded-md px-2 py-3 hover:bg-muted/60'
                >
                  <FolderSync className='size-5 text-sky-500' />
                  <div className='min-w-0 flex-1'>
                    <div className='flex items-center gap-2 text-sm font-medium'>
                      {f.name}
                      {fc > 0 && (
                        <Badge variant='outline' className='border-amber-500/40 text-amber-600 dark:text-amber-400'>
                          {t('common.conflicts', { count: fc })}
                        </Badge>
                      )}
                    </div>
                    <div className='truncate font-mono text-xs text-muted-foreground'>{f.winPath}</div>
                  </div>
                  <div className='hidden text-end text-xs text-muted-foreground sm:block'>
                    <div>{t('common.bindings', { count: bs.length })}</div>
                    <div>{t('common.files', { count: f.fileCount })}</div>
                  </div>
                  <SyncState state={!bs.length ? 'unbound' : fc ? 'conflict' : f.state} className='w-36 justify-end' />
                </Link>
              )
            })}
          </CardContent>
        </Card>

        <Card className='lg:col-span-3'>
          <CardHeader className='flex flex-row items-center justify-between'>
            <div className='space-y-1.5'>
              <CardTitle>{t('dashboard.recent')}</CardTitle>
              <CardDescription>{t('common.live')}</CardDescription>
            </div>
            <Button variant='ghost' size='sm' asChild>
              <Link to='/activity'>
                {t('common.log')} <ArrowRight />
              </Link>
            </Button>
          </CardHeader>
          <CardContent className='space-y-3'>
            {activity.length === 0 && <Empty>{t('dashboard.noActivity')}</Empty>}
            {activity.slice(0, 7).map((e) => (
              <div key={e.id} className='flex gap-3 text-sm'>
                <ActivityIcon event={e} />
                <div className='min-w-0 flex-1'>
                  <div className='truncate'>
                    <EventText event={e} />
                  </div>
                  {e.path && <div className='truncate font-mono text-xs text-muted-foreground'>{e.path}</div>}
                </div>
                <span className='shrink-0 text-xs text-muted-foreground'>{ago(e.time)}</span>
              </div>
            ))}
          </CardContent>
        </Card>
      </div>
    </PageShell>
  )
}

type Tone = 'emerald' | 'amber' | 'sky' | 'muted'
type AttentionItem = {
  key: string
  tone: Exclude<Tone, 'emerald'>
  icon: React.ElementType
  title: string
  text: string
  link: React.ReactElement
}

const toneBg: Record<Tone, string> = {
  emerald: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  amber: 'bg-amber-500/10 text-amber-600 dark:text-amber-400',
  sky: 'bg-sky-500/10 text-sky-600 dark:text-sky-400',
  muted: 'bg-muted text-muted-foreground',
}
const toneText: Record<Tone, string> = {
  emerald: 'text-emerald-500',
  amber: 'text-amber-500',
  sky: 'text-sky-500',
  muted: 'text-muted-foreground',
}

function Metric({ label, value, sub }: { label: string; value: React.ReactNode; sub: React.ReactNode }) {
  return (
    <div className='px-5 py-4'>
      <div className='text-xs text-muted-foreground'>{label}</div>
      <div className='mt-1 text-xl font-semibold tabular-nums'>{value}</div>
      <div className='mt-0.5 text-xs text-muted-foreground'>{sub}</div>
    </div>
  )
}

function Empty({ children }: { children: React.ReactNode }) {
  return (
    <div className='flex h-32 items-center justify-center rounded-lg border border-dashed text-sm text-muted-foreground'>
      {children}
    </div>
  )
}

// Throughput sampled with every overview poll (see api/data.ts).
function useLiveRates() {
  const [data, setData] = useState<RatePoint[]>(() => rateHistory())
  useEffect(() => {
    const t = setInterval(() => setData(rateHistory()), 2000)
    return () => clearInterval(t)
  }, [])
  return data.length ? data : [{ t: new Date().toISOString(), up: 0, down: 0 }]
}

function RateChart({ data }: { data: RatePoint[] }) {
  const { t } = useTranslation()
  const rows = useMemo(
    () => data.map((p) => ({ t: clock(p.t), up: p.up / 1024 ** 2, down: p.down / 1024 ** 2 })),
    [data]
  )
  return (
    <ResponsiveContainer width='100%' height='100%' initialDimension={{ width: 640, height: 256 }}>
      <AreaChart data={rows} margin={{ left: 0, right: 12, top: 4 }}>
        <defs>
          <linearGradient id='gUp' x1='0' y1='0' x2='0' y2='1'>
            <stop offset='0%' stopColor='#0ea5e9' stopOpacity={0.35} />
            <stop offset='100%' stopColor='#0ea5e9' stopOpacity={0} />
          </linearGradient>
          <linearGradient id='gDown' x1='0' y1='0' x2='0' y2='1'>
            <stop offset='0%' stopColor='#8b5cf6' stopOpacity={0.3} />
            <stop offset='100%' stopColor='#8b5cf6' stopOpacity={0} />
          </linearGradient>
        </defs>
        <CartesianGrid vertical={false} strokeDasharray='3 3' className='stroke-border' />
        <XAxis dataKey='t' tickLine={false} axisLine={false} fontSize={11} minTickGap={48} stroke='currentColor' className='text-muted-foreground' />
        <YAxis tickLine={false} axisLine={false} fontSize={11} width={56} unit=' MB/s' stroke='currentColor' className='text-muted-foreground' />
        <Tooltip
          contentStyle={{
            background: 'var(--popover)',
            border: '1px solid var(--border)',
            borderRadius: 8,
            fontSize: 12,
          }}
          formatter={(v, name) => [`${Number(v).toFixed(1)} MB/s`, name === 'up' ? t('dashboard.chartUp') : t('dashboard.chartDown')]}
        />
        <Area type='monotone' dataKey='up' stroke='#0ea5e9' strokeWidth={2} fill='url(#gUp)' isAnimationActive={false} />
        <Area type='monotone' dataKey='down' stroke='#8b5cf6' strokeWidth={2} fill='url(#gDown)' isAnimationActive={false} />
      </AreaChart>
    </ResponsiveContainer>
  )
}
