import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Building2, Check, Mail, MoreVertical, Pause } from 'lucide-react'

import { api } from '@/lib/api'
import { compactNumber, formatDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input, Textarea } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/misc'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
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
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useToast } from '@/components/ui/toast'
import { EmptyState, ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { AccountStatusBadge, PlanBadge } from '@/components/badges'
import type { AccountStatus, AdminClub } from '@/types/api'

const STATUSES: AccountStatus[] = ['pending', 'active', 'suspended']

export default function AdminClubsPage() {
  const { t } = useTranslation()
  const [status, setStatus] = useState<AccountStatus | ''>('')

  const query = useInfiniteQuery({
    queryKey: ['admin', 'clubs', { status }],
    queryFn: ({ pageParam }) => api.admin.clubs({ status, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const rows = query.data?.pages.flatMap((p) => p.items) ?? []
  const pending = rows.filter((c) => c.status === 'pending').length

  return (
    <>
      <PageHeader
        title={t('admin.clubsTitle')}
        description={t('admin.clubsSubtitle')}
        actions={
          <span className="text-sm text-muted-foreground">
            {pending > 0 ? t('admin.pendingCount', { count: pending }) : t('admin.noPending')}
          </span>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <SimpleSelect
          className="w-[200px]"
          ariaLabel={t('common.status')}
          value={status}
          onValueChange={(v) => setStatus(v as AccountStatus | '')}
          options={[
            { value: '', label: `${t('common.status')}: ${t('common.all')}` },
            ...STATUSES.map((s) => ({ value: s, label: t(`accountStatus.${s}`) })),
          ]}
        />
      </div>

      <Card>
        {query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : query.isPending ? (
          <div className="space-y-2 p-5">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-14 w-full" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <EmptyState icon={<Building2 className="h-5 w-5" />} title={t('common.noData')} />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>{t('auth.clubName')}</TH>
                <TH>{t('admin.owner')}</TH>
                <TH>{t('club.plan')}</TH>
                <TH>{t('common.status')}</TH>
                <TH className="text-right">{t('admin.studentsCount')}</TH>
                <TH className="text-right">{t('admin.codesCount')}</TH>
                <TH className="text-right">{t('admin.balance')}</TH>
                <TH className="text-right">{t('admin.videosCount')}</TH>
                <TH className="text-right">{t('common.actions')}</TH>
              </TR>
            </THead>
            <TBody>
              {rows.map((club) => (
                <ClubRow key={club.id} club={club} />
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

function ClubRow({ club }: { club: AdminClub }) {
  const { t, i18n } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [messageOpen, setMessageOpen] = useState(false)
  const [subject, setSubject] = useState('')
  const [body, setBody] = useState('')

  const invalidate = () => void queryClient.invalidateQueries({ queryKey: ['admin', 'clubs'] })
  const onError = (err: unknown) => toast({ title: toMessage(err), variant: 'error' })

  const approve = useMutation({ mutationFn: () => api.admin.approveClub(club.id), onSuccess: invalidate, onError })
  const suspend = useMutation({ mutationFn: () => api.admin.suspendClub(club.id), onSuccess: invalidate, onError })
  const message = useMutation({
    mutationFn: () => api.admin.messageClub(club.id, { subject, body }),
    onSuccess: () => {
      setMessageOpen(false)
      setSubject('')
      setBody('')
      toast({ title: t('admin.messageSent'), variant: 'success' })
    },
    onError,
  })

  return (
    <TR>
      <TD>
        <div className="flex items-center gap-3">
          <span
            className="h-8 w-8 shrink-0 rounded-chip"
            style={{
              backgroundImage: `linear-gradient(135deg, ${club.primary_color} 0%, ${club.secondary_color} 100%)`,
            }}
          />
          <div className="min-w-0">
            <p className="truncate font-medium">{club.name}</p>
            <p className="truncate text-xs text-muted-foreground">
              {club.city ?? '—'} · {formatDate(club.created_at, i18n.language)}
            </p>
          </div>
        </div>
      </TD>
      <TD>
        <p className="truncate text-sm">{club.owner_name}</p>
        <p className="truncate text-xs text-muted-foreground">{club.owner_email}</p>
      </TD>
      <TD>
        <PlanBadge plan={club.plan} />
      </TD>
      <TD>
        <AccountStatusBadge status={club.status} />
      </TD>
      <TD className="text-right tabular">
        {compactNumber(club.active_students)} / {compactNumber(club.student_count)}
      </TD>
      <TD className="text-right tabular">{compactNumber(club.codes_issued)}</TD>
      <TD className="text-right tabular">{compactNumber(club.credit_balance)}</TD>
      <TD className="text-right tabular">{compactNumber(club.video_count)}</TD>
      <TD className="text-right">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" aria-label={t('common.actions')}>
              <MoreVertical className="h-4 w-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {club.status !== 'active' && (
              <DropdownMenuItem onSelect={() => approve.mutate()}>
                <Check className="h-4 w-4" />
                {club.status === 'pending' ? t('admin.approve') : t('admin.reinstate')}
              </DropdownMenuItem>
            )}
            {club.status === 'active' && (
              <DropdownMenuItem onSelect={() => suspend.mutate()}>
                <Pause className="h-4 w-4" />
                {t('admin.suspend')}
              </DropdownMenuItem>
            )}
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onSelect={(e) => {
                e.preventDefault()
                setMessageOpen(true)
              }}
            >
              <Mail className="h-4 w-4" />
              {t('admin.messageClub')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>

        <Dialog open={messageOpen} onOpenChange={setMessageOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>
                {t('admin.messageClub')} — {club.name}
              </DialogTitle>
            </DialogHeader>
            <form
              className="space-y-4"
              onSubmit={(e) => {
                e.preventDefault()
                if (subject.trim() && body.trim()) message.mutate()
              }}
            >
              <Field label={t('mailbox.replySubject')} htmlFor={`subject-${club.id}`}>
                <Input
                  id={`subject-${club.id}`}
                  value={subject}
                  onChange={(e) => setSubject(e.target.value)}
                />
              </Field>
              <Field label={t('mailbox.replyBody')} htmlFor={`body-${club.id}`}>
                <Textarea
                  id={`body-${club.id}`}
                  rows={5}
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                />
              </Field>
              <DialogFooter>
                <Button type="button" variant="outline" onClick={() => setMessageOpen(false)}>
                  {t('common.cancel')}
                </Button>
                <Button type="submit" disabled={!subject.trim() || !body.trim() || message.isPending}>
                  {t('common.send')}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>
      </TD>
    </TR>
  )
}
