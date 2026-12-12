// Sticky notes in the panel: every note (also the closed ones), show or hide
// them all, delete for good, groups, and the note settings. The tray's
// "Sticky note settings" opens this page.
import { useEffect, useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { tx } from '@/i18n'
import {
  Crosshair,
  Eye,
  EyeOff,
  FolderOpen,
  Image,
  Layers,
  Pin,
  Plus,
  StickyNote,
  Trash2,
  Type,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ago } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import {
  defaultMono,
  defaultSans,
  type Note,
  noteApi,
  noteColors,
  noteLabel,
  notePath,
  type NoteSettings,
  noteViews,
  subscribeNotes,
} from '@/lib/notes'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { PageShell } from '@/components/page-shell'

type NoteList = { notes: Note[]; settings: NoteSettings }

const notesKey = ['notes']

const commonFonts = [
  'Segoe UI',
  'Segoe UI Variable Text',
  'Microsoft YaHei UI',
  'Microsoft JhengHei UI',
  'DengXian',
  'SimSun',
  'KaiTi',
  'FangSong',
  'Yu Gothic UI',
  'Malgun Gothic',
  'Arial',
  'Calibri',
  'Georgia',
  'Verdana',
  'Cascadia Code',
  'Cascadia Mono',
  'Consolas',
  'Courier New',
]

export function Notes() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const list = useQuery({
    queryKey: notesKey,
    queryFn: () => noteApi<NoteList>('GET', '/api/notes'),
  })
  const [deleting, setDeleting] = useState<Note>()

  useEffect(
    () =>
      subscribeNotes(() => void qc.invalidateQueries({ queryKey: notesKey })),
    [qc]
  )

  const notes = useMemo(() => list.data?.notes ?? [], [list.data])
  const byId = useMemo(() => new Map(notes.map((n) => [n.id, n])), [notes])
  const groups = notes.filter((n) => n.kind === 'group')
  const top = notes.filter((n) => !n.parent || !byId.has(n.parent))

  const run = async (f: () => Promise<unknown>, done?: string) => {
    try {
      await f()
      if (done) toast.success(done)
    } catch (e) {
      handleServerError(e)
    }
    void qc.invalidateQueries({ queryKey: notesKey })
  }
  const patch = (n: Note, body: Record<string, unknown>) =>
    run(() => noteApi('PATCH', notePath(n.id), body))

  return (
    <PageShell
      title={t('notes.title')}
      description={t('notes.description')}
      actions={
        <>
          <Button
            size='sm'
            onClick={() => void run(() => noteApi('POST', '/api/notes', {}))}
          >
            <Plus /> {t('notes.newNote')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            onClick={() =>
              void run(() => noteApi('POST', '/api/notes', { kind: 'group' }))
            }
          >
            <Layers /> {t('notes.newGroup')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            onClick={() =>
              void run(() => noteApi('PUT', '/api/notes/open', { open: true }))
            }
          >
            <Eye /> {t('notes.showAll')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            onClick={() =>
              void run(() => noteApi('PUT', '/api/notes/open', { open: false }))
            }
          >
            <EyeOff /> {t('notes.hideAll')}
          </Button>
        </>
      }
    >
      <Card>
        <CardHeader>
          <CardTitle>{t('notes.allNotes')}</CardTitle>
          <CardDescription>{t('notes.allNotesDesc')}</CardDescription>
        </CardHeader>
        <CardContent className='px-0'>
          {list.isLoading ? null : top.length === 0 ? (
            <div className='flex flex-col items-center gap-2 py-10 text-sm text-muted-foreground'>
              <StickyNote className='size-8 opacity-40' />
              {t('notes.none')}
            </div>
          ) : (
            <ul className='divide-y'>
              {top.map((n) => (
                <li key={n.id}>
                  <NoteRow
                    note={n}
                    groups={groups}
                    onPatch={patch}
                    onRun={run}
                    onDelete={setDeleting}
                  />
                  {n.kind === 'group' &&
                    (n.children ?? [])
                      .map((c) => byId.get(c))
                      .filter((c): c is Note => !!c)
                      .map((c) => (
                        <NoteRow
                          key={c.id}
                          note={c}
                          groups={groups}
                          child
                          onPatch={patch}
                          onRun={run}
                          onDelete={setDeleting}
                        />
                      ))}
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      {list.data && (
        <SettingsCard
          key={JSON.stringify(list.data.settings)}
          initial={list.data.settings}
          onSaved={() => void qc.invalidateQueries({ queryKey: notesKey })}
        />
      )}

      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(undefined)}
        title={t('notes.deleteTitle')}
        desc={
          deleting?.kind === 'group'
            ? t('notes.deleteGroupDesc', {
                name: deleting ? noteLabel(deleting) : '',
                count: deleting?.children?.length ?? 0,
              })
            : t('notes.deleteDesc', {
                name: deleting ? noteLabel(deleting) : '',
              })
        }
        confirmText={t('notes.delete')}
        destructive
        handleConfirm={() => {
          const n = deleting
          setDeleting(undefined)
          if (n)
            void run(
              () => noteApi('DELETE', notePath(n.id)),
              t('notes.deleted')
            )
        }}
      />
    </PageShell>
  )
}

const kindIcons = { text: Type, images: Image, group: Layers }

function NoteRow({
  note,
  groups,
  child,
  onPatch,
  onRun,
  onDelete,
}: {
  note: Note
  groups: Note[]
  child?: boolean
  onPatch: (n: Note, body: Record<string, unknown>) => Promise<void>
  onRun: (f: () => Promise<unknown>) => Promise<void>
  onDelete: (n: Note) => void
}) {
  const { t } = useTranslation()
  const KindIcon = kindIcons[note.kind]
  const color = noteColors[note.color ?? 'yellow'] ?? noteColors.yellow
  const move = (parent: string) =>
    onRun(() => noteApi('POST', `${notePath(note.id)}/move`, { parent }))

  return (
    <div
      className={cn(
        'flex flex-wrap items-center gap-x-3 gap-y-2 px-6 py-2.5',
        child && 'bg-muted/30 ps-12'
      )}
    >
      <span
        className='size-3 shrink-0 rounded-full border'
        style={{ background: color.light }}
      />
      <KindIcon className='size-4 shrink-0 text-muted-foreground' />
      <div className='min-w-0 flex-1'>
        <div className='truncate text-sm font-medium'>{noteLabel(note)}</div>
        <div className='flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground'>
          <span className='font-mono'>{note.id}</span>
          <span>{tx(`notes.kinds.${note.kind}`)}</span>
          {note.kind === 'text' && (
            <span>{tx(`notes.views.${note.view ?? 'plain'}`)}</span>
          )}
          {note.kind === 'group' && (
            <span>
              {t('notes.childCount', { count: note.children?.length ?? 0 })}
            </span>
          )}
          <span>{ago(note.updated)}</span>
          {note.originName && (
            <Badge variant='secondary' className='h-4 px-1 text-[10px]'>
              {t('notes.fromClient', { name: note.originName })}
            </Badge>
          )}
          {note.private && (
            <span className='inline-flex items-center gap-0.5'>
              <EyeOff className='size-3' /> {t('notes.private')}
            </span>
          )}
          {note.assigned && (
            <span className='inline-flex items-center gap-0.5 text-primary'>
              <Crosshair className='size-3' /> {t('notes.assigned')}
            </span>
          )}
          {!child && note.topmost && (
            <span className='inline-flex items-center gap-0.5'>
              <Pin className='size-3' /> {t('notes.onTop')}
            </span>
          )}
        </div>
      </div>
      <div className='flex flex-wrap items-center gap-1.5'>
        <div
          className='flex gap-0.5'
          role='radiogroup'
          aria-label={t('notes.color')}
        >
          {Object.entries(noteColors).map(([name, c]) => (
            <button
              key={name}
              type='button'
              role='radio'
              aria-checked={(note.color ?? 'yellow') === name}
              title={tx(`notes.colors.${name}`)}
              onClick={() => void onPatch(note, { color: name })}
              className={cn(
                'size-4 rounded-full border',
                (note.color ?? 'yellow') === name &&
                  'ring-2 ring-ring ring-offset-1'
              )}
              style={{ background: c.light }}
            />
          ))}
        </div>
        {note.kind !== 'group' && (
          <Select
            value={note.parent ?? '-'}
            onValueChange={(v) => void move(v === '-' ? '' : v)}
          >
            <SelectTrigger size='sm' className='h-7 w-36 text-xs'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='-'>{t('notes.noGroup')}</SelectItem>
              {groups.map((g) => (
                <SelectItem key={g.id} value={g.id}>
                  {t('notes.inGroup', { name: noteLabel(g) })}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        {!child && (
          <Button
            size='sm'
            variant='outline'
            className='h-7'
            onClick={() =>
              void onPatch(note, note.open ? { open: false } : { open: true })
            }
          >
            {note.open ? <EyeOff /> : <FolderOpen />}
            {note.open ? t('notes.hide') : t('notes.show')}
          </Button>
        )}
        <Button
          size='icon'
          variant='ghost'
          className='size-7 text-destructive'
          title={t('notes.delete')}
          onClick={() => onDelete(note)}
        >
          <Trash2 />
        </Button>
      </div>
    </div>
  )
}

type LocalFont = { family: string }

function SettingsCard({
  initial,
  onSaved,
}: {
  initial: NoteSettings
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const [s, setS] = useState(initial)
  const [fonts, setFonts] = useState<string[]>(commonFonts)
  const [saving, setSaving] = useState(false)
  const set = <K extends keyof NoteSettings>(k: K, v: NoteSettings[K]) =>
    setS((x) => ({ ...x, [k]: v }))
  const dirty = JSON.stringify(s) !== JSON.stringify(initial)

  const queryFonts = (
    window as unknown as { queryLocalFonts?: () => Promise<LocalFont[]> }
  ).queryLocalFonts
  const loadFonts = async () => {
    try {
      const list = await queryFonts!()
      setFonts(
        [...new Set(list.map((f) => f.family))].sort((a, b) =>
          a.localeCompare(b)
        )
      )
      toast.success(t('notes.fontsLoaded', { count: list.length }))
    } catch (e) {
      toast.error(String(e))
    }
  }

  const save = async () => {
    setSaving(true)
    try {
      await noteApi('PUT', '/api/notes/settings', s)
      toast.success(t('common.saved'))
      onSaved()
    } catch (e) {
      handleServerError(e)
    } finally {
      setSaving(false)
    }
  }

  const sample = noteColors[s.color] ?? noteColors.yellow
  const dark =
    s.theme === 'dark' ||
    (s.theme === 'system' &&
      window.matchMedia('(prefers-color-scheme: dark)').matches)

  return (
    <Card id='settings'>
      <CardHeader>
        <CardTitle>{t('notes.settings')}</CardTitle>
        <CardDescription>{t('notes.settingsDesc')}</CardDescription>
      </CardHeader>
      <CardContent className='grid gap-6 lg:grid-cols-[1fr_280px]'>
        <div className='grid gap-4 sm:grid-cols-2'>
          <datalist id='note-fonts'>
            {fonts.map((f) => (
              <option key={f} value={f} />
            ))}
          </datalist>
          <div className='space-y-1.5 sm:col-span-2'>
            <Label htmlFor='note-font'>{t('notes.font')}</Label>
            <div className='flex gap-2'>
              <Input
                id='note-font'
                list='note-fonts'
                value={s.fontFamily}
                placeholder={defaultSans}
                onChange={(e) => set('fontFamily', e.target.value)}
              />
              {queryFonts && (
                <Button variant='outline' onClick={() => void loadFonts()}>
                  {t('notes.loadFonts')}
                </Button>
              )}
            </div>
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='note-title-font'>{t('notes.titleFont')}</Label>
            <Input
              id='note-title-font'
              list='note-fonts'
              value={s.titleFontFamily}
              placeholder={t('notes.titleFontSame')}
              onChange={(e) => set('titleFontFamily', e.target.value)}
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='note-title-size'>{t('notes.titleFontSize')}</Label>
            <Input
              id='note-title-size'
              type='number'
              min={10}
              max={32}
              value={s.titleFontSize}
              onChange={(e) => set('titleFontSize', Number(e.target.value))}
            />
          </div>
          <div className='space-y-1.5 sm:col-span-2'>
            <Label htmlFor='note-mono'>{t('notes.monoFont')}</Label>
            <Input
              id='note-mono'
              list='note-fonts'
              value={s.monoFamily}
              placeholder={defaultMono}
              onChange={(e) => set('monoFamily', e.target.value)}
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='note-size'>{t('notes.fontSize')}</Label>
            <Input
              id='note-size'
              type='number'
              min={10}
              max={32}
              value={s.fontSize}
              onChange={(e) => set('fontSize', Number(e.target.value))}
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='note-line'>{t('notes.lineHeight')}</Label>
            <Input
              id='note-line'
              type='number'
              min={1}
              max={2.5}
              step={0.05}
              value={s.lineHeight}
              onChange={(e) => set('lineHeight', Number(e.target.value))}
            />
          </div>
          <div className='space-y-1.5'>
            <Label>{t('notes.theme')}</Label>
            <Select
              value={s.theme}
              onValueChange={(v) => set('theme', v as NoteSettings['theme'])}
            >
              <SelectTrigger className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {(['system', 'light', 'dark'] as const).map((x) => (
                  <SelectItem key={x} value={x}>
                    {tx(`notes.themes.${x}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className='space-y-1.5'>
            <Label>{t('notes.defaultView')}</Label>
            <Select
              value={s.view}
              onValueChange={(v) => set('view', v as NoteSettings['view'])}
            >
              <SelectTrigger className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {noteViews.map((x) => (
                  <SelectItem key={x} value={x}>
                    {tx(`notes.views.${x}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className='space-y-1.5 sm:col-span-2'>
            <Label>{t('notes.defaultColor')}</Label>
            <div className='flex gap-2'>
              {Object.entries(noteColors).map(([name, c]) => (
                <button
                  key={name}
                  type='button'
                  title={tx(`notes.colors.${name}`)}
                  onClick={() => set('color', name)}
                  className={cn(
                    'size-7 rounded-full border',
                    s.color === name && 'ring-2 ring-ring ring-offset-2'
                  )}
                  style={{ background: c.light }}
                />
              ))}
            </div>
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='note-w'>{t('notes.defaultWidth')}</Label>
            <Input
              id='note-w'
              type='number'
              min={160}
              max={1600}
              value={s.width}
              onChange={(e) => set('width', Number(e.target.value))}
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='note-h'>{t('notes.defaultHeight')}</Label>
            <Input
              id='note-h'
              type='number'
              min={120}
              max={1600}
              value={s.height}
              onChange={(e) => set('height', Number(e.target.value))}
            />
          </div>
          <SwitchRow
            id='note-top'
            label={t('notes.topmostDefault')}
            checked={s.topmost}
            onChange={(v) => set('topmost', v)}
          />
          <SwitchRow
            id='note-read'
            label={t('notes.clientRead')}
            hint={t('notes.clientReadHint')}
            checked={s.clientRead}
            onChange={(v) => set('clientRead', v)}
          />
          <SwitchRow
            id='note-write'
            label={t('notes.clientWrite')}
            hint={t('notes.clientWriteHint')}
            checked={s.clientWrite}
            disabled={!s.clientRead}
            onChange={(v) => set('clientWrite', v)}
          />
        </div>
        <div className='space-y-1.5'>
          <Label>{t('notes.preview')}</Label>
          <div
            className='overflow-hidden rounded-md border shadow-sm'
            style={{
              background: dark ? sample.dark : sample.light,
              color: dark ? '#ececec' : '#1d1d1d',
              fontFamily: s.fontFamily || defaultSans,
              fontSize: s.fontSize,
              lineHeight: s.lineHeight,
            }}
          >
            <div
              className='px-2 py-1.5 font-semibold'
              style={{
                fontFamily: s.titleFontFamily || s.fontFamily || defaultSans,
                fontSize: s.titleFontSize,
                lineHeight: 1.3,
              }}
            >
              {t('notes.previewTitle')}
            </div>
            <div className='px-3 pb-3 whitespace-pre-wrap'>
              {t('notes.previewText')}
              <code
                className='mt-1 block'
                style={{
                  fontFamily: s.monoFamily || defaultMono,
                  fontSize: '0.92em',
                }}
              >
                fdsync note list
              </code>
            </div>
          </div>
        </div>
      </CardContent>
      <CardFooter className='justify-end gap-2'>
        <Button
          variant='outline'
          disabled={!dirty || saving}
          onClick={() => setS(initial)}
        >
          {t('notes.reset')}
        </Button>
        <Button disabled={!dirty || saving} onClick={() => void save()}>
          {t('common.save')}
        </Button>
      </CardFooter>
    </Card>
  )
}

function SwitchRow({
  id,
  label,
  hint,
  checked,
  disabled,
  onChange,
}: {
  id: string
  label: string
  hint?: string
  checked: boolean
  disabled?: boolean
  onChange: (v: boolean) => void
}) {
  return (
    <div className='flex items-start justify-between gap-3 sm:col-span-2'>
      <div className='space-y-0.5'>
        <Label htmlFor={id}>{label}</Label>
        {hint && <p className='text-xs text-muted-foreground'>{hint}</p>}
      </div>
      <Switch
        id={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
      />
    </div>
  )
}
