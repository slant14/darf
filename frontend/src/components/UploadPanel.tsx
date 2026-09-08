import { useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { AlertTriangle, CheckCircle2, Film, ImageUp, Loader2, UploadCloud } from 'lucide-react'

import { api, uploadToStorage } from '@/lib/api'
import { clock, formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/misc'
import { useToast } from '@/components/ui/toast'
import { useErrorMessage } from '@/components/feedback'
import type { UploadURLResponse, Video, VideoStatus } from '@/types/api'

// Mirrors ALLOWED_MIME_TYPES / MAX_UPLOAD_BYTES on the API so the browser can
// reject an impossible file before spending an upload on it.
const ACCEPTED: Record<string, string> = {
  mp4: 'video/mp4',
  mov: 'video/quicktime',
  webm: 'video/webm',
}
const MAX_BYTES = 2 * 1024 * 1024 * 1024 // 2 GiB

/** Some browsers report an empty `type`; fall back to the file extension. */
function contentTypeOf(file: File): string | null {
  const byType = Object.values(ACCEPTED).find((v) => v === file.type.toLowerCase())
  if (byType) return byType
  const ext = file.name.split('.').pop()?.toLowerCase() ?? ''
  return ACCEPTED[ext] ?? null
}

/**
 * The upload step, shared by club videos and the reference video attached to a
 * special-training request: both presign, PUT straight to storage, then tell the
 * API the object landed.
 */
export function MediaUploadPanel({
  status,
  durationSeconds,
  requestUploadURL,
  completeUpload,
  onCompleted,
  thumbnail,
}: {
  status: VideoStatus
  durationSeconds: number
  requestUploadURL: (contentType: string) => Promise<UploadURLResponse>
  completeUpload: () => Promise<unknown>
  onCompleted: () => void
  /** Optional custom-thumbnail slot; only club videos have one. */
  thumbnail?: React.ReactNode
}) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const inputRef = useRef<HTMLInputElement>(null)
  const [progress, setProgress] = useState(0)
  const [dragging, setDragging] = useState(false)
  const [localError, setLocalError] = useState<string | null>(null)

  const upload = useMutation({
    mutationFn: async (file: File) => {
      const contentType = contentTypeOf(file)
      if (!contentType) throw new Error('unsupported')
      setProgress(0)
      const presigned = await requestUploadURL(contentType)
      await uploadToStorage(
        presigned.upload_url,
        presigned.method,
        presigned.headers,
        file,
        setProgress,
      )
      // Tells the API the object landed; it then probes and builds a thumbnail.
      await completeUpload()
    },
    onSuccess: () => {
      setProgress(0)
      onCompleted()
    },
    onError: (err) => {
      setProgress(0)
      toast({ title: toMessage(err), variant: 'error' })
    },
  })

  function pick(file: File | undefined) {
    setLocalError(null)
    if (!file) return
    if (!contentTypeOf(file)) {
      setLocalError(t('upload.fileTypes'))
      return
    }
    if (file.size > MAX_BYTES) {
      setLocalError(`${formatBytes(file.size)} > ${formatBytes(MAX_BYTES)}`)
      return
    }
    upload.mutate(file)
  }

  const busy = upload.isPending
  const processing = status === 'processing' || status === 'uploading'
  const hasFile = status === 'ready' || status === 'published' || status === 'archived'

  if (processing) {
    return (
      <div className="flex items-center gap-3 rounded-card border border-border bg-secondary/40 p-5">
        <Loader2 className="h-5 w-5 shrink-0 animate-spin text-primary" />
        <div>
          <p className="text-sm font-medium">{t('upload.processing')}</p>
          <p className="text-xs text-muted-foreground">{t('upload.processingHint')}</p>
        </div>
      </div>
    )
  }

  return (
    <div className="space-y-4">
      {hasFile ? (
        <div className="flex flex-wrap items-center gap-3 rounded-card border border-border p-4">
          <CheckCircle2 className="h-5 w-5 shrink-0 text-emerald-500" />
          <div className="min-w-0 flex-1">
            <p className="text-sm font-medium">{t('upload.ready')}</p>
            <p className="text-xs tabular text-muted-foreground">{clock(durationSeconds)}</p>
          </div>
          <Button variant="outline" size="sm" onClick={() => inputRef.current?.click()} disabled={busy}>
            {t('upload.replaceFile')}
          </Button>
        </div>
      ) : (
        <div
          onDragOver={(e) => {
            e.preventDefault()
            setDragging(true)
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={(e) => {
            e.preventDefault()
            setDragging(false)
            pick(e.dataTransfer.files?.[0])
          }}
          onClick={() => !busy && inputRef.current?.click()}
          role="button"
          tabIndex={0}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') inputRef.current?.click()
          }}
          className={cn(
            'flex cursor-pointer flex-col items-center justify-center gap-2 rounded-card border-2 border-dashed p-10 text-center transition-colors focus-ring',
            dragging ? 'border-primary bg-primary/5' : 'border-border hover:border-foreground/25',
            busy && 'pointer-events-none opacity-70',
          )}
        >
          {busy ? (
            <Loader2 className="h-6 w-6 animate-spin text-primary" />
          ) : (
            <UploadCloud className="h-6 w-6 text-muted-foreground" />
          )}
          <p className="text-sm font-medium">
            {busy ? t('upload.uploading', { pct: progress }) : t('upload.dropHere')}
          </p>
          <p className="text-xs text-muted-foreground">{t('upload.fileTypes')}</p>
        </div>
      )}

      {busy && <Progress value={progress} />}

      {status === 'failed' && (
        <p className="flex items-center gap-2 rounded-chip bg-destructive/10 px-3 py-2 text-sm text-destructive">
          <AlertTriangle className="h-4 w-4 shrink-0" />
          {t('upload.failed')}
        </p>
      )}

      {localError && (
        <p role="alert" className="rounded-chip bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {localError}
        </p>
      )}

      <input
        ref={inputRef}
        type="file"
        accept=".mp4,.mov,.webm,video/mp4,video/quicktime,video/webm"
        className="hidden"
        onChange={(e) => {
          pick(e.target.files?.[0])
          e.target.value = ''
        }}
      />

      {thumbnail}
    </div>
  )
}

/** The club-video flavour: adds the custom thumbnail slot. */
export function UploadPanel({ video, onCompleted }: { video: Video; onCompleted: () => void }) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const thumbRef = useRef<HTMLInputElement>(null)

  const uploadThumb = useMutation({
    mutationFn: async (file: File) => {
      const presigned = await api.videos.thumbnailURL(video.id)
      await uploadToStorage(presigned.upload_url, presigned.method, presigned.headers, file)
    },
    onSuccess: () => onCompleted(),
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  return (
    <MediaUploadPanel
      status={video.status}
      durationSeconds={video.duration_seconds}
      requestUploadURL={(ct) => api.videos.uploadURL(video.id, ct)}
      completeUpload={() => api.videos.complete(video.id)}
      onCompleted={onCompleted}
      thumbnail={
        /* Processing already extracts a thumbnail; this is the override. */
        <div className="flex flex-wrap items-center gap-3 rounded-card border border-border p-4">
          {video.thumbnail_url ? (
            <img src={video.thumbnail_url} alt="" className="h-12 w-20 rounded-lg object-cover" />
          ) : (
            <div className="flex h-12 w-20 items-center justify-center rounded-lg bg-muted text-muted-foreground">
              <Film className="h-5 w-5" />
            </div>
          )}
          <div className="min-w-0 flex-1">
            <p className="text-sm font-medium">{t('upload.thumbnail')}</p>
            <p className="text-xs text-muted-foreground">{t('upload.thumbnailHint')}</p>
          </div>
          <Button
            variant="outline"
            size="sm"
            onClick={() => thumbRef.current?.click()}
            disabled={uploadThumb.isPending}
          >
            {uploadThumb.isPending ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <ImageUp className="h-4 w-4" />
            )}
            {t('upload.uploadThumbnail')}
          </Button>
          <input
            ref={thumbRef}
            type="file"
            accept="image/jpeg"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0]
              if (f) uploadThumb.mutate(f)
              e.target.value = ''
            }}
          />
        </div>
      }
    />
  )
}
