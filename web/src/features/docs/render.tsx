import { Fragment, useState, type ReactNode } from 'react'
import { Check, Copy, Info, TriangleAlert } from 'lucide-react'
import { cn } from '@/lib/utils'
import { copyText } from '@/features/browser/rows'
import { commandAnchors } from './anchors'
import { Figure } from './diagrams'
import type { Block, Section } from './types'

/** `code`, **bold** and [text](#anchor) inside a line of documentation. */
function Inline({ text }: { text: string }) {
  const parts: ReactNode[] = []
  const re = /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\((#[\w-]+)\)/g
  let last = 0
  for (const m of text.matchAll(re)) {
    const i = m.index
    if (i > last) parts.push(text.slice(last, i))
    if (m[1] !== undefined) {
      parts.push(
        <code
          key={i}
          className='rounded bg-muted px-1 py-0.5 font-mono text-[0.85em] break-words'
        >
          {m[1]}
        </code>
      )
    } else if (m[2] !== undefined) {
      parts.push(
        <strong key={i} className='font-semibold'>
          {m[2]}
        </strong>
      )
    } else {
      parts.push(
        <a
          key={i}
          href={m[4]}
          className='text-primary underline-offset-2 hover:underline'
        >
          {m[3]}
        </a>
      )
    }
    last = i + m[0].length
  }
  if (last < text.length) parts.push(text.slice(last))
  return <>{parts}</>
}

function CopyButton({ text }: { text: string }) {
  const [done, setDone] = useState(false)
  return (
    <button
      type='button'
      aria-label='Copy'
      className='rounded p-1 text-muted-foreground opacity-60 transition hover:bg-accent hover:opacity-100'
      onClick={() =>
        void copyText(text).then(() => {
          setDone(true)
          setTimeout(() => setDone(false), 1500)
        })
      }
    >
      {done ? <Check className='size-3.5' /> : <Copy className='size-3.5' />}
    </button>
  )
}

function Code({ code }: { code: string }) {
  return (
    <div className='group relative rounded-md border bg-muted/50'>
      <pre className='overflow-x-auto px-4 py-3 font-mono text-[13px] leading-relaxed'>
        {code.split('\n').map((line, i) => (
          <div
            key={i}
            className={cn(
              line.trimStart().startsWith('#') && 'text-muted-foreground'
            )}
          >
            {line || ' '}
          </div>
        ))}
      </pre>
      <div className='absolute end-1.5 top-1.5'>
        <CopyButton text={code.replace(/^\s*#.*$\n?/gm, '').trim()} />
      </div>
    </div>
  )
}

function Cmd({
  usage,
  text,
  flags,
  anchor,
}: Extract<Block, { t: 'cmd' }> & { anchor?: string }) {
  return (
    <div id={anchor} className='scroll-mt-20 rounded-lg border'>
      <div className='flex items-start justify-between gap-2 border-b bg-muted/40 px-4 py-2'>
        <code className='font-mono text-[13px] font-medium break-all'>
          {usage}
        </code>
        <CopyButton text={usage} />
      </div>
      <div className='space-y-2 px-4 py-3 text-sm leading-relaxed'>
        {text.map((p, i) => (
          <p key={i}>
            <Inline text={p} />
          </p>
        ))}
        {flags && flags.length > 0 && (
          <dl className='grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 pt-1 text-[13px]'>
            {flags.map(([f, d]) => (
              <Fragment key={f}>
                <dt className='font-mono whitespace-nowrap text-muted-foreground'>
                  {f}
                </dt>
                <dd>
                  <Inline text={d} />
                </dd>
              </Fragment>
            ))}
          </dl>
        )}
      </div>
    </div>
  )
}

function BlockView({ b, anchor }: { b: Block; anchor?: string }) {
  switch (b.t) {
    case 'p':
      return (
        <p className='text-sm leading-relaxed'>
          <Inline text={b.text} />
        </p>
      )
    case 'h3':
      return <h3 className='pt-2 text-base font-semibold'>{b.text}</h3>
    case 'list': {
      const L = b.ordered ? 'ol' : 'ul'
      return (
        <L
          className={cn(
            'space-y-1 ps-5 text-sm leading-relaxed',
            b.ordered ? 'list-decimal' : 'list-disc'
          )}
        >
          {b.items.map((it, i) => (
            <li key={i}>
              <Inline text={it} />
            </li>
          ))}
        </L>
      )
    }
    case 'code':
      return <Code code={b.code} />
    case 'cmd':
      return <Cmd {...b} anchor={anchor} />
    case 'table':
      return (
        <div className='overflow-x-auto rounded-lg border'>
          <table className='w-full text-sm'>
            <thead className='bg-muted/40'>
              <tr>
                {b.head.map((h) => (
                  <th key={h} className='px-3 py-2 text-start font-medium'>
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {b.rows.map((r, i) => (
                <tr key={i} className='border-t align-top'>
                  {r.map((c, j) => (
                    <td key={j} className='px-3 py-2 leading-relaxed'>
                      <Inline text={c} />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )
    case 'fig':
      return (
        <figure className='space-y-2'>
          <div className='overflow-x-auto rounded-lg border bg-card p-3'>
            <Figure id={b.fig} />
          </div>
          {b.caption && (
            <figcaption className='text-center text-xs text-muted-foreground'>
              <Inline text={b.caption} />
            </figcaption>
          )}
        </figure>
      )
    case 'note': {
      const warn = b.tone === 'warn'
      const Icon = warn ? TriangleAlert : Info
      return (
        <div
          className={cn(
            'flex gap-2.5 rounded-lg border px-4 py-3 text-sm leading-relaxed',
            warn
              ? 'border-amber-500/40 bg-amber-500/5'
              : 'border-sky-500/30 bg-sky-500/5'
          )}
        >
          <Icon
            className={cn(
              'mt-0.5 size-4 shrink-0',
              warn
                ? 'text-amber-600 dark:text-amber-400'
                : 'text-sky-600 dark:text-sky-400'
            )}
          />
          <div>
            <Inline text={b.text} />
          </div>
        </div>
      )
    }
  }
}

export function SectionView({ s }: { s: Section }) {
  const anchors = new Map(commandAnchors(s).map((a) => [a.index, a.id]))
  return (
    <section id={s.id} className='scroll-mt-20 space-y-4'>
      <h2 className='border-b pb-2 text-xl font-semibold tracking-tight'>
        <a href={`#${s.id}`} className='hover:underline'>
          {s.title}
        </a>
      </h2>
      {s.intro && (
        <p className='text-sm leading-relaxed text-muted-foreground'>
          <Inline text={s.intro} />
        </p>
      )}
      {s.blocks.map((b, i) => (
        <BlockView key={i} b={b} anchor={anchors.get(i)} />
      ))}
    </section>
  )
}
