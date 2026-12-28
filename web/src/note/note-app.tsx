import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { tx } from '@/i18n'
import {
  Check,
  ChevronLeft,
  ChevronRight,
  Code,
  Crosshair,
  Ellipsis,
  EyeOff,
  FileText,
  Grid2x2,
  Layers,
  Pin,
  Plus,
  Trash2,
  Type,
  X,
  Image as ImageIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { ApiError, setCsrf } from '@/api/client'
import {
  addNoteImage,
  defaultMono,
  defaultSans,
  editorId,
  type Note,
  type NoteKind,
  noteApi,
  noteColors,
  noteImageURL,
  noteLabel,
  notePath,
  type NoteSettings,
  type NoteView,
  noteViews,
  subscribeNotes,
} from '@/lib/notes'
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
import { Hint } from '@/components/hint'
import { type Confirm, useConfirm } from './confirm'
import { host, inWindow } from './host'
import { NoteMarkdownEditor } from './markdown-editor'

type Loaded = { note: Note; items: Note[] }

const noteId = new URLSearchParams(window.location.search).get('id') ?? ''

function useDark(settings?: NoteSettings): boolean {
  const query = useMemo(
    () => window.matchMedia('(prefers-color-scheme: dark)'),
    []
  )
  const [systemDark, setSystemDark] = useState(query.matches)
  useEffect(() => {
    const on = () => setSystemDark(query.matches)
    query.addEventListener('change', on)
    return () => query.removeEventListener('change', on)
  }, [query])
  const dark =
    settings?.theme === 'dark' || (settings?.theme !== 'light' && systemDark)
  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark)
    document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
  }, [dark])
  return dark
}

/** The first image in a paste or drop. */
function imageFile(data: DataTransfer | null): File | undefined {
  if (!data) return undefined
  for (const it of Array.from(data.items)) {
    if (it.kind === 'file' && it.type.startsWith('image/')) {
      const f = it.getAsFile()
      if (f) return f
    }
  }
  return undefined
}

/** Can this note take images (an image note, or an empty text note)? */
const takesImages = (n?: Note) =>
  !!n && (n.kind === 'images' || (n.kind === 'text' && !(n.text ?? '').trim()))

