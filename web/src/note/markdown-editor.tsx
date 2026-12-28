import { useEffect, useRef, type CSSProperties } from 'react'
import { Crepe } from '@milkdown/crepe'
import '@milkdown/crepe/theme/common/style.css'
import '@milkdown/crepe/theme/frame.css'
import '@milkdown/crepe/theme/frame-dark.css'
import { defaultMono, defaultSans, type NoteSettings } from '@/lib/notes'
import { host, inWindow } from './host'
import './markdown-editor.css'

function isSafeExternalUrl(url: string): boolean {
  const trimmed = url.trim().toLowerCase()
  return (
    trimmed.startsWith('http://') ||
    trimmed.startsWith('https://') ||
    trimmed.startsWith('mailto:')
  )
}

export function NoteMarkdownEditor({
  noteId,
  value,
  dark,
  settings,
  placeholder,
  onChange,
  onBlur,
}: {
  noteId: string
  value: string
  dark: boolean
  settings?: NoteSettings
  placeholder: string
  onChange: (next: string) => void
  onBlur?: () => void
}) {
  const hostRef = useRef<HTMLDivElement | null>(null)
  const crepeRef = useRef<Crepe | null>(null)
  const readyRef = useRef(false)
  const onChangeRef = useRef(onChange)
  const onBlurRef = useRef(onBlur)
  const valueRef = useRef(value)
  const lastSyncedRef = useRef(value)
  const applyingExternalRef = useRef(false)
  const darkRef = useRef(dark)

  useEffect(() => {
    onChangeRef.current = onChange
    onBlurRef.current = onBlur
    valueRef.current = value
    darkRef.current = dark
  }, [onChange, onBlur, value, dark])

  useEffect(() => {
    const el = hostRef.current
    if (!el) return

    let cancelled = false
    readyRef.current = false
    const initial = valueRef.current
    lastSyncedRef.current = initial

    const crepe = new Crepe({
      root: el,
      defaultValue: initial,
      preserveSource: true,
      theme: darkRef.current ? 'frame-dark' : 'frame',
      features: {
        [Crepe.Feature.CodeMirror]: true,
        [Crepe.Feature.ListItem]: true,
        [Crepe.Feature.LinkTooltip]: true,
        [Crepe.Feature.Cursor]: true,
        [Crepe.Feature.ImageBlock]: true,
        [Crepe.Feature.BlockEdit]: true,
        [Crepe.Feature.Toolbar]: true,
        [Crepe.Feature.Placeholder]: true,
        [Crepe.Feature.Table]: true,
        [Crepe.Feature.Frontmatter]: false,
        [Crepe.Feature.Latex]: false,
        [Crepe.Feature.Mermaid]: false,
        [Crepe.Feature.TopBar]: false,
        [Crepe.Feature.AI]: false,
        [Crepe.Feature.Mdx]: false,
      },
      featureConfigs: {
        [Crepe.Feature.Placeholder]: {
          text: placeholder,
          mode: 'block',
        },
        [Crepe.Feature.LinkTooltip]: {
          inputPlaceholder: '粘贴或输入链接地址...',
          copyLabel: '复制链接',
          editLabel: '编辑链接',
          removeLabel: '移除链接',
          confirmLabel: '确认',
        },
      },
    })

    crepe.on((listener) => {
      listener.markdownUpdated((_ctx, markdown, prevMarkdown) => {
        if (cancelled || applyingExternalRef.current) return
        if (markdown === prevMarkdown || markdown === lastSyncedRef.current)
          return
        lastSyncedRef.current = markdown
        onChangeRef.current(markdown)
      })
      listener.blur(() => {
        onBlurRef.current?.()
      })
    })

    crepeRef.current = crepe

    void crepe.create().then(() => {
      if (cancelled) {
        void crepe.destroy()
        return
      }
      readyRef.current = true
      const latest = valueRef.current
      if (latest !== lastSyncedRef.current) {
        applyingExternalRef.current = true
        try {
          crepe.setMarkdown(latest)
          lastSyncedRef.current = latest
        } finally {
          applyingExternalRef.current = false
        }
      }
    })

    const handleClick = (event: MouseEvent) => {
      if (event.altKey || event.shiftKey) return
      const target = event.target as HTMLElement | null
      if (!target) return
      if (target.closest('.milkdown-link-preview, .milkdown-link-edit')) return
      const anchor = target.closest(
        '.ProseMirror a[href]'
      ) as HTMLAnchorElement | null
      if (!anchor) return
      const sel = window.getSelection()
      if (sel && !sel.isCollapsed) return
      const href = anchor.getAttribute('href') ?? ''
      if (!isSafeExternalUrl(href)) return
      event.preventDefault()
      event.stopPropagation()
      if (inWindow) {
        host({ t: 'open', url: href })
      } else {
        window.open(href, '_blank', 'noopener,noreferrer')
      }
    }

    el.addEventListener('click', handleClick)

    return () => {
      cancelled = true
      readyRef.current = false
      el.removeEventListener('click', handleClick)
      if (crepeRef.current === crepe) {
        crepeRef.current = null
      }
      void crepe.destroy()
    }
  }, [noteId, placeholder])

  useEffect(() => {
    const crepe = crepeRef.current
    if (!crepe || !readyRef.current) return
    if (value === lastSyncedRef.current) return
    try {
      if (crepe.getMarkdown() === value) {
        lastSyncedRef.current = value
        return
      }
      applyingExternalRef.current = true
      crepe.setMarkdown(value)
      lastSyncedRef.current = value
    } finally {
      applyingExternalRef.current = false
    }
  }, [value])

  useEffect(() => {
    const crepe = crepeRef.current
    if (!crepe || !readyRef.current) return
    crepe.setTheme(dark ? 'frame-dark' : 'frame')
  }, [dark])

  const style = {
    '--crepe-base-font-size': `${settings?.fontSize ?? 14}px`,
    '--crepe-font-default': settings?.fontFamily || defaultSans,
    '--crepe-font-title': settings?.fontFamily || defaultSans,
    '--crepe-font-code': settings?.monoFamily || defaultMono,
    '--fdsync-note-line-height': String(settings?.lineHeight ?? 1.55),
  } as CSSProperties

  return (
    <div
      ref={hostRef}
      className='fdsync-crepe'
      style={style}
      spellCheck={false}
    />
  )
}
