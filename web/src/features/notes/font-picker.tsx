// A font field: pick from the list (common Windows fonts, or the fonts on
// this computer once read) or type any name. Empty means the default.
import { useState } from 'react'
import { Check, ChevronsUpDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'

export function FontPicker({
  id,
  value,
  fonts,
  defaultLabel,
  onChange,
}: {
  id?: string
  value: string
  fonts: string[]
  /** What an empty value means, e.g. the default font stack. */
  defaultLabel: string
  onChange: (font: string) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const typed = search.trim()
  const pick = (font: string) => {
    onChange(font)
    setOpen(false)
    setSearch('')
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          id={id}
          variant='outline'
          role='combobox'
          aria-expanded={open}
          className='w-full min-w-0 flex-1 justify-between px-3 font-normal'
        >
          {value ? (
            <span className='truncate' style={{ fontFamily: value }}>
              {value}
            </span>
          ) : (
            <span className='truncate text-muted-foreground'>
              {defaultLabel}
            </span>
          )}
          <ChevronsUpDown className='opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align='start'
        className='w-(--radix-popover-trigger-width) min-w-64 p-0'
      >
        <Command>
          <CommandInput
            value={search}
            onValueChange={setSearch}
            placeholder={t('notes.fontSearch')}
          />
          <CommandList>
            <CommandGroup>
              <CommandItem value={`\0default`} onSelect={() => pick('')}>
                <Check className={cn(value && 'invisible')} />
                <span className='truncate text-muted-foreground'>
                  {defaultLabel}
                </span>
              </CommandItem>
            </CommandGroup>
            <CommandSeparator />
            <CommandGroup>
              {fonts.map((f) => (
                <CommandItem key={f} value={f} onSelect={() => pick(f)}>
                  <Check className={cn(value !== f && 'invisible')} />
                  <span className='truncate' style={{ fontFamily: f }}>
                    {f}
                  </span>
                </CommandItem>
              ))}
            </CommandGroup>
            {/* After the fonts that match: Enter takes a match first. Its
                value never matches the search, so the list ranks it last. */}
            {typed && !fonts.includes(typed) && (
              <CommandGroup forceMount>
                <CommandItem
                  forceMount
                  value={'\u0000'}
                  onSelect={() => pick(typed)}
                >
                  <span className='truncate' style={{ fontFamily: typed }}>
                    {t('notes.fontUse', { name: typed })}
                  </span>
                </CommandItem>
              </CommandGroup>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
