import { Navigate, Outlet, useLocation } from 'react-router-dom'

import { useAuth } from './AuthContext'
import { FullPageSpinner } from '@/components/feedback'

/** Any authenticated identity, regardless of account status. */
export function RequireAuth() {
  const { user, initializing } = useAuth()
  const location = useLocation()

  if (initializing) return <FullPageSpinner />
  if (!user) return <Navigate to="/login" state={{ from: location }} replace />
  return <Outlet />
}

/**
 * Active accounts only. Pending and suspended instructors are parked on a
 * status screen — this mirrors the backend's RequireActive middleware, which
 * would otherwise reject every video/analytics call with 403.
 */
export function RequireActive() {
  const { user } = useAuth()
  if (!user) return <Navigate to="/login" replace />
  if (user.status !== 'active') return <Navigate to="/account-status" replace />
  return <Outlet />
}

export function RequireAdmin() {
  const { user } = useAuth()
  if (!user) return <Navigate to="/login" replace />
  if (user.role !== 'admin') return <Navigate to="/" replace />
  return <Outlet />
}

/** Sends already-signed-in visitors away from /login and /signup. */
export function RedirectIfAuthed() {
  const { user, initializing } = useAuth()
  if (initializing) return <FullPageSpinner />
  if (user) return <Navigate to={user.status === 'active' ? '/' : '/account-status'} replace />
  return <Outlet />
}