export function NoteApp() {
  const { t, i18n } = useTranslation()
  const [settings, setSettings] = useState<NoteSettings>()
  const [data, setData] = useState<Loaded>()
  const [gone, setGone] = useState(false)
  const [error, setError] = useState<string>()
  const [active, setActive] = useState<string | undefined>(
    () => localStorage.getItem(`fdsync-note-tab-${noteId}`) ?? undefined
  )
  const dark = useDark(settings)
  const ids = useRef(new Set<string>())

  const fail = useCallback((e: unknown) => {
    if (e instanceof ApiError && e.status === 401) {
      host({ t: 'reauth' })
      return
    }
    setError(e instanceof Error ? e.message : String(e))
    window.setTimeout(() => setError(undefined), 4000)
  }, [])

  const loadSettings = useCallback(async () => {
    try {
      const s = await noteApi<{ csrf: string; settings: NoteSettings }>(
        'GET',
        '/api/notes/session'
      )
      setCsrf(s.csrf)
      setSettings(s.settings)
    } catch (e) {
      fail(e)
    }
  }, [fail])

  const load = useCallback(async () => {
    try {
      const d = await noteApi<Loaded>('GET', notePath(noteId))
      ids.current = new Set([d.note.id, ...d.items.map((i) => i.id)])
      setData(d)
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) setGone(true)
      else fail(e)
    }
  }, [fail])

  // Changes from elsewhere (another window, the panel, a client).
  useEffect(() => {
    let timer = 0
    return subscribeNotes(
      (ev) => {
        if (ev.ids?.includes('*settings')) void loadSettings()
        if (ev.editor === editorId) return
        if (ev.ids?.some((x) => ids.current.has(x))) {
          window.clearTimeout(timer)
          timer = window.setTimeout(() => void load(), 80)
        }
      },
      () => {
        // The stream broke: was it the session?
        void fetch('/api/notes/session', { credentials: 'same-origin' }).then(
          (r) => {
            if (r.status === 401) host({ t: 'reauth' })
          }
        )
      },
      () => void loadSettings().then(load) // (re)connected: load everything
    )
  }, [load, loadSettings])

  useEffect(() => {
    document.title = data ? noteLabel(data.note) : 'fdsync note'
  }, [data, t, i18n.language])

  const patch = useCallback(
    async (id: string, body: Record<string, unknown>) => {
      try {
        const n = await noteApi<Note>('PATCH', notePath(id), body)
        setData((d) => {
          if (!d) return d
          if (d.note.id === n.id) return { ...d, note: n }
          return { ...d, items: d.items.map((i) => (i.id === n.id ? n : i)) }
        })
        return n
      } catch (e) {
        fail(e)
        return undefined
      }
    },
    [fail]
  )

  const addImage = useCallback(
    async (id: string, file: Blob) => {
      try {
        await addNoteImage(id, file)
        await load()
      } catch (e) {
        fail(e)
      }
    },
    [fail, load]
  )

  const note = data?.note
  const items = data?.items ?? []
  const current =
    note?.kind === 'group'
      ? (items.find((i) => i.id === active) ?? items[0])
      : note

  // Paste or drop an image into an image note (or an empty text note).
  useEffect(() => {
    const onPaste = (e: ClipboardEvent) => {
      const f = imageFile(e.clipboardData)
      if (f && current && takesImages(current)) {
        e.preventDefault()
        void addImage(current.id, f)
      }
    }
    const onDragOver = (e: DragEvent) => e.preventDefault() // never navigate to a dropped file
    const onDrop = (e: DragEvent) => {
      e.preventDefault()
      const files = Array.from(e.dataTransfer?.files ?? []).filter((f) =>
        f.type.startsWith('image/')
      )
      if (current && files.length && takesImages(current)) {
        void (async () => {
          for (const f of files) await addImage(current.id, f)
        })()
      }
    }
    document.addEventListener('paste', onPaste)
    document.addEventListener('dragover', onDragOver)
    document.addEventListener('drop', onDrop)
    return () => {
      document.removeEventListener('paste', onPaste)
      document.removeEventListener('dragover', onDragOver)
      document.removeEventListener('drop', onDrop)
    }
  }, [addImage, current])

  const pick = (id: string) => {
    setActive(id)
    localStorage.setItem(`fdsync-note-tab-${noteId}`, id)
  }

  // A new note on the desktop, next to this one (it takes the keyboard).
  const newNote = async (kind: NoteKind) => {
    try {
      await noteApi<Note>('POST', '/api/notes', { kind, near: noteId })
    } catch (e) {
      fail(e)
    }
  }

  // Delete for good, after asking (a group goes with its notes). The
  // window of a deleted note closes; a group shows its other notes.
  const [confirm, confirmDialog] = useConfirm()
  const remove = async (n: Note) => {
    const ask =
      n.kind === 'group'
        ? t('notes.deleteGroupConfirm', { count: n.children?.length ?? 0 })
        : t('notes.deleteConfirm')
    if (!(await confirm(ask, t('notes.delete')))) return
    try {
      await noteApi('DELETE', notePath(n.id))
      if (n.id !== noteId) await load()
    } catch (e) {
      fail(e)
    }
  }

  const addToGroup = async () => {
    if (!note) return
    try {
      const n = await noteApi<Note>('POST', '/api/notes', { parent: note.id })
      await load()
      pick(n.id)
    } catch (e) {
      fail(e)
    }
  }

  const palette =
    noteColors[note?.color ?? settings?.color ?? 'yellow'] ?? noteColors.yellow
  const bg = dark ? palette.dark : palette.light
  const style: React.CSSProperties = {
    background: bg,
    color: dark ? '#ececec' : '#1d1d1d',
    fontFamily: settings?.fontFamily || defaultSans,
    fontSize: settings?.fontSize ?? 14,
    lineHeight: settings?.lineHeight ?? 1.5,
  }

  return (
    <div
      className='relative flex h-svh flex-col overflow-hidden border border-black/10 dark:border-white/10'
      style={style}
    >
      {inWindow && <ResizeEdges />}
      {note ? (
        <>
          <Header
            note={note}
            settings={settings}
            dark={dark}
            onPatch={patch}
            onNew={(kind) => void newNote(kind)}
            onDelete={() => void remove(note)}
            draggable
          />
          {note.kind === 'group' && (
            <div className='flex shrink-0 items-end gap-0.5 overflow-x-auto border-b border-black/10 px-1 text-xs dark:border-white/10'>
              {items.map((i) => (
                <button
                  key={i.id}
                  type='button'
                  onClick={() => pick(i.id)}
                  className={cn(
                    'max-w-36 shrink-0 truncate rounded-t px-2 py-1 opacity-60 hover:opacity-100',
                    i.id === current?.id &&
                      'bg-black/8 font-medium opacity-100 dark:bg-white/10'
                  )}
                >
                  {noteLabel(i)}
                </button>
              ))}
              <Hint text={t('notes.addToGroup')} label>
                <Button
                  variant='ghost'
                  size='icon'
                  className='size-6 shrink-0 [&_svg]:size-3.5'
                  onClick={() => void addToGroup()}
                >
                  <Plus />
                </Button>
              </Hint>
            </div>
          )}
          {note.kind === 'group' && current && (
            <Header
              note={current}
              settings={settings}
              dark={dark}
              onPatch={patch}
              onDelete={() => void remove(current)}
              child
            />
          )}
          {current ? (
            <Body
              key={current.id}
              note={current}
              settings={settings}
              dark={dark}
              bg={bg}
              onPatch={patch}
              onAddImage={addImage}
              confirm={confirm}
            />
          ) : (
            <div className='flex flex-1 items-center justify-center p-4 text-center text-xs opacity-60'>
              {t('notes.emptyGroup')}
            </div>
          )}
        </>
      ) : (
        <div className='flex flex-1 items-center justify-center p-4 text-xs opacity-60'>
          {gone ? t('notes.gone') : ''}
        </div>
      )}
      {error && (
        <div className='absolute inset-x-2 bottom-2 rounded bg-rose-600/90 px-2 py-1 text-xs text-white shadow'>
          {error}
        </div>
      )}
      {confirmDialog}
    </div>
  )
}

