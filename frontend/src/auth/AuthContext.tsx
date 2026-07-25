import * as React from 'react'
import { useQueryClient } from '@tanstack/react-query'

import { api, setAccessToken, setAuthLostHandler, type SignupPayload } from '@/lib/api'
import type { Instructor } from '@/types/api'

interface AuthContextValue {
  user: Instructor | null
  /** True until the boot-time silent refresh settles, so routes don't flash. */
  initializing: boolean
  login: (email: string, password: string) => Promise<Instructor>
  signup: (payload: SignupPayload) => Promise<Instructor>
  logout: () => Promise<void>
  /** Replaces the cached user after a profile edit. */
  setUser: (u: Instructor) => void
  refreshUser: () => Promise<void>
}

const AuthContext = React.createContext<AuthContextValue | null>(null)

/**
 * Holds the session. The access token lives only in module memory inside
 * `lib/api` (never localStorage, spec §7); durability comes from the httpOnly
 * refresh cookie, which is exchanged for a new access token on every boot.
 */
export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUserState] = React.useState<Instructor | null>(null)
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
      setUserState(res.instructor)
      queryClient.clear()
      return res.instructor
    },
    [queryClient],
  )

  const signup = React.useCallback(
    async (payload: SignupPayload) => {
      const res = await api.auth.signup(payload)
      setAccessToken(res.access_token)
      setUserState(res.instructor)
      queryClient.clear()
      return res.instructor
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

  const value = React.useMemo<AuthContextValue>(
    () => ({ user, initializing, login, signup, logout, setUser: setUserState, refreshUser }),
    [user, initializing, login, signup, logout, refreshUser],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const ctx = React.useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}
