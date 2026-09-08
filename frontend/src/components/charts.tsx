import * as React from 'react'
import { useTranslation } from 'react-i18next'
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Legend,
  Line,
  LineChart,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'

import { useTheme } from '@/lib/theme'
import { compactNumber, formatDateShort, ratio } from '@/lib/format'
import { BRAND, NEUTRAL_SERIES } from '@/lib/tokens'
import { formatMetric } from '@/components/metrics'
import { EmptyState } from '@/components/feedback'
import type { RetentionPoint, SeriesPoint } from '@/types/api'

/** Axis/grid colours track the active theme so charts stay legible in both. */
function useChartTheme() {
  const { theme } = useTheme()
  return React.useMemo(
    () =>
      theme === 'dark'
        ? { grid: '#2A2E33', axis: '#8A9099', tooltipBg: '#1D2024', tooltipBorder: '#2A2E33', text: '#E6E9ED' }
        : { grid: '#E5E8EC', axis: '#647084', tooltipBg: '#FFFFFF', tooltipBorder: '#E5E8EC', text: '#1A1F27' },
    [theme],
  )
}

function useTooltipStyles() {
  const c = useChartTheme()
  return {
    contentStyle: {
      background: c.tooltipBg,
      border: `1px solid ${c.tooltipBorder}`,
      borderRadius: 12,
      color: c.text,
      fontSize: 12,
    },
    labelStyle: { color: c.axis, marginBottom: 4 },
    itemStyle: { color: c.text },
  }
}

// ---- time series ------------------------------------------------------------

export function TimeSeriesChart({
  points,
  metric,
  color = BRAND.green,
  height = 280,
}: {
  points: SeriesPoint[]
  metric: string
  color?: string
  height?: number
}) {
  const { i18n, t } = useTranslation()
  const c = useChartTheme()
  const tooltip = useTooltipStyles()
  const gradientId = React.useId().replace(/:/g, '')

  if (points.length === 0) {
    return <EmptyState title={t('common.noData')} className="py-10" />
  }

  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={points} margin={{ top: 8, right: 8, bottom: 0, left: -12 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={color} stopOpacity={0.35} />
              <stop offset="100%" stopColor={color} stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid stroke={c.grid} strokeDasharray="3 3" vertical={false} />
          <XAxis
            dataKey="date"
            tickFormatter={(v: string) => formatDateShort(v, i18n.language)}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={{ stroke: c.grid }}
            minTickGap={24}
          />
          <YAxis
            tickFormatter={(v: number) => compactNumber(v)}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={false}
            width={56}
          />
          <Tooltip
            {...tooltip}
            labelFormatter={(v) => formatDateShort(String(v), i18n.language)}
            formatter={(v: number) => [formatMetric(metric, v), t(`metrics.${metric}` as 'metrics.practices')]}
          />
          <Area
            type="monotone"
            dataKey="value"
            stroke={color}
            strokeWidth={2}
            fill={`url(#${gradientId})`}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  )
}

/** Two metrics on independent axes — views vs watch time on the video deep-dive. */
export function DualSeriesChart({
  primary,
  secondary,
  primaryMetric,
  secondaryMetric,
  color = BRAND.green,
  height = 280,
}: {
  primary: SeriesPoint[]
  secondary: SeriesPoint[]
  primaryMetric: string
  secondaryMetric: string
  color?: string
  height?: number
}) {
  const { i18n, t } = useTranslation()
  const c = useChartTheme()
  const tooltip = useTooltipStyles()

  const merged = React.useMemo(() => {
    const bySecondary = new Map(secondary.map((p) => [p.date, p.value]))
    return primary.map((p) => ({ date: p.date, primary: p.value, secondary: bySecondary.get(p.date) ?? 0 }))
  }, [primary, secondary])

  if (merged.length === 0) return <EmptyState title={t('common.noData')} className="py-10" />

  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={merged} margin={{ top: 8, right: 8, bottom: 0, left: -12 }}>
          <CartesianGrid stroke={c.grid} strokeDasharray="3 3" vertical={false} />
          <XAxis
            dataKey="date"
            tickFormatter={(v: string) => formatDateShort(v, i18n.language)}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={{ stroke: c.grid }}
            minTickGap={24}
          />
          <YAxis
            yAxisId="left"
            tickFormatter={(v: number) => compactNumber(v)}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={false}
            width={56}
          />
          <YAxis
            yAxisId="right"
            orientation="right"
            tickFormatter={(v: number) => compactNumber(v)}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={false}
            width={56}
          />
          <Tooltip
            {...tooltip}
            labelFormatter={(v) => formatDateShort(String(v), i18n.language)}
            formatter={(v: number, name) =>
              name === 'primary'
                ? [formatMetric(primaryMetric, v), t(`metrics.${primaryMetric}` as 'metrics.practices')]
                : [formatMetric(secondaryMetric, v), t(`metrics.${secondaryMetric}` as 'metrics.practices')]
            }
          />
          <Line
            yAxisId="left"
            type="monotone"
            dataKey="primary"
            stroke={color}
            strokeWidth={2}
            dot={false}
          />
          <Line
            yAxisId="right"
            type="monotone"
            dataKey="secondary"
            stroke={NEUTRAL_SERIES[1]}
            strokeWidth={2}
            dot={false}
            strokeDasharray="4 3"
          />
        </LineChart>
      </ResponsiveContainer>
    </div>
  )
}

// ---- retention --------------------------------------------------------------

