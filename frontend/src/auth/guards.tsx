import * as React from 'react'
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
 * Active accounts only. A club awaiting approval (or suspended) is parked on a
 * status screen — this mirrors the backend's RequireActive middleware, which
 * would otherwise reject every students/analytics call with 403.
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

/**
 * DARF staff have no club of their own, so the club dashboard would be empty
 * for them: their home is the clubs queue.
 */
export function ClubHome({ children }: { children: React.ReactNode }) {
  const { user } = useAuth()
  if (user?.role === 'admin') return <Navigate to="/admin/clubs" replace />
  return <>{children}</>
}

/** Sends already-signed-in visitors away from /login and /signup. */
export function RedirectIfAuthed() {
  const { user, initializing } = useAuth()
  if (initializing) return <FullPageSpinner />
  if (user) return <Navigate to={user.status === 'active' ? '/' : '/account-status'} replace />
  return <Outlet />
}
