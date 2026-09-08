import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ClipboardCheck, Inbox, Loader2 } from 'lucide-react'

import { api } from '@/lib/api'
import { formatDate, money } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input, Textarea } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton, Switch } from '@/components/ui/misc'
import { Label } from '@/components/ui/label'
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
import { ComplexityBadge, LevelBadge, RequestStatusBadge, TagList } from '@/components/badges'
import type { Complexity, TrainingRequest } from '@/types/api'

const COMPLEXITIES: Complexity[] = ['standard', 'advanced', 'expert']

export default function AdminRequestsPage() {
  const { t, i18n } = useTranslation()
  const [openOnly, setOpenOnly] = useState(true)
  const [quoting, setQuoting] = useState<TrainingRequest | null>(null)

  const query = useInfiniteQuery({
    queryKey: ['admin', 'requests', { openOnly }],
    queryFn: ({ pageParam }) => api.admin.requests({ open: openOnly, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const rows = query.data?.pages.flatMap((p) => p.items) ?? []

  return (
    <>
      <PageHeader
        title={t('admin.requestsTitle')}
        description={t('admin.requestsSubtitle')}
        actions={
          <div className="flex items-center gap-2 rounded-chip border border-border px-3 py-2">
            <Switch id="open_only" checked={openOnly} onCheckedChange={setOpenOnly} />
            <Label htmlFor="open_only" className="text-xs">
              {t('requestStatus.submitted')}
            </Label>
          </div>
        }
      />

      {query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.isPending ? (
        <div className="space-y-3">
          {Array.from({ length: 3 }).map((_, i) => (
            <Skeleton key={i} className="h-32 w-full" />
          ))}
        </div>
      ) : rows.length === 0 ? (
        <Card>
          <EmptyState icon={<Inbox className="h-5 w-5" />} title={t('admin.noPending')} />
        </Card>
      ) : (
        <div className="space-y-3">
          {rows.map((req) => (
            <RequestCard key={req.id} req={req} lang={i18n.language} onQuote={() => setQuoting(req)} />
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

      {quoting && (
        <QuoteDialog
          req={quoting}
          open={Boolean(quoting)}
          onOpenChange={(open) => !open && setQuoting(null)}
        />
      )}
    </>
  )
}

function RequestCard({
  req,
  lang,
  onQuote,
}: {
  req: TrainingRequest
  lang: string
  onQuote: () => void
}) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()

  const invalidate = () => void queryClient.invalidateQueries({ queryKey: ['admin', 'requests'] })
  const onError = (err: unknown) => toast({ title: toMessage(err), variant: 'error' })

  const review = useMutation({ mutationFn: () => api.admin.startReview(req.id), onSuccess: invalidate, onError })
  const deliver = useMutation({ mutationFn: () => api.admin.deliver(req.id), onSuccess: invalidate, onError })

  return (
    <Card>
      <CardContent className="flex flex-wrap items-start gap-4 p-5">
        {req.playback_url ? (
          <video
            src={req.playback_url}
            poster={req.thumbnail_url ?? undefined}
            controls
            className="h-40 w-64 shrink-0 rounded-card bg-muted object-cover"
          />
        ) : (
          <div className="flex h-40 w-64 shrink-0 items-center justify-center rounded-card bg-muted text-muted-foreground">
            <ClipboardCheck className="h-6 w-6" />
          </div>
        )}

        <div className="min-w-0 flex-1 space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <p className="font-medium">{req.title}</p>
            <RequestStatusBadge status={req.status} />
            {req.complexity && <ComplexityBadge complexity={req.complexity} />}
            <span className="text-sm text-muted-foreground">{req.club_name}</span>
          </div>
          <p className="whitespace-pre-line text-sm text-muted-foreground">{req.description}</p>
          <div className="flex flex-wrap items-center gap-1.5">
            <LevelBadge level={req.skill_level} />
            <TagList tags={req.tags} />
          </div>
          <dl className="flex flex-wrap gap-x-8 gap-y-2 text-sm">
            <div>
              <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
                {t('requests.equipment')}
              </dt>
              <dd>{req.equipment ?? '—'}</dd>
            </div>
            <div>
              <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
                {t('requests.athletes')}
              </dt>
              <dd className="tabular">{req.athletes ?? '—'}</dd>
            </div>
            <div>
              <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
                {t('requests.createdOn')}
              </dt>
              <dd>{formatDate(req.created_at, lang)}</dd>
            </div>
            {req.quoted_price_cents !== null && (
              <div>
                <dt className="text-[11px] uppercase tracking-wide text-muted-foreground">
                  {t('requests.quotePrice')}
                </dt>
                <dd className="font-semibold tabular">{money(req.quoted_price_cents)}</dd>
              </div>
            )}
          </dl>

          <div className="flex flex-wrap items-center gap-2">
            {req.status === 'submitted' && (
              <Button variant="outline" size="sm" onClick={() => review.mutate()} disabled={review.isPending}>
                {t('admin.takeReview')}
              </Button>
            )}
            {(req.status === 'submitted' || req.status === 'in_review' || req.status === 'quoted') && (
              <Button size="sm" onClick={onQuote}>
                {t('admin.quoteTitle')}
              </Button>
            )}
            {req.status === 'accepted' && (
              <Button size="sm" onClick={() => deliver.mutate()} disabled={deliver.isPending}>
                {deliver.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
                {t('admin.deliver')}
              </Button>
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

function QuoteDialog({
  req,
  open,
  onOpenChange,
}: {
  req: TrainingRequest
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [complexity, setComplexity] = useState<Complexity>(req.complexity ?? 'standard')
  const [price, setPrice] = useState(
    req.quoted_price_cents !== null ? String(req.quoted_price_cents / 100) : '',
  )
  const [notes, setNotes] = useState(req.expert_notes ?? '')

  const quote = useMutation({
    mutationFn: () =>
      api.admin.quote(req.id, {
        complexity,
        // The API speaks integer cents; the expert types dollars.
        price_cents: Math.round(Number(price) * 100),
        notes,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'requests'] })
      toast({ title: t('admin.quoteSent'), variant: 'success' })
      onOpenChange(false)
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  const priceValid = Number.isFinite(Number(price)) && Number(price) >= 0 && price !== ''

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('admin.quoteTitle')}</DialogTitle>
          <DialogDescription>{req.title}</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault()
            if (priceValid) quote.mutate()
          }}
        >
          <Field label={t('admin.quoteComplexity')}>
            <SimpleSelect
              value={complexity}
              onValueChange={(v) => setComplexity(v as Complexity)}
              ariaLabel={t('admin.quoteComplexity')}
              options={COMPLEXITIES.map((c) => ({ value: c, label: t(`complexity.${c}`) }))}
            />
          </Field>
          <Field label={t('admin.quotePrice')} htmlFor="price">
            <Input
              id="price"
              type="number"
              min={0}
              step="0.01"
              value={price}
              onChange={(e) => setPrice(e.target.value)}
            />
          </Field>
          <Field label={t('admin.quoteNotes')} htmlFor="notes" hint={t('common.optional')}>
            <Textarea id="notes" rows={5} value={notes} onChange={(e) => setNotes(e.target.value)} />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" disabled={!priceValid || quote.isPending}>
              {quote.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
              {t('admin.quoteSend')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
