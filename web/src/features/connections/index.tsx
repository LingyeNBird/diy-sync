import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import {
  AlertTriangle,
  ArrowRight,
  ArrowUpCircle,
  Columns2,
  Copy,
  FolderSync,
  Plus,
  ShieldCheck,
  Terminal,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { ago, formatRate, isNewerVersion } from '@/lib/format'
import { remember } from '@/lib/page-state'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { useData } from '@/api/data'
import { copyText } from '@/features/browser/rows'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { PageShell } from '@/components/page-shell'
import { OnlineDot, SyncState } from '@/components/status'
import { NewBindingDialog } from './new-binding-dialog'

export function Connections() {
  const { t } = useTranslation()
  const { server, connections, folders, pairing, conflicts, bindings } = useData()
  return (
    <PageShell
      title={t('connections.title')}
      description={t('connections.description')}
      breadcrumb={`${t('nav.sync')} / ${t('nav.connections')}`}
      actions={<PairDialog />}
    >
      {pairing.map((p) => (
        <div key={p.code} className='flex items-center gap-4 rounded-lg border border-sky-500/30 bg-sky-500/5 p-4'>
          <ShieldCheck className='size-5 text-sky-500' />
          <div className='min-w-0 flex-1 text-sm'>
            {t('connections.waiting', { host: p.hostname, distro: p.distro, address: p.address })}{' '}
            <span className='font-mono font-medium'>{p.code}</span>
          </div>
          <Button size='sm' asChild>
            <Link to='/pair' search={{ code: p.code }}>
              {t('common.review')}
            </Link>
          </Button>
        </div>
      ))}

      {connections.length === 0 && (
        <div className='rounded-lg border border-dashed p-8 text-center text-muted-foreground'>
          <div className='font-medium text-foreground'>{t('browser.noConnections')}</div>
          <p className='mt-1 text-sm'>{t('connections.noneHint')}</p>
        </div>
      )}
      {connections.length > 0 && (
        <div className='overflow-hidden rounded-lg border bg-card'>
          {connections.map((c) => {
            const bs = bindings.filter((b) => b.connectionId === c.id)
            const outdated = isNewerVersion(server?.version, c.version)
            const moving = c.online && (c.upBps > 0 || c.downBps > 0)
            return (
              <section key={c.id} className='border-b last:border-b-0'>
                {/* The client: who it is, how it is doing, what you can do with it. */}
                <div className='flex flex-wrap items-center gap-x-3 gap-y-2 bg-muted/40 px-4 py-3'>
                  <div className='flex size-9 shrink-0 items-center justify-center rounded-md border bg-card'>
                    <Terminal className='size-4' />
                  </div>
                  <div className='min-w-0 flex-1'>
                    <div className='flex items-center gap-2'>
                      <Link
                        to='/connections/$connectionId'
                        params={{ connectionId: c.id }}
                        className='truncate font-medium hover:underline'
                      >
                        {c.name}
                      </Link>
                      <OnlineDot online={c.online} />
                      {outdated && server?.version && (
                        <button
                          type='button'
                          onClick={() => void copyText('fdsync upgrade').then(() => toast.success(t('connections.upgradeCopied')))}
                          title={t('connections.upgradeCopy')}
                          className='inline-flex items-center gap-1 rounded-full border border-sky-500/40 bg-sky-500/5 px-2 py-0.5 text-xs font-medium text-sky-600 transition-colors hover:bg-sky-500/15 dark:text-sky-400'
                        >
                          <ArrowUpCircle className='size-3.5' />
                          {t('connections.updateAvailable', { version: server.version })}
                        </button>
                      )}
                    </div>
                    <div className='truncate text-xs text-muted-foreground'>
                      {c.online ? null : `${t('connections.lastSeen', { ago: ago(c.lastSeen) })} · `}
                      {c.distro} · <span className='font-mono'>{c.address}</span> · {c.networkMode}
                      {c.version ? ` · v${c.version}` : ''}
                      {moving && (
                        <span className='tabular-nums'>{` · ↑ ${formatRate(c.upBps)} ↓ ${formatRate(c.downBps)}`}</span>
                      )}
                    </div>
                  </div>
                  <div className='flex items-center gap-1'>
                    <NewBindingDialog
                      connection={c}
                      trigger={
                        <Button size='sm' variant='ghost'>
                          <Plus /> {t('connection.newBinding')}
                        </Button>
                      }
                    />
                    <Button size='sm' variant='ghost' asChild>
                      <Link to='/browse' search={{ connection: c.id }}>
                        <Columns2 /> {t('connections.browse')}
                      </Link>
                    </Button>
                    <Button size='sm' variant='outline' asChild>
                      <Link to='/connections/$connectionId' params={{ connectionId: c.id }}>
                        {t('common.open')} <ArrowRight />
                      </Link>
                    </Button>
                  </div>
                </div>
                {/* Its bindings, one row each. */}
                {bs.length === 0 && (
                  <div className='px-4 py-3 ps-16 text-sm text-muted-foreground'>{t('connections.noBindings')}</div>
                )}
                <ul className='divide-y'>
                  {bs.map((b) => {
                    const f = folders.find((x) => x.id === b.folderId)!
                    const kc = conflicts.filter((k) => k.connectionId === c.id && k.folderId === b.folderId).length
                    return (
                      <li key={b.id}>
                        <Link
                          to='/connections/$connectionId'
                          params={{ connectionId: c.id }}
                          onClick={() => remember(`conn/${c.id}/tab`, b.id)}
                          className='flex items-center gap-3 px-4 py-2.5 ps-16 hover:bg-muted/40'
                        >
                          <FolderSync className='size-4 shrink-0 text-sky-500' />
                          <div className='min-w-0 flex-1'>
                            <div className='text-sm font-medium'>{f.name}</div>
                            <div className='truncate font-mono text-xs text-muted-foreground'>{b.localPath}</div>
                          </div>
                          <span className='hidden text-xs text-muted-foreground tabular-nums sm:block'>
                            {t('connections.inScope', { count: b.inScopeCount })}
                          </span>
                          {kc > 0 && c.online ? (
                            <span className='inline-flex w-32 items-center justify-end gap-1.5 text-sm text-amber-600 dark:text-amber-400'>
                              <AlertTriangle className='size-4' />
                              {t('common.conflicts', { count: kc })}
                            </span>
                          ) : (
                            <SyncState state={c.online ? b.state : 'offline'} className='w-32 justify-end' />
                          )}
                        </Link>
                      </li>
                    )
                  })}
                </ul>
              </section>
            )
          })}
        </div>
      )}
    </PageShell>
  )
}

function PairDialog() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  // Phase 1: clients connect with the server token. Pairing (fdsync connect) comes with TLS.
  const { data } = useQuery({
    queryKey: ['settings'],
    queryFn: () => api<{ listen: string; token: string; fingerprint: string }>('GET', '/api/settings'),
    enabled: open,
  })
  const port = data?.listen.split(':').pop() ?? '7443'
  const gw = "$(ip route | awk '/default/ {print $3}')"
  const cmd = !data
    ? '…'
    : data.fingerprint
      ? `fdsync connect https://${gw}:${port}`
      : `fdsync daemon --server http://${gw}:${port} \\\n  --token ${data.token}`
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button>
          <Plus /> {t('connections.pairButton')}
        </Button>
      </DialogTrigger>
      <DialogContent className='sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{t('connections.pairTitle')}</DialogTitle>
          <DialogDescription>{t('connections.connectDesc')}</DialogDescription>
        </DialogHeader>
        <div className='relative min-w-0'>
          <pre className='rounded-md bg-muted px-4 py-3 pe-12 font-mono text-xs leading-relaxed break-all whitespace-pre-wrap'>{cmd}</pre>
          <Button
            variant='ghost'
            size='icon'
            className='absolute end-2 top-2 size-7'
            disabled={!data}
            aria-label={t('common.copied')}
            onClick={() => void copyText(cmd.replace(/\\\n\s*/g, '')).then(() => toast.success(t('common.copied')))}
          >
            <Copy />
          </Button>
        </div>
        <ul className='list-disc space-y-1 ps-5 text-sm text-muted-foreground'>
          {data?.fingerprint && <li>{t('connections.connectPair', { fp: data.fingerprint })}</li>}
          <li>{t('connections.connectGateway')}</li>
          <li>{t('connections.connectBind')}</li>
          <li>{t('connections.connectFirewall', { port })}</li>
        </ul>
      </DialogContent>
    </Dialog>
  )
}
