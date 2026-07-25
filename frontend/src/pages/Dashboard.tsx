import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'

import { api } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { bilingual, compactNumber, percent, watchTime } from '@/lib/format'
import { SPORT_COLOR, levelColor } from '@/lib/tokens'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/misc'
import { KpiGrid } from '@/components/metrics'
import { BreakdownBars, DonutBreakdown, TimeSeriesChart } from '@/components/charts'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'
import { CardSkeletonGrid, ChartSkeleton, EmptyState, ErrorState, PageHeader } from '@/components/feedback'
import { LevelBadge, SportBadge } from '@/components/badges'
import type { MetricKey, SkillLevel, Sport, TopVideoRow } from '@/types/api'

const PRIMARY_KPIS: MetricKey[] = ['views', 'watch_time', 'unique_viewers', 'completion_rate']
const SECONDARY_KPIS: MetricKey[] = ['impressions', 'ctr', 'avg_watch_percent', 'avg_rating']

const CHART_METRICS: MetricKey[] = ['views', 'watch_time', 'unique_viewers', 'impressions', 'completes']

export default function DashboardPage() {
  const { t, i18n } = useTranslation()
  const { user } = useAuth()
  const [range, setRange] = useAnalyticsRange()
  const [metric, setMetric] = useState<MetricKey>('views')
  const [interval, setInterval] = useState<'day' | 'week' | 'month'>('day')
  const [topSort, setTopSort] = useState('views')

  const overview = useQuery({
    queryKey: ['analytics', 'overview', range],
    queryFn: () => api.analytics.overview({ range }),
  })

  const series = useQuery({
    queryKey: ['analytics', 'timeseries', range, metric, interval],
    queryFn: () => api.analytics.timeseries({ range, metric, interval }),
  })

  const top = useQuery({
    queryKey: ['analytics', 'top-videos', range, topSort],
    queryFn: () => api.analytics.topVideos({ range, sort: topSort, limit: 8 }),
  })

  const audience = useQuery({
    queryKey: ['analytics', 'audience', range],
    queryFn: () => api.analytics.audience({ range }),
  })

  const sportData =
    audience.data?.audience.sport
      .filter((b) => b.key === 'soccer' || b.key === 'boxing')
      .map((b) => ({
        label: t(`sports.${b.key as Sport}`),
        value: b.views,
        color: SPORT_COLOR[b.key as Sport],
      })) ?? []

  const levelData =
    audience.data?.audience.skill_level.map((b) => ({
      label: t(`levels.${b.key as SkillLevel}`),
      value: b.views,
      color: levelColor(b.key as SkillLevel),
    })) ?? []

  return (
    <>
      <PageHeader
        title={user ? t('dashboard.greeting', { name: bilingual(user.name, i18n.language) }) : t('dashboard.title')}
        description={t('dashboard.subtitle')}
        actions={<RangePicker value={range} onChange={setRange} />}
      />

      {overview.isError ? (
        <ErrorState error={overview.error} onRetry={() => void overview.refetch()} />
      ) : overview.isPending ? (
        <CardSkeletonGrid />
      ) : (
        <div className="space-y-4">
          <KpiGrid metrics={PRIMARY_KPIS} kpis={overview.data.kpis} sparkline={overview.data.sparkline} />
          <KpiGrid metrics={SECONDARY_KPIS} kpis={overview.data.kpis} />
        </div>
      )}

      <Card>
        <CardHeader className="flex-row flex-wrap items-center justify-between gap-3 space-y-0">
          <CardTitle>{t('dashboard.viewsOverTime')}</CardTitle>
          <div className="flex flex-wrap items-center gap-2">
            <SimpleSelect
              className="h-9 w-[190px]"
              ariaLabel={t('dashboard.metric')}
              value={metric}
              onValueChange={(v) => setMetric(v as MetricKey)}
              options={CHART_METRICS.map((m) => ({ value: m, label: t(`metrics.${m}`) }))}
            />
            <SimpleSelect
              className="h-9 w-[140px]"
              ariaLabel={t('dashboard.interval')}
              value={interval}
              onValueChange={(v) => setInterval(v as 'day' | 'week' | 'month')}
              options={[
                { value: 'day', label: t('dashboard.day') },
                { value: 'week', label: t('dashboard.week') },
                { value: 'month', label: t('dashboard.month') },
              ]}
            />
          </div>
        </CardHeader>
        <CardContent>
          {series.isError ? (
            <ErrorState error={series.error} onRetry={() => void series.refetch()} />
          ) : series.isPending ? (
            <ChartSkeleton height={280} />
          ) : (
            <TimeSeriesChart points={series.data.points} metric={metric} />
          )}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t('dashboard.sportSplit')}</CardTitle>
          </CardHeader>
          <CardContent>
            {audience.isPending ? <ChartSkeleton height={240} /> : <DonutBreakdown data={sportData} />}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('dashboard.levelSplit')}</CardTitle>
          </CardHeader>
          <CardContent>
            {audience.isPending ? <ChartSkeleton height={240} /> : <BreakdownBars data={levelData} height={240} />}
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader className="flex-row flex-wrap items-center justify-between gap-3 space-y-0">
          <CardTitle>{t('dashboard.topVideos')}</CardTitle>
          <SimpleSelect
            className="h-9 w-[200px]"
            ariaLabel={t('dashboard.topBy')}
            value={topSort}
            onValueChange={setTopSort}
            options={[
              { value: 'views', label: t('dashboard.byViews') },
              { value: 'watch_time', label: t('dashboard.byWatchTime') },
              { value: 'completion_rate', label: t('dashboard.byCompletion') },
            ]}
          />
        </CardHeader>
        <CardContent className="p-0 pb-2">
          {top.isError ? (
            <ErrorState error={top.error} onRetry={() => void top.refetch()} />
          ) : top.isPending ? (
            <div className="space-y-2 p-5 pt-0">
              {Array.from({ length: 4 }).map((_, i) => (
                <Skeleton key={i} className="h-16 w-full" />
              ))}
            </div>
          ) : top.data.items.length === 0 ? (
            <EmptyState title={t('dashboard.emptyTop')} />
          ) : (
            <ol className="divide-y divide-border">
              {top.data.items.map((row, i) => (
                <TopVideoRowItem key={row.video_id} row={row} rank={i + 1} />
              ))}
            </ol>
          )}
        </CardContent>
      </Card>
    </>
  )
}