// ---------------------------------------------------------------- header

const viewIcons: Record<NoteView, React.ElementType> = {
  plain: Type,
  markdown: FileText,
  html: Code,
}

function IconButton({
  title,
  on,
  disabled,
  onClick,
  children,
}: {
  title: string
  on?: boolean
  disabled?: boolean
  onClick: () => void
  children: React.ReactNode
}) {
  const button = (
    <Button
      variant='ghost'
      size='icon'
      aria-label={title}
      aria-pressed={on}
      disabled={disabled}
      onClick={onClick}
      className={cn(
        iconButtonClass,
        on && 'bg-black/10 opacity-100 dark:bg-white/15',
        disabled && 'opacity-25'
      )}
    >
      {children}
    </Button>
  )
  // A disabled button gets no pointer events: its hint (why it is
  // disabled) goes on a wrapper.
  return (
    <Hint text={title}>
      {disabled ? <span className='inline-flex'>{button}</span> : button}
    </Hint>
  )
}

const iconButtonClass =
  'size-6 shrink-0 rounded text-current opacity-60 hover:bg-black/8 hover:opacity-100 dark:hover:bg-white/10 [&_svg]:size-3.5'

/**
 * The title bar: + (a new note), the title (double-click to rename), and the
 * buttons; colour, keep on top and hide from clients are in the ⋯ menu. A
 * note in a group has its own row, without + and colours, with keep on top
 * and close disabled: the group owns the window.
 */
