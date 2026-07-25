import { Navigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Clock, LogOut, RefreshCw, ShieldAlert } from 'lucide-react'

import { useAuth } from '@/auth/AuthContext'
import { AuthLayout } from '@/components/layout/AuthLayout'
import { Button } from '@/components/ui/button'

/**
 * Holding screen for accounts the backend's RequireActive middleware would
 * reject: `pending` (awaiting admin approval) and `suspended`.
 */
export default function AccountStatusPage() {
  const { t } = useTranslation()
  const { user, logout, refreshUser } = useAuth()

  if (!user) return <Navigate to="/login" replace />
  if (user.status === 'active') return <Navigate to="/" replace />

  const pending = user.status === 'pending'

  return (
    <AuthLayout title={t(pending ? 'auth.pendingTitle' : 'auth.suspendedTitle')}>
      <div className="space-y-5 text-center">
        <div className="flex justify-center">
          <div
            className={
              pending
                ? 'rounded-full bg-amber-500/15 p-3 text-amber-500'
                : 'rounded-full bg-destructive/15 p-3 text-destructive'
            }
          >
            {pending ? <Clock className="h-6 w-6" /> : <ShieldAlert className="h-6 w-6" />}
          </div>
        </div>

        <p className="text-sm text-muted-foreground">
          {t(pending ? 'auth.pendingBody' : 'auth.suspendedBody')}
        </p>

        <p className="text-sm">
          <span className="text-muted-foreground">{t('auth.signedInAs')} </span>
          <span className="font-medium">{user.email}</span>
        </p>

        <div className="flex flex-col gap-2 sm:flex-row">
          {pending && (
            <Button variant="outline" className="flex-1" onClick={() => void refreshUser()}>
              <RefreshCw className="h-4 w-4" />
              {t('common.retry')}
            </Button>
          )}
          <Button variant="secondary" className="flex-1" onClick={() => void logout()}>
            <LogOut className="h-4 w-4" />
            {t('nav.logout')}
          </Button>
        </div>
      </div>
    </AuthLayout>
  )
}
