import type { ReactNode } from 'react'
import { usePermission } from '@/components/use-permission'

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
