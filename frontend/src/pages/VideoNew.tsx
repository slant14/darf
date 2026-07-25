import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Check, Loader2 } from 'lucide-react'

import { api } from '@/lib/api'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useToast } from '@/components/ui/toast'
import { PageHeader, useErrorMessage } from '@/components/feedback'
import {
  VideoDetailsForm,
  emptyVideoForm,
  toPayload,
  type VideoFormValues,
} from '@/components/VideoDetailsForm'
import { UploadPanel } from '@/components/UploadPanel'
import { AccessBadge, LevelBadge, SportBadge, VideoStatusBadge } from '@/components/badges'

type Step = 0 | 1 | 2

function Stepper({ step }: { step: Step }) {
  const { t } = useTranslation()
  const labels = [t('upload.stepDetails'), t('upload.stepFile'), t('upload.stepReview')]
  return (
    <ol className="flex flex-wrap items-center gap-2">
      {labels.map((label, i) => {
        const done = i < step
        const active = i === step
        return (
          <li key={label} className="flex items-center gap-2">
            <span
              className={cn(
                'flex h-6 w-6 items-center justify-center rounded-full text-xs font-semibold',
                done
                  ? 'bg-primary text-primary-foreground'
                  : active
                    ? 'border-2 border-primary text-primary'
                    : 'border border-border text-muted-foreground',
              )}
            >
              {done ? <Check className="h-3.5 w-3.5" /> : i + 1}
            </span>
            <span className={cn('text-sm', active ? 'font-medium' : 'text-muted-foreground')}>
              {label}
            </span>
            {i < labels.length - 1 && <span className="mx-1 h-px w-6 bg-border" />}
          </li>
        )
      })}
    </ol>
  )
}

/**
 * Three-step lesson creation: metadata creates the draft, the file uploads
 * straight to storage, then publishing goes live. Each step persists server-side
 * so a reload never loses work — the draft is already saved after step 1.
 */
export default function VideoNewPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()

  const [videoId, setVideoId] = useState<string | null>(null)
  const [step, setStep] = useState<Step>(0)

  // Once the draft exists this poll drives the UI; while the API is probing the
  // file (status `processing`) it re-checks until the video turns ready/failed.
  const videoQuery = useQuery({
    queryKey: ['video', videoId],
    queryFn: () => api.videos.get(videoId as string),
    enabled: Boolean(videoId),
    refetchInterval: (q) =>
      q.state.data?.status === 'processing' || q.state.data?.status === 'uploading' ? 2000 : false,
  })
  const video = videoQuery.data

  const create = useMutation({
    mutationFn: (values: VideoFormValues) => api.videos.create(toPayload(values)),
    onSuccess: (created) => {
      setVideoId(created.id)
      queryClient.setQueryData(['video', created.id], created)
      void queryClient.invalidateQueries({ queryKey: ['videos'] })
      toast({ title: t('upload.savedDraft'), variant: 'success' })
      setStep(1)
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  const publish = useMutation({
    mutationFn: () => api.videos.publish(videoId as string),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['videos'] })
      navigate('/videos')
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  const readyToPublish = video?.status === 'ready'

  return (
    <>
      <PageHeader title={t('upload.title')} description={t('upload.subtitle')} />
      <Stepper step={step} />

      {step === 0 && (
        <Card>
          <CardHeader>
            <CardTitle>{t('upload.stepDetails')}</CardTitle>
          </CardHeader>
          <CardContent>
            <VideoDetailsForm
              defaultValues={emptyVideoForm}
              submitLabel={t('upload.createDraft')}
              onSubmit={async (values) => {
                await create.mutateAsync(values)
              }}
            />
          </CardContent>
        </Card>
      )}

      {step === 1 && video && (
        <Card>
          <CardHeader>
            <CardTitle>{t('upload.stepFile')}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <UploadPanel video={video} onCompleted={() => void videoQuery.refetch()} />
            <div className="flex flex-wrap items-center gap-2">
              <Button onClick={() => setStep(2)} disabled={!readyToPublish}>
                {t('common.next')}
              </Button>
              <Button variant="ghost" onClick={() => navigate('/videos')}>
                {t('upload.savedDraft')}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      {step === 2 && video && (
        <Card>
          <CardHeader>
            <CardTitle>{t('upload.stepReview')}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex flex-wrap items-start gap-4">
              {video.thumbnail_url && (
                <img
                  src={video.thumbnail_url}
                  alt=""
                  className="h-24 w-40 shrink-0 rounded-card object-cover"
                />
              )}
              <div className="min-w-0 space-y-2">
                <p className="font-medium">{video.title.ru}</p>
                <div className="flex flex-wrap items-center gap-1.5">
                  <VideoStatusBadge status={video.status} />
                  <SportBadge sport={video.sport} />
                  <LevelBadge level={video.skill_level} />
                  <AccessBadge isFree={video.is_free} />
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <Button onClick={() => publish.mutate()} disabled={publish.isPending || !readyToPublish}>
                {publish.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
                {t('upload.publishNow')}
              </Button>
              <Button variant="outline" onClick={() => setStep(1)}>
                {t('common.back')}
              </Button>
              <Button variant="ghost" onClick={() => navigate('/videos')}>
                {t('common.cancel')}
              </Button>
            </div>

            {!readyToPublish && (
              <p className="text-sm text-muted-foreground">{t('videos.publishBlocked')}</p>
            )}
          </CardContent>
        </Card>
      )}
    </>
  )
}
