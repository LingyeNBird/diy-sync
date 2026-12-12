// A number field with its own up/down buttons in place of the browser's
// spin buttons (which look like the OS, not like the panel). Typing and
// the arrow keys work as in any number field.
import { ChevronDown, ChevronUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Input } from '@/components/ui/input'

export function NumberInput({
  id,
  value,
  min,
  max,
  step = 1,
  className,
  onChange,
}: {
  id?: string
  value: number
  min?: number
  max?: number
  step?: number
  className?: string
  onChange: (value: number) => void
}) {
  const { t } = useTranslation()
  // Round to the step's decimals: 1.5 + 0.05 is 1.55, not 1.5500000000000003.
  const decimals = (String(step).split('.')[1] ?? '').length
  const bump = (dir: 1 | -1) => {
    let v = Number((value + dir * step).toFixed(decimals))
    if (min !== undefined) v = Math.max(min, v)
    if (max !== undefined) v = Math.min(max, v)
    onChange(v)
  }
  const btn =
    'flex flex-1 items-center justify-center text-muted-foreground hover:bg-muted hover:text-foreground disabled:pointer-events-none disabled:opacity-40'

  return (
    <div className={cn('relative', className)}>
      <Input
        id={id}
        type='number'
        inputMode='decimal'
        value={value}
        min={min}
        max={max}
        step={step}
        onChange={(e) => onChange(Number(e.target.value))}
        className='[appearance:textfield] pe-8 [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none'
      />
      <div className='absolute inset-y-px end-px flex w-6 flex-col overflow-hidden rounded-e-md border-s'>
        <button
          type='button'
          tabIndex={-1}
          aria-label={t('common.increase')}
          disabled={max !== undefined && value >= max}
          onClick={() => bump(1)}
          className={btn}
        >
          <ChevronUp className='size-3' />
        </button>
        <button
          type='button'
          tabIndex={-1}
          aria-label={t('common.decrease')}
          disabled={min !== undefined && value <= min}
          onClick={() => bump(-1)}
          className={cn(btn, 'border-t')}
        >
          <ChevronDown className='size-3' />
        </button>
      </div>
    </div>
  )
}
