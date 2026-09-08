import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { QrCode } from 'lucide-react'

import { api } from '@/lib/api'
import { formatDate, money } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/misc'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import { useToast } from '@/components/ui/toast'
import { EmptyState, ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { OrderStatusBadge, PlanBadge } from '@/components/badges'
import type { OrderStatus } from '@/types/api'

const STATUSES: OrderStatus[] = ['pending', 'paid', 'cancelled']

export default function AdminOrdersPage() {
  const { t, i18n } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [status, setStatus] = useState<OrderStatus | ''>('pending')

  const query = useInfiniteQuery({
    queryKey: ['admin', 'orders', { status }],
    queryFn: ({ pageParam }) => api.admin.orders({ status, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const pay = useMutation({
    mutationFn: (id: string) => api.admin.payOrder(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'orders'] })
      toast({ title: t('orders.paid'), variant: 'success' })
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  const rows = query.data?.pages.flatMap((p) => p.items) ?? []

  return (
    <>
      <PageHeader title={t('admin.ordersTitle')} description={t('admin.ordersSubtitle')} />

      <div className="flex flex-wrap items-center gap-2">
        <SimpleSelect
          className="w-[210px]"
          ariaLabel={t('common.status')}
          value={status}
          onValueChange={(v) => setStatus(v as OrderStatus | '')}
          options={[
            { value: '', label: `${t('common.status')}: ${t('common.all')}` },
            ...STATUSES.map((s) => ({ value: s, label: t(`orderStatus.${s}`) })),
          ]}
        />
      </div>

      <Card>
        {query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : query.isPending ? (
          <div className="space-y-2 p-5">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-12 w-full" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <EmptyState icon={<QrCode className="h-5 w-5" />} title={t('orders.empty')} />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>{t('auth.clubName')}</TH>
                <TH>{t('club.plan')}</TH>
                <TH className="text-right">{t('orders.quantity')}</TH>
                <TH className="text-right">{t('orders.discount')}</TH>
                <TH className="text-right">{t('orders.totalDue')}</TH>
                <TH>{t('common.status')}</TH>
                <TH>{t('orders.orderedOn')}</TH>
                <TH className="text-right">{t('common.actions')}</TH>
              </TR>
            </THead>
            <TBody>
              {rows.map((order) => (
                <TR key={order.id}>
                  <TD className="font-medium">{order.club_name}</TD>
                  <TD>
                    <PlanBadge plan={order.plan} />
                  </TD>
                  <TD className="text-right tabular">{order.quantity}</TD>
                  <TD className="text-right tabular">
                    {order.discount_pct > 0 ? `−${order.discount_pct}%` : '—'}
                  </TD>
                  <TD className="text-right font-medium tabular">{money(order.total_cents)}</TD>
                  <TD>
                    <OrderStatusBadge status={order.status} />
                  </TD>
                  <TD className="text-xs text-muted-foreground">
                    {formatDate(order.created_at, i18n.language)}
                  </TD>
                  <TD className="text-right">
                    {order.status === 'pending' && (
                      <Button size="sm" onClick={() => pay.mutate(order.id)} disabled={pay.isPending}>
                        {t('admin.markPaid')}
                      </Button>
                    )}
                  </TD>
                </TR>
              ))}
            </TBody>
          </Table>
        )}
      </Card>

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
    </>
  )
}
