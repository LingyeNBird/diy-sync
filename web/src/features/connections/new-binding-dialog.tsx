import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronRight, Folder, FolderPlus, Home } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { useData } from '@/api/data'
import type { Connection } from '@/lib/types'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Hint } from '@/components/hint'
import { AddFolderDialog } from '@/features/folders/add-folder-dialog'

type ListResult = { path: string; home: string; dirs: string[]; files: number }

export function NewBindingDialog({
  connection,
  trigger,
  folder,
}: {
  connection: Connection
  trigger: React.ReactNode
  /** The sync folder picked when the dialog opens (if it is still free). */
  folder?: string
}) {
  const { t } = useTranslation()
  const { folders, bindings, refresh } = useData()
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const free = folders.filter(
    (f) =>
      !bindings.some(
        (b) => b.connectionId === connection.id && b.folderId === f.id
      )
  )
  const [picked, setPicked] = useState(folder ?? '')
  // A folder added while the dialog is open shows up here without picking it again.
  const folderId = free.some((f) => f.id === picked)
    ? picked
    : (free[0]?.id ?? '')
  const [path, setPath] = useState('') // '' = the client's home
  const [busy, setBusy] = useState(false)
  const [naming, setNaming] = useState<string>() // the new folder's name while it is typed
  // The client lists its own folders (only under its allowed root).
  const ls = useQuery({
    queryKey: ['dirs', connection.id, path],
    queryFn: () =>
      api<ListResult>(
        'GET',
        `/api/connections/${encodeURIComponent(connection.id)}/dirs?path=${encodeURIComponent(path)}`
      ),
    enabled: open && connection.online && free.length > 0,
    retry: false,
  })
  const cur = ls.data
  const entries = cur?.dirs ?? []
  const rel = cur
    ? cur.path.slice(cur.home.length).split('/').filter(Boolean)
    : []
  const join = (...p: string[]) =>
    [cur?.home ?? '', ...p].join('/').replace(/\/+/g, '/')

  const mkdir = () => {
    const name = naming?.trim()
    if (!cur || !name) return
    api<{ path: string }>(
      'POST',
      `/api/connections/${encodeURIComponent(connection.id)}/dirs`,
      { path: cur.path, name }
    ).then(
      (r) => {
        setNaming(undefined)
        void queryClient.invalidateQueries({
          queryKey: ['dirs', connection.id],
        })
        setPath(r.path)
      },
      (e: Error) =>
        toast.error(t('errors.actionFailed'), { description: e.message })
    )
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        if (!o) setNaming(undefined)
      }}
    >
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent
        className='sm:max-w-lg'
        aria-describedby={undefined}
        onEscapeKeyDown={(e) => {
          // Esc while naming a new folder cancels the naming, not the dialog.
          if (naming === undefined) return
          e.preventDefault()
          setNaming(undefined)
        }}
      >
        <DialogHeader>
          <DialogTitle>
            {t('newBinding.title', { name: connection.name })}
          </DialogTitle>
        </DialogHeader>

        {free.length === 0 ? (
          <div className='flex flex-col items-center justify-center gap-3 rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground'>
            <FolderPlus className='size-8' />
            <p>
              {folders.length
                ? t('newBinding.allBound', {
                    name: connection.name,
                    count: folders.length,
                  })
                : t('newBinding.noFolders')}
            </p>
            <AddFolderDialog trigger={<Button>{t('folders.add')}</Button>} />
          </div>
        ) : (
          <>
            <div className='min-w-0 space-y-2'>
              <Label>{t('newBinding.folder')}</Label>
              <Select value={folderId} onValueChange={setPicked}>
                <SelectTrigger className='w-full min-w-0'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {free.map((f) => (
                    <SelectItem key={f.id} value={f.id}>
                      {f.name}{' '}
                      <span className='font-mono text-xs text-muted-foreground'>
                        {f.winPath}
                      </span>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className='min-w-0 space-y-2'>
              <Label>{t('newBinding.local', { name: connection.name })}</Label>
              <div className='overflow-hidden rounded-md border'>
                <div className='flex items-center gap-1 border-b bg-muted/40 px-2 py-1.5 font-mono text-xs'>
                  <Hint text={cur?.home} delay={500}>
                    <button
                      type='button'
                      onClick={() => setPath('')}
                      className='flex min-w-0 items-center gap-1 rounded p-0.5 hover:bg-muted'
                    >
                      <Home className='size-3.5 shrink-0' />
                      <span
                        className={
                          rel.length
                            ? 'truncate text-muted-foreground'
                            : 'truncate font-medium text-foreground'
                        }
                      >
                        {cur?.home}
                      </span>
                    </button>
                  </Hint>
                  {rel.map((c, i) => (
                    <span key={i} className='flex shrink-0 items-center gap-1'>
                      <ChevronRight className='size-3 text-muted-foreground' />
                      <button
                        type='button'
                        className={cn(
                          'rounded px-0.5 hover:bg-muted',
                          i === rel.length - 1 && 'font-medium text-foreground'
                        )}
                        onClick={() => setPath(join(...rel.slice(0, i + 1)))}
                      >
                        {c}
                      </button>
                    </span>
                  ))}
                </div>
                <div className='h-44 overflow-y-auto p-1'>
                  {naming !== undefined && (
                    <form
                      className='flex items-center gap-2 px-2 py-1'
                      onSubmit={(e) => {
                        e.preventDefault()
                        mkdir()
                      }}
                    >
                      <Folder className='size-4 shrink-0 fill-sky-500/15 text-sky-500' />
                      <Input
                        value={naming}
                        onChange={(e) => setNaming(e.target.value)}
                        placeholder={t('newBinding.folderName')}
                        className='h-7'
                        autoFocus
                      />
                      <Button
                        type='submit'
                        size='sm'
                        className='h-7'
                        disabled={!naming.trim()}
                      >
                        {t('newBinding.createFolder')}
                      </Button>
                    </form>
                  )}
                  {!connection.online && (
                    <div className='p-4 text-center text-xs text-muted-foreground'>
                      {t('newBinding.offline', { name: connection.name })}
                    </div>
                  )}
                  {ls.isLoading && (
                    <div className='p-4 text-center text-xs text-muted-foreground'>
                      {t('viewer.loading')}
                    </div>
                  )}
                  {ls.error && (
                    <div className='p-4 text-center text-xs text-destructive'>
                      {ls.error.message}
                    </div>
                  )}
                  {cur && entries.length === 0 && naming === undefined && (
                    <div className='p-4 text-center text-xs text-muted-foreground'>
                      {cur.files === 0
                        ? t('newBinding.empty')
                        : t('newBinding.noSubfolders', { count: cur.files })}
                    </div>
                  )}
                  {entries.map((e) => (
                    <button
                      key={e}
                      type='button'
                      onClick={() => setPath(join(...rel, e))}
                      className='flex w-full items-center gap-2 rounded px-2 py-1.5 text-sm hover:bg-muted'
                    >
                      <Folder className='size-4 fill-sky-500/15 text-sky-500' />{' '}
                      {e}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </>
        )}

        <DialogFooter>
          {free.length > 0 && (
            <Button
              variant='ghost'
              className='sm:me-auto'
              disabled={!cur || naming !== undefined}
              onClick={() => setNaming('')}
            >
              <FolderPlus /> {t('newBinding.newFolder')}
            </Button>
          )}
          <Button variant='outline' onClick={() => setOpen(false)}>
            {free.length ? t('common.cancel') : t('common.close')}
          </Button>
          {free.length > 0 && (
            <Button
              disabled={!cur || !folderId || busy}
              onClick={() => {
                if (!cur) return
                setBusy(true)
                api(
                  'POST',
                  `/api/connections/${encodeURIComponent(connection.id)}/bindings`,
                  { folder: folderId, path: cur.path }
                ).then(
                  () => {
                    setBusy(false)
                    setOpen(false)
                    refresh()
                    toast.success(t('newBinding.created'), {
                      description: t('newBinding.createdDesc', {
                        folder: folders.find((f) => f.id === folderId)?.name,
                        path: cur.path,
                      }),
                    })
                  },
                  (e: Error) => {
                    setBusy(false)
                    toast.error(t('errors.actionFailed'), {
                      description: e.message,
                    })
                  }
                )
              }}
            >
              {t('newBinding.create')}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
