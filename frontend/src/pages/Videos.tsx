import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { Archive, BarChart3, Film, MoreVertical, Pencil, Plus, Search, Send, Trash2 } from 'lucide-react'

import { api } from '@/lib/api'
import { useDebounced } from '@/hooks/useDebounced'
import { bilingual, clock, formatDate } from '@/lib/format'
import { SKILL_LEVELS } from '@/lib/tokens'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton, Switch } from '@/components/ui/misc'
import { Label } from '@/components/ui/label'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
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
import { LevelBadge, SourceBadge, TagList, VideoStatusBadge } from '@/components/badges'
import type { SkillLevel, Video, VideoStatus } from '@/types/api'

const STATUSES: VideoStatus[] = [
  'draft',
  'uploading',
  'processing',
  'ready',
  'published',
  'archived',
  'rejected',
  'failed',
]

export default function VideosPage() {
  const { t } = useTranslation()
  const [status, setStatus] = useState<VideoStatus | ''>('')
  const [level, setLevel] = useState<SkillLevel | ''>('')
  const [trainerID, setTrainerID] = useState('')
  const [includeGeneral, setIncludeGeneral] = useState(false)
  const [searchInput, setSearchInput] = useState('')
  const search = useDebounced(searchInput)

  const trainers = useQuery({ queryKey: ['trainers'], queryFn: () => api.trainers.list() })

  const query = useInfiniteQuery({
    queryKey: ['videos', 'mine', { status, level, trainerID, includeGeneral, search }],
    queryFn: ({ pageParam }) =>
      api.videos.listMine({
        status,
        level,
        trainer_id: trainerID,
        include_general: includeGeneral,
        search,
        cursor: pageParam,
        limit: 20,
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const videos = query.data?.pages.flatMap((p) => p.items) ?? []
  const filtersActive = Boolean(status || level || trainerID || search)

  return (
    <>
      <PageHeader
        title={t('videos.title')}
        description={t('videos.subtitle')}
        actions={
          <Button asChild>
            <Link to="/videos/new">
              <Plus className="h-4 w-4" />
              {t('videos.newVideo')}
            </Link>
          </Button>
        }
      />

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
          ariaLabel={t('videos.filterLevel')}
          value={level}
          onValueChange={(v) => setLevel(v as SkillLevel | '')}
          options={[
            { value: '', label: `${t('videos.filterLevel')}: ${t('common.all')}` },
            ...SKILL_LEVELS.map((l) => ({ value: l, label: t(`levels.${l}`) })),
          ]}
        />
        <SimpleSelect
          className="w-[190px]"
          ariaLabel={t('videos.filterTrainer')}
          value={trainerID}
          onValueChange={setTrainerID}
          options={[
            { value: '', label: `${t('videos.filterTrainer')}: ${t('common.all')}` },
            ...(trainers.data?.items ?? []).map((tr) => ({ value: tr.id, label: tr.name })),
          ]}
        />
        <div className="flex items-center gap-2 rounded-chip border border-border px-3 py-2">
          <Switch id="include_general" checked={includeGeneral} onCheckedChange={setIncludeGeneral} />
          <Label htmlFor="include_general" className="text-xs">
            {t('videos.includeGeneral')}
          </Label>
        </div>
      </div>

      {query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.isPending ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {Array.from({ length: 6 }).map((_, i) => (
            <Skeleton key={i} className="h-[268px] w-full" />
          ))}
        </div>
      ) : videos.length === 0 ? (
        <Card>
          <EmptyState
            icon={<Film className="h-5 w-5" />}
            title={t('videos.empty')}
            description={filtersActive ? undefined : t('videos.emptyHint')}
            action={
              filtersActive ? (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setStatus('')
                    setLevel('')
                    setTrainerID('')
                    setSearchInput('')
                  }}
                >
                  {t('common.reset')}
                </Button>
              ) : (
                <Button asChild size="sm">
                  <Link to="/videos/new">
                    <Plus className="h-4 w-4" />
                    {t('videos.newVideo')}
                  </Link>
                </Button>
              )
            }
          />
        </Card>
      ) : (
        <>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
            {videos.map((v) => (
              <VideoCard key={v.id} video={v} />
            ))}
          </div>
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
      )}
    </>
  )
}

function VideoCard({ video }: { video: Video }) {
  const { t, i18n } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [confirmDelete, setConfirmDelete] = useState(false)

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['videos'] })
    void queryClient.invalidateQueries({ queryKey: ['analytics'] })
  }
  const onError = (err: unknown) => toast({ title: toMessage(err), variant: 'error' })

  const publish = useMutation({ mutationFn: () => api.videos.publish(video.id), onSuccess: invalidate, onError })
  const archive = useMutation({ mutationFn: () => api.videos.archive(video.id), onSuccess: invalidate, onError })
  const remove = useMutation({
    mutationFn: () => api.videos.remove(video.id),
    onSuccess: () => {
      setConfirmDelete(false)
      invalidate()
    },
    onError,
  })

  const title = bilingual(video.title, i18n.language)
  const busy = publish.isPending || archive.isPending || remove.isPending
  // The DARF library is read-only for a club: it belongs to the platform.
  const editable = !video.is_general

  return (
    <Card className="flex flex-col overflow-hidden">
      <div className="relative aspect-video w-full bg-muted">
        {video.thumbnail_url ? (
          <img src={video.thumbnail_url} alt="" className="h-full w-full object-cover" loading="lazy" />
        ) : (
          <div className="flex h-full items-center justify-center text-muted-foreground">
            <Film className="h-7 w-7" />
          </div>
        )}
        <div className="absolute left-2 top-2 flex flex-wrap gap-1.5">
          <VideoStatusBadge status={video.status} />
          <SourceBadge isGeneral={video.is_general} />
        </div>
        {video.duration_seconds > 0 && (
          <span className="absolute bottom-2 right-2 rounded-lg bg-black/70 px-1.5 py-0.5 text-xs font-medium tabular text-white">
            {clock(video.duration_seconds)}
          </span>
        )}
      </div>

      <CardContent className="flex flex-1 flex-col gap-3 p-4">
        <div className="flex items-start justify-between gap-2">
          <h3 className="line-clamp-2 min-h-[2.5rem] text-sm font-medium leading-5">{title}</h3>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" disabled={busy} aria-label={t('common.actions')}>
                <MoreVertical className="h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem asChild>
                <Link to={`/videos/${video.id}/analytics`}>
                  <BarChart3 className="h-4 w-4" />
                  {t('videos.openAnalytics')}
                </Link>
              </DropdownMenuItem>
              {editable && (
                <DropdownMenuItem asChild>
                  <Link to={`/videos/${video.id}/edit`}>
                    <Pencil className="h-4 w-4" />
                    {t('common.edit')}
                  </Link>
                </DropdownMenuItem>
              )}
              {editable && video.status === 'ready' && (
                <DropdownMenuItem onSelect={() => publish.mutate()}>
                  <Send className="h-4 w-4" />
                  {t('videos.publish')}
                </DropdownMenuItem>
              )}
              {editable && video.status === 'published' && (
                <DropdownMenuItem onSelect={() => archive.mutate()}>
                  <Archive className="h-4 w-4" />
                  {t('videos.archive')}
                </DropdownMenuItem>
              )}
              {editable && (
                <>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    className="text-destructive focus:text-destructive"
                    onSelect={(e) => {
                      e.preventDefault()
                      setConfirmDelete(true)
                    }}
                  >
                    <Trash2 className="h-4 w-4" />
                    {t('common.delete')}
                  </DropdownMenuItem>
                </>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <LevelBadge level={video.skill_level} />
          {video.trainer_name && (
            <span className="text-xs text-muted-foreground">{video.trainer_name}</span>
          )}
        </div>

        <TagList tags={video.tags} max={3} />

        {video.status === 'rejected' && video.rejection_reason && (
          <p className="rounded-chip bg-destructive/10 px-2.5 py-1.5 text-xs text-destructive">
            <span className="font-medium">{t('videos.rejectedReason')}: </span>
            {video.rejection_reason}
          </p>
        )}

        <div className="mt-auto flex items-center justify-between border-t border-border pt-3 text-xs text-muted-foreground">
          <span>
            {video.published_at
              ? `${t('videos.published')}: ${formatDate(video.published_at, i18n.language)}`
              : `${t('videos.created')}: ${formatDate(video.created_at, i18n.language)}`}
          </span>
          <span className="tabular">
            {video.points} {t('videos.points').toLowerCase()}
          </span>
        </div>
      </CardContent>

      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('videos.deleteTitle')}</DialogTitle>
            <DialogDescription>{t('videos.deleteBody')}</DialogDescription>
          </DialogHeader>
          <p className="truncate text-sm font-medium">{title}</p>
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
    </Card>
  )
}
