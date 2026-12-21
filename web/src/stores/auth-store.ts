import { create } from 'zustand'
import {
  apiRequest,
  clearAuthSession,
  refreshSession,
  setAccessToken as setClientAccessToken,
  setAuthSession,
  type ApiUser,
} from '@/lib/api-client'
import { queryClient, resetSessionExpiredGuard } from '@/lib/query-client'

export type AuthUser = ApiUser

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

export const useAuthStore = create<AuthState>()((set) => ({
  auth: {
    user: null,
    setUser: (user) =>
      set((state) => ({ ...state, auth: { ...state.auth, user } })),
    reset: () => {
      clearAuthSession()
      queryClient.clear()
      set((state) => ({
        ...state,
        auth: { ...state.auth, user: null },
      }))
    },
    login: async (input) => {
      const data = await apiRequest<AuthResponse>('/auth/login', {
        method: 'POST',
        body: JSON.stringify(input),
        skipAuthRefresh: true,
      })
      setAuthSession({ accessToken: data.access_token, user: data.user })
      // Drop any cached server state from the previous account before switching users.
      queryClient.clear()
      resetSessionExpiredGuard()
      set((state) => ({
        ...state,
        auth: { ...state.auth, user: data.user },
      }))
      return data.user
    },
    register: async (input) => {
      const data = await apiRequest<AuthResponse>('/auth/register', {
        method: 'POST',
        body: JSON.stringify(input),
        skipAuthRefresh: true,
      })
      setAuthSession({ accessToken: data.access_token, user: data.user })
      queryClient.clear()
      resetSessionExpiredGuard()
      set((state) => ({
        ...state,
        auth: { ...state.auth, user: data.user },
      }))
      return data.user
    },
    logout: async () => {
      try {
        await apiRequest<void>('/auth/logout', {
          method: 'POST',
          skipAuthRefresh: true,
        })
      } catch {
        // Ignore backend logout errors and always clear local session
      } finally {
        clearAuthSession()
        queryClient.clear()
        set((state) => ({
          ...state,
          auth: { ...state.auth, user: null },
        }))
      }
    },
    fetchMe: async () => {
      // /auth/refresh already returns the authenticated user, avoiding an extra /auth/me round-trip.
      const session = await refreshSession()
      if (!session || !session.user) {
        setClientAccessToken(null)
        set((state) => ({
          ...state,
          auth: { ...state.auth, user: null },
        }))
        return null
      }
      resetSessionExpiredGuard()
      set((state) => ({
        ...state,
        auth: { ...state.auth, user: session.user },
      }))
      return session.user
    },
  },
}))
