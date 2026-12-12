import { useEffect } from 'react'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Hint } from '@/components/hint'

/**
 * "21–40 / 134" with previous / next buttons, for lists that fill the
 * viewport one page at a time instead of scrolling. PageUp / PageDown
 * turn the page too, unless focus is in a text field.
 */
export function Pager({
  page,
  pages,
  from,
  to,
  total,
  onPage,
}: {
  /** zero-based */
  page: number
  pages: number
  /** one-based range of the items shown */
  from: number
  to: number
  total: number
  onPage: (page: number) => void
}) {
  const { t } = useTranslation()
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'PageDown' && e.key !== 'PageUp') return
      const el = e.target as HTMLElement | null
      if (el?.closest('input, textarea, [contenteditable=true], [role=dialog]'))
        return
      e.preventDefault()
      onPage(
        Math.max(0, Math.min(pages - 1, page + (e.key === 'PageDown' ? 1 : -1)))
      )
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [page, pages, onPage])
  if (total === 0) return null
  return (
    <div className='flex items-center gap-1'>
      <span className='me-1 text-xs whitespace-nowrap text-muted-foreground tabular-nums'>
        {t('common.range', { from, to, total })}
      </span>
      <Hint text={t('common.prevPage')}>
        <Button
          variant='outline'
          size='icon'
          className='size-8'
          disabled={page <= 0}
          onClick={() => onPage(page - 1)}
          aria-label={t('common.prevPage')}
        >
          <ChevronLeft />
        </Button>
      </Hint>
      <Hint text={t('common.nextPage')}>
        <Button
          variant='outline'
          size='icon'
          className='size-8'
          disabled={page >= pages - 1}
          onClick={() => onPage(page + 1)}
          aria-label={t('common.nextPage')}
        >
          <ChevronRight />
        </Button>
      </Hint>
    </div>
  )
}
