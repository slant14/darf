import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { ArrowLeft, Pencil } from 'lucide-react'

import { api } from '@/lib/api'
import { bilingual, clock, compactNumber } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { KpiGrid } from '@/components/metrics'
import { DualSeriesChart, RatingBars, RetentionChart } from '@/components/charts'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'
import { CardSkeletonGrid, ChartSkeleton, ErrorState, PageHeader } from '@/components/feedback'
import { AccessBadge, LevelBadge, SportBadge, TagList, VideoStatusBadge } from '@/components/badges'
import type { MetricKey } from '@/types/api'

const PRIMARY_KPIS: MetricKey[] = ['views', 'watch_time', 'completion_rate', 'avg_watch_percent']
const SECONDARY_KPIS: MetricKey[] = ['unique_viewers', 'avg_watch_time', 'avg_rating', 'ctr']
const ENGAGEMENT_KPIS: MetricKey[] = ['likes', 'shares', 'followers_gained', 'impressions']

export default function VideoAnalyticsPage() {
  const { id = '' } = useParams()
  const { t, i18n } = useTranslation()
  const [range, setRange] = useAnalyticsRange()

  const videoQuery = useQuery({ queryKey: ['video', id], queryFn: () => api.videos.get(id) })
  const statsQuery = useQuery({
    queryKey: ['analytics', 'video', id, range],
    queryFn: () => api.analytics.video(id, { range }),
  })

  const video = videoQuery.data
  const stats = statsQuery.data

  return (
    <>
      <PageHeader
        title={video ? bilingual(video.title, i18n.language) : t('videoAnalytics.title')}
        description={t('videoAnalytics.title')}
        actions={
          <>
            <RangePicker value={range} onChange={setRange} />
            <Button variant="outline" asChild>
              <Link to={`/videos/${id}/edit`}>
                <Pencil className="h-4 w-4" />
                {t('common.edit')}
              </Link>
            </Button>
            <Button variant="ghost" asChild>
              <Link to="/videos">
                <ArrowLeft className="h-4 w-4" />
                {t('videoAnalytics.backToVideos')}
              </Link>
            </Button>
          </>
        }
      />

      {video && (
        <Card>
          <CardContent className="flex flex-wrap items-start gap-4 p-4">
            {video.thumbnail_url ? (
              <img
                src={video.thumbnail_url}
                alt=""
                className="h-24 w-40 shrink-0 rounded-card object-cover"
              />
            ) : (
              <div className="h-24 w-40 shrink-0 rounded-card bg-muted" />
            )}
            <div className="min-w-0 flex-1 space-y-2">
              <div className="flex flex-wrap items-center gap-1.5">
                <VideoStatusBadge status={video.status} />
                <SportBadge sport={video.sport} />
                <LevelBadge level={video.skill_level} />
                <AccessBadge isFree={video.is_free} />
              </div>
              <TagList tags={video.tags} />
              {video.description.ru && (
                <p className="line-clamp-2 text-sm text-muted-foreground">
                  {bilingual(video.description, i18n.language)}
                </p>
              )}
            </div>
            <dl className="shrink-0 space-y-1 text-right">
              <div>
                <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
                  {t('videos.duration')}
                </dt>
                <dd className="text-sm font-semibold tabular">{clock(video.duration_seconds)}</dd>
              </div>
              <div>
                <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
                  {t('videos.points')}
                </dt>
                <dd className="text-sm font-semibold tabular">{video.points}</dd>
              </div>
            </dl>
          </CardContent>
        </Card>
      )}

      {statsQuery.isError ? (
        <ErrorState error={statsQuery.error} onRetry={() => void statsQuery.refetch()} />
      ) : statsQuery.isPending ? (
        <CardSkeletonGrid />
      ) : (
        <div className="space-y-4">
          <KpiGrid metrics={PRIMARY_KPIS} kpis={stats?.kpis} sparkline={stats?.views_timeseries} />
          <KpiGrid metrics={SECONDARY_KPIS} kpis={stats?.kpis} />
          <KpiGrid metrics={ENGAGEMENT_KPIS} kpis={stats?.kpis} />
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle>{t('videoAnalytics.retention')}</CardTitle>
          <CardDescription>
            {t('videoAnalytics.retentionHint')}
            {stats && ` · ${t('videoAnalytics.retentionViews', { count: stats.retention_views })}`}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {statsQuery.isPending ? (
            <ChartSkeleton height={260} />
          ) : (
            <RetentionChart points={stats?.retention ?? []} />
          )}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>{t('videoAnalytics.viewsAndWatch')}</CardTitle>
          </CardHeader>
          <CardContent>
            {statsQuery.isPending ? (
              <ChartSkeleton height={280} />
            ) : (
              <DualSeriesChart
                primary={stats?.views_timeseries ?? []}
                secondary={stats?.watch_timeseries ?? []}
                primaryMetric="views"
                secondaryMetric="watch_time"
              />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('videoAnalytics.ratings')}</CardTitle>
            <CardDescription>
              {stats
                ? compactNumber(stats.rating_distribution.reduce((a, b) => a + b, 0))
                : '—'}
            </CardDescription>
          </CardHeader>
          <CardContent>
            {statsQuery.isPending ? (
              <ChartSkeleton height={200} />
            ) : (
              <RatingBars counts={stats?.rating_distribution ?? []} />
            )}
          </CardContent>
        </Card>
      </div>
    </>
  )
}
