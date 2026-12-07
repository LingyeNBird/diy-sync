// The user documentation (Docs page) is data: one Doc per language, rendered
// by render.tsx. Text supports `code`, **bold** and [links](#section-id).

export type FigId =
  | 'architecture'
  | 'clip'
  | 'adopt'
  | 'how-git-runs'
  | 'lifecycle'
  | 'drop'
  | 'config'
  | 'credentials'
  | 'clone-local'

export type Block =
  | { t: 'p'; text: string }
  | { t: 'h3'; text: string }
  | { t: 'list'; items: string[]; ordered?: boolean }
  /** A shell snippet, with a copy button. */
  | { t: 'code'; code: string }
  /** One command: its usage line, what it does, and its options. */
  | { t: 'cmd'; usage: string; text: string[]; flags?: [string, string][] }
  | { t: 'table'; head: string[]; rows: string[][] }
  | { t: 'fig'; fig: FigId; caption?: string }
  | { t: 'note'; text: string; tone?: 'info' | 'warn' }

export type Section = {
  id: string
  title: string
  intro?: string
  blocks: Block[]
}

export type Doc = { sections: Section[] }
