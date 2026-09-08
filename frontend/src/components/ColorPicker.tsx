import { useTranslation } from 'react-i18next'
import { Check } from 'lucide-react'

import { cn } from '@/lib/utils'
import { CLUB_COLOR_PRESETS } from '@/lib/tokens'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

const HEX = /^#[0-9a-fA-F]{6}$/

/**
 * Kit colour picker. Clubs think in colour pairs ("red and black"), so the
 * presets set both at once; the hex inputs stay for a club whose exact shade
 * matters.
 */
export function ColorPicker({
  primary,
  secondary,
  onChange,
  className,
}: {
  primary: string
  secondary: string
  onChange: (colors: { primary: string; secondary: string }) => void
  className?: string
}) {
  const { t } = useTranslation()

  return (
    <div className={cn('space-y-4', className)}>
      <div className="flex flex-wrap gap-2">
        {CLUB_COLOR_PRESETS.map((preset) => {
          const active =
            preset.primary.toLowerCase() === primary.toLowerCase() &&
            preset.secondary.toLowerCase() === secondary.toLowerCase()
          return (
            <button
              key={preset.key}
              type="button"
              aria-pressed={active}
              title={t(`colors.${preset.key}`)}
              onClick={() => onChange({ primary: preset.primary, secondary: preset.secondary })}
              className={cn(
                'relative h-10 w-16 overflow-hidden rounded-chip border transition-transform focus-ring',
                active ? 'border-foreground ring-2 ring-ring ring-offset-2 ring-offset-background' : 'border-border hover:scale-105',
              )}
            >
              <span className="absolute inset-y-0 left-0 w-1/2" style={{ background: preset.primary }} />
              <span className="absolute inset-y-0 right-0 w-1/2" style={{ background: preset.secondary }} />
              {active && (
                <Check className="absolute left-1/2 top-1/2 h-4 w-4 -translate-x-1/2 -translate-y-1/2 text-white drop-shadow" />
              )}
              <span className="sr-only">{t(`colors.${preset.key}`)}</span>
            </button>
          )
        })}
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="primary_color">{t('club.primary')}</Label>
          <div className="flex items-center gap-2">
            <Input
              id="primary_color"
              value={primary}
              aria-invalid={!HEX.test(primary)}
              onChange={(e) => onChange({ primary: e.target.value, secondary })}
            />
            <span
              aria-hidden
              className="h-9 w-9 shrink-0 rounded-chip border border-border"
              style={{ backgroundColor: HEX.test(primary) ? primary : 'transparent' }}
            />
          </div>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="secondary_color">{t('club.secondary')}</Label>
          <div className="flex items-center gap-2">
            <Input
              id="secondary_color"
              value={secondary}
              aria-invalid={!HEX.test(secondary)}
              onChange={(e) => onChange({ primary, secondary: e.target.value })}
            />
            <span
              aria-hidden
              className="h-9 w-9 shrink-0 rounded-chip border border-border"
              style={{ backgroundColor: HEX.test(secondary) ? secondary : 'transparent' }}
            />
          </div>
        </div>
      </div>
    </div>
  )
}

/** How the club's colours look on the pieces of UI that use them. */
export function ColorPreview({
  primary,
  secondary,
  name,
}: {
  primary: string
  secondary: string
  name: string
}) {
  const initial = name.trim().slice(0, 1).toUpperCase() || 'D'
  return (
    <div className="flex items-center gap-3 rounded-card border border-border p-4">
      <div
        className="flex h-12 w-12 items-center justify-center rounded-chip text-lg font-bold text-white"
        style={{ backgroundImage: `linear-gradient(135deg, ${primary} 0%, ${secondary} 100%)` }}
      >
        {initial}
      </div>
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-medium">{name || '—'}</p>
        <div className="mt-1.5 flex items-center gap-1.5">
          <span
            className="rounded-chip px-2 py-0.5 text-[11px] font-medium text-white"
            style={{ background: primary }}
          >
            DARF
          </span>
          <span className="h-1.5 w-16 rounded-full" style={{ background: primary }} />
          <span className="h-1.5 w-8 rounded-full" style={{ background: secondary }} />
        </div>
      </div>
    </div>
  )
}
