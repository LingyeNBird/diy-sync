// Sticky notes in the panel: every note (also the hidden ones) in one tab,
// the note settings in another (the tray's "Sticky note settings" opens it).
// Ticking notes turns the table header into actions for all of them.
import { useEffect, useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { tx } from '@/i18n'
import {
  Check,
  Crosshair,
  Ellipsis,
  Eye,
  EyeOff,
  FolderInput,
  Image,
  Layers,
  Palette,
  Pin,
  Plus,
  StickyNote,
  Trash2,
  Type,
  X,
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
import { Card, CardContent, CardFooter } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Hint } from '@/components/hint'
import { PageShell } from '@/components/page-shell'
import { FontPicker } from './font-picker'

type NoteList = { notes: Note[]; settings: NoteSettings }

export type NotesTab = 'notes' | 'settings'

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

export function Notes({ tab = 'notes' }: { tab?: NotesTab }) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const list = useQuery({
    queryKey: notesKey,
    queryFn: () => noteApi<NoteList>('GET', '/api/notes'),
  })
  const [deleting, setDeleting] = useState<Note>()
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set())
  const [bulkDeleting, setBulkDeleting] = useState(false)

  useEffect(
    () =>
      subscribeNotes(() => void qc.invalidateQueries({ queryKey: notesKey })),
    [qc]
  )

  const notes = useMemo(() => list.data?.notes ?? [], [list.data])
  const byId = useMemo(() => new Map(notes.map((n) => [n.id, n])), [notes])
  const groups = notes.filter((n) => n.kind === 'group')
  const top = notes.filter((n) => !n.parent || !byId.has(n.parent))
  // Notes deleted meanwhile drop out of the selection.
  const selected = [...picked].filter((id) => byId.has(id))
  const withChildren = (id: string) => {
    const n = byId.get(id)
    return [id, ...(n?.kind === 'group' ? (n.children ?? []) : [])]
  }
  // What a delete takes: a group goes with its notes.
  const doomed = new Set(selected.flatMap(withChildren))
  const pick = (n: Note, on: boolean) =>
    setPicked((prev) => {
      const next = new Set(prev)
      for (const id of withChildren(n.id)) {
        if (on) next.add(id)
        else next.delete(id)
      }
      return next
    })
  const allPicked =
    selected.length === notes.length
      ? true
      : selected.length > 0
        ? 'indeterminate'
        : false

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
  const bulk = (action: string, extra?: Record<string, string>) =>
    run(() =>
      noteApi('POST', '/api/notes/batch', { ids: selected, action, ...extra })
    )

  return (
    <PageShell
      title={t('notes.title')}
      breadcrumb={`${t('nav.sync')} / ${t('nav.notes')}`}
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
      <Tabs
        value={tab}
        onValueChange={(v) =>
          void navigate({
            to: '/notes',
            search: v === 'settings' ? { tab: 'settings' } : {},
            replace: true,
          })
        }
        className='gap-4'
      >
        <TabsList>
          <TabsTrigger value='notes'>
            {t('notes.tabNotes')}
            {notes.length > 0 && (
              <Badge variant='secondary' className='ms-1 h-5 px-1.5'>
                {notes.length}
              </Badge>
            )}
          </TabsTrigger>
          <TabsTrigger value='settings'>{t('notes.tabSettings')}</TabsTrigger>
        </TabsList>
        <TabsContent value='notes'>
          {list.isLoading ? null : top.length === 0 ? (
            <Card>
              <CardContent className='flex flex-col items-center gap-2 py-10 text-sm text-muted-foreground'>
                <StickyNote className='size-8 opacity-40' />
                {t('notes.none')}
              </CardContent>
            </Card>
          ) : (
            <div className='overflow-hidden rounded-lg border bg-card'>
              {/* Fixed column widths: the header turning into the actions
                  for the ticked notes must not move the columns. */}
              <Table className='min-w-[40rem] table-fixed'>
                <colgroup>
                  <col className='w-10' />
                  <col />
                  <col className='w-28' />
                  <col className='w-28' />
                  <col className='w-36' />
                </colgroup>
                <TableHeader>
                  <TableRow className='bg-muted/40 hover:bg-muted/40'>
                    <TableHead className='ps-4'>
                      <Checkbox
                        checked={allPicked}
                        onCheckedChange={(v) =>
                          setPicked(
                            v === true
                              ? new Set(notes.map((n) => n.id))
                              : new Set()
                          )
                        }
                        aria-label={t('notes.selectAll')}
                      />
                    </TableHead>
                    {selected.length > 0 ? (
                      <TableHead colSpan={4} className='pe-4'>
                        <BulkBar
                          count={selected.length}
                          groups={groups}
                          onRun={bulk}
                          onDelete={() => setBulkDeleting(true)}
                          onClear={() => setPicked(new Set())}
                        />
                      </TableHead>
                    ) : (
                      <>
                        <TableHead>{t('notes.colNote')}</TableHead>
                        <TableHead>{t('notes.colStatus')}</TableHead>
                        <TableHead>{t('notes.colUpdated')}</TableHead>
                        <TableHead className='pe-4' />
                      </>
                    )}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {top.flatMap((n) => [
                    <NoteRow
                      key={n.id}
                      note={n}
                      groups={groups}
                      selected={picked.has(n.id)}
                      onSelect={(on) => pick(n, on)}
                      onPatch={patch}
                      onRun={run}
                      onDelete={setDeleting}
                    />,
                    ...(n.kind === 'group'
                      ? (n.children ?? [])
                          .map((c) => byId.get(c))
                          .filter((c): c is Note => !!c)
                          .map((c) => (
                            <NoteRow
                              key={c.id}
                              note={c}
                              groups={groups}
                              child
                              selected={picked.has(c.id)}
                              onSelect={(on) => pick(c, on)}
                              onPatch={patch}
                              onRun={run}
                              onDelete={setDeleting}
                            />
                          ))
                      : []),
                  ])}
                </TableBody>
              </Table>
            </div>
          )}
        </TabsContent>
        <TabsContent value='settings'>
          {list.data && (
            <SettingsCard
              key={JSON.stringify(list.data.settings)}
              initial={list.data.settings}
              onSaved={() => void qc.invalidateQueries({ queryKey: notesKey })}
            />
          )}
        </TabsContent>
      </Tabs>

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

      <ConfirmDialog
        open={bulkDeleting}
        onOpenChange={setBulkDeleting}
        title={t('notes.bulkDeleteTitle')}
        desc={t('notes.bulkDeleteDesc', { count: doomed.size })}
        confirmText={t('notes.delete')}
        destructive
        handleConfirm={() => {
          const ids = selected
          const count = doomed.size
          setBulkDeleting(false)
          setPicked(new Set())
          void run(
            () =>
              noteApi('POST', '/api/notes/batch', { ids, action: 'delete' }),
            t('notes.bulkDeleted', { count })
          )
        }}
      />
    </PageShell>
  )
}

