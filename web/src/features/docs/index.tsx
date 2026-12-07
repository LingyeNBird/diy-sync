// Docs: what every fdsync command does, for users. The text is data
// (content.zh.ts / content.en.ts), the diagrams are SVG (diagrams.tsx).
import { useEffect, useState, type MouseEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { PageShell } from '@/components/page-shell'
import { commandAnchors } from './anchors'
import { docEn } from './content.en'
import { docZh } from './content.zh'
import { SectionView } from './render'

function jump(id: string) {
  const el = document.getElementById(id)
  if (!el) return
  el.scrollIntoView({ behavior: 'smooth', block: 'start' })
  history.replaceState(history.state, '', `#${id}`)
}

/** In-page links (#id) scroll instead of going through the router. */
function onLinkClick(e: MouseEvent) {
  const a = (e.target as HTMLElement).closest('a')
  const href = a?.getAttribute('href')
  if (!href?.startsWith('#')) return
  e.preventDefault()
  jump(href.slice(1))
}

export function Docs() {
  const { t, i18n } = useTranslation()
  const doc = i18n.language === 'zh-CN' ? docZh : docEn
  const [active, setActive] = useState(doc.sections[0].id)

  // The section nearest the top of the window is the current one.
  useEffect(() => {
    const els = doc.sections
      .map((s) => document.getElementById(s.id))
      .filter((e): e is HTMLElement => !!e)
    const obs = new IntersectionObserver(
      (entries) => {
        const seen = entries.filter((e) => e.isIntersecting)
        if (seen.length > 0) {
          seen.sort(
            (a, b) => a.boundingClientRect.top - b.boundingClientRect.top
          )
          setActive(seen[0].target.id)
        }
      },
      { rootMargin: '-80px 0px -65% 0px' }
    )
    els.forEach((e) => obs.observe(e))
    return () => obs.disconnect()
  }, [doc])

  // Opened with #section: go there once the page is drawn.
  useEffect(() => {
    const id = decodeURIComponent(location.hash.slice(1))
    if (id)
      requestAnimationFrame(() => document.getElementById(id)?.scrollIntoView())
  }, [])

  return (
    <PageShell title={t('docs.title')} description={t('docs.description')}>
      <div
        className='grid gap-10 lg:grid-cols-[13rem_minmax(0,1fr)]'
        onClick={onLinkClick}
      >
        <nav className='hidden lg:block' aria-label={t('docs.contents')}>
          <div className='sticky top-20 max-h-[calc(100vh-6rem)] space-y-1 overflow-y-auto pe-1'>
            <div className='mb-2 text-xs font-semibold tracking-wide text-muted-foreground uppercase'>
              {t('docs.contents')}
            </div>
            {doc.sections.map((s) => (
              <div key={s.id}>
                <a
                  href={`#${s.id}`}
                  className={cn(
                    'block rounded-md px-2 py-1 text-sm transition-colors hover:bg-accent',
                    active === s.id
                      ? 'bg-accent font-medium text-foreground'
                      : 'text-muted-foreground'
                  )}
                >
                  {s.title}
                </a>
                {/* The commands of the section being read. */}
                {active === s.id && (
                  <div className='my-1 ms-3 space-y-0.5 border-s ps-2'>
                    {commandAnchors(s).map((a) => (
                      <a
                        key={a.id}
                        href={`#${a.id}`}
                        className='block truncate rounded px-2 py-0.5 font-mono text-xs text-muted-foreground hover:bg-accent hover:text-foreground'
                      >
                        {a.label}
                      </a>
                    ))}
                  </div>
                )}
              </div>
            ))}
          </div>
        </nav>
        <article className='max-w-3xl min-w-0 space-y-12 pb-24'>
          <nav
            className='flex flex-wrap gap-2 lg:hidden'
            aria-label={t('docs.contents')}
          >
            {doc.sections.map((s) => (
              <a
                key={s.id}
                href={`#${s.id}`}
                className='rounded-full border px-3 py-1 text-xs hover:bg-accent'
              >
                {s.title}
              </a>
            ))}
          </nav>
          {doc.sections.map((s) => (
            <SectionView key={s.id} s={s} />
          ))}
        </article>
      </div>
    </PageShell>
  )
}