function Header({
  note,
  settings,
  dark,
  onPatch,
  onNew,
  onDelete,
  draggable,
  child,
}: {
  note: Note
  settings?: NoteSettings
  dark: boolean
  onPatch: (
    id: string,
    body: Record<string, unknown>
  ) => Promise<Note | undefined>
  onNew?: (kind: NoteKind) => void
  onDelete: () => void
  draggable?: boolean
  child?: boolean
}) {
  const { t } = useTranslation()
  const [renaming, setRenaming] = useState(false)
  const down = useRef<{ x: number; y: number } | null>(null)

  // Drag the window once the mouse moves (a click or double-click stays a click).
  const onMouseDown = (e: React.MouseEvent) => {
    if (
      !draggable ||
      e.button !== 0 ||
      (e.target as HTMLElement).closest('button,input')
    )
      return
    down.current = { x: e.screenX, y: e.screenY }
  }
  const onMouseMove = (e: React.MouseEvent) => {
    const d = down.current
    if (
      d &&
      e.buttons === 1 &&
      Math.abs(e.screenX - d.x) + Math.abs(e.screenY - d.y) > 3
    ) {
      down.current = null
      host({ t: 'drag' })
    }
  }

  const view = note.view ?? 'plain'
  const ViewIcon = viewIcons[view]
  const nextView = noteViews[(noteViews.indexOf(view) + 1) % noteViews.length]
  const managed = t('notes.managedByGroup')
  const titleSize = (settings?.titleFontSize ?? 15) - (child ? 1 : 0)
  const titleStyle: React.CSSProperties = {
    fontFamily:
      settings?.titleFontFamily || settings?.fontFamily || defaultSans,
    fontSize: titleSize,
    lineHeight: 1.3,
  }
  const color = note.color ?? settings?.color ?? 'yellow'

  return (
    <div
      className={cn(
        'flex shrink-0 items-center gap-0.5 py-1 ps-1 pe-1 select-none',
        child && 'bg-black/4 ps-2 dark:bg-white/5'
      )}
      onMouseDown={onMouseDown}
      onMouseMove={onMouseMove}
      onMouseUp={() => (down.current = null)}
    >
      {onNew && (
        <DropdownMenu modal={false}>
          <Hint text={t('notes.newFromNote')}>
            <DropdownMenuTrigger asChild>
              <Button
                variant='ghost'
                size='icon'
                aria-label={t('notes.newFromNote')}
                className={iconButtonClass}
              >
                <Plus />
              </Button>
            </DropdownMenuTrigger>
          </Hint>
          <DropdownMenuContent
            align='start'
            className='w-44'
            onCloseAutoFocus={(e) => e.preventDefault()}
          >
            <DropdownMenuItem onSelect={() => onNew('text')}>
              <Type /> {t('notes.newText')}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onNew('images')}>
              <ImageIcon /> {t('notes.newImages')}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onNew('group')}>
              <Layers /> {t('notes.newGroupItem')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {renaming ? (
        <input
          autoFocus
          defaultValue={note.title ?? ''}
          placeholder={t('notes.titlePlaceholder')}
          className='min-w-0 flex-1 rounded bg-black/5 px-1 font-semibold outline-none dark:bg-white/10'
          style={titleStyle}
          onBlur={(e) => {
            setRenaming(false)
            if (e.target.value !== (note.title ?? ''))
              void onPatch(note.id, { title: e.target.value })
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') e.currentTarget.blur()
            if (e.key === 'Escape') {
              e.currentTarget.value = note.title ?? ''
              e.currentTarget.blur()
            }
          }}
        />
      ) : (
        <Hint text={t('notes.renameHint')}>
          <span
            className={cn(
              'min-w-0 flex-1 truncate px-1 font-semibold',
              !note.title && 'font-normal opacity-40'
            )}
            style={titleStyle}
            onDoubleClick={() => setRenaming(true)}
          >
            {note.title || (child ? '' : t('notes.untitled'))}
          </span>
        </Hint>
      )}
      {note.kind === 'text' && (
        <IconButton
          title={t('notes.viewSwitch', {
            view: tx(`notes.views.${view}`),
            next: tx(`notes.views.${nextView}`),
          })}
          onClick={() => void onPatch(note.id, { view: nextView })}
        >
          <ViewIcon />
        </IconButton>
      )}
      <IconButton
        title={note.assigned ? t('notes.assignedOn') : t('notes.assignedOff')}
        on={note.assigned}
        onClick={() => void onPatch(note.id, { assigned: !note.assigned })}
      >
        <Crosshair />
      </IconButton>
      <DropdownMenu modal={false}>
        <Hint text={t('notes.more')}>
          <DropdownMenuTrigger asChild>
            <Button
              variant='ghost'
              size='icon'
              aria-label={t('notes.more')}
              className={iconButtonClass}
            >
              <Ellipsis />
            </Button>
          </DropdownMenuTrigger>
        </Hint>
        <DropdownMenuContent
          align='end'
          className='w-56 overflow-hidden p-0'
          onCloseAutoFocus={(e) => e.preventDefault()}
        >
          {!child && (
            <div
              className='flex'
              role='radiogroup'
              aria-label={t('notes.color')}
            >
              {Object.entries(noteColors).map(([name, c]) => (
                <Hint key={name} text={tx(`notes.colors.${name}`)} label>
                  <button
                    type='button'
                    role='radio'
                    aria-checked={color === name}
                    onClick={() => void onPatch(note.id, { color: name })}
                    className='flex h-9 flex-1 items-center justify-center text-black/70 hover:brightness-95 dark:text-white/80 dark:hover:brightness-125'
                    style={{ background: dark ? c.dark : c.light }}
                  >
                    {color === name && <Check className='size-4' />}
                  </button>
                </Hint>
              ))}
            </div>
          )}
          <div className='p-1'>
            <DropdownMenuCheckboxItem
              checked={!child && !!note.topmost}
              disabled={child}
              onCheckedChange={(v) => void onPatch(note.id, { topmost: v })}
            >
              <Pin /> {child ? managed : t('notes.keepOnTop')}
            </DropdownMenuCheckboxItem>
            <DropdownMenuCheckboxItem
              checked={!!note.private}
              onCheckedChange={(v) => void onPatch(note.id, { private: v })}
            >
              <EyeOff /> {t('notes.hideFromClients')}
            </DropdownMenuCheckboxItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant='destructive' onSelect={onDelete}>
              <Trash2 /> {t('notes.delete')}
            </DropdownMenuItem>
          </div>
        </DropdownMenuContent>
      </DropdownMenu>
      <IconButton
        title={child ? managed : t('notes.close')}
        disabled={child}
        onClick={() => void onPatch(note.id, { open: false })}
      >
        <X />
      </IconButton>
    </div>
  )
}

// ---------------------------------------------------------------- content

function Body({
  note,
  settings,
  dark,
  bg,
  onPatch,
  onAddImage,
  confirm,
}: {
  note: Note
  settings?: NoteSettings
  dark: boolean
  bg: string
  onPatch: (
    id: string,
    body: Record<string, unknown>
  ) => Promise<Note | undefined>
  onAddImage: (id: string, file: Blob) => Promise<void>
  confirm: Confirm
}) {
  if (note.kind === 'images')
    return (
      <ImagesBody
        note={note}
        onPatch={onPatch}
        onAddImage={onAddImage}
        confirm={confirm}
      />
    )
  return (
    <TextBody
      note={note}
      settings={settings}
      dark={dark}
      bg={bg}
      onPatch={onPatch}
      onAddImage={onAddImage}
    />
  )
}

/** Plain text is edited right in place; Markdown and HTML show rendered. */
function TextBody({
  note,
  settings,
  dark,
  bg,
  onPatch,
  onAddImage,
}: {
  note: Note
  settings?: NoteSettings
  dark: boolean
  bg: string
  onPatch: (
    id: string,
    body: Record<string, unknown>
  ) => Promise<Note | undefined>
  onAddImage: (id: string, file: Blob) => Promise<void>
}) {
  const { t } = useTranslation()
  const [text, setText] = useState(note.text ?? '')
  const edits = useRef(0) // local edits not saved yet
  const timer = useRef(0)
  const latest = useRef(text)

  // Take the server's text unless we have unsaved edits (ours win then).
  useEffect(() => {
    if (edits.current === 0) {
      setText(note.text ?? '')
      latest.current = note.text ?? ''
    }
  }, [note.text, note.rev])

  const save = useCallback(async () => {
    window.clearTimeout(timer.current)
    const n = edits.current
    if (n === 0) return
    await onPatch(note.id, { text: latest.current })
    if (edits.current === n) edits.current = 0
  }, [note.id, onPatch])

  useEffect(() => () => void save(), [save]) // switching tabs or closing: don't lose the last keystrokes

  const change = (v: string) => {
    setText(v)
    latest.current = v
    edits.current++
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => void save(), 400)
  }

  const view = note.view ?? 'plain'
  if (view === 'plain') {
    return (
      <textarea
        className='min-h-0 w-full flex-1 resize-none bg-transparent px-3 pt-1 pb-2 outline-none placeholder:opacity-40'
        style={{ font: 'inherit' }}
        value={text}
        spellCheck={false}
        placeholder={t('notes.placeholder')}
        autoFocus
        onChange={(e) => change(e.target.value)}
        onBlur={() => void save()}
        onPaste={(e) => {
          const f = imageFile(e.clipboardData)
          if (f && !text.trim()) {
            e.preventDefault()
            e.stopPropagation()
            void onAddImage(note.id, f)
          }
        }}
      />
    )
  }
  if (view === 'markdown') {
    return (
      <NoteMarkdownEditor
        noteId={note.id}
        value={text}
        dark={dark}
        settings={settings}
        placeholder={t('notes.placeholder')}
        onChange={change}
        onBlur={() => void save()}
      />
    )
  }
  return (
    <Rendered text={text} settings={settings} dark={dark} bg={bg} />
  )
}

