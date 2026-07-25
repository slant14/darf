import { useCallback } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'
import type { AnalyticsRange } from '@/types/api'

const RANGES: AnalyticsRange[] = ['7d', '28d', '90d', 'all']

function isRange(v: string | null): v is AnalyticsRange {
  return v === '7d' || v === '28d' || v === '90d' || v === 'all'
}

/**
 * Analytics range lives in the query string so a view can be linked or
 * refreshed without losing it. Default is 28d, per spec §8.
 */
export function useAnalyticsRange(): [AnalyticsRange, (r: AnalyticsRange) => void] {
  const [params, setParams] = useSearchParams()
  const raw = params.get('range')
  const range: AnalyticsRange = isRange(raw) ? raw : '28d'

  const setRange = useCallback(
    (r: AnalyticsRange) => {
      const next = new URLSearchParams(params)
      if (r === '28d') next.delete('range')
      else next.set('range', r)
      setParams(next, { replace: true })
    },
    [params, setParams],
  )

  return [range, setRange]
}

export function RangePicker({
  value,
  onChange,
  className,
}: {
  value: AnalyticsRange
  onChange: (r: AnalyticsRange) => void
  className?: string
}) {
  const { t } = useTranslation()
  return (
    <div
      role="group"
      aria-label={t('ranges.label')}
      className={cn('inline-flex items-center rounded-chip bg-muted p-1', className)}
    >
      {RANGES.map((r) => (
        <button
          key={r}
          type="button"
          onClick={() => onChange(r)}
          aria-pressed={value === r}
          className={cn(
            'rounded-lg px-3 py-1.5 text-xs font-medium transition-colors focus-ring',
            value === r
              ? 'bg-background text-foreground shadow-sm'
              : 'text-muted-foreground hover:text-foreground',
          )}
        >
          {t(`ranges.${r}`)}
        </button>
      ))}
    </div>
  )
}
