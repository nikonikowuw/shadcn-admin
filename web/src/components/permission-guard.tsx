import type { ReactNode } from 'react'
import { useAuthStore } from '@/stores/auth-store'

export function usePermission(code: string): boolean {
  const user = useAuthStore((state) => state.auth.user)
  if (!user) return false
  if (user.roles?.includes('super_admin')) return true
  return user.permissions?.includes(code) ?? false
}

export function PermissionGuard({
  code,
  fallback = null,
  children,
}: {
  code: string
  fallback?: ReactNode
  children: ReactNode
}) {
  const allowed = usePermission(code)
  return allowed ? <>{children}</> : <>{fallback}</>
}
