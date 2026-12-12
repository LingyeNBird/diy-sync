import { useEffect, useState } from 'react'
import { ArrowUpCircle, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { isNewerVersion } from '@/lib/format'
import type { Connection } from '@/lib/types'
import { api } from '@/api/client'
import { copyText } from '@/features/browser/rows'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Hint } from '@/components/hint'

/**
 * "vX available" for a client older than the server. A daemon that can
 * upgrade itself does it when clicked (it downloads the server's version,
 * checks it and restarts); an older one gets `fdsync upgrade` copied.
 */
export function UpgradeClientButton({
  conn,
  serverVersion,
  pill,
}: {
  conn: Connection
  serverVersion?: string
  pill?: boolean // the small badge on the connection list
}) {
  const { t } = useTranslation()
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [restarting, setRestarting] = useState(false)
  useEffect(() => {
    if (!restarting) return
    const id = setTimeout(() => setRestarting(false), 60_000) // it should have said hello again by now
    return () => clearTimeout(id)
  }, [restarting])

  if (!serverVersion || !isNewerVersion(serverVersion, conn.version)) return null
  const remote = conn.canUpgrade && conn.online
  const working = busy || restarting || conn.upgrading

  const copy = () => void copyText('fdsync upgrade').then(() => toast.success(t('connections.upgradeCopied')))
  const upgrade = async () => {
    setBusy(true)
    try {
      const res = await api<{ from: string; to: string }>('POST', `/api/connections/${encodeURIComponent(conn.id)}/upgrade`)
      setRestarting(true)
      toast.success(t('connections.upgradeDone', { name: conn.name, version: res.to }))
    } catch (e) {
      toast.error(t('connections.upgradeFailed', { error: e instanceof Error ? e.message : String(e) }))
    } finally {
      setBusy(false)
      setConfirm(false)
    }
  }

  const label = working
    ? restarting
      ? t('connections.upgradeRestarting')
      : t('connections.upgrading')
    : t('connections.updateAvailable', { version: serverVersion })
  const icon = working ? <Loader2 className={cn('animate-spin', pill && 'size-3.5')} /> : <ArrowUpCircle className={cn(pill && 'size-3.5')} />
  const title = remote ? t('connections.upgradeRemote', { version: serverVersion }) : t('connections.upgradeCopy')
  const onClick = remote ? () => setConfirm(true) : copy

  return (
    <>
      {pill ? (
        <Hint text={title}>
          <button
            type='button'
            disabled={working}
            onClick={onClick}
            className='inline-flex items-center gap-1 rounded-full border border-sky-500/40 bg-sky-500/5 px-2 py-0.5 text-xs font-medium text-sky-600 transition-colors hover:bg-sky-500/15 disabled:opacity-70 dark:text-sky-400'
          >
            {icon}
            {label}
          </button>
        </Hint>
      ) : (
        <Hint text={title}>
          <Button
            variant='outline'
            size='sm'
            disabled={working}
            className='border-sky-500/40 text-sky-600 hover:bg-sky-500/10 dark:text-sky-400'
            onClick={onClick}
          >
            {icon} {label}
          </Button>
        </Hint>
      )}
      {remote && (
        <ConfirmDialog
          open={confirm}
          onOpenChange={(o) => !busy && setConfirm(o)}
          title={t('connections.upgradeTitle', { name: conn.name })}
          desc={t('connections.upgradeDesc', { from: conn.version, version: serverVersion })}
          confirmText={t('connections.upgradeConfirm')}
          isLoading={busy}
          handleConfirm={() => void upgrade()}
        />
      )}
    </>
  )
}
