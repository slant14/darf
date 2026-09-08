import { useId } from 'react'
import { ArrowDownRight, ArrowRight, ArrowUpRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Area, AreaChart, ResponsiveContainer } from 'recharts'

import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/misc'
import { InfoHint } from '@/components/InfoHint'
import { cn } from '@/lib/utils'
import { compactNumber, delta, deltaTone, duration, percent, rating } from '@/lib/format'
import { BRAND } from '@/lib/tokens'
import type { KPI, MetricKey, SeriesPoint } from '@/types/api'

/**
 * Each metric has one canonical presentation, shared by KPI tiles, tables and
 * chart tooltips so the same number never appears in two different shapes.
 */
export function formatMetric(metric: MetricKey | string, value: number): string {
  switch (metric) {
    case 'training_time':
      return duration(value)
    case 'avg_session_time':
      return duration(value)
    case 'completion_rate':
      return percent(value)
    case 'avg_rating':
      return rating(value)
    case 'avg_practices_per_student':
      return value.toFixed(1)
    default:
      return compactNumber(value)
  }
}

/** Every KPI here is "more is better", so up is always positive. */
function toneClass(tone: 'up' | 'down' | 'flat'): string {
  return tone === 'up'
    ? 'text-emerald-500'
    : tone === 'down'
      ? 'text-destructive'
      : 'text-muted-foreground'
}

export function DeltaPill({ pct }: { pct: number | null | undefined }) {
  const { t } = useTranslation()
  const tone = deltaTone(pct)
  const Icon = tone === 'up' ? ArrowUpRight : tone === 'down' ? ArrowDownRight : ArrowRight
  return (
    <span
      className={cn('inline-flex items-center gap-1 text-xs font-medium tabular', toneClass(tone))}
      title={pct === null || pct === undefined ? t('ranges.noBaseline') : t('ranges.vsPrevious')}
    >
      <Icon className="h-3.5 w-3.5" />
      {delta(pct)}
    </span>
  )
}

export function KpiCard({
  metric,
  kpi,
  sparkline,
  highlight,
  accent,
}: {
  metric: MetricKey
  kpi: KPI | undefined
  sparkline?: SeriesPoint[]
  highlight?: boolean
  accent?: string
}) {
  const { t } = useTranslation()
  // SVG gradient ids are document-global, so each card needs its own.
  const gradientId = `kpi-spark-${useId().replace(/:/g, '')}`
  const color = accent ?? BRAND.green
  if (!kpi) return <Skeleton className="h-[104px] w-full" />

  return (
    <Card className={cn(highlight && 'ring-1 ring-primary/40')}>
      <CardContent className="p-5">
        <p className="flex items-center gap-1.5 truncate text-xs font-medium uppercase tracking-wide text-muted-foreground">
          {t(`metrics.${metric}`)}
          <InfoHint text={t(`metricHints.${metric}`)} />
        </p>
        <div className="mt-2 flex items-end justify-between gap-3">
          <div className="space-y-1">
            <p className="text-2xl font-semibold leading-none tabular">
              {formatMetric(metric, kpi.value)}
            </p>
            <DeltaPill pct={kpi.delta_pct} />
          </div>
          {sparkline && sparkline.length > 1 && (
            <div className="h-10 w-24 shrink-0">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={sparkline} margin={{ top: 2, right: 0, bottom: 0, left: 0 }}>
                  <defs>
                    <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor={color} stopOpacity={0.45} />
                      <stop offset="100%" stopColor={color} stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <Area
                    type="monotone"
                    dataKey="value"
                    stroke={color}
                    strokeWidth={1.5}
                    fill={`url(#${gradientId})`}
                    isAnimationActive={false}
                  />
                </AreaChart>
              </ResponsiveContainer>
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

export function KpiGrid({
  metrics,
  kpis,
  sparkline,
  accent,
}: {
  metrics: MetricKey[]
  kpis: Record<MetricKey, KPI> | undefined
  sparkline?: SeriesPoint[]
  accent?: string
}) {
  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      {metrics.map((m, i) => (
        <KpiCard
          key={m}
          metric={m}
          kpi={kpis?.[m]}
          sparkline={i === 0 ? sparkline : undefined}
          highlight={i === 0}
          accent={accent}
        />
      ))}
    </div>
  )
}

/** A compact stat for panels that are not the main KPI grid. */
export function Stat({
  label,
  value,
  hint,
  tone,
}: {
  label: string
  value: string
  hint?: string
  tone?: 'default' | 'warning'
}) {
  return (
    <div className="space-y-1">
      <p className="flex items-center gap-1.5 text-[11px] uppercase tracking-wide text-muted-foreground">
        {label}
        {hint && <InfoHint text={hint} />}
      </p>
      <p
        className={cn(
          'text-lg font-semibold tabular',
          tone === 'warning' && 'text-amber-500',
        )}
      >
        {value}
      </p>
    </div>
  )
}
