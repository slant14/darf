import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Archive, BarChart3, Loader2, Send } from 'lucide-react'

import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/misc'
import { useToast } from '@/components/ui/toast'
import { ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { VideoDetailsForm, toPayload, type VideoFormValues } from '@/components/VideoDetailsForm'
import { UploadPanel } from '@/components/UploadPanel'
import { VideoStatusBadge } from '@/components/badges'
import { bilingual } from '@/lib/format'

export default function VideoEditPage() {
  const { id = '' } = useParams()
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()

  const videoQuery = useQuery({
    queryKey: ['video', id],
    queryFn: () => api.videos.get(id),
    refetchInterval: (q) =>
      q.state.data?.status === 'processing' || q.state.data?.status === 'uploading' ? 2000 : false,
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['video', id] })
    void queryClient.invalidateQueries({ queryKey: ['videos'] })
  }
  const onError = (err: unknown) => toast({ title: toMessage(err), variant: 'error' })

  const update = useMutation({
    mutationFn: (values: VideoFormValues) => api.videos.update(id, toPayload(values)),
    onSuccess: () => {
      invalidate()
      toast({ title: t('common.saved'), variant: 'success' })
    },
    onError,
  })

  const publish = useMutation({
    mutationFn: () => api.videos.publish(id),
    onSuccess: invalidate,
    onError,
  })

  const archive = useMutation({
    mutationFn: () => api.videos.archive(id),
    onSuccess: invalidate,
    onError,
  })

  if (videoQuery.isError) {
    return <ErrorState error={videoQuery.error} onRetry={() => void videoQuery.refetch()} />
  }
  if (videoQuery.isPending) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-9 w-64" />
        <Skeleton className="h-[520px] w-full" />
      </div>
    )
  }

  const video = videoQuery.data
  const defaults: VideoFormValues = {
    title_ru: video.title.ru,
    title_en: video.title.en ?? '',
    description_ru: video.description.ru ?? '',
    description_en: video.description.en ?? '',
    sport: video.sport,
    skill_level: video.skill_level,
    tags: video.tags,
    points: video.points,
    is_free: video.is_free,
  }

  return (
    <>
      <PageHeader
        title={bilingual(video.title, i18n.language)}
        description={t('videos.subtitle')}
        actions={
          <>
            <VideoStatusBadge status={video.status} />
            <Button variant="outline" asChild>
              <Link to={`/videos/${video.id}/analytics`}>
                <BarChart3 className="h-4 w-4" />
                {t('videos.openAnalytics')}
              </Link>
            </Button>
            {video.status === 'ready' && (
              <Button onClick={() => publish.mutate()} disabled={publish.isPending}>
                {publish.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
                {t('videos.publish')}
              </Button>
            )}
            {video.status === 'published' && (
              <Button variant="outline" onClick={() => archive.mutate()} disabled={archive.isPending}>
                <Archive className="h-4 w-4" />
                {t('videos.archive')}
              </Button>
            )}
          </>
        }
      />

      {video.status === 'rejected' && video.rejection_reason && (
        <p className="rounded-card bg-destructive/10 px-4 py-3 text-sm text-destructive">
          <span className="font-medium">{t('videos.rejectedReason')}: </span>
          {video.rejection_reason}
        </p>
      )}

      <Card>
        <CardHeader>
          <CardTitle>{t('upload.stepFile')}</CardTitle>
        </CardHeader>
        <CardContent>
          <UploadPanel video={video} onCompleted={() => void videoQuery.refetch()} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t('upload.stepDetails')}</CardTitle>
        </CardHeader>
        <CardContent>
          <VideoDetailsForm
            defaultValues={defaults}
            submitLabel={t('common.save')}
            onSubmit={async (values) => {
              await update.mutateAsync(values)
            }}
            extraActions={
              <Button type="button" variant="ghost" onClick={() => navigate('/videos')}>
                {t('common.cancel')}
              </Button>
            }
          />
        </CardContent>
      </Card>
    </>
  )
}
