import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { api } from '@/lib/api'
import { compactNumber } from '@/lib/format'
import { CLUB_KPIS, SECONDARY_KPIS } from '@/lib/tokens'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { KpiGrid, Stat } from '@/components/metrics'
import { TimeSeriesChart } from '@/components/charts'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'
import { CardSkeletonGrid, ChartSkeleton, ErrorState, PageHeader } from '@/components/feedback'

export default function AdminOverviewPage() {
  const { t } = useTranslation()
  const [range, setRange] = useAnalyticsRange()

  const overview = useQuery({
    queryKey: ['admin', 'overview', range],
    queryFn: () => api.admin.overview({ range }),
  })

  const p = overview.data?.platform

  return (
    <>
      <PageHeader
        title={t('admin.overviewTitle')}
        description={t('admin.overviewSubtitle')}
        actions={<RangePicker value={range} onChange={setRange} />}
      />

      <Card>
        <CardContent className="flex flex-wrap items-center gap-x-10 gap-y-4 p-5">
          <Stat label={t('admin.clubs')} value={compactNumber(p?.clubs ?? 0)} />
          <Stat label={t('admin.activeClubs')} value={compactNumber(p?.active_clubs ?? 0)} />
          <Stat
            label={t('admin.pendingClubs')}
            value={compactNumber(p?.pending_clubs ?? 0)}
            tone={(p?.pending_clubs ?? 0) > 0 ? 'warning' : 'default'}
          />
          <Stat label={t('admin.students')} value={compactNumber(p?.students ?? 0)} />
          <Stat label={t('admin.activeStudents')} value={compactNumber(p?.active_students ?? 0)} />
          <Stat label={t('admin.codesIssued')} value={compactNumber(p?.codes_issued ?? 0)} />
          <Stat label={t('admin.codesActive')} value={compactNumber(p?.codes_active ?? 0)} />
          <Stat
            label={t('admin.openRequests')}
            value={compactNumber(p?.open_requests ?? 0)}
            tone={(p?.open_requests ?? 0) > 0 ? 'warning' : 'default'}
          />
          <Stat
            label={t('admin.pendingOrders')}
            value={compactNumber(p?.pending_orders ?? 0)}
            tone={(p?.pending_orders ?? 0) > 0 ? 'warning' : 'default'}
          />
          <Stat label={t('admin.generalVideos')} value={compactNumber(p?.general_videos ?? 0)} />
          <Stat label={t('admin.clubVideos')} value={compactNumber(p?.club_videos ?? 0)} />
        </CardContent>
      </Card>

      {overview.isError ? (
        <ErrorState error={overview.error} onRetry={() => void overview.refetch()} />
      ) : overview.isPending ? (
        <CardSkeletonGrid />
      ) : (
        <div className="space-y-4">
          <KpiGrid metrics={CLUB_KPIS} kpis={overview.data.kpis} sparkline={overview.data.sparkline} />
          <KpiGrid metrics={SECONDARY_KPIS} kpis={overview.data.kpis} />
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle>{t('dashboard.activityOverTime')}</CardTitle>
        </CardHeader>
        <CardContent>
          {overview.isPending ? (
            <ChartSkeleton height={280} />
          ) : (
            <TimeSeriesChart points={overview.data?.sparkline ?? []} metric="practices" />
          )}
        </CardContent>
      </Card>
    </>
  )
}
