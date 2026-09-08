import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Loader2, RefreshCw } from 'lucide-react'

import { api, ApiError } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { SimpleSelect } from '@/components/ui/select'
import { Field } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/misc'
import { useToast } from '@/components/ui/toast'
import { EmptyState, useErrorMessage } from '@/components/feedback'
import { QRCard } from '@/components/QRCard'
import type { CodeReason, Student } from '@/types/api'

const REASONS: CodeReason[] = ['device_change', 'lost', 'other']

/**
 * The QR a club hands to one student — and the place they come back to when the
 * student changes phone or SIM and the old code has to be replaced.
 */
export function StudentQRDialog({
  student,
  open,
  onOpenChange,
}: {
  student: Student
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const { club } = useAuth()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [reason, setReason] = useState<CodeReason>('device_change')

  const qr = useQuery({
    queryKey: ['student', student.id, 'qr'],
    queryFn: () => api.students.qr(student.id),
    enabled: open,
    retry: false,
  })

  const issue = useMutation({
    mutationFn: (r: CodeReason) => api.students.issueQR(student.id, r),
    onSuccess: (code) => {
      queryClient.setQueryData(['student', student.id, 'qr'], code)
      void queryClient.invalidateQueries({ queryKey: ['students'] })
      void queryClient.invalidateQueries({ queryKey: ['codes'] })
      void queryClient.invalidateQueries({ queryKey: ['credits'] })
    },
    onError: (err) => {
      const outOfCodes = err instanceof ApiError && err.details?.reason === 'no_credits'
      toast({ title: outOfCodes ? t('qr.noCredits') : toMessage(err), variant: 'error' })
    },
  })

  const missing = qr.isError && qr.error instanceof ApiError && qr.error.status === 404

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{t('qr.codeFor', { name: student.name })}</DialogTitle>
          <DialogDescription>{t('qr.deviceChangeHint')}</DialogDescription>
        </DialogHeader>

        {qr.isPending ? (
          <Skeleton className="h-[340px] w-full" />
        ) : missing ? (
          <EmptyState
            title={t('students.noCode')}
            action={
              <Button onClick={() => issue.mutate('initial')} disabled={issue.isPending}>
                {issue.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <RefreshCw className="h-4 w-4" />
                )}
                {t('students.issueNew')}
              </Button>
            }
          />
        ) : qr.data ? (
          <div className="space-y-4">
            <QRCard code={qr.data} studentName={student.name} clubName={club?.name} />

            <div className="space-y-2 rounded-card border border-border p-4 print:hidden">
              <p className="text-sm font-medium">{t('qr.issueNewTitle')}</p>
              <p className="text-xs text-muted-foreground">{t('qr.issueNewBody')}</p>
              <div className="flex flex-wrap items-end gap-2">
                <Field label={t('qr.reasonLabel')} className="min-w-[200px] flex-1">
                  <SimpleSelect
                    value={reason}
                    onValueChange={(v) => setReason(v as CodeReason)}
                    ariaLabel={t('qr.reasonLabel')}
                    options={REASONS.map((r) => ({ value: r, label: t(`codeReason.${r}`) }))}
                  />
                </Field>
                <Button
                  variant="secondary"
                  onClick={() => issue.mutate(reason)}
                  disabled={issue.isPending}
                >
                  {issue.isPending ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <RefreshCw className="h-4 w-4" />
                  )}
                  {t('students.issueNew')}
                </Button>
              </div>
            </div>
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}
