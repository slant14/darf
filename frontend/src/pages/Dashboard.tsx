import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { ArrowRight, QrCode, Trophy } from 'lucide-react'

import { api } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { compactNumber, duration, percent } from '@/lib/format'
import { CHART_METRICS, CLUB_KPIS, SECONDARY_KPIS, SOURCE_COLOR, levelColor } from '@/lib/tokens'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { SimpleSelect } from '@/components/ui/select'
import { Progress, Skeleton } from '@/components/ui/misc'
import { KpiGrid } from '@/components/metrics'
import { InfoHint, TitleWithHint } from '@/components/InfoHint'
import { BreakdownBars, DonutBreakdown, TimeSeriesChart } from '@/components/charts'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'
import { CardSkeletonGrid, ChartSkeleton, EmptyState, ErrorState, PageHeader } from '@/components/feedback'
import { LevelBadge, SourceBadge } from '@/components/badges'
import type { MetricKey, SkillLevel, VideoRow } from '@/types/api'

export default function DashboardPage() {
  const { t, i18n } = useTranslation()
  const { club, accent } = useAuth()
  const [range, setRange] = useAnalyticsRange()
  const [metric, setMetric] = useState<MetricKey>('practices')
  const [interval, setInterval] = useState<'day' | 'week' | 'month'>('day')
  const [topSort, setTopSort] = useState('practices')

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
    queryFn: () => api.analytics.topVideos({ range, sort: topSort, limit: 6 }),
  })
  const leaders = useQuery({
    queryKey: ['analytics', 'leaderboard', range, 'preview'],
    queryFn: () => api.analytics.leaderboard({ range, sort: 'points', limit: 5 }),
  })
  const breakdowns = useQuery({
    queryKey: ['analytics', 'breakdowns', range],
    queryFn: () => api.analytics.breakdowns({ range }),
  })
  const credits = useQuery({ queryKey: ['credits'], queryFn: () => api.codes.credits() })

  const levelData =
    breakdowns.data?.level.map((b) => ({
      label: t(`levels.${b.key as SkillLevel}`),
      value: b.practices,
      color: levelColor(b.key as SkillLevel),
    })) ?? []

  const squadData =
    breakdowns.data?.squad.map((b) => ({
      label: b.key || t('dashboard.noSquad'),
      value: b.practices,
    })) ?? []

  const sourceData =
    breakdowns.data?.source.map((b) => ({
      label: b.key === 'general' ? t('dashboard.general') : t('dashboard.club'),
      value: b.practices,
      color: SOURCE_COLOR[b.key] ?? SOURCE_COLOR.club,
    })) ?? []

  const leaderRows = leaders.data?.items ?? []
  const roster = overview.data?.roster_size ?? 0
  const active = overview.data?.kpis.active_students.value ?? 0
  const coverage = roster > 0 ? Math.min(100, (active / roster) * 100) : 0
  const balance = credits.data?.balance ?? 0

  return (
    <>
      <PageHeader
        title={club ? t('dashboard.greeting', { name: club.name }) : t('dashboard.title')}
        description={t('dashboard.subtitle')}
        actions={<RangePicker value={range} onChange={setRange} />}
      />

      {overview.isError ? (
        <ErrorState error={overview.error} onRetry={() => void overview.refetch()} />
      ) : overview.isPending ? (
        <CardSkeletonGrid />
      ) : (
        <div className="space-y-4">
          <KpiGrid
            metrics={CLUB_KPIS}
            kpis={overview.data.kpis}
            sparkline={overview.data.sparkline}
            accent={accent}
          />
          <KpiGrid metrics={SECONDARY_KPIS} kpis={overview.data.kpis} accent={accent} />
        </div>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        {/* Roster coverage answers the first question a club owner asks: is the
            squad actually using it? */}
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm">
              <TitleWithHint
                title={t('metrics.active_students')}
                hint={t('metricHints.rosterCoverage')}
              />
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <p className="text-2xl font-semibold tabular">
              {compactNumber(active)}
              <span className="text-base font-normal text-muted-foreground">
                {' '}
                {t('common.of')} {compactNumber(roster)}
              </span>
            </p>
            <Progress value={coverage} />
            <p className="text-xs text-muted-foreground">
              {t('dashboard.rosterCoverage', { active, total: roster })}
            </p>
          </CardContent>
        </Card>

        {/* QR balance sits on the dashboard because running out of codes stops
            new students from joining. */}
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="flex items-center gap-1.5 text-sm">
              <QrCode className="h-4 w-4 text-muted-foreground" />
              {t('dashboard.codesWidget')}
              <InfoHint text={t('metricHints.codeBalance')} />
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            {credits.isPending ? (
              <Skeleton className="h-16 w-full" />
            ) : (
              <>
                <p
                  className={
                    balance <= 3 ? 'text-2xl font-semibold tabular text-amber-500' : 'text-2xl font-semibold tabular'
                  }
                >
                  {compactNumber(balance)}
                </p>
                <div className="flex flex-wrap gap-4 text-xs text-muted-foreground">
                  <span>
                    {t('qr.quota')}: <span className="tabular">{credits.data?.period_quota}</span>
                  </span>
                  <span>
                    {t('qr.purchased')}: <span className="tabular">{credits.data?.purchased_total}</span>
                  </span>
                  <span>
                    {t('qr.issuedTotal')}: <span className="tabular">{credits.data?.issued_total}</span>
                  </span>
                </div>
                <Button variant="outline" size="sm" asChild>
                  <Link to="/qr-codes/order">{t('dashboard.orderMore')}</Link>
                </Button>
              </>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="flex items-center gap-1.5 text-sm">
              <Trophy className="h-4 w-4 text-muted-foreground" />
              {t('dashboard.leaderboardPreview')}
              <InfoHint text={t('metricHints.leaderboardPoints')} />
            </CardTitle>
            <Button variant="ghost" size="sm" asChild>
              <Link to="/leaderboard">
                {t('dashboard.seeAll')}
                <ArrowRight className="h-4 w-4" />
              </Link>
            </Button>
          </CardHeader>
          <CardContent className="p-0 pb-3">
            {leaders.isPending ? (
              <div className="space-y-2 px-5">
                {Array.from({ length: 4 }).map((_, i) => (
                  <Skeleton key={i} className="h-8 w-full" />
                ))}
              </div>
            ) : leaderRows.length === 0 ? (
              <EmptyState title={t('leaderboard.empty')} className="py-6" />
            ) : (
              <ol className="divide-y divide-border">
                {leaderRows.map((row, i) => (
                  <li key={row.student_id}>
                    <Link
                      to={`/students/${row.student_id}`}
                      className="flex items-center gap-3 px-5 py-2 text-sm transition-colors hover:bg-secondary/50 focus-ring"
                    >
                      <span className="w-4 shrink-0 font-semibold tabular text-muted-foreground">
                        {i + 1}
                      </span>
                      <span className="min-w-0 flex-1 truncate">{row.name}</span>
                      <span className="shrink-0 font-semibold tabular" style={{ color: accent }}>
                        {compactNumber(row.points)}
                      </span>
                    </Link>
                  </li>
                ))}
              </ol>
            )}
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader className="flex-row flex-wrap items-center justify-between gap-3 space-y-0">
          <CardTitle>
            <TitleWithHint
              title={t('dashboard.activityOverTime')}
              hint={t(`metricHints.${metric}`)}
            />
          </CardTitle>
          <div className="flex flex-wrap items-center gap-2">
            <SimpleSelect
              className="h-9 w-[200px]"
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
            <TimeSeriesChart points={series.data.points} metric={metric} color={accent} />
          )}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <Card>
          <CardHeader>
            <CardTitle className="text-sm">{t('dashboard.levelSplit')}</CardTitle>
          </CardHeader>
          <CardContent>
            {breakdowns.isPending ? (
              <ChartSkeleton height={240} />
            ) : (
              <BreakdownBars data={levelData} height={240} />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-sm">{t('dashboard.squadSplit')}</CardTitle>
          </CardHeader>
          <CardContent>
            {breakdowns.isPending ? (
              <ChartSkeleton height={240} />
            ) : (
              <BreakdownBars data={squadData} height={240} />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-sm">{t('dashboard.sourceSplit')}</CardTitle>
          </CardHeader>
          <CardContent>
            {breakdowns.isPending ? (
              <ChartSkeleton height={240} />
            ) : (
              <DonutBreakdown data={sourceData} />
            )}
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
              { value: 'practices', label: t('dashboard.byPractices') },
              { value: 'training_time', label: t('dashboard.byTrainingTime') },
              { value: 'students', label: t('dashboard.byStudents') },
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
                <TopVideoRowItem key={row.video_id} row={row} rank={i + 1} lang={i18n.language} />
              ))}
            </ol>
          )}
        </CardContent>
      </Card>
    </>
  )
}

function TopVideoRowItem({ row, rank, lang }: { row: VideoRow; rank: number; lang: string }) {
  const { t } = useTranslation()
  const title = lang.startsWith('en') && row.title_en ? row.title_en : row.title_ru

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
            <LevelBadge level={row.skill_level} />
            <SourceBadge isGeneral={row.is_general} />
            {row.trainer_name && (
              <span className="text-xs text-muted-foreground">{row.trainer_name}</span>
            )}
          </div>
        </div>

        <dl className="hidden shrink-0 gap-6 text-right sm:flex">
          <div>
            <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
              {t('metrics.practices')}
            </dt>
            <dd className="text-sm font-semibold tabular">{compactNumber(row.practices)}</dd>
          </div>
          <div>
            <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
              {t('metrics.training_time')}
            </dt>
            <dd className="text-sm font-semibold tabular">{duration(row.watch_seconds)}</dd>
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
