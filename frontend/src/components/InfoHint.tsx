import * as React from 'react'
import { Info } from 'lucide-react'

import { cn } from '@/lib/utils'

/**
 * The ⓘ next to a number. Every metric, abbreviation and chart on the portal
 * carries one: a club owner should never have to guess what "completion rate"
 * counts. Hover or focus opens it on desktop; a tap toggles it on touch.
 */
export function InfoHint({
  text,
  className,
  align = 'start',
}: {
  text: string
  className?: string
  align?: 'start' | 'end'
}) {
  const [open, setOpen] = React.useState(false)
  const id = React.useId()

  return (
    <span className={cn('relative inline-flex', className)}>
      <button
        type="button"
        aria-label={text}
        aria-describedby={open ? id : undefined}
        aria-expanded={open}
        onClick={(e) => {
          e.preventDefault()
          e.stopPropagation()
          setOpen((v) => !v)
        }}
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => setOpen(false)}
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        className="inline-flex h-4 w-4 items-center justify-center rounded-full text-muted-foreground/70 transition-colors hover:text-foreground focus-ring"
      >
        <Info className="h-3.5 w-3.5" />
      </button>
      {open && (
        <span
          id={id}
          role="tooltip"
          className={cn(
            'absolute top-6 z-50 w-64 rounded-chip border border-border bg-popover p-3 text-xs font-normal leading-relaxed text-popover-foreground shadow-lg',
            align === 'end' ? 'right-0' : 'left-0',
          )}
        >
          {text}
        </span>
      )}
    </span>
  )
}

/** A card/section heading with its own explanation. */
export function TitleWithHint({
  title,
  hint,
  className,
}: {
  title: React.ReactNode
  hint: string
  className?: string
}) {
  return (
    <span className={cn('inline-flex items-center gap-1.5', className)}>
      {title}
      <InfoHint text={hint} />
    </span>
  )
}
