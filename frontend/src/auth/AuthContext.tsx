import * as React from 'react'
import { useQueryClient } from '@tanstack/react-query'

import { api, setAccessToken, setAuthLostHandler, type SignupPayload } from '@/lib/api'
import { DEFAULT_CLUB_COLORS } from '@/lib/tokens'
import type { Club, User } from '@/types/api'

interface AuthContextValue {
  user: User | null
  /** The club the signed-in account belongs to; null for DARF staff. */
  club: Club | null
  /** The club's primary colour, used as the accent across charts and chips. */
  accent: string
  /** True until the boot-time silent refresh settles, so routes don't flash. */
  initializing: boolean
  login: (email: string, password: string) => Promise<User>
  signup: (payload: SignupPayload) => Promise<User>
  logout: () => Promise<void>
  /** Replaces the cached user after a profile or club edit. */
  setUser: (u: User) => void
  refreshUser: () => Promise<void>
}

const AuthContext = React.createContext<AuthContextValue | null>(null)

/**
 * Holds the session. The access token lives only in module memory inside
 * `lib/api` (never localStorage, spec §7); durability comes from the httpOnly
 * refresh cookie, which is exchanged for a new access token on every boot.
 */
export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUserState] = React.useState<User | null>(null)
  const [initializing, setInitializing] = React.useState(true)
  const queryClient = useQueryClient()

  // A refresh that fails mid-session (cookie expired/revoked) drops the user.
  React.useEffect(() => {
    setAuthLostHandler(() => {
      setUserState(null)
      queryClient.clear()
    })
    return () => setAuthLostHandler(null)
  }, [queryClient])

  React.useEffect(() => {
    let cancelled = false
    void (async () => {
      const token = await api.auth.refresh()
      if (cancelled) return
      if (token) {
        try {
          const me = await api.auth.me()
          if (!cancelled) setUserState(me)
        } catch {
          if (!cancelled) setUserState(null)
        }
      }
      if (!cancelled) setInitializing(false)
    })()
    return () => {
      cancelled = true
    }
  }, [])

  const login = React.useCallback(
    async (email: string, password: string) => {
      const res = await api.auth.login(email, password)
      setAccessToken(res.access_token)
      setUserState(res.user)
      queryClient.clear()
      return res.user
    },
    [queryClient],
  )

  const signup = React.useCallback(
    async (payload: SignupPayload) => {
      const res = await api.auth.signup(payload)
      setAccessToken(res.access_token)
      setUserState(res.user)
      queryClient.clear()
      return res.user
    },
    [queryClient],
  )

  const logout = React.useCallback(async () => {
    try {
      await api.auth.logout()
    } catch {
      // A failed logout still clears the client; the cookie expires on its own.
    }
    setAccessToken(null)
    setUserState(null)
    queryClient.clear()
  }, [queryClient])

  const refreshUser = React.useCallback(async () => {
    try {
      setUserState(await api.auth.me())
    } catch {
      /* leave the cached user in place */
    }
  }, [])

  const club = user?.club ?? null
  const accent = club?.primary_color ?? DEFAULT_CLUB_COLORS.primary

  // The club's colours drive the portal's accent: charts, chips and the brand
  // mark all read them from these variables rather than hard-coding a palette.
  React.useEffect(() => {
    const root = document.documentElement
    root.style.setProperty('--club-primary', accent)
    root.style.setProperty('--club-secondary', club?.secondary_color ?? DEFAULT_CLUB_COLORS.secondary)
  }, [accent, club?.secondary_color])

  const value = React.useMemo<AuthContextValue>(
    () => ({ user, club, accent, initializing, login, signup, logout, setUser: setUserState, refreshUser }),
    [user, club, accent, initializing, login, signup, logout, refreshUser],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const ctx = React.useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}
