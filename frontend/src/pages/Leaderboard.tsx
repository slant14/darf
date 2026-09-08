import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { Medal, Search, Trophy } from 'lucide-react'

import { api } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { useDebounced } from '@/hooks/useDebounced'
import { compactNumber, duration, relativeDays } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton, Switch } from '@/components/ui/misc'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import { Label } from '@/components/ui/label'
import { EmptyState, ErrorState, PageHeader } from '@/components/feedback'
import { InfoHint } from '@/components/InfoHint'
import { StudentStatusBadge } from '@/components/badges'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'

const SORTS = ['points', 'practices', 'training_time', 'videos_watched'] as const

/** Medal colours for the top three, the only decoration on this screen. */
const MEDAL = ['#E0A400', '#B9C2CC', '#B4703A']

export default function LeaderboardPage() {
  const { t, i18n } = useTranslation()
  const { accent } = useAuth()
  const [range, setRange] = useAnalyticsRange()
  const [sort, setSort] = useState<(typeof SORTS)[number]>('points')
  const [includeInactive, setIncludeInactive] = useState(false)
  const [searchInput, setSearchInput] = useState('')
  const search = useDebounced(searchInput)

  const query = useQuery({
    queryKey: ['analytics', 'leaderboard', range, sort, search, includeInactive],
    queryFn: () =>
      api.analytics.leaderboard({ range, sort, search, include_inactive: includeInactive, limit: 100 }),
  })

  const rows = query.data?.items ?? []

  return (
    <>
      <PageHeader
        title={t('leaderboard.title')}
        description={t('leaderboard.subtitle')}
        actions={<RangePicker value={range} onChange={setRange} />}
      />

      <div className="flex flex-wrap items-center gap-3">
        <div className="relative min-w-[200px] flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder={t('students.searchPlaceholder')}
            className="pl-9"
            aria-label={t('common.search')}
          />
        </div>
        <SimpleSelect
          className="w-[220px]"
          ariaLabel={t('leaderboard.sortBy')}
          value={sort}
          onValueChange={(v) => setSort(v as (typeof SORTS)[number])}
          options={SORTS.map((s) => ({ value: s, label: t(`metrics.${s}`) }))}
        />
        <div className="flex items-center gap-2 rounded-chip border border-border px-3 py-2">
          <Switch
            id="include_inactive"
            checked={includeInactive}
            onCheckedChange={setIncludeInactive}
          />
          <Label htmlFor="include_inactive" className="text-xs">
            {t('leaderboard.includeInactive')}
          </Label>
        </div>
      </div>

      <Card>
        {query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : query.isPending ? (
          <div className="space-y-2 p-5">
            {Array.from({ length: 8 }).map((_, i) => (
              <Skeleton key={i} className="h-12 w-full" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <EmptyState icon={<Trophy className="h-5 w-5" />} title={t('leaderboard.empty')} />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH className="w-14">{t('leaderboard.rank')}</TH>
                <TH>{t('leaderboard.student')}</TH>
                <TH>{t('students.squad')}</TH>
                <TH className="text-right">
                  <span className="inline-flex items-center gap-1">
                    {t('metrics.points')}
                    <InfoHint text={t('metricHints.points')} align="end" />
                  </span>
                </TH>
                <TH className="text-right">{t('metrics.practices')}</TH>
                <TH className="text-right">{t('metrics.videos_watched')}</TH>
                <TH className="text-right">{t('metrics.training_time')}</TH>
                <TH className="text-right">{t('students.lastActive')}</TH>
              </TR>
            </THead>
            <TBody>
              {rows.map((row, i) => (
                <TR key={row.student_id}>
                  <TD>
                    <span
                      className={cn(
                        'inline-flex h-7 w-7 items-center justify-center rounded-full text-xs font-semibold tabular',
                        i < 3 ? 'text-white' : 'bg-secondary text-muted-foreground',
                      )}
                      style={i < 3 ? { backgroundColor: MEDAL[i] } : undefined}
                    >
                      {i < 3 ? <Medal className="h-3.5 w-3.5" /> : i + 1}
                    </span>
                  </TD>
                  <TD>
                    <Link
                      to={`/students/${row.student_id}`}
                      className="font-medium hover:underline focus-ring"
                    >
                      {row.name}
                    </Link>
                    {row.status !== 'active' && (
                      <span className="ml-2">
                        <StudentStatusBadge status={row.status} />
                      </span>
                    )}
                  </TD>
                  <TD className="text-muted-foreground">{row.squad ?? '—'}</TD>
                  <TD className="text-right font-semibold tabular" style={{ color: accent }}>
                    {compactNumber(row.points)}
                  </TD>
                  <TD className="text-right tabular">{compactNumber(row.practices)}</TD>
                  <TD className="text-right tabular">{compactNumber(row.videos_watched)}</TD>
                  <TD className="text-right tabular">{duration(row.watch_seconds)}</TD>
                  <TD className="text-right text-xs text-muted-foreground">
                    {relativeDays(row.last_active, i18n.language)}
                  </TD>
                </TR>
              ))}
            </TBody>
          </Table>
        )}
      </Card>
    </>
  )
}
