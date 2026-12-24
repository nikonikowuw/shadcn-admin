import { useSyncExternalStore } from 'react'
import {
  apiRequest,
  clearAuthSession,
  refreshSession,
  setAccessToken as setClientAccessToken,
  setAuthSession,
  type ApiUser,
} from '@/lib/api-client'
import { queryClient, resetSessionExpiredGuard } from '@/lib/query-client'

type AuthUser = ApiUser

interface AuthResponse {
  access_token: string
  expires_in?: number
  user: AuthUser
}

interface AuthState {
  auth: {
    user: AuthUser | null
    setUser: (user: AuthUser | null) => void
    reset: () => void
    login: (input: { email: string; password: string }) => Promise<AuthUser>
    register: (input: {
      email: string
      password: string
      display_name: string
    }) => Promise<AuthUser>
    logout: () => Promise<void>
    fetchMe: () => Promise<AuthUser | null>
  }
}

const listeners = new Set<() => void>()

function setUser(user: AuthUser | null) {
  state = { auth: { ...state.auth, user } }
  for (const listener of listeners) {
    listener()
  }
}

function applySession(data: AuthResponse): AuthUser {
  setAuthSession({ accessToken: data.access_token, user: data.user })
  // Drop any cached server state from the previous account before switching users.
  queryClient.clear()
  resetSessionExpiredGuard()
  setUser(data.user)
  return data.user
}

function reset() {
  clearAuthSession()
  queryClient.clear()
  setUser(null)
}

async function login(input: { email: string; password: string }) {
  const data = await apiRequest<AuthResponse>('/auth/login', {
    method: 'POST',
    body: JSON.stringify(input),
    skipAuthRefresh: true,
  })
  return applySession(data)
}

async function register(input: {
  email: string
  password: string
  display_name: string
}) {
  const data = await apiRequest<AuthResponse>('/auth/register', {
    method: 'POST',
    body: JSON.stringify(input),
    skipAuthRefresh: true,
  })
  return applySession(data)
}

async function logout() {
  try {
    await apiRequest<void>('/auth/logout', {
      method: 'POST',
      skipAuthRefresh: true,
    })
  } catch {
    // Ignore backend logout errors and always clear local session
  } finally {
    reset()
  }
}

async function fetchMe() {
  // /auth/refresh already returns the authenticated user, avoiding an extra /auth/me round-trip.
  const session = await refreshSession()
  if (!session || !session.user) {
    setClientAccessToken(null)
    setUser(null)
    return null
  }
  resetSessionExpiredGuard()
  setUser(session.user)
  return session.user
}

let state: AuthState = {
  auth: {
    user: null,
    setUser,
    reset,
    login,
    register,
    logout,
    fetchMe,
  },
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

function getState(): AuthState {
  return state
}

function useAuthStoreImpl(): AuthState
function useAuthStoreImpl<T>(selector: (state: AuthState) => T): T
function useAuthStoreImpl<T>(
  selector?: (state: AuthState) => T
): AuthState | T {
  return useSyncExternalStore(
    subscribe,
    () => (selector ? selector(state) : state),
    () => (selector ? selector(state) : state)
  )
}

export const useAuthStore = Object.assign(useAuthStoreImpl, { getState })
