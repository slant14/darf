import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Dumbbell, MoreVertical, Plus, Trash2, Pencil } from 'lucide-react'

import { api } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { compactNumber, duration, percent } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/misc'
import { Avatar, Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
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
import { InfoHint } from '@/components/InfoHint'
import { RangePicker, useAnalyticsRange } from '@/components/RangePicker'
import type { Trainer } from '@/types/api'

export default function TrainersPage() {
  const { t } = useTranslation()
  const { accent } = useAuth()
  const [range, setRange] = useAnalyticsRange()
  const [editing, setEditing] = useState<Trainer | null>(null)
  const [adding, setAdding] = useState(false)

  const trainers = useQuery({ queryKey: ['trainers'], queryFn: () => api.trainers.list() })
  const stats = useQuery({
    queryKey: ['analytics', 'trainers', range],
    queryFn: () => api.analytics.trainers({ range }),
  })

  const byTrainer = new Map((stats.data?.items ?? []).map((row) => [row.trainer_id, row]))
  const rows = trainers.data?.items ?? []

  return (
    <>
      <PageHeader
        title={t('trainers.title')}
        description={t('trainers.subtitle')}
        actions={
          <>
            <RangePicker value={range} onChange={setRange} />
            <Button onClick={() => setAdding(true)}>
              <Plus className="h-4 w-4" />
              {t('trainers.add')}
            </Button>
          </>
        }
      />

      <Card>
        {trainers.isError ? (
          <ErrorState error={trainers.error} onRetry={() => void trainers.refetch()} />
        ) : trainers.isPending ? (
          <div className="space-y-2 p-5">
            {Array.from({ length: 3 }).map((_, i) => (
              <Skeleton key={i} className="h-14 w-full" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            icon={<Dumbbell className="h-5 w-5" />}
            title={t('trainers.empty')}
            description={t('trainers.emptyHint')}
            action={
              <Button size="sm" onClick={() => setAdding(true)}>
                <Plus className="h-4 w-4" />
                {t('trainers.add')}
              </Button>
            }
          />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>{t('common.name')}</TH>
                <TH className="text-right">{t('trainers.videos')}</TH>
                <TH className="text-right">{t('trainers.publishedVideos')}</TH>
                <TH className="text-right">
                  <span className="inline-flex items-center gap-1">
                    {t('metrics.practices')}
                    <InfoHint text={t('metricHints.practices')} align="end" />
                  </span>
                </TH>
                <TH className="text-right">{t('metrics.active_students')}</TH>
                <TH className="text-right">{t('metrics.training_time')}</TH>
                <TH className="text-right">
                  <span className="inline-flex items-center gap-1">
                    {t('metrics.completion_rate')}
                    <InfoHint text={t('metricHints.completion_rate')} align="end" />
                  </span>
                </TH>
                <TH className="text-right">{t('common.actions')}</TH>
              </TR>
            </THead>
            <TBody>
              {rows.map((trainer) => {
                const s = byTrainer.get(trainer.id)
                return (
                  <TR key={trainer.id}>
                    <TD>
                      <div className="flex items-center gap-3">
                        <Avatar src={trainer.avatar_url} name={trainer.name} color={accent} size={32} />
                        <div className="min-w-0">
                          <p className="truncate font-medium">{trainer.name}</p>
                          {trainer.title && (
                            <p className="truncate text-xs text-muted-foreground">{trainer.title}</p>
                          )}
                        </div>
                      </div>
                    </TD>
                    <TD className="text-right tabular">{s?.videos ?? 0}</TD>
                    <TD className="text-right tabular">{s?.published ?? 0}</TD>
                    <TD className="text-right font-medium tabular">{compactNumber(s?.practices ?? 0)}</TD>
                    <TD className="text-right tabular">{compactNumber(s?.students ?? 0)}</TD>
                    <TD className="text-right tabular">{duration(s?.watch_seconds ?? 0)}</TD>
                    <TD className="text-right tabular">{percent(s?.completion_rate ?? 0)}</TD>
                    <TD className="text-right">
                      <TrainerActions trainer={trainer} onEdit={() => setEditing(trainer)} />
                    </TD>
                  </TR>
                )
              })}
            </TBody>
          </Table>
        )}
      </Card>

      <TrainerDialog
        open={adding || editing !== null}
        trainer={editing}
        onOpenChange={(open) => {
          if (!open) {
            setAdding(false)
            setEditing(null)
          }
        }}
      />
    </>
  )
}

function TrainerActions({ trainer, onEdit }: { trainer: Trainer; onEdit: () => void }) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [confirm, setConfirm] = useState(false)

  const remove = useMutation({
    mutationFn: () => api.trainers.remove(trainer.id),
    onSuccess: () => {
      setConfirm(false)
      void queryClient.invalidateQueries({ queryKey: ['trainers'] })
      void queryClient.invalidateQueries({ queryKey: ['videos'] })
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon" aria-label={t('common.actions')}>
            <MoreVertical className="h-4 w-4" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={onEdit}>
            <Pencil className="h-4 w-4" />
            {t('common.edit')}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            className="text-destructive focus:text-destructive"
            onSelect={(e) => {
              e.preventDefault()
              setConfirm(true)
            }}
          >
            <Trash2 className="h-4 w-4" />
            {t('common.delete')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <Dialog open={confirm} onOpenChange={setConfirm}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('trainers.deleteTitle')}</DialogTitle>
            <DialogDescription>{t('trainers.deleteBody')}</DialogDescription>
          </DialogHeader>
          <p className="text-sm font-medium">{trainer.name}</p>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(false)}>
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

function TrainerDialog({
  open,
  trainer,
  onOpenChange,
}: {
  open: boolean
  trainer: Trainer | null
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [title, setTitle] = useState('')
  const [avatar, setAvatar] = useState('')
  const [initialised, setInitialised] = useState(false)

  // Load the edited trainer into the form once per opening.
  if (open && !initialised) {
    setName(trainer?.name ?? '')
    setTitle(trainer?.title ?? '')
    setAvatar(trainer?.avatar_url ?? '')
    setInitialised(true)
  }
  if (!open && initialised) setInitialised(false)

  const save = useMutation({
    mutationFn: () => {
      const payload = {
        name: name.trim(),
        title: title.trim() ? title.trim() : null,
        avatar_url: avatar.trim() ? avatar.trim() : null,
      }
      return trainer ? api.trainers.update(trainer.id, payload) : api.trainers.create(payload)
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['trainers'] })
      toast({ title: trainer ? t('common.saved') : t('trainers.created'), variant: 'success' })
      onOpenChange(false)
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{trainer ? t('common.edit') : t('trainers.add')}</DialogTitle>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim()) save.mutate()
          }}
        >
          <Field label={t('trainers.nameLabel')} htmlFor="trainer_name">
            <Input id="trainer_name" autoFocus value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <Field label={t('trainers.titleLabel')} htmlFor="trainer_title" hint={t('common.optional')}>
            <Input
              id="trainer_title"
              value={title}
              placeholder={t('trainers.titlePlaceholder')}
              onChange={(e) => setTitle(e.target.value)}
            />
          </Field>
          <Field label={t('trainers.avatar')} htmlFor="trainer_avatar" hint={t('common.optional')}>
            <Input
              id="trainer_avatar"
              value={avatar}
              placeholder="https://…"
              onChange={(e) => setAvatar(e.target.value)}
            />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" disabled={!name.trim() || save.isPending}>
              {t('common.save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
