import { useState } from 'react'
import { useInfiniteQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { ClipboardList, Plus } from 'lucide-react'

import { api } from '@/lib/api'
import { formatDate, money } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/misc'
import { EmptyState, ErrorState, PageHeader } from '@/components/feedback'
import { ComplexityBadge, LevelBadge, RequestStatusBadge, TagList } from '@/components/badges'
import type { RequestStatus } from '@/types/api'

const STATUSES: RequestStatus[] = [
  'draft',
  'submitted',
  'in_review',
  'quoted',
  'accepted',
  'declined',
  'delivered',
]

export default function TrainingRequestsPage() {
  const { t, i18n } = useTranslation()
  const [status, setStatus] = useState<RequestStatus | ''>('')

  const query = useInfiniteQuery({
    queryKey: ['requests', { status }],
    queryFn: ({ pageParam }) => api.requests.list({ status, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const rows = query.data?.pages.flatMap((p) => p.items) ?? []

  return (
    <>
      <PageHeader
        title={t('requests.title')}
        description={t('requests.subtitle')}
        actions={
          <Button asChild>
            <Link to="/training-requests/new">
              <Plus className="h-4 w-4" />
              {t('requests.new')}
            </Link>
          </Button>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <SimpleSelect
          className="w-[220px]"
          ariaLabel={t('requests.filterStatus')}
          value={status}
          onValueChange={(v) => setStatus(v as RequestStatus | '')}
          options={[
            { value: '', label: `${t('requests.filterStatus')}: ${t('common.all')}` },
            ...STATUSES.map((s) => ({ value: s, label: t(`requestStatus.${s}`) })),
          ]}
        />
      </div>

      {query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.isPending ? (
        <div className="space-y-3">
          {Array.from({ length: 3 }).map((_, i) => (
            <Skeleton key={i} className="h-28 w-full" />
          ))}
        </div>
      ) : rows.length === 0 ? (
        <Card>
          <EmptyState
            icon={<ClipboardList className="h-5 w-5" />}
            title={t('requests.empty')}
            description={t('requests.emptyHint')}
            action={
              <Button size="sm" asChild>
                <Link to="/training-requests/new">
                  <Plus className="h-4 w-4" />
                  {t('requests.new')}
                </Link>
              </Button>
            }
          />
        </Card>
      ) : (
        <div className="space-y-3">
          {rows.map((req) => (
            <Card key={req.id} className="transition-colors hover:border-foreground/20">
              <CardContent className="p-0">
                <Link
                  to={`/training-requests/${req.id}`}
                  className="flex flex-wrap items-start gap-4 p-5 focus-ring"
                >
                  {req.thumbnail_url ? (
                    <img
                      src={req.thumbnail_url}
                      alt=""
                      className="h-20 w-32 shrink-0 rounded-card object-cover"
                      loading="lazy"
                    />
                  ) : (
                    <div className="flex h-20 w-32 shrink-0 items-center justify-center rounded-card bg-muted text-muted-foreground">
                      <ClipboardList className="h-5 w-5" />
                    </div>
                  )}

                  <div className="min-w-0 flex-1 space-y-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="font-medium">{req.title}</p>
                      <RequestStatusBadge status={req.status} />
                      {req.complexity && <ComplexityBadge complexity={req.complexity} />}
                    </div>
                    <p className="line-clamp-2 text-sm text-muted-foreground">{req.description}</p>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <LevelBadge level={req.skill_level} />
                      <TagList tags={req.tags} max={3} />
                    </div>
                  </div>

                  <div className="shrink-0 space-y-1 text-right">
                    {req.quoted_price_cents !== null && (
                      <p className="text-lg font-semibold tabular">
                        {money(req.quoted_price_cents)}
                      </p>
                    )}
                    <p className="text-xs text-muted-foreground">
                      {t('requests.createdOn')}: {formatDate(req.created_at, i18n.language)}
                    </p>
                  </div>
                </Link>
              </CardContent>
            </Card>
          ))}
          {query.hasNextPage && (
            <div className="flex justify-center">
              <Button
                variant="outline"
                onClick={() => void query.fetchNextPage()}
                disabled={query.isFetchingNextPage}
              >
                {query.isFetchingNextPage ? t('common.loading') : t('common.loadMore')}
              </Button>
            </div>
          )}
        </div>
      )}
    </>
  )
}
