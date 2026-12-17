import { create } from 'zustand'
import {
  apiRequest,
  refreshAccessToken,
  setAccessToken as setClientAccessToken,
} from '@/lib/api-client'

export interface AuthUser {
  id: string
  email: string
  display_name: string
  role: string
  created_at?: string
  updated_at?: string
}

interface AuthResponse {
  access_token: string
  user: AuthUser
}

interface AuthState {
  auth: {
    user: AuthUser | null
    setUser: (user: AuthUser | null) => void
    accessToken: string
    setAccessToken: (accessToken: string) => void
    resetAccessToken: () => void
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
    accessToken: '',
    setAccessToken: (accessToken) => {
      setClientAccessToken(accessToken || null)
      set((state) => ({ ...state, auth: { ...state.auth, accessToken } }))
    },
    resetAccessToken: () => {
      setClientAccessToken(null)
      set((state) => ({ ...state, auth: { ...state.auth, accessToken: '' } }))
    },
    reset: () => {
      setClientAccessToken(null)
      set((state) => ({
        ...state,
        auth: { ...state.auth, user: null, accessToken: '' },
      }))
    },
    login: async (input) => {
      const data = await apiRequest<AuthResponse>('/auth/login', {
        method: 'POST',
        body: JSON.stringify(input),
        skipAuthRefresh: true,
      })
      setClientAccessToken(data.access_token)
      set((state) => ({
        ...state,
        auth: {
          ...state.auth,
          user: data.user,
          accessToken: data.access_token,
        },
      }))
      return data.user
    },
    register: async (input) => {
      const data = await apiRequest<AuthResponse>('/auth/register', {
        method: 'POST',
        body: JSON.stringify(input),
        skipAuthRefresh: true,
      })
      setClientAccessToken(data.access_token)
      set((state) => ({
        ...state,
        auth: {
          ...state.auth,
          user: data.user,
          accessToken: data.access_token,
        },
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
        setClientAccessToken(null)
        set((state) => ({
          ...state,
          auth: { ...state.auth, user: null, accessToken: '' },
        }))
      }
    },
    fetchMe: async () => {
      const token = await refreshAccessToken()
      if (!token) {
        return null
      }
      try {
        const user = await apiRequest<AuthUser>('/auth/me')
        set((state) => ({
          ...state,
          auth: { ...state.auth, user, accessToken: token },
        }))
        return user
      } catch {
        setClientAccessToken(null)
        return null
      }
    },
  },
}))
