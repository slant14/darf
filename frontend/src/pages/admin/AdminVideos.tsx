import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Check, Film, Library, X } from 'lucide-react'

import { api } from '@/lib/api'
import { useDebounced } from '@/hooks/useDebounced'
import { bilingual, clock, formatDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input, Textarea } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton, Switch } from '@/components/ui/misc'
import { Label } from '@/components/ui/label'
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
import { LevelBadge, SourceBadge, VideoStatusBadge } from '@/components/badges'
import type { Video, VideoStatus } from '@/types/api'

const STATUSES: VideoStatus[] = ['ready', 'published', 'archived', 'rejected', 'draft', 'failed']

export default function AdminVideosPage() {
  const { t, i18n } = useTranslation()
  const [generalOnly, setGeneralOnly] = useState(false)
  const [status, setStatus] = useState<VideoStatus | ''>('')
  const [searchInput, setSearchInput] = useState('')
  const search = useDebounced(searchInput)

  const query = useInfiniteQuery({
    queryKey: ['admin', 'videos', { generalOnly, status, search }],
    queryFn: ({ pageParam }) =>
      api.admin.videos({ general: generalOnly, status, search, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const rows = query.data?.pages.flatMap((p) => p.items) ?? []

  return (
    <>
      <PageHeader
        title={t('admin.videosTitle')}
        description={t('admin.videosSubtitle')}
        actions={
          <div className="flex items-center gap-2 rounded-chip border border-border px-3 py-2">
            <Switch id="general_only" checked={generalOnly} onCheckedChange={setGeneralOnly} />
            <Label htmlFor="general_only" className="text-xs">
              {t('videos.generalBadge')}
            </Label>
          </div>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <Input
          value={searchInput}
          onChange={(e) => setSearchInput(e.target.value)}
          placeholder={t('videos.searchPlaceholder')}
          className="min-w-[200px] flex-1"
          aria-label={t('common.search')}
        />
        <SimpleSelect
          className="w-[190px]"
          ariaLabel={t('videos.filterStatus')}
          value={status}
          onValueChange={(v) => setStatus(v as VideoStatus | '')}
          options={[
            { value: '', label: `${t('videos.filterStatus')}: ${t('common.all')}` },
            ...STATUSES.map((s) => ({ value: s, label: t(`videoStatus.${s}`) })),
          ]}
        />
      </div>

      <Card>
        {query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : query.isPending ? (
          <div className="space-y-2 p-5">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-14 w-full" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <EmptyState icon={<Library className="h-5 w-5" />} title={t('common.noData')} />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>{t('upload.titleRu')}</TH>
                <TH>{t('videos.generalBadge')}</TH>
                <TH>{t('upload.level')}</TH>
                <TH>{t('common.status')}</TH>
                <TH className="text-right">{t('videos.duration')}</TH>
                <TH>{t('videos.published')}</TH>
                <TH className="text-right">{t('admin.moderate')}</TH>
              </TR>
            </THead>
            <TBody>
              {rows.map((video) => (
                <VideoRow key={video.id} video={video} lang={i18n.language} />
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

function VideoRow({ video, lang }: { video: Video; lang: string }) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [rejecting, setRejecting] = useState(false)
  const [reason, setReason] = useState('')

  const invalidate = () => void queryClient.invalidateQueries({ queryKey: ['admin', 'videos'] })
  const onError = (err: unknown) => toast({ title: toMessage(err), variant: 'error' })

  const approve = useMutation({
    mutationFn: () => api.admin.moderate(video.id, 'approve'),
    onSuccess: invalidate,
    onError,
  })
  const reject = useMutation({
    mutationFn: () => api.admin.moderate(video.id, 'reject', reason),
    onSuccess: () => {
      setRejecting(false)
      setReason('')
      invalidate()
    },
    onError,
  })

  return (
    <TR>
      <TD>
        <div className="flex items-center gap-3">
          {video.thumbnail_url ? (
            <img
              src={video.thumbnail_url}
              alt=""
              className="h-9 w-16 shrink-0 rounded-lg object-cover"
              loading="lazy"
            />
          ) : (
            <div className="flex h-9 w-16 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
              <Film className="h-4 w-4" />
            </div>
          )}
          <div className="min-w-0">
            <p className="truncate font-medium">{bilingual(video.title, lang)}</p>
            {video.trainer_name && (
              <p className="truncate text-xs text-muted-foreground">{video.trainer_name}</p>
            )}
          </div>
        </div>
      </TD>
      <TD>
        <SourceBadge isGeneral={video.is_general} />
      </TD>
      <TD>
        <LevelBadge level={video.skill_level} />
      </TD>
      <TD>
        <VideoStatusBadge status={video.status} />
      </TD>
      <TD className="text-right tabular">{clock(video.duration_seconds)}</TD>
      <TD className="text-xs text-muted-foreground">
        {video.published_at ? formatDate(video.published_at, lang) : '—'}
      </TD>
      <TD className="text-right">
        <div className="flex justify-end gap-2">
          {video.status !== 'published' && (
            <Button size="sm" variant="outline" onClick={() => approve.mutate()} disabled={approve.isPending}>
              <Check className="h-4 w-4" />
              {t('admin.approveVideo')}
            </Button>
          )}
          {video.status !== 'rejected' && (
            <Button size="sm" variant="ghost" onClick={() => setRejecting(true)}>
              <X className="h-4 w-4" />
              {t('admin.rejectVideo')}
            </Button>
          )}
        </div>

        <Dialog open={rejecting} onOpenChange={setRejecting}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t('admin.rejectVideo')}</DialogTitle>
              <DialogDescription>{bilingual(video.title, lang)}</DialogDescription>
            </DialogHeader>
            <Field
              label={t('admin.rejectReason')}
              htmlFor={`reason-${video.id}`}
              error={reason.trim() ? undefined : t('admin.rejectReasonRequired')}
            >
              <Textarea
                id={`reason-${video.id}`}
                rows={4}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </Field>
            <DialogFooter>
              <Button variant="outline" onClick={() => setRejecting(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                variant="destructive"
                onClick={() => reject.mutate()}
                disabled={!reason.trim() || reject.isPending}
              >
                {t('admin.rejectVideo')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </TD>
    </TR>
  )
}
