// A hint on hover or keyboard focus, in place of the title attribute (the
// browser's own tooltip, which looks like the OS and not like the panel).
import * as React from 'react'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

/**
 * Wraps one element (a button, usually) in a tooltip. With label set the
 * hint also names the element for screen readers: use it for icon-only
 * buttons; leave it off when the element shows its own text.
 */
export function Hint({
  text,
  label,
  side,
  children,
}: {
  text: React.ReactNode
  label?: boolean
  side?: React.ComponentProps<typeof TooltipContent>['side']
  children: React.ReactElement
}) {
  return (
    <Tooltip>
      <TooltipTrigger
        asChild
        aria-label={label && typeof text === 'string' ? text : undefined}
      >
        {children}
      </TooltipTrigger>
      <TooltipContent side={side}>{text}</TooltipContent>
    </Tooltip>
  )
}
