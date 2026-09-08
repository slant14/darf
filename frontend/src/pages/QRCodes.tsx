import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { AlertTriangle, Ban, QrCode, Search, ShoppingCart } from 'lucide-react'

import { api } from '@/lib/api'
import { useDebounced } from '@/hooks/useDebounced'
import { compactNumber, formatDate, money } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/misc'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useToast } from '@/components/ui/toast'
import { EmptyState, ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { CodeStatusBadge, PlanBadge } from '@/components/badges'
import { Stat } from '@/components/metrics'
import type { ActivationCode, CodeStatus } from '@/types/api'

const STATUSES: CodeStatus[] = ['issued', 'active', 'revoked', 'replaced']

export default function QRCodesPage() {
  const { t, i18n } = useTranslation()
  const [status, setStatus] = useState<CodeStatus | ''>('')
  const [searchInput, setSearchInput] = useState('')
  const search = useDebounced(searchInput)

  const credits = useQuery({ queryKey: ['credits'], queryFn: () => api.codes.credits() })
  const query = useInfiniteQuery({
    queryKey: ['codes', { status, search }],
    queryFn: ({ pageParam }) => api.codes.list({ status, search, cursor: pageParam, limit: 20 }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const codes = query.data?.pages.flatMap((p) => p.items) ?? []
  const balance = credits.data?.balance ?? 0
  const lowBalance = credits.data !== undefined && balance <= 5

  return (
    <>
      <PageHeader
        title={t('qr.title')}
        description={t('qr.subtitle')}
        actions={
          <Button asChild>
            <Link to="/qr-codes/order">
              <ShoppingCart className="h-4 w-4" />
              {t('orders.title')}
            </Link>
          </Button>
        }
      />

      <Card>
        <CardContent className="flex flex-wrap items-center gap-x-10 gap-y-4 p-5">
          {credits.isPending ? (
            <Skeleton className="h-12 w-full" />
          ) : (
            <>
              <Stat
                label={t('qr.balance')}
                value={compactNumber(balance)}
                hint={t('metricHints.codeBalance')}
                tone={lowBalance ? 'warning' : 'default'}
              />
              <Stat
                label={t('qr.quota')}
                value={compactNumber(credits.data?.period_quota ?? 0)}
                hint={t('metricHints.codeQuota')}
              />
              <Stat label={t('qr.granted')} value={compactNumber(credits.data?.granted_total ?? 0)} />
              <Stat label={t('qr.purchased')} value={compactNumber(credits.data?.purchased_total ?? 0)} />
              <Stat label={t('qr.issuedTotal')} value={compactNumber(credits.data?.issued_total ?? 0)} />
              <div className="flex flex-col gap-1">
                <span className="text-[11px] uppercase tracking-wide text-muted-foreground">
                  {t('club.plan')}
                </span>
                <div className="flex items-center gap-2">
                  {credits.data && <PlanBadge plan={credits.data.plan} />}
                  <span className="text-xs text-muted-foreground">
                    {money(credits.data?.unit_price_cents ?? 0)}
                  </span>
                </div>
              </div>
            </>
          )}
        </CardContent>
      </Card>

      {lowBalance && (
        <div className="flex flex-wrap items-center gap-3 rounded-card border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-600 dark:text-amber-400">
          <AlertTriangle className="h-4 w-4 shrink-0" />
          <span className="flex-1">{balance === 0 ? t('qr.noCredits') : t('qr.lowBalance')}</span>
          <Button size="sm" variant="outline" asChild>
            <Link to="/qr-codes/order">{t('dashboard.orderMore')}</Link>
          </Button>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-[200px] flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder={t('qr.searchPlaceholder')}
            className="pl-9"
            aria-label={t('common.search')}
          />
        </div>
        <SimpleSelect
          className="w-[200px]"
          ariaLabel={t('qr.filterStatus')}
          value={status}
          onValueChange={(v) => setStatus(v as CodeStatus | '')}
          options={[
            { value: '', label: `${t('qr.filterStatus')}: ${t('common.all')}` },
            ...STATUSES.map((s) => ({ value: s, label: t(`codeStatus.${s}`) })),
          ]}
        />
      </div>

      <Card>
        {query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : query.isPending ? (
          <div className="space-y-2 p-5">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-12 w-full" />
            ))}
          </div>
        ) : codes.length === 0 ? (
          <EmptyState icon={<QrCode className="h-5 w-5" />} title={t('qr.empty')} />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>{t('leaderboard.student')}</TH>
                <TH>{t('qr.title')}</TH>
                <TH>{t('common.status')}</TH>
                <TH>{t('qr.reasonLabel')}</TH>
                <TH>{t('qr.issued')}</TH>
                <TH>{t('qr.activated')}</TH>
                <TH className="text-right">{t('common.actions')}</TH>
              </TR>
            </THead>
            <TBody>
              {codes.map((code) => (
                <CodeRow key={code.id} code={code} lang={i18n.language} />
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

function CodeRow({ code, lang }: { code: ActivationCode; lang: string }) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [confirm, setConfirm] = useState(false)

  const revoke = useMutation({
    mutationFn: () => api.codes.revoke(code.id),
    onSuccess: () => {
      setConfirm(false)
      void queryClient.invalidateQueries({ queryKey: ['codes'] })
      void queryClient.invalidateQueries({ queryKey: ['students'] })
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  const live = code.status === 'issued' || code.status === 'active'

  return (
    <TR>
      <TD>
        <Link to={`/students/${code.student_id}`} className="font-medium hover:underline focus-ring">
          {code.student_name}
        </Link>
      </TD>
      <TD className="font-mono text-xs tracking-wider tabular">{code.code}</TD>
      <TD>
        <CodeStatusBadge status={code.status} />
      </TD>
      <TD className="text-xs text-muted-foreground">{t(`codeReason.${code.reason}`)}</TD>
      <TD className="text-xs text-muted-foreground">{formatDate(code.issued_at, lang)}</TD>
      <TD className="text-xs text-muted-foreground">
        {code.activated_at ? formatDate(code.activated_at, lang) : t('qr.notScanned')}
      </TD>
      <TD className="text-right">
        {live && (
          <Button variant="ghost" size="sm" onClick={() => setConfirm(true)}>
            <Ban className="h-4 w-4" />
            {t('qr.revokeAction')}
          </Button>
        )}
        <Dialog open={confirm} onOpenChange={setConfirm}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t('qr.revokeTitle')}</DialogTitle>
              <DialogDescription>{t('qr.revokeBody')}</DialogDescription>
            </DialogHeader>
            <p className="font-mono text-sm">{code.code}</p>
            <DialogFooter>
              <Button variant="outline" onClick={() => setConfirm(false)}>
                {t('common.cancel')}
              </Button>
              <Button variant="destructive" onClick={() => revoke.mutate()} disabled={revoke.isPending}>
                {t('qr.revokeAction')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </TD>
    </TR>
  )
}