const kindIcons = { text: Type, images: Image, group: Layers }

/** The note colours as a strip of swatches, the current one ticked. */
function ColorStrip({
  value,
  onPick,
}: {
  value?: string
  onPick: (color: string) => void
}) {
  const { t } = useTranslation()
  return (
    <div className='flex' role='radiogroup' aria-label={t('notes.color')}>
      {Object.entries(noteColors).map(([name, c]) => (
        <Hint key={name} text={tx(`notes.colors.${name}`)} label>
          <button
            type='button'
            role='radio'
            aria-checked={value === name}
            onClick={() => onPick(name)}
            className='flex h-9 flex-1 items-center justify-center text-black/70 hover:brightness-95'
            style={{ background: c.light }}
          >
            {value === name && <Check className='size-4' />}
          </button>
        </Hint>
      ))}
    </div>
  )
}

/**
 * The table header while notes are ticked: how many, and what to do with
 * all of them. Show and hide skip notes in a group (their group's window
 * decides), move skips groups.
 */
function BulkBar({
  count,
  groups,
  onRun,
  onDelete,
  onClear,
}: {
  count: number
  groups: Note[]
  onRun: (action: string, extra?: Record<string, string>) => Promise<void>
  onDelete: () => void
  onClear: () => void
}) {
  const { t } = useTranslation()
  const [colorOpen, setColorOpen] = useState(false)
  return (
    <div className='flex items-center gap-1 font-normal'>
      <span className='me-auto text-sm'>{t('notes.selected', { count })}</span>
      <Button
        size='sm'
        variant='outline'
        className='h-7'
        onClick={() => void onRun('show')}
      >
        <Eye /> {t('notes.show')}
      </Button>
      <Button
        size='sm'
        variant='outline'
        className='h-7'
        onClick={() => void onRun('hide')}
      >
        <EyeOff /> {t('notes.hide')}
      </Button>
      <DropdownMenu open={colorOpen} onOpenChange={setColorOpen}>
        <DropdownMenuTrigger asChild>
          <Button size='sm' variant='outline' className='h-7'>
            <Palette /> {t('notes.color')}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align='end' className='w-52 overflow-hidden p-0'>
          <ColorStrip
            onPick={(color) => {
              setColorOpen(false)
              void onRun('color', { color })
            }}
          />
        </DropdownMenuContent>
      </DropdownMenu>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button size='sm' variant='outline' className='h-7'>
            <FolderInput /> {t('notes.moveTo')}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align='end'>
          <DropdownMenuItem onSelect={() => void onRun('move', { parent: '' })}>
            {t('notes.noGroup')}
          </DropdownMenuItem>
          {groups.map((g) => (
            <DropdownMenuItem
              key={g.id}
              onSelect={() => void onRun('move', { parent: g.id })}
            >
              {noteLabel(g)}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <Button
        size='sm'
        variant='outline'
        className='h-7 text-destructive hover:text-destructive'
        onClick={onDelete}
      >
        <Trash2 /> {t('notes.delete')}
      </Button>
      <Hint text={t('notes.clearSelection')} label>
        <Button
          size='icon'
          variant='ghost'
          className='size-7'
          onClick={onClear}
        >
          <X />
        </Button>
      </Hint>
    </div>
  )
}

/**
 * One note: name and what it is, whether its window is shown, when it
 * changed, and its actions: show or hide (top-level notes), and in ⋯ the
 * colour, its group and delete.
 */
function NoteRow({
  note,
  groups,
  child,
  selected,
  onSelect,
  onPatch,
  onRun,
  onDelete,
}: {
  note: Note
  groups: Note[]
  child?: boolean
  selected: boolean
  onSelect: (on: boolean) => void
  onPatch: (n: Note, body: Record<string, unknown>) => Promise<void>
  onRun: (f: () => Promise<unknown>) => Promise<void>
  onDelete: (n: Note) => void
}) {
  const { t } = useTranslation()
  const KindIcon = kindIcons[note.kind]
  const color = note.color ?? 'yellow'
  const move = (parent: string) =>
    onRun(() => noteApi('POST', `${notePath(note.id)}/move`, { parent }))

  return (
    <TableRow
      data-state={selected ? 'selected' : undefined}
      className={cn(child && 'bg-muted/20')}
    >
      <TableCell className='ps-4'>
        <Checkbox
          checked={selected}
          onCheckedChange={(v) => onSelect(v === true)}
          aria-label={t('notes.selectNote', { name: noteLabel(note) })}
        />
      </TableCell>
      <TableCell className={cn(child && 'ps-9')}>
        <div className='flex items-center gap-3'>
          <span
            className='flex size-7 shrink-0 items-center justify-center rounded-md border'
            style={{
              background: (noteColors[color] ?? noteColors.yellow).light,
            }}
          >
            <KindIcon className='size-3.5 text-black/60' />
          </span>
          <div className='min-w-0'>
            <div className='truncate text-sm font-medium'>
              {noteLabel(note)}
            </div>
            <div className='flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground'>
              <span className='font-mono'>{note.id}</span>
              <span>{tx(`notes.kinds.${note.kind}`)}</span>
              {note.kind === 'text' && (
                <span>{tx(`notes.views.${note.view ?? 'plain'}`)}</span>
              )}
              {note.kind === 'group' && (
                <span>
                  {t('notes.childCount', {
                    count: note.children?.length ?? 0,
                  })}
                </span>
              )}
              {note.originName && (
                <span>{t('notes.fromClient', { name: note.originName })}</span>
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
        </div>
      </TableCell>
      <TableCell className='text-sm'>
        {child ? (
          <span className='text-muted-foreground'>{t('notes.inItsGroup')}</span>
        ) : note.open ? (
          t('notes.shown')
        ) : (
          <span className='text-muted-foreground'>{t('notes.hidden')}</span>
        )}
      </TableCell>
      <TableCell className='text-sm text-muted-foreground'>
        {ago(note.updated)}
      </TableCell>
      <TableCell className='pe-4'>
        <div className='flex items-center justify-end gap-1'>
          {!child && (
            <Button
              size='sm'
              variant='outline'
              className='h-7 w-20'
              onClick={() => void onPatch(note, { open: !note.open })}
            >
              {note.open ? <EyeOff /> : <Eye />}
              {note.open ? t('notes.hide') : t('notes.show')}
            </Button>
          )}
          <DropdownMenu>
            <Hint text={t('notes.more')}>
              <DropdownMenuTrigger asChild>
                <Button
                  size='icon'
                  variant='ghost'
                  className='size-7'
                  aria-label={t('notes.more')}
                >
                  <Ellipsis />
                </Button>
              </DropdownMenuTrigger>
            </Hint>
            <DropdownMenuContent
              align='end'
              className='w-52 overflow-hidden p-0'
            >
              {!child && (
                <ColorStrip
                  value={color}
                  onPick={(name) => void onPatch(note, { color: name })}
                />
              )}
              <div className='p-1'>
                {note.kind !== 'group' && (
                  <DropdownMenuSub>
                    <DropdownMenuSubTrigger>
                      <FolderInput /> {t('notes.moveTo')}
                    </DropdownMenuSubTrigger>
                    <DropdownMenuSubContent>
                      <DropdownMenuRadioGroup
                        value={note.parent ?? '-'}
                        onValueChange={(v) => void move(v === '-' ? '' : v)}
                      >
                        <DropdownMenuRadioItem value='-'>
                          {t('notes.noGroup')}
                        </DropdownMenuRadioItem>
                        {groups.map((g) => (
                          <DropdownMenuRadioItem key={g.id} value={g.id}>
                            {noteLabel(g)}
                          </DropdownMenuRadioItem>
                        ))}
                      </DropdownMenuRadioGroup>
                    </DropdownMenuSubContent>
                  </DropdownMenuSub>
                )}
                {note.kind !== 'group' && <DropdownMenuSeparator />}
                <DropdownMenuItem
                  variant='destructive'
                  onSelect={() => onDelete(note)}
                >
                  <Trash2 /> {t('notes.delete')}
                </DropdownMenuItem>
              </div>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </TableCell>
    </TableRow>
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
    <Card>
      <CardContent className='grid gap-6 lg:grid-cols-[1fr_280px]'>
        <div className='grid gap-4 sm:grid-cols-2'>
          <div className='space-y-1.5 sm:col-span-2'>
            <Label htmlFor='note-font'>{t('notes.font')}</Label>
            <div className='flex gap-2'>
              <FontPicker
                id='note-font'
                value={s.fontFamily}
                fonts={fonts}
                defaultLabel={defaultSans}
                onChange={(v) => set('fontFamily', v)}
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
            <FontPicker
              id='note-title-font'
              value={s.titleFontFamily}
              fonts={fonts}
              defaultLabel={t('notes.titleFontSame')}
              onChange={(v) => set('titleFontFamily', v)}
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
            <FontPicker
              id='note-mono'
              value={s.monoFamily}
              fonts={fonts}
              defaultLabel={defaultMono}
              onChange={(v) => set('monoFamily', v)}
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
                <Hint key={name} text={tx(`notes.colors.${name}`)} label>
                  <button
                    type='button'
                    aria-pressed={s.color === name}
                    onClick={() => set('color', name)}
                    className={cn(
                      'size-7 rounded-full border',
                      s.color === name && 'ring-2 ring-ring ring-offset-2'
                    )}
                    style={{ background: c.light }}
                  />
                </Hint>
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
