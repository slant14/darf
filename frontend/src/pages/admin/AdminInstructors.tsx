import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { BadgeCheck, BadgeX, Check, Crown, MoreVertical, Pause, Play, User } from 'lucide-react'

import { api } from '@/lib/api'
import { bilingual, formatDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/misc'
import { Avatar, Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useToast } from '@/components/ui/toast'
import { EmptyState, ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { AccountStatusBadge, RoleBadge, SportBadge, VerifiedBadge } from '@/components/badges'
import type { AccountStatus, Instructor, Role } from '@/types/api'

const STATUSES: AccountStatus[] = ['pending', 'active', 'suspended']
const ROLES: Role[] = ['instructor', 'admin']

export default function AdminInstructorsPage() {
  const { t } = useTranslation()
  const [status, setStatus] = useState<AccountStatus | ''>('')
  const [role, setRole] = useState<Role | ''>('')

  const query = useInfiniteQuery({
    queryKey: ['admin', 'instructors', { status, role }],
    queryFn: ({ pageParam }) => api.admin.instructors({ status, role, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const rows = query.data?.pages.flatMap((p) => p.items) ?? []
  const pendingCount = rows.filter((r) => r.status === 'pending').length

  return (
    <>
      <PageHeader
        title={t('admin.instructorsTitle')}
        description={t('admin.instructorsSubtitle')}
        actions={
          <span className="text-sm text-muted-foreground">
            {pendingCount > 0 ? t('admin.pendingCount', { count: pendingCount }) : t('admin.noPending')}
          </span>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <SimpleSelect
          className="w-[190px]"
          ariaLabel={t('common.status')}
          value={status}
          onValueChange={(v) => setStatus(v as AccountStatus | '')}
          options={[
            { value: '', label: `${t('common.status')}: ${t('common.all')}` },
            ...STATUSES.map((s) => ({ value: s, label: t(`accountStatus.${s}`) })),
          ]}
        />
        <SimpleSelect
          className="w-[190px]"
          ariaLabel={t('admin.filterRole')}
          value={role}
          onValueChange={(v) => setRole(v as Role | '')}
          options={[
            { value: '', label: `${t('admin.filterRole')}: ${t('common.all')}` },
            ...ROLES.map((r) => ({ value: r, label: t(`roles.${r}`) })),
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
          <EmptyState icon={<User className="h-5 w-5" />} title={t('common.noData')} />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>{t('admin.instructor')}</TH>
                <TH>{t('auth.sport')}</TH>
                <TH>{t('common.status')}</TH>
                <TH>{t('admin.filterRole')}</TH>
                <TH>{t('videos.created')}</TH>
                <TH className="text-right">{t('common.actions')}</TH>
              </TR>
            </THead>
            <TBody>
              {rows.map((row) => (
                <InstructorRow key={row.id} instructor={row} />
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

function InstructorRow({ instructor }: { instructor: Instructor }) {
  const { t, i18n } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()

  const invalidate = () => void queryClient.invalidateQueries({ queryKey: ['admin', 'instructors'] })
  const onError = (err: unknown) => toast({ title: toMessage(err), variant: 'error' })

  const approve = useMutation({
    mutationFn: () => api.admin.approve(instructor.id),
    onSuccess: invalidate,
    onError,
  })
  const suspend = useMutation({
    mutationFn: () => api.admin.suspend(instructor.id),
    onSuccess: invalidate,
    onError,
  })
  const patch = useMutation({
    mutationFn: (payload: { verified?: boolean; role?: Role }) =>
      api.admin.updateInstructor(instructor.id, payload),
    onSuccess: invalidate,
    onError,
  })

  const name = bilingual(instructor.name, i18n.language)
  const busy = approve.isPending || suspend.isPending || patch.isPending

  return (
    <TR>
      <TD>
        <div className="flex items-center gap-3">
          <Avatar
            src={instructor.avatar_url}
            name={name}
            color={instructor.accent_color}
            size={34}
          />
          <div className="min-w-0">
            <p className="flex items-center gap-1.5 truncate font-medium">
              {name}
              <VerifiedBadge verified={instructor.verified} />
            </p>
            <p className="truncate text-xs text-muted-foreground">{instructor.email}</p>
          </div>
        </div>
      </TD>
      <TD>
        <SportBadge sport={instructor.sport} />
      </TD>
      <TD>
        <AccountStatusBadge status={instructor.status} />
      </TD>
      <TD>
        <RoleBadge role={instructor.role} />
      </TD>
      <TD className="whitespace-nowrap text-sm text-muted-foreground">
        {formatDate(instructor.created_at, i18n.language)}
      </TD>
      <TD>
        <div className="flex items-center justify-end gap-2">
          {instructor.status === 'pending' && (
            <Button size="sm" onClick={() => approve.mutate()} disabled={busy}>
              <Check className="h-4 w-4" />
              {t('admin.approve')}
            </Button>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" disabled={busy} aria-label={t('common.actions')}>
                <MoreVertical className="h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {instructor.status !== 'active' && (
                <DropdownMenuItem onSelect={() => approve.mutate()}>
                  <Play className="h-4 w-4" />
                  {instructor.status === 'pending' ? t('admin.approve') : t('admin.reinstate')}
                </DropdownMenuItem>
              )}
              {instructor.status !== 'suspended' && (
                <DropdownMenuItem onSelect={() => suspend.mutate()}>
                  <Pause className="h-4 w-4" />
                  {t('admin.suspend')}
                </DropdownMenuItem>
              )}
              <DropdownMenuSeparator />
              <DropdownMenuItem onSelect={() => patch.mutate({ verified: !instructor.verified })}>
                {instructor.verified ? (
                  <BadgeX className="h-4 w-4" />
                ) : (
                  <BadgeCheck className="h-4 w-4" />
                )}
                {instructor.verified ? t('admin.unverify') : t('admin.verify')}
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={() =>
                  patch.mutate({ role: instructor.role === 'admin' ? 'instructor' : 'admin' })
                }
              >
                {instructor.role === 'admin' ? (
                  <User className="h-4 w-4" />
                ) : (
                  <Crown className="h-4 w-4" />
                )}
                {instructor.role === 'admin' ? t('admin.makeInstructor') : t('admin.makeAdmin')}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </TD>
    </TR>
  )
}
