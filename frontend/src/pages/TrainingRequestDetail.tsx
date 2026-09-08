import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { ArrowLeft, Check, Loader2, Send, Trash2, X } from 'lucide-react'
import { useState } from 'react'

import { api } from '@/lib/api'
import { formatDate, money } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/misc'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useToast } from '@/components/ui/toast'
import { ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { MediaUploadPanel } from '@/components/UploadPanel'
import { ComplexityBadge, LevelBadge, RequestStatusBadge, TagList } from '@/components/badges'

export default function TrainingRequestDetailPage() {
  const { id = '' } = useParams()
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [confirmDelete, setConfirmDelete] = useState(false)

  const requestQuery = useQuery({
    queryKey: ['request', id],
    queryFn: () => api.requests.get(id),
    // While the reference video is being processed the page polls itself.
    refetchInterval: (q) =>
      q.state.data?.media_status === 'processing' || q.state.data?.media_status === 'uploading'
        ? 2000
        : false,
  })
  const messages = useQuery({
    queryKey: ['messages', { request_id: id }],
    queryFn: () => api.messages.list({ request_id: id, limit: 20 }),
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['request', id] })
    void queryClient.invalidateQueries({ queryKey: ['requests'] })
    void queryClient.invalidateQueries({ queryKey: ['messages'] })
  }
  const onError = (err: unknown) => toast({ title: toMessage(err), variant: 'error' })

  const submit = useMutation({
    mutationFn: () => api.requests.submit(id),
    onSuccess: () => {
      invalidate()
      toast({ title: t('requests.submitted'), variant: 'success' })
    },
    onError,
  })
  const accept = useMutation({
    mutationFn: () => api.requests.accept(id),
    onSuccess: () => {
      invalidate()
      toast({ title: t('requests.accepted'), variant: 'success' })
    },
    onError,
  })
  const decline = useMutation({
    mutationFn: () => api.requests.decline(id),
    onSuccess: () => {
      invalidate()
      toast({ title: t('requests.declined') })
    },
    onError,
  })
  const remove = useMutation({
    mutationFn: () => api.requests.remove(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['requests'] })
      navigate('/training-requests')
    },
    onError,
  })

  if (requestQuery.isError) {
    return <ErrorState error={requestQuery.error} onRetry={() => void requestQuery.refetch()} />
  }
  if (requestQuery.isPending) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-9 w-64" />
        <Skeleton className="h-[420px] w-full" />
      </div>
    )
  }

  const req = requestQuery.data
  const isDraft = req.status === 'draft'
  const canSubmit = isDraft && req.media_status === 'ready'

  return (
    <>
      <PageHeader
        title={req.title}
        description={`${t('requests.createdOn')}: ${formatDate(req.created_at, i18n.language)}`}
        actions={
          <>
            <RequestStatusBadge status={req.status} />
            {isDraft && (
              <Button onClick={() => submit.mutate()} disabled={!canSubmit || submit.isPending}>
                {submit.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Send className="h-4 w-4" />
                )}
                {t('requests.submit')}
              </Button>
            )}
            {req.status === 'quoted' && (
              <>
                <Button onClick={() => accept.mutate()} disabled={accept.isPending}>
                  <Check className="h-4 w-4" />
                  {t('requests.accept')}
                </Button>
                <Button variant="outline" onClick={() => decline.mutate()} disabled={decline.isPending}>
                  <X className="h-4 w-4" />
                  {t('requests.decline')}
                </Button>
              </>
            )}
            <Button variant="ghost" asChild>
              <Link to="/training-requests">
                <ArrowLeft className="h-4 w-4" />
                {t('nav.requests')}
              </Link>
            </Button>
          </>
        }
      />

      {req.status === 'quoted' && req.quoted_price_cents !== null && (
        <Card className="border-primary/40">
          <CardHeader>
            <CardTitle>{t('requests.quote')}</CardTitle>
            <CardDescription>{t('requests.submitHint')}</CardDescription>
          </CardHeader>
          <CardContent className="flex flex-wrap items-center gap-x-10 gap-y-4">
            <div>
              <p className="text-[11px] uppercase tracking-wide text-muted-foreground">
                {t('requests.quotePrice')}
              </p>
              <p className="text-2xl font-semibold tabular">{money(req.quoted_price_cents)}</p>
            </div>
            <div>
              <p className="text-[11px] uppercase tracking-wide text-muted-foreground">
                {t('requests.quoteComplexity')}
              </p>
              {req.complexity && <ComplexityBadge complexity={req.complexity} />}
            </div>
            {req.expert_notes && (
              <p className="min-w-[240px] flex-1 whitespace-pre-line text-sm text-muted-foreground">
                {req.expert_notes}
              </p>
            )}
          </CardContent>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>{t('requests.description')}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="whitespace-pre-line text-sm">{req.description}</p>
            <div className="flex flex-wrap items-center gap-1.5">
              <LevelBadge level={req.skill_level} />
              <TagList tags={req.tags} />
            </div>
            <dl className="grid grid-cols-2 gap-4 text-sm">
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
            </dl>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('requests.video')}</CardTitle>
            <CardDescription>{t('requests.videoHint')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            {req.playback_url && (
              <video
                src={req.playback_url}
                poster={req.thumbnail_url ?? undefined}
                controls
                className="aspect-video w-full rounded-card bg-muted"
              />
            )}
            {isDraft ? (
              <MediaUploadPanel
                status={req.media_status}
                durationSeconds={req.duration_seconds}
                requestUploadURL={(ct) => api.requests.uploadURL(req.id, ct)}
                completeUpload={() => api.requests.complete(req.id)}
                onCompleted={() => void requestQuery.refetch()}
              />
            ) : null}
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t('mailbox.title')}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          {messages.isPending ? (
            <Skeleton className="h-24 w-full" />
          ) : (messages.data?.items.length ?? 0) === 0 ? (
            <p className="text-sm text-muted-foreground">{t('requests.awaitingQuote')}</p>
          ) : (
            (messages.data?.items ?? []).map((m) => (
              <div key={m.id} className="rounded-card border border-border p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="text-sm font-medium">{m.subject}</p>
                  <span className="text-xs text-muted-foreground">
                    {m.sender === 'platform' ? t('mailbox.fromPlatform') : t('mailbox.fromClub')} ·{' '}
                    {formatDate(m.created_at, i18n.language)}
                  </span>
                </div>
                <p className="mt-2 whitespace-pre-line text-sm text-muted-foreground">{m.body}</p>
              </div>
            ))
          )}
        </CardContent>
      </Card>

      {isDraft && (
        <div>
          <Button variant="ghost" className="text-destructive" onClick={() => setConfirmDelete(true)}>
            <Trash2 className="h-4 w-4" />
            {t('common.delete')}
          </Button>
        </div>
      )}

      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('requests.deleteTitle')}</DialogTitle>
            <DialogDescription>{t('requests.deleteBody')}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmDelete(false)}>
              {t('common.cancel')}
            </Button>
            <Button variant="destructive" onClick={() => remove.mutate()} disabled={remove.isPending}>
              {t('common.delete')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
