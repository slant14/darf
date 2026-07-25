import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { BarChart3, Check, Film, Search, X } from 'lucide-react'

import { api } from '@/lib/api'
import { useDebounced } from '@/hooks/useDebounced'
import { bilingual, clock, formatDate } from '@/lib/format'
import { SPORTS } from '@/lib/tokens'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input, Textarea } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/misc'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useToast } from '@/components/ui/toast'
import { EmptyState, ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { LevelBadge, SportBadge, VideoStatusBadge } from '@/components/badges'
import type { Sport, Video, VideoStatus } from '@/types/api'

const STATUSES: VideoStatus[] = [
  'draft',
  'processing',
  'ready',
  'published',
  'archived',
  'rejected',
  'failed',
]

export default function AdminVideosPage() {
  const { t } = useTranslation()
  const [status, setStatus] = useState<VideoStatus | ''>('')
  const [sport, setSport] = useState<Sport | ''>('')
  const [instructorId, setInstructorId] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const search = useDebounced(searchInput)

  // Populates the instructor filter; the roster is small enough for one page.
  const instructors = useQuery({
    queryKey: ['admin', 'instructors', 'filter'],
    queryFn: () => api.admin.instructors({}),
  })

  const query = useInfiniteQuery({
    queryKey: ['admin', 'videos', { status, sport, instructorId, search }],
    queryFn: ({ pageParam }) =>
      api.admin.videos({
        status,
        sport,
        instructor_id: instructorId,
        search,
        cursor: pageParam,
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const rows = query.data?.pages.flatMap((p) => p.items) ?? []
  const instructorName = new Map(
    (instructors.data?.items ?? []).map((i) => [i.id, i.name.ru]),
  )

  return (
    <>
      <PageHeader title={t('admin.videosTitle')} description={t('admin.videosSubtitle')} />

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-[200px] flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder={t('videos.searchPlaceholder')}
            className="pl-9"
            aria-label={t('common.search')}
          />
        </div>
        <SimpleSelect
          className="w-[190px]"
          ariaLabel={t('admin.scopeLabel')}
          value={instructorId}
          onValueChange={setInstructorId}
          options={[
            { value: '', label: t('admin.scopeAll') },
            ...(instructors.data?.items ?? []).map((i) => ({ value: i.id, label: i.name.ru })),
          ]}
        />
        <SimpleSelect
          className="w-[170px]"
          ariaLabel={t('videos.filterStatus')}
          value={status}
          onValueChange={(v) => setStatus(v as VideoStatus | '')}
          options={[
            { value: '', label: `${t('videos.filterStatus')}: ${t('common.all')}` },
            ...STATUSES.map((s) => ({ value: s, label: t(`videoStatus.${s}`) })),
          ]}
        />
        <SimpleSelect
          className="w-[170px]"
          ariaLabel={t('videos.filterSport')}
          value={sport}
          onValueChange={(v) => setSport(v as Sport | '')}
          options={[
            { value: '', label: `${t('videos.filterSport')}: ${t('common.all')}` },
            ...SPORTS.map((s) => ({ value: s, label: t(`sports.${s}`) })),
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
          <EmptyState icon={<Film className="h-5 w-5" />} title={t('videos.empty')} />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>{t('videos.title')}</TH>
                <TH>{t('admin.instructor')}</TH>
                <TH>{t('common.status')}</TH>
                <TH>{t('videos.duration')}</TH>
                <TH>{t('videos.created')}</TH>
                <TH className="text-right">{t('common.actions')}</TH>
              </TR>
            </THead>
            <TBody>
              {rows.map((video) => (
                <AdminVideoRow
                  key={video.id}
                  video={video}
                  instructorName={instructorName.get(video.instructor_id) ?? '—'}
                />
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

function AdminVideoRow({ video, instructorName }: { video: Video; instructorName: string }) {
  const { t, i18n } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [rejecting, setRejecting] = useState(false)
  const [reason, setReason] = useState('')
  const [reasonError, setReasonError] = useState(false)

  const invalidate = () => void queryClient.invalidateQueries({ queryKey: ['admin', 'videos'] })
  const onError = (err: unknown) => toast({ title: toMessage(err), variant: 'error' })

  const moderate = useMutation({
    mutationFn: (input: { decision: 'approve' | 'reject'; reason?: string }) =>
      api.admin.moderate(video.id, input.decision, input.reason),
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
            <img src={video.thumbnail_url} alt="" className="h-10 w-16 shrink-0 rounded-lg object-cover" />
          ) : (
            <div className="h-10 w-16 shrink-0 rounded-lg bg-muted" />
          )}
          <div className="min-w-0">
            <p className="max-w-[22rem] truncate font-medium">
              {bilingual(video.title, i18n.language)}
            </p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5">
              <SportBadge sport={video.sport} />
              <LevelBadge level={video.skill_level} />
            </div>
          </div>
        </div>
      </TD>
      <TD className="whitespace-nowrap text-sm">{instructorName}</TD>
      <TD>
        <VideoStatusBadge status={video.status} />
        {video.status === 'rejected' && video.rejection_reason && (
          <p className="mt-1 max-w-[16rem] truncate text-xs text-destructive">
            {video.rejection_reason}
          </p>
        )}
      </TD>
      <TD className="whitespace-nowrap tabular">{clock(video.duration_seconds)}</TD>
      <TD className="whitespace-nowrap text-sm text-muted-foreground">
        {formatDate(video.created_at, i18n.language)}
      </TD>
      <TD>
        <div className="flex items-center justify-end gap-2">
          <Button variant="ghost" size="icon" asChild aria-label={t('videos.openAnalytics')}>
            <Link to={`/videos/${video.id}/analytics`}>
              <BarChart3 className="h-4 w-4" />
            </Link>
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => moderate.mutate({ decision: 'approve' })}
            disabled={moderate.isPending}
          >
            <Check className="h-4 w-4" />
            {t('admin.approveVideo')}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            className="text-destructive hover:text-destructive"
            onClick={() => setRejecting(true)}
            disabled={moderate.isPending}
          >
            <X className="h-4 w-4" />
            {t('admin.rejectVideo')}
          </Button>
        </div>

        <Dialog open={rejecting} onOpenChange={setRejecting}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t('admin.rejectVideo')}</DialogTitle>
            </DialogHeader>
            <Field
              label={t('admin.rejectReason')}
              htmlFor={`reason-${video.id}`}
              error={reasonError ? t('admin.rejectReasonRequired') : undefined}
            >
              <Textarea
                id={`reason-${video.id}`}
                rows={3}
                value={reason}
                onChange={(e) => {
                  setReason(e.target.value)
                  setReasonError(false)
                }}
                aria-invalid={reasonError}
              />
            </Field>
            <DialogFooter>
              <Button variant="outline" onClick={() => setRejecting(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                variant="destructive"
                disabled={moderate.isPending}
                onClick={() => {
                  // The API rejects an empty reason with 422; catch it here first.
                  if (!reason.trim()) {
                    setReasonError(true)
                    return
                  }
                  moderate.mutate({ decision: 'reject', reason: reason.trim() })
                }}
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
