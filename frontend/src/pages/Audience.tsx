import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { api } from '@/lib/api'
import { compactNumber, countryFlag, watchTime } from '@/lib/format'
import { NEUTRAL_SERIES, SPORT_COLOR, levelColor } from '@/lib/tokens'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import { BreakdownBars, DonutBreakdown } from '@/components/charts'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'
import { ChartSkeleton, EmptyState, ErrorState, PageHeader } from '@/components/feedback'
import type { Bucket, SkillLevel, Sport } from '@/types/api'

/** Platform/language keys come back as raw enum values; give them proper labels. */
function useDimensionLabel() {
  const { t } = useTranslation()
  return (dimension: 'platform' | 'language', key: string): string => {
    if (dimension === 'platform') {
      if (key === 'ios') return t('audience.ios')
      if (key === 'android') return t('audience.android')
    } else {
      if (key === 'ru') return t('audience.ru')
      if (key === 'en') return t('audience.en')
    }
    return key || t('common.unknown')
  }
}

export default function AudiencePage() {
  const { t } = useTranslation()
  const [range, setRange] = useAnalyticsRange()
  const label = useDimensionLabel()

  const query = useQuery({
    queryKey: ['analytics', 'audience', range],
    queryFn: () => api.analytics.audience({ range }),
  })

  const a = query.data?.audience

  const sportData =
    a?.sport
      .filter((b) => b.key === 'soccer' || b.key === 'boxing')
      .map((b) => ({
        label: t(`sports.${b.key as Sport}`),
        value: b.views,
        color: SPORT_COLOR[b.key as Sport],
      })) ?? []

  const levelData =
    a?.skill_level.map((b) => ({
      label: t(`levels.${b.key as SkillLevel}`),
      value: b.views,
      color: levelColor(b.key as SkillLevel),
    })) ?? []

  const platformData =
    a?.platform.map((b, i) => ({
      label: label('platform', b.key),
      value: b.views,
      color: NEUTRAL_SERIES[i % NEUTRAL_SERIES.length],
    })) ?? []

  const languageData =
    a?.language.map((b, i) => ({
      label: label('language', b.key),
      value: b.views,
      color: NEUTRAL_SERIES[(i + 2) % NEUTRAL_SERIES.length],
    })) ?? []

  const countries = a?.country ?? []
  const countryTotal = countries.reduce((sum, b) => sum + b.views, 0)

  if (query.isError) {
    return (
      <>
        <PageHeader title={t('audience.title')} description={t('audience.subtitle')} />
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      </>
    )
  }

  return (
    <>
      <PageHeader
        title={t('audience.title')}
        description={t('audience.subtitle')}
        actions={<RangePicker value={range} onChange={setRange} />}
      />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t('audience.bySport')}</CardTitle>
          </CardHeader>
          <CardContent>
            {query.isPending ? <ChartSkeleton height={240} /> : <DonutBreakdown data={sportData} />}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('audience.byLevel')}</CardTitle>
          </CardHeader>
          <CardContent>
            {query.isPending ? <ChartSkeleton height={240} /> : <BreakdownBars data={levelData} height={240} />}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('audience.byPlatform')}</CardTitle>
          </CardHeader>
          <CardContent>
            {query.isPending ? <ChartSkeleton height={240} /> : <DonutBreakdown data={platformData} />}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('audience.byLanguage')}</CardTitle>
          </CardHeader>
          <CardContent>
            {query.isPending ? <ChartSkeleton height={240} /> : <DonutBreakdown data={languageData} />}
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t('audience.byCountry')}</CardTitle>
        </CardHeader>
        <CardContent className="p-0 pb-2">
          {query.isPending ? (
            <div className="p-5 pt-0">
              <ChartSkeleton height={240} />
            </div>
          ) : countries.length === 0 ? (
            <EmptyState title={t('audience.empty')} />
          ) : (
            <CountryTable rows={countries} total={countryTotal} />
          )}
        </CardContent>
      </Card>
    </>
  )
}

function CountryTable({ rows, total }: { rows: Bucket[]; total: number }) {
  const { t } = useTranslation()
  return (
    <Table>
      <THead>
        <TR>
          <TH>{t('audience.byCountry')}</TH>
          <TH className="text-right">{t('metrics.views')}</TH>
          <TH className="text-right">{t('metrics.watch_time')}</TH>
          <TH className="text-right">{t('metrics.completes')}</TH>
          <TH className="w-32 text-right">{t('audience.share')}</TH>
        </TR>
      </THead>
      <TBody>
        {rows.map((row) => {
          const share = total > 0 ? (row.views / total) * 100 : 0
          return (
            <TR key={row.key || 'unknown'}>
              <TD className="font-medium">
                <span className="mr-2" aria-hidden>
                  {countryFlag(row.key)}
                </span>
                {row.key || t('common.unknown')}
              </TD>
              <TD className="text-right tabular">{compactNumber(row.views)}</TD>
              <TD className="text-right tabular">{watchTime(row.watch_seconds)}</TD>
              <TD className="text-right tabular">{compactNumber(row.completes)}</TD>
              <TD>
                <div className="flex items-center justify-end gap-2">
                  <div className="h-1.5 w-16 overflow-hidden rounded-full bg-muted">
                    <div
                      className="h-full brand-gradient"
                      style={{ width: `${Math.max(2, share)}%` }}
                    />
                  </div>
                  <span className="w-11 text-right text-xs tabular text-muted-foreground">
                    {share.toFixed(1)}%
                  </span>
                </div>
              </TD>
            </TR>
          )
        })}
      </TBody>
    </Table>
  )
}
