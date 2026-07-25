import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'

import { api } from '@/lib/api'
import { bilingual, compactNumber, percent, watchTime } from '@/lib/format'
import { SPORT_COLOR, levelColor } from '@/lib/tokens'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { SimpleSelect } from '@/components/ui/select'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import { KpiGrid } from '@/components/metrics'
import { BreakdownBars, DonutBreakdown, TimeSeriesChart } from '@/components/charts'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'
import { CardSkeletonGrid, ChartSkeleton, EmptyState, ErrorState, PageHeader } from '@/components/feedback'
import { LevelBadge, SportBadge } from '@/components/badges'
import type { MetricKey, SkillLevel, Sport } from '@/types/api'

const PRIMARY_KPIS: MetricKey[] = ['views', 'watch_time', 'unique_viewers', 'completion_rate']
const SECONDARY_KPIS: MetricKey[] = ['impressions', 'ctr', 'avg_rating', 'followers_gained']

/**
 * Platform-wide analytics. `/admin/analytics/overview` is always unfiltered;
 * the other analytics endpoints accept `instructor_id` for admins, so the scope
 * picker narrows the charts while the KPI row follows the same scope via
 * `/analytics/overview`.
 */
export default function AdminOverviewPage() {
  const { t, i18n } = useTranslation()
  const [range, setRange] = useAnalyticsRange()
  const [instructorId, setInstructorId] = useState('')

  const instructors = useQuery({
    queryKey: ['admin', 'instructors', 'filter'],
    queryFn: () => api.admin.instructors({}),
  })

  const overview = useQuery({
    queryKey: ['analytics', 'overview', range, instructorId, 'admin'],
    queryFn: () =>
      instructorId
        ? api.analytics.overview({ range, instructor_id: instructorId })
        : api.admin.overview({ range }),
  })

  const series = useQuery({
    queryKey: ['analytics', 'timeseries', range, 'views', instructorId, 'admin'],
    queryFn: () => api.analytics.timeseries({ range, metric: 'views', instructor_id: instructorId }),
  })

  const audience = useQuery({
    queryKey: ['analytics', 'audience', range, instructorId, 'admin'],
    queryFn: () => api.analytics.audience({ range, instructor_id: instructorId }),
  })

  const top = useQuery({
    queryKey: ['analytics', 'top-videos', range, instructorId, 'admin'],
    queryFn: () =>
      api.analytics.topVideos({ range, sort: 'views', limit: 10, instructor_id: instructorId }),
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
        title={t('admin.overviewTitle')}
        description={t('admin.overviewSubtitle')}
        actions={
          <>
            <SimpleSelect
              className="w-[200px]"
              ariaLabel={t('admin.scopeLabel')}
              value={instructorId}
              onValueChange={setInstructorId}
              options={[
                { value: '', label: t('admin.scopeAll') },
                ...(instructors.data?.items ?? []).map((i) => ({ value: i.id, label: i.name.ru })),
              ]}
            />
            <RangePicker value={range} onChange={setRange} />
          </>
        }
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
        <CardHeader>
          <CardTitle>{t('dashboard.viewsOverTime')}</CardTitle>
        </CardHeader>
        <CardContent>
          {series.isPending ? (
            <ChartSkeleton height={280} />
          ) : (
            <TimeSeriesChart points={series.data?.points ?? []} metric="views" />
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
            {audience.isPending ? (
              <ChartSkeleton height={240} />
            ) : (
              <BreakdownBars data={levelData} height={240} />
            )}
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t('dashboard.topVideos')}</CardTitle>
        </CardHeader>
        <CardContent className="p-0 pb-2">
          {top.isPending ? (
            <div className="p-5 pt-0">
              <ChartSkeleton height={240} />
            </div>
          ) : (top.data?.items.length ?? 0) === 0 ? (
            <EmptyState title={t('dashboard.emptyTop')} />
          ) : (
            <Table>
              <THead>
                <TR>
                  <TH>{t('videos.title')}</TH>
                  <TH>{t('admin.instructor')}</TH>
                  <TH className="text-right">{t('metrics.views')}</TH>
                  <TH className="text-right">{t('metrics.watch_time')}</TH>
                  <TH className="text-right">{t('metrics.completion_rate')}</TH>
                </TR>
              </THead>
              <TBody>
                {(top.data?.items ?? []).map((row) => (
                  <TR key={row.video_id}>
                    <TD>
                      <Link
                        to={`/videos/${row.video_id}/analytics`}
                        className="flex items-center gap-3 hover:underline"
                      >
                        {row.thumbnail_url ? (
                          <img
                            src={row.thumbnail_url}
                            alt=""
                            className="h-10 w-16 shrink-0 rounded-lg object-cover"
                          />
                        ) : (
                          <div className="h-10 w-16 shrink-0 rounded-lg bg-muted" />
                        )}
                        <div className="min-w-0">
                          <p className="max-w-[20rem] truncate font-medium">
                            {bilingual({ ru: row.title_ru, en: row.title_en }, i18n.language)}
                          </p>
                          <div className="mt-1 flex flex-wrap items-center gap-1.5">
                            <SportBadge sport={row.sport} />
                            <LevelBadge level={row.skill_level} />
                          </div>
                        </div>
                      </Link>
                    </TD>
                    <TD className="whitespace-nowrap text-sm">{row.instructor_name_ru}</TD>
                    <TD className="text-right tabular">{compactNumber(row.views)}</TD>
                    <TD className="text-right tabular">{watchTime(row.watch_seconds)}</TD>
                    <TD className="text-right tabular">{percent(row.completion_rate)}</TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          )}
        </CardContent>
      </Card>
    </>
  )
}