/**
 * HTML, rendered in a sandboxed frame: no scripts, no access to
 * this page or the panel (a note's HTML may come from a client). Links open
 * in the browser (the window turns new-window requests into that).
 */
function Rendered({
  text,
  settings,
  dark,
  bg,
}: {
  text: string
  settings?: NoteSettings
  dark: boolean
  bg: string
}) {
  const doc = useMemo(() => {
    const body = text
    const fg = dark ? '#ececec' : '#1d1d1d'
    const line = dark ? 'rgba(255,255,255,.15)' : 'rgba(0,0,0,.12)'
    // The panel's scrollbar (styles/index.css: thin, the theme's --border),
    // which doesn't reach into the iframe's own document.
    const sans = settings?.fontFamily || defaultSans
    const mono = settings?.monoFamily || defaultMono
    return `<!doctype html><html><head><meta charset="utf-8"><base target="_blank"><style>
:root{color-scheme:${dark ? 'dark' : 'light'}}
*{scrollbar-width:thin;scrollbar-color:${dark ? 'oklch(1 0 0 / 10%)' : 'oklch(0.929 0.013 255.508)'} transparent}
html,body{margin:0;background:${bg};color:${fg}}
body{padding:4px 12px 10px;font-family:${sans};font-size:${settings?.fontSize ?? 14}px;line-height:${settings?.lineHeight ?? 1.5};overflow-wrap:anywhere}
h1,h2,h3,h4{line-height:1.25;margin:.6em 0 .35em}h1{font-size:1.4em}h2{font-size:1.2em}h3{font-size:1.05em}
p,ul,ol,pre,blockquote,table{margin:.4em 0}ul,ol{padding-inline-start:1.4em}
code,pre,kbd{font-family:${mono};font-size:.92em}
code{background:${line};border-radius:3px;padding:0 .25em}
pre{background:${line};border-radius:4px;padding:.5em .7em;overflow:auto}pre code{background:none;padding:0}
blockquote{border-inline-start:3px solid ${line};padding-inline-start:.7em;opacity:.85;margin-inline:0}
table{border-collapse:collapse}th,td{border:1px solid ${line};padding:.15em .5em}
img{max-width:100%}hr{border:0;border-top:1px solid ${line}}
a{color:${dark ? '#8cc4ff' : '#0b57d0'}}
input[type=checkbox]{margin:0 .3em 0 0;vertical-align:-.1em}
li:has(> input[type=checkbox]){list-style:none;margin-inline-start:-1.2em}
</style></head><body>${body}</body></html>`
  }, [bg, dark, settings, text])
  return (
    <iframe
      title='note'
      sandbox='allow-popups allow-popups-to-escape-sandbox'
      srcDoc={doc}
      className='min-h-0 w-full flex-1 border-0'
    />
  )
}

