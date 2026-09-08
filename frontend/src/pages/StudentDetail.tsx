import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { ArrowLeft, QrCode } from 'lucide-react'
import { useState } from 'react'

import { api } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { compactNumber, duration, formatDate, percent } from '@/lib/format'
import { levelColor } from '@/lib/tokens'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/misc'
import { KpiGrid } from '@/components/metrics'
import { BreakdownBars, TimeSeriesChart } from '@/components/charts'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'
import { CardSkeletonGrid, ChartSkeleton, EmptyState, ErrorState, PageHeader } from '@/components/feedback'
import { CodeStatusBadge, LevelBadge, SourceBadge, StudentStatusBadge } from '@/components/badges'
import { StudentQRDialog } from '@/components/StudentQRDialog'
import type { MetricKey, SkillLevel } from '@/types/api'

const PRIMARY: MetricKey[] = ['practices', 'videos_watched', 'training_time', 'points']
const SECONDARY: MetricKey[] = ['starts', 'completion_rate', 'avg_session_time', 'avg_rating']

export default function StudentDetailPage() {
  const { id = '' } = useParams()
  const { t, i18n } = useTranslation()
  const { accent, club } = useAuth()
  const [range, setRange] = useAnalyticsRange()
  const [qrOpen, setQrOpen] = useState(false)

  const studentQuery = useQuery({
    queryKey: ['student', id],
    queryFn: () => api.students.get(id),
  })
  const statsQuery = useQuery({
    queryKey: ['analytics', 'student', id, range],
    queryFn: () => api.analytics.student(id, { range }),
  })

  const student = studentQuery.data
  const stats = statsQuery.data

  const levelData =
    stats?.level.map((b) => ({
      label: t(`levels.${b.key as SkillLevel}`),
      value: b.practices,
      color: levelColor(b.key as SkillLevel),
    })) ?? []

  if (studentQuery.isError) {
    return <ErrorState error={studentQuery.error} onRetry={() => void studentQuery.refetch()} />
  }

  return (
    <>
      <PageHeader
        title={student?.name ?? t('students.detailTitle')}
        description={club?.name}
        actions={
          <>
            <RangePicker value={range} onChange={setRange} />
            <Button variant="outline" onClick={() => setQrOpen(true)}>
              <QrCode className="h-4 w-4" />
              {t('students.qr')}
            </Button>
            <Button variant="ghost" asChild>
              <Link to="/students">
                <ArrowLeft className="h-4 w-4" />
                {t('nav.students')}
              </Link>
            </Button>
          </>
        }
      />

      {student ? (
        <Card>
          <CardContent className="flex flex-wrap items-center gap-x-6 gap-y-3 p-5">
            <div className="flex flex-wrap items-center gap-2">
              <StudentStatusBadge status={student.status} />
              {student.code && <CodeStatusBadge status={student.code.status} />}
            </div>
            <div className="text-sm">
              <span className="text-muted-foreground">{t('students.squad')}: </span>
              {student.squad ?? '—'}
            </div>
            <div className="text-sm">
              <span className="text-muted-foreground">{t('videos.created')}: </span>
              {formatDate(student.created_at, i18n.language)}
            </div>
            {student.activated_at && (
              <div className="text-sm">
                <span className="text-muted-foreground">{t('qr.activated')}: </span>
                {formatDate(student.activated_at, i18n.language)}
              </div>
            )}
          </CardContent>
        </Card>
      ) : (
        <Skeleton className="h-[72px] w-full" />
      )}

      {statsQuery.isError ? (
        <ErrorState error={statsQuery.error} onRetry={() => void statsQuery.refetch()} />
      ) : statsQuery.isPending ? (
        <CardSkeletonGrid />
      ) : (
        <div className="space-y-4">
          <KpiGrid
            metrics={PRIMARY}
            kpis={stats?.kpis}
            sparkline={stats?.practices_timeseries}
            accent={accent}
          />
          <KpiGrid metrics={SECONDARY} kpis={stats?.kpis} accent={accent} />
        </div>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>{t('students.activity')}</CardTitle>
          </CardHeader>
          <CardContent>
            {statsQuery.isPending ? (
              <ChartSkeleton height={260} />
            ) : (
              <TimeSeriesChart
                points={stats?.practices_timeseries ?? []}
                metric="practices"
                color={accent}
                height={260}
              />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-sm">{t('dashboard.levelSplit')}</CardTitle>
          </CardHeader>
          <CardContent>
            {statsQuery.isPending ? <ChartSkeleton height={240} /> : <BreakdownBars data={levelData} height={240} />}
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t('students.topVideos')}</CardTitle>
        </CardHeader>
        <CardContent className="p-0 pb-2">
          {statsQuery.isPending ? (
            <div className="space-y-2 p-5 pt-0">
              {Array.from({ length: 3 }).map((_, i) => (
                <Skeleton key={i} className="h-14 w-full" />
              ))}
            </div>
          ) : (stats?.top_videos.length ?? 0) === 0 ? (
            <EmptyState title={t('students.noActivity')} />
          ) : (
            <ul className="divide-y divide-border">
              {stats?.top_videos.map((row) => (
                <li key={row.video_id}>
                  <Link
                    to={`/videos/${row.video_id}/analytics`}
                    className="flex items-center gap-4 px-5 py-3 transition-colors hover:bg-secondary/50 focus-ring"
                  >
                    {row.thumbnail_url ? (
                      <img
                        src={row.thumbnail_url}
                        alt=""
                        className="h-10 w-16 shrink-0 rounded-lg object-cover"
                        loading="lazy"
                      />
                    ) : (
                      <div className="h-10 w-16 shrink-0 rounded-lg bg-muted" />
                    )}
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-medium">
                        {i18n.language.startsWith('en') && row.title_en ? row.title_en : row.title_ru}
                      </p>
                      <div className="mt-1 flex flex-wrap items-center gap-1.5">
                        <LevelBadge level={row.skill_level} />
                        <SourceBadge isGeneral={row.is_general} />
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
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      {student && (
        <StudentQRDialog student={student} open={qrOpen} onOpenChange={setQrOpen} />
      )}
    </>
  )
}
