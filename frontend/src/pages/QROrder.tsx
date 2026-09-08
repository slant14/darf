import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { ArrowLeft, Check, Loader2, Minus, Plus, ShoppingCart } from 'lucide-react'

import { api } from '@/lib/api'
import { compactNumber, formatDate, money } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/misc'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import { useToast } from '@/components/ui/toast'
import { EmptyState, PageHeader, useErrorMessage } from '@/components/feedback'
import { OrderStatusBadge, PlanBadge } from '@/components/badges'
import { InfoHint } from '@/components/InfoHint'
import type { BillingPlan, DiscountTier } from '@/types/api'

/**
 * The tiers and prices mirror `internal/billing` so the calculator answers
 * instantly as the club types. The order the club actually places is priced by
 * the API, which stays the single source of truth.
 */
const TIERS: DiscountTier[] = [
  { MinQuantity: 100, DiscountPct: 25 },
  { MinQuantity: 40, DiscountPct: 20 },
  { MinQuantity: 25, DiscountPct: 10 },
  { MinQuantity: 10, DiscountPct: 5 },
]

const UNIT_PRICE: Record<BillingPlan, number> = { monthly: 500, yearly: 400 }

const MAX_QUANTITY = 10000

function discountFor(quantity: number): number {
  for (const tier of TIERS) {
    if (quantity >= tier.MinQuantity) return tier.DiscountPct
  }
  return 0
}

function quoteFor(plan: BillingPlan, quantity: number) {
  const unit = UNIT_PRICE[plan]
  const pct = discountFor(quantity)
  const subtotal = unit * quantity
  // Integer-cent rounding, exactly as the server computes it.
  const discount = Math.floor((subtotal * pct) / 100)
  const total = subtotal - discount
  const next = [...TIERS].reverse().find((tier) => quantity < tier.MinQuantity)
  return {
    unit,
    pct,
    subtotal,
    discount,
    total,
    effectiveUnit: quantity > 0 ? Math.floor(total / quantity) : unit,
    next: next ? { ...next, missing: next.MinQuantity - quantity } : null,
  }
}

const PRESETS = [10, 25, 40, 100]