/** One image fills the note; several show as a grid (click one to see it alone). */
function ImagesBody({
  note,
  onPatch,
  onAddImage,
  confirm,
}: {
  note: Note
  onPatch: (
    id: string,
    body: Record<string, unknown>
  ) => Promise<Note | undefined>
  onAddImage: (id: string, file: Blob) => Promise<void>
  confirm: Confirm
}) {
  const { t } = useTranslation()
  const imgs = note.images ?? []
  const [zoom, setZoom] = useState<number | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const one =
    imgs.length === 1 ? 0 : zoom !== null && zoom < imgs.length ? zoom : null

  const remove = async (img: string) => {
    if (!(await confirm(t('notes.deleteImage'), t('notes.removeImage')))) return
    try {
      await noteApi(
        'DELETE',
        `${notePath(note.id)}/images/${encodeURIComponent(img)}`
      )
      setZoom(null)
    } catch {
      /* the window shows it on the next load */
    }
    void onPatch(note.id, {}) // refresh this note
  }

  // A new image note: paste, drop, or pick files.
  if (imgs.length === 0) {
    return (
      <div className='flex min-h-0 flex-1 flex-col items-center justify-center gap-3 p-4 text-center'>
        <ImageIcon className='size-8 opacity-30' />
        <div className='text-sm opacity-60'>{t('notes.imagesEmpty')}</div>
        <Button
          size='sm'
          variant='outline'
          className='border-black/15 bg-transparent hover:bg-black/5 dark:border-white/20 dark:hover:bg-white/10'
          onClick={() => fileInput.current?.click()}
        >
          {t('notes.chooseImages')}
        </Button>
        <input
          ref={fileInput}
          type='file'
          accept='image/png,image/jpeg,image/gif'
          multiple
          hidden
          onChange={(e) => {
            const files = Array.from(e.target.files ?? [])
            e.target.value = ''
            void (async () => {
              for (const f of files) await onAddImage(note.id, f)
            })()
          }}
        />
      </div>
    )
  }

  if (one !== null) {
    const im = imgs[one]
    return (
      <div className='group relative min-h-0 flex-1'>
        <img
          src={noteImageURL(note.id, im.id)}
          alt=''
          draggable={false}
          className='absolute inset-0 size-full object-contain p-1'
        />
        <div className='absolute end-1 top-1 flex gap-0.5 opacity-0 transition-opacity group-hover:opacity-100'>
          {imgs.length > 1 && (
            <IconButton
              title={t('notes.allImages')}
              onClick={() => setZoom(null)}
            >
              <Grid2x2 />
            </IconButton>
          )}
          <IconButton
            title={t('notes.removeImage')}
            onClick={() => void remove(im.id)}
          >
            <X />
          </IconButton>
        </div>
        {imgs.length > 1 && (
          <>
            <div className='absolute start-1 top-1/2 -translate-y-1/2'>
              <IconButton
                title={t('notes.prev')}
                disabled={one === 0}
                onClick={() => setZoom(one - 1)}
              >
                <ChevronLeft />
              </IconButton>
            </div>
            <div className='absolute end-1 top-1/2 -translate-y-1/2'>
              <IconButton
                title={t('notes.next')}
                disabled={one === imgs.length - 1}
                onClick={() => setZoom(one + 1)}
              >
                <ChevronRight />
              </IconButton>
            </div>
          </>
        )}
      </div>
    )
  }
  return (
    <div className='grid min-h-0 flex-1 auto-rows-[minmax(90px,1fr)] grid-cols-[repeat(auto-fill,minmax(110px,1fr))] gap-1 overflow-auto p-1'>
      {imgs.map((im, i) => (
        <div
          key={im.id}
          className='group relative overflow-hidden rounded bg-black/5 dark:bg-white/5'
        >
          <Hint text={`${im.width} × ${im.height}`} label>
            <button
              type='button'
              className='size-full'
              onClick={() => setZoom(i)}
            >
              <img
                src={noteImageURL(note.id, im.id)}
                alt=''
                draggable={false}
                className='size-full object-contain'
              />
            </button>
          </Hint>
          <div className='absolute end-0.5 top-0.5 opacity-0 transition-opacity group-hover:opacity-100'>
            <IconButton
              title={t('notes.removeImage')}
              onClick={() => void remove(im.id)}
            >
              <X />
            </IconButton>
          </div>
        </div>
      ))}
    </div>
  )
}