function TopVideoRowItem({ row, rank }: { row: TopVideoRow; rank: number }) {
  const { t, i18n } = useTranslation()
  const title = bilingual({ ru: row.title_ru, en: row.title_en }, i18n.language)

  return (
    <li>
      <Link
        to={`/videos/${row.video_id}/analytics`}
        className="flex items-center gap-4 px-5 py-3 transition-colors hover:bg-secondary/50 focus-ring"
      >
        <span className="w-5 shrink-0 text-sm font-semibold tabular text-muted-foreground">{rank}</span>

        {row.thumbnail_url ? (
          <img
            src={row.thumbnail_url}
            alt=""
            className="h-11 w-20 shrink-0 rounded-lg object-cover"
            loading="lazy"
          />
        ) : (
          <div className="h-11 w-20 shrink-0 rounded-lg bg-muted" />
        )}

        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium">{title}</p>
          <div className="mt-1 flex flex-wrap items-center gap-1.5">
            <SportBadge sport={row.sport} />
            <LevelBadge level={row.skill_level} />
          </div>
        </div>

        <dl className="hidden shrink-0 gap-6 text-right sm:flex">
          <div>
            <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
              {t('metrics.views')}
            </dt>
            <dd className="text-sm font-semibold tabular">{compactNumber(row.views)}</dd>
          </div>
          <div>
            <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
              {t('metrics.watch_time')}
            </dt>
            <dd className="text-sm font-semibold tabular">{watchTime(row.watch_seconds)}</dd>
          </div>
          <div>
            <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
              {t('metrics.completion_rate')}
            </dt>
            <dd className="text-sm font-semibold tabular">{percent(row.completion_rate)}</dd>
          </div>
        </dl>
      </Link>
    </li>
  )
}