export default function QROrderPage() {
  const { t, i18n } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [quantity, setQuantity] = useState(25)

  const credits = useQuery({ queryKey: ['credits'], queryFn: () => api.codes.credits() })
  const orders = useQuery({ queryKey: ['orders'], queryFn: () => api.codes.orders({}) })

  const plan: BillingPlan = credits.data?.plan ?? 'monthly'
  const quote = useMemo(() => quoteFor(plan, Math.max(1, quantity)), [plan, quantity])

  const place = useMutation({
    mutationFn: () => api.codes.order(Math.max(1, quantity)),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['orders'] })
      toast({ title: t('orders.placed'), variant: 'success' })
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  const pay = useMutation({
    mutationFn: (id: string) => api.codes.pay(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['orders'] })
      void queryClient.invalidateQueries({ queryKey: ['credits'] })
      toast({ title: t('orders.paid'), variant: 'success' })
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  const cancel = useMutation({
    mutationFn: (id: string) => api.codes.cancelOrder(id),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['orders'] }),
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  return (
    <>
      <PageHeader
        title={t('orders.title')}
        description={t('orders.subtitle')}
        actions={
          <Button variant="ghost" asChild>
            <Link to="/qr-codes">
              <ArrowLeft className="h-4 w-4" />
              {t('qr.title')}
            </Link>
          </Button>
        }
      />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>{t('orders.calculator')}</CardTitle>
            <CardDescription>{t('orders.tiersNote')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-6">
            <div className="flex flex-wrap items-end gap-3">
              <Field label={t('orders.quantity')} htmlFor="quantity" className="w-[220px]">
                <div className="flex items-center gap-1">
                  <Button
                    type="button"
                    variant="outline"
                    size="icon"
                    aria-label="-10"
                    onClick={() => setQuantity((q) => Math.max(1, q - 10))}
                  >
                    <Minus className="h-4 w-4" />
                  </Button>
                  <Input
                    id="quantity"
                    type="number"
                    min={1}
                    max={MAX_QUANTITY}
                    value={quantity}
                    className="text-center tabular"
                    onChange={(e) => {
                      const v = Number(e.target.value)
                      setQuantity(Number.isFinite(v) ? Math.min(MAX_QUANTITY, Math.max(0, Math.trunc(v))) : 0)
                    }}
                  />
                  <Button
                    type="button"
                    variant="outline"
                    size="icon"
                    aria-label="+10"
                    onClick={() => setQuantity((q) => Math.min(MAX_QUANTITY, q + 10))}
                  >
                    <Plus className="h-4 w-4" />
                  </Button>
                </div>
              </Field>

              <div className="flex flex-wrap gap-1.5">
                {PRESETS.map((p) => (
                  <Button
                    key={p}
                    type="button"
                    variant={quantity === p ? 'secondary' : 'outline'}
                    size="sm"
                    onClick={() => setQuantity(p)}
                  >
                    {p}
                  </Button>
                ))}
              </div>
            </div>

            <input
              type="range"
              min={1}
              max={150}
              value={Math.min(150, Math.max(1, quantity))}
              onChange={(e) => setQuantity(Number(e.target.value))}
              aria-label={t('orders.quantity')}
              className="w-full accent-primary"
            />

            <dl className="grid grid-cols-1 gap-x-8 gap-y-3 sm:grid-cols-2">
              <Row label={t('orders.yourPlan')}>
                <span className="flex items-center gap-2">
                  <PlanBadge plan={plan} />
                </span>
              </Row>
              <Row label={t('orders.unitPrice')}>{money(quote.unit)}</Row>
              <Row label={t('orders.subtotal')}>{money(quote.subtotal)}</Row>
              <Row label={t('orders.discount')}>
                {quote.pct > 0 ? (
                  <span className="text-emerald-500">
                    −{money(quote.discount)} ({quote.pct}%)
                  </span>
                ) : (
                  <span className="text-muted-foreground">{t('orders.noDiscount')}</span>
                )}
              </Row>
              <Row label={t('orders.effectiveUnit')}>{money(quote.effectiveUnit)}</Row>
              <Row label={t('orders.totalDue')} strong>
                {money(quote.total)}
              </Row>
            </dl>

            {quote.next && (
              <p className="rounded-chip bg-secondary px-3 py-2 text-sm">
                {t('orders.nextTier', { count: quote.next.missing, pct: quote.next.DiscountPct })}
              </p>
            )}

            <div className="flex flex-wrap items-center gap-3">
              <Button onClick={() => place.mutate()} disabled={quantity < 1 || place.isPending}>
                {place.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <ShoppingCart className="h-4 w-4" />
                )}
                {t('orders.place')}
              </Button>
              <span className="text-xs text-muted-foreground">{t('orders.payHint')}</span>
            </div>
          </CardContent>
        </Card>

        <div className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-1.5 text-sm">
                {t('qr.balance')}
                <InfoHint text={t('metricHints.codeBalance')} />
              </CardTitle>
            </CardHeader>
            <CardContent>
              {credits.isPending ? (
                <Skeleton className="h-8 w-24" />
              ) : (
                <p className="text-3xl font-semibold tabular">
                  {compactNumber(credits.data?.balance ?? 0)}
                </p>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-sm">{t('orders.tiers')}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-2">
              {[...TIERS].reverse().map((tier) => {
                const active = quote.pct === tier.DiscountPct
                return (
                  <div
                    key={tier.MinQuantity}
                    className={cn(
                      'flex items-center justify-between rounded-chip px-3 py-2 text-sm',
                      active ? 'bg-primary/15 font-medium text-primary' : 'text-muted-foreground',
                    )}
                  >
                    <span>{t('orders.tierRow', { count: tier.MinQuantity })}</span>
                    <span className="flex items-center gap-1.5 tabular">
                      −{tier.DiscountPct}%{active && <Check className="h-3.5 w-3.5" />}
                    </span>
                  </div>
                )
              })}
              <p className="pt-1 text-xs text-muted-foreground">{t('orders.tiersNote')}</p>
            </CardContent>
          </Card>
        </div>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t('orders.history')}</CardTitle>
        </CardHeader>
        <CardContent className="p-0 pb-2">
          {orders.isPending ? (
            <div className="space-y-2 p-5 pt-0">
              {Array.from({ length: 3 }).map((_, i) => (
                <Skeleton key={i} className="h-12 w-full" />
              ))}
            </div>
          ) : (orders.data?.items.length ?? 0) === 0 ? (
            <EmptyState title={t('orders.empty')} />
          ) : (
            <Table>
              <THead>
                <TR>
                  <TH>{t('orders.orderedOn')}</TH>
                  <TH className="text-right">{t('orders.quantity')}</TH>
                  <TH className="text-right">{t('orders.discount')}</TH>
                  <TH className="text-right">{t('orders.totalDue')}</TH>
                  <TH>{t('common.status')}</TH>
                  <TH className="text-right">{t('common.actions')}</TH>
                </TR>
              </THead>
              <TBody>
                {orders.data?.items.map((order) => (
                  <TR key={order.id}>
                    <TD className="text-muted-foreground">
                      {formatDate(order.created_at, i18n.language)}
                    </TD>
                    <TD className="text-right tabular">{order.quantity}</TD>
                    <TD className="text-right tabular">
                      {order.discount_pct > 0 ? `−${order.discount_pct}%` : '—'}
                    </TD>
                    <TD className="text-right font-medium tabular">{money(order.total_cents)}</TD>
                    <TD>
                      <OrderStatusBadge status={order.status} />
                    </TD>
                    <TD className="text-right">
                      {order.status === 'pending' && (
                        <div className="flex justify-end gap-2">
                          <Button
                            size="sm"
                            onClick={() => pay.mutate(order.id)}
                            disabled={pay.isPending}
                          >
                            {t('orders.pay')}
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => cancel.mutate(order.id)}
                            disabled={cancel.isPending}
                          >
                            {t('orders.cancel')}
                          </Button>
                        </div>
                      )}
                    </TD>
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

function Row({
  label,
  children,
  strong,
}: {
  label: string
  children: React.ReactNode
  strong?: boolean
}) {
  return (
    <div className="flex items-center justify-between gap-4 border-b border-border/60 pb-2 last:border-0">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className={cn('tabular', strong ? 'text-lg font-semibold' : 'text-sm font-medium')}>
        {children}
      </dd>
    </div>
  )
}
