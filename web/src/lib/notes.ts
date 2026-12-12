// Sticky notes: types and API shared by the note windows (note.html) and
// the panel's notes page. The server is internal/server/notes*.go.
import { tx } from '@/i18n'
import { ApiError, getCsrf } from '@/api/client'

export type NoteKind = 'text' | 'images' | 'group'
export type NoteView = 'plain' | 'markdown' | 'html'

export type NoteImage = {
  id: string
  width: number
  height: number
  size: number
}

export type Note = {
  id: string
  kind: NoteKind
  title?: string
  view?: NoteView
  text?: string
  parent?: string
  children?: string[]
  images?: NoteImage[]
  private?: boolean // hidden from clients (eye button)
  assigned?: boolean // clients may write it (assign button)
  origin: string // "windows" | "wsl:<device>"
  originName?: string
  created: string
  updated: string
  rev: number
  size: number
  preview?: string
  // the window
  open?: boolean
  topmost?: boolean
  color?: string
}

export type NoteSettings = {
  fontFamily: string
  monoFamily: string
  titleFontFamily: string // "" = fontFamily
  titleFontSize: number
  fontSize: number
  lineHeight: number
  theme: 'system' | 'light' | 'dark'
  color: string
  view: NoteView
  width: number
  height: number
  topmost: boolean
  clientRead: boolean
  clientWrite: boolean
}

/** Note colors (the same as noteColors in internal/server/notes.go). */
export const noteColors: Record<string, { light: string; dark: string }> = {
  yellow: { light: '#fff6bf', dark: '#3b3720' },
  green: { light: '#dcf3d2', dark: '#243425' },
  blue: { light: '#d7eafc', dark: '#1f2f3f' },
  pink: { light: '#fbdcea', dark: '#3b2430' },
  purple: { light: '#e8dffa', dark: '#2e2640' },
  gray: { light: '#ececec', dark: '#2b2b2b' },
}

export const noteViews: NoteView[] = ['plain', 'markdown', 'html']

export const defaultSans =
  '"Segoe UI Variable Text", "Segoe UI", "Microsoft YaHei UI", system-ui, sans-serif'
export const defaultMono =
  '"Cascadia Mono", Consolas, "JetBrains Mono Variable", monospace'

/** This page, so it can ignore the events its own changes cause. */
export const editorId = Math.random().toString(36).slice(2)

async function send(
  method: string,
  path: string,
  body?: BodyInit,
  type?: string
): Promise<Response> {
  const headers: Record<string, string> = { 'X-Fdsync-Editor': editorId }
  if (type) headers['Content-Type'] = type
  const csrf = getCsrf()
  if (method !== 'GET' && csrf) headers['X-CSRF-Token'] = csrf
  const res = await fetch(path, {
    method,
    headers,
    body,
    credentials: 'same-origin',
  })
  if (!res.ok) {
    let msg = res.statusText
    try {
      msg = ((await res.json()) as { error?: string }).error ?? msg
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, msg)
  }
  return res
}

export async function noteApi<T = void>(
  method: string,
  path: string,
  body?: unknown
): Promise<T> {
  const res = await send(
    method,
    path,
    body === undefined ? undefined : JSON.stringify(body),
    body === undefined ? undefined : 'application/json'
  )
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

export const notePath = (id: string) => `/api/notes/${encodeURIComponent(id)}`

export const noteImageURL = (id: string, img: string) =>
  `${notePath(id)}/images/${encodeURIComponent(img)}`

export async function addNoteImage(id: string, blob: Blob): Promise<Note> {
  const res = await send(
    'POST',
    `${notePath(id)}/images`,
    blob,
    blob.type || 'application/octet-stream'
  )
  return (await res.json()) as Note
}

/** A short label: the title, else the first line, else what it holds. */
export function noteLabel(
  n: Note,
  t: (k: string, o?: Record<string, unknown>) => string = tx
): string {
  if (n.title) return n.title
  const text = n.text ?? n.preview ?? ''
  const line = text.split('\n').find((l) => l.trim() !== '')
  if (line) return line.replace(/^#+\s*/, '').slice(0, 60)
  if (n.kind === 'images')
    return t('notes.imagesCount', { count: n.images?.length ?? 0 })
  if (n.kind === 'group') return t('notes.group')
  return t('notes.empty')
}

/**
 * Listens to note changes (server-sent events). onOpen runs whenever the
 * stream (re)connects: the time to load, as events may have been missed.
 */
export function subscribeNotes(
  onEvent: (ev: { ids?: string[]; editor?: string }) => void,
  onError?: () => void,
  onOpen?: () => void
): () => void {
  const es = new EventSource('/api/notes/events')
  if (onOpen) es.onopen = onOpen
  es.onmessage = (m) => {
    try {
      onEvent(
        JSON.parse(m.data as string) as { ids?: string[]; editor?: string }
      )
    } catch {
      /* ignore */
    }
  }
  if (onError) es.onerror = onError
  return () => es.close()
}