export function RetentionChart({
  points,
  color = BRAND.green,
  height = 260,
}: {
  points: RetentionPoint[]
  color?: string
  height?: number
}) {
  const { t } = useTranslation()
  const c = useChartTheme()
  const tooltip = useTooltipStyles()
  const gradientId = React.useId().replace(/:/g, '')

  if (points.length === 0) return <EmptyState title={t('common.noData')} className="py-10" />

  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={points} margin={{ top: 8, right: 8, bottom: 0, left: -12 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={color} stopOpacity={0.4} />
              <stop offset="100%" stopColor={color} stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid stroke={c.grid} strokeDasharray="3 3" vertical={false} />
          <XAxis
            dataKey="decile"
            tickFormatter={(v: number) => `${v}%`}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={{ stroke: c.grid }}
          />
          <YAxis
            domain={[0, 1]}
            tickFormatter={(v: number) => ratio(v)}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={false}
            width={56}
          />
          <Tooltip
            {...tooltip}
            labelFormatter={(v) => `${v}%`}
            formatter={(v: number) => [ratio(v, 1), t('videoAnalytics.retention')]}
          />
          <Area
            type="monotone"
            dataKey="retention"
            stroke={color}
            strokeWidth={2}
            fill={`url(#${gradientId})`}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  )
}

// ---- breakdowns -------------------------------------------------------------

export interface BreakdownDatum {
  label: string
  value: number
  color?: string
}

/** Horizontal bars for ranked categorical breakdowns (countries, levels…). */
export function BreakdownBars({
  data,
  metric = 'practices',
  height,
}: {
  data: BreakdownDatum[]
  metric?: string
  height?: number
}) {
  const { t } = useTranslation()
  const c = useChartTheme()
  const tooltip = useTooltipStyles()

  if (data.length === 0) return <EmptyState title={t('common.noData')} className="py-10" />
  const h = height ?? Math.max(140, data.length * 40 + 20)

  return (
    <div style={{ height: h }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} layout="vertical" margin={{ top: 4, right: 16, bottom: 4, left: 4 }}>
          <CartesianGrid stroke={c.grid} strokeDasharray="3 3" horizontal={false} />
          <XAxis
            type="number"
            tickFormatter={(v: number) => compactNumber(v)}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={false}
          />
          <YAxis
            type="category"
            dataKey="label"
            tick={{ fill: c.axis, fontSize: 12 }}
            tickLine={false}
            axisLine={false}
            width={110}
          />
          <Tooltip
            {...tooltip}
            cursor={{ fill: c.grid, opacity: 0.35 }}
            formatter={(v: number) => [formatMetric(metric, v), t(`metrics.${metric}` as 'metrics.practices')]}
          />
          <Bar dataKey="value" radius={[0, 6, 6, 0]} maxBarSize={22}>
            {data.map((d, i) => (
              <Cell key={d.label} fill={d.color ?? NEUTRAL_SERIES[i % NEUTRAL_SERIES.length]} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

/** Donut for two-to-four way splits (discipline, platform, language). */
export function DonutBreakdown({
  data,
  metric = 'practices',
  height = 240,
}: {
  data: BreakdownDatum[]
  metric?: string
  height?: number
}) {
  const { t } = useTranslation()
  const c = useChartTheme()
  const tooltip = useTooltipStyles()

  const total = data.reduce((sum, d) => sum + d.value, 0)
  if (total === 0) return <EmptyState title={t('common.noData')} className="py-10" />

  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <PieChart>
          <Pie
            data={data}
            dataKey="value"
            nameKey="label"
            innerRadius="58%"
            outerRadius="82%"
            paddingAngle={2}
            stroke="none"
          >
            {data.map((d, i) => (
              <Cell key={d.label} fill={d.color ?? NEUTRAL_SERIES[i % NEUTRAL_SERIES.length]} />
            ))}
          </Pie>
          <Tooltip
            {...tooltip}
            formatter={(v: number, name) => [
              `${formatMetric(metric, v)} · ${((v / total) * 100).toFixed(1)}%`,
              String(name),
            ]}
          />
          <Legend
            verticalAlign="bottom"
            height={28}
            formatter={(value) => <span style={{ color: c.axis, fontSize: 12 }}>{value}</span>}
          />
        </PieChart>
      </ResponsiveContainer>
    </div>
  )
}

/** Rating histogram, 1★ … 5★. */
export function RatingBars({ counts, height = 200 }: { counts: number[]; height?: number }) {
  const { t } = useTranslation()
  const c = useChartTheme()
  const tooltip = useTooltipStyles()

  const total = counts.reduce((a, b) => a + b, 0)
  if (total === 0) return <EmptyState title={t('videoAnalytics.noRatings')} className="py-10" />

  const data = counts.map((count, i) => ({ label: `${i + 1}★`, value: count }))

  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: -20 }}>
          <CartesianGrid stroke={c.grid} strokeDasharray="3 3" vertical={false} />
          <XAxis dataKey="label" tick={{ fill: c.axis, fontSize: 12 }} tickLine={false} axisLine={false} />
          <YAxis
            tickFormatter={(v: number) => compactNumber(v)}
            tick={{ fill: c.axis, fontSize: 11 }}
            tickLine={false}
            axisLine={false}
            width={56}
          />
          <Tooltip
            {...tooltip}
            cursor={{ fill: c.grid, opacity: 0.35 }}
            formatter={(v: number) => [compactNumber(v), t('videoAnalytics.ratings')]}
          />
          <Bar dataKey="value" radius={[6, 6, 0, 0]} maxBarSize={48}>
            {data.map((_, i) => (
              <Cell key={i} fill={NEUTRAL_SERIES[i % NEUTRAL_SERIES.length]} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}
