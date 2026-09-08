import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { MoreVertical, Plus, QrCode, Search, Trash2, UserPlus, Users } from 'lucide-react'

import { api, ApiError } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { useDebounced } from '@/hooks/useDebounced'
import { compactNumber, duration, relativeDays } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SimpleSelect } from '@/components/ui/select'
import { Skeleton, Switch } from '@/components/ui/misc'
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
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Field, Label } from '@/components/ui/label'
import { useToast } from '@/components/ui/toast'
import { EmptyState, ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { CodeStatusBadge, StudentStatusBadge } from '@/components/badges'
import { InfoHint } from '@/components/InfoHint'
import { StudentQRDialog } from '@/components/StudentQRDialog'
import type { Student, StudentRow, StudentStatus } from '@/types/api'

const STATUSES: StudentStatus[] = ['invited', 'active', 'inactive']

export default function StudentsPage() {
  const { t, i18n } = useTranslation()
  const { accent } = useAuth()
  const [status, setStatus] = useState<StudentStatus | ''>('')
  const [squad, setSquad] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const search = useDebounced(searchInput)
  const [adding, setAdding] = useState(false)
  const [qrStudent, setQrStudent] = useState<Student | null>(null)

  const query = useInfiniteQuery({
    queryKey: ['students', { status, squad, search }],
    queryFn: ({ pageParam }) =>
      api.students.list({ status, squad, search, cursor: pageParam, limit: 20 }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const filters = useQuery({ queryKey: ['students', 'filters'], queryFn: () => api.students.filters() })

  // Activity comes from the same query that powers the leaderboard, so the
  // roster and the ranking can never disagree about a student's numbers.
  const activity = useQuery({
    queryKey: ['analytics', 'leaderboard', '28d', 'roster'],
    queryFn: () =>
      api.analytics.leaderboard({ range: '28d', include_inactive: true, limit: 200, sort: 'points' }),
  })
  const byStudent = new Map<string, StudentRow>(
    (activity.data?.items ?? []).map((row) => [row.student_id, row]),
  )

  const students = query.data?.pages.flatMap((p) => p.items) ?? []
  const counts = filters.data?.counts
  const filtersActive = Boolean(status || squad || search)

  return (
    <>
      <PageHeader
        title={t('students.title')}
        description={t('students.subtitle')}
        actions={
          <Button onClick={() => setAdding(true)}>
            <UserPlus className="h-4 w-4" />
            {t('students.add')}
          </Button>
        }
      />

      {counts && (
        <p className="text-sm text-muted-foreground">
          {t('students.counts', {
            total: counts.total,
            active: counts.active,
            invited: counts.invited,
          })}
        </p>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-[200px] flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder={t('students.searchPlaceholder')}
            className="pl-9"
            aria-label={t('common.search')}
          />
        </div>
        <SimpleSelect
          className="w-[180px]"
          ariaLabel={t('students.filterStatus')}
          value={status}
          onValueChange={(v) => setStatus(v as StudentStatus | '')}
          options={[
            { value: '', label: `${t('students.filterStatus')}: ${t('common.all')}` },
            ...STATUSES.map((s) => ({ value: s, label: t(`studentStatus.${s}`) })),
          ]}
        />
        <SimpleSelect
          className="w-[180px]"
          ariaLabel={t('students.filterSquad')}
          value={squad}
          onValueChange={setSquad}
          options={[
            { value: '', label: `${t('students.filterSquad')}: ${t('common.all')}` },
            ...(filters.data?.squads ?? []).map((s) => ({ value: s, label: s })),
          ]}
        />
      </div>

      <Card>
        {query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : query.isPending ? (
          <div className="space-y-2 p-5">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-12 w-full" />
            ))}
          </div>
        ) : students.length === 0 ? (
          <EmptyState
            icon={<Users className="h-5 w-5" />}
            title={t('students.empty')}
            description={filtersActive ? undefined : t('students.emptyHint')}
            action={
              filtersActive ? (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setStatus('')
                    setSquad('')
                    setSearchInput('')
                  }}
                >
                  {t('common.reset')}
                </Button>
              ) : (
                <Button size="sm" onClick={() => setAdding(true)}>
                  <Plus className="h-4 w-4" />
                  {t('students.add')}
                </Button>
              )
            }
          />
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>{t('leaderboard.student')}</TH>
                <TH>{t('students.squad')}</TH>
                <TH>{t('common.status')}</TH>
                <TH>{t('students.qr')}</TH>
                <TH className="text-right">
                  <span className="inline-flex items-center gap-1">
                    {t('metrics.practices')}
                    <InfoHint text={t('metricHints.practices')} align="end" />
                  </span>
                </TH>
                <TH className="text-right">
                  <span className="inline-flex items-center gap-1">
                    {t('metrics.videos_watched')}
                    <InfoHint text={t('metricHints.videos_watched')} align="end" />
                  </span>
                </TH>
                <TH className="text-right">{t('metrics.training_time')}</TH>
                <TH className="text-right">{t('students.lastActive')}</TH>
                <TH className="text-right">{t('common.actions')}</TH>
              </TR>
            </THead>
            <TBody>
              {students.map((s) => (
                <StudentRowItem
                  key={s.id}
                  student={s}
                  metrics={byStudent.get(s.id)}
                  accent={accent}
                  lang={i18n.language}
                  onShowQR={() => setQrStudent(s)}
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

      <AddStudentDialog open={adding} onOpenChange={setAdding} onCreated={(s) => setQrStudent(s)} />

      {qrStudent && (
        <StudentQRDialog
          student={qrStudent}
          open={Boolean(qrStudent)}
          onOpenChange={(open) => !open && setQrStudent(null)}
        />
      )}
    </>
  )
}

function StudentRowItem({
  student,
  metrics,
  accent,
  lang,
  onShowQR,
}: {
  student: Student
  metrics?: StudentRow
  accent: string
  lang: string
  onShowQR: () => void
}) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [confirmDelete, setConfirmDelete] = useState(false)

  const remove = useMutation({
    mutationFn: () => api.students.remove(student.id),
    onSuccess: () => {
      setConfirmDelete(false)
      void queryClient.invalidateQueries({ queryKey: ['students'] })
      void queryClient.invalidateQueries({ queryKey: ['analytics'] })
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  return (
    <TR>
      <TD>
        <Link
          to={`/students/${student.id}`}
          className="font-medium hover:underline focus-ring"
          style={{ textDecorationColor: accent }}
        >
          {student.name}
        </Link>
      </TD>
      <TD className="text-muted-foreground">{student.squad ?? '—'}</TD>
      <TD>
        <StudentStatusBadge status={student.status} />
      </TD>
      <TD>
        {student.code ? (
          <button onClick={onShowQR} className="focus-ring rounded-chip">
            <CodeStatusBadge status={student.code.status} />
          </button>
        ) : (
          <span className="text-xs text-muted-foreground">{t('students.noCode')}</span>
        )}
      </TD>
      <TD className="text-right font-medium tabular">{compactNumber(metrics?.practices ?? 0)}</TD>
      <TD className="text-right tabular">{compactNumber(metrics?.videos_watched ?? 0)}</TD>
      <TD className="text-right tabular">{duration(metrics?.watch_seconds ?? 0)}</TD>
      <TD className="text-right text-xs text-muted-foreground">
        {relativeDays(metrics?.last_active ?? null, lang)}
      </TD>
      <TD className="text-right">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" aria-label={t('common.actions')}>
              <MoreVertical className="h-4 w-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={onShowQR}>
              <QrCode className="h-4 w-4" />
              {student.code ? t('students.showQR') : t('students.issueNew')}
            </DropdownMenuItem>
            <DropdownMenuItem asChild>
              <Link to={`/students/${student.id}`}>
                <Users className="h-4 w-4" />
                {t('students.detailTitle')}
              </Link>
            </DropdownMenuItem>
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
          </DropdownMenuContent>
        </DropdownMenu>

        <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t('students.deleteTitle')}</DialogTitle>
              <DialogDescription>{t('students.deleteBody')}</DialogDescription>
            </DialogHeader>
            <p className="truncate text-sm font-medium">{student.name}</p>
            <DialogFooter>
              <Button variant="outline" onClick={() => setConfirmDelete(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                variant="destructive"
                onClick={() => remove.mutate()}
                disabled={remove.isPending}
              >
                {t('common.delete')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </TD>
    </TR>
  )
}

/**
 * Registration is deliberately one field. A club can add a whole squad in a
 * minute, and DARF never holds a minor's personal data — the QR code is the
 * identity.
 */
function AddStudentDialog({
  open,
  onOpenChange,
  onCreated,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (student: Student) => void
}) {
  const { t } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [squad, setSquad] = useState('')
  const [issueCode, setIssueCode] = useState(true)

  const create = useMutation({
    mutationFn: () =>
      api.students.create({
        name: name.trim(),
        squad: squad.trim() ? squad.trim() : null,
        issue_code: issueCode,
      }),
    onSuccess: (student) => {
      void queryClient.invalidateQueries({ queryKey: ['students'] })
      void queryClient.invalidateQueries({ queryKey: ['credits'] })
      toast({ title: t('students.created'), variant: 'success' })
      setName('')
      setSquad('')
      onOpenChange(false)
      if (issueCode && student.code) onCreated(student)
    },
    onError: (err) => {
      const outOfCodes = err instanceof ApiError && err.details?.reason === 'no_credits'
      toast({ title: outOfCodes ? t('qr.noCredits') : toMessage(err), variant: 'error' })
    },
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('students.addTitle')}</DialogTitle>
          <DialogDescription>{t('students.addBody')}</DialogDescription>
        </DialogHeader>

        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim()) create.mutate()
          }}
        >
          <Field label={t('students.nameLabel')} htmlFor="student_name">
            <Input
              id="student_name"
              autoFocus
              value={name}
              placeholder={t('students.namePlaceholder')}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <Field label={t('students.squad')} htmlFor="student_squad" hint={t('common.optional')}>
            <Input
              id="student_squad"
              value={squad}
              placeholder={t('students.squadPlaceholder')}
              onChange={(e) => setSquad(e.target.value)}
            />
          </Field>

          <div className="flex items-center justify-between rounded-card border border-border p-4">
            <div className="space-y-0.5 pr-4">
              <Label htmlFor="issue_code">{t('students.issueCode')}</Label>
              <p className="text-xs text-muted-foreground">{t('students.issueCodeHint')}</p>
            </div>
            <Switch id="issue_code" checked={issueCode} onCheckedChange={setIssueCode} />
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" disabled={!name.trim() || create.isPending}>
              {t('common.add')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