// ---------------------------------------------------------------- window edges

const edges: { edge: string; className: string }[] = [
  { edge: 'n', className: 'inset-x-2 top-0 h-1 cursor-ns-resize' },
  { edge: 's', className: 'inset-x-2 bottom-0 h-1 cursor-ns-resize' },
  { edge: 'w', className: 'inset-y-2 start-0 w-1 cursor-ew-resize' },
  { edge: 'e', className: 'inset-y-2 end-0 w-1 cursor-ew-resize' },
  { edge: 'nw', className: 'start-0 top-0 size-2 cursor-nwse-resize' },
  { edge: 'ne', className: 'end-0 top-0 size-2 cursor-nesw-resize' },
  { edge: 'sw', className: 'bottom-0 start-0 size-2 cursor-nesw-resize' },
  { edge: 'se', className: 'end-0 bottom-0 size-3 cursor-nwse-resize' },
]

/** Invisible grips along the borderless window's edges. */
function ResizeEdges() {
  return (
    <>
      {edges.map((e) => (
        <div
          key={e.edge}
          className={cn('absolute z-50', e.className)}
          onMouseDown={(ev) => {
            if (ev.button === 0) {
              ev.preventDefault()
              host({ t: 'resize', edge: e.edge })
            }
          }}
        />
      ))}
    </>
  )
}
