import type { TFunction } from 'i18next'

// 与 server/internal/modules/*/routes.go 中所有可能产生写操作审计的路由前缀保持一致
export const AUDIT_MODULE_KEYS = [
  'users',
  'roles',
  'permissions',
  'api-keys',
  'auth',
  'configs',
  'dicts',
  'files',
  'tasks',
  'audit-logs',
  'notifications',
  'announcements',
] as const

export function getModuleLabel(t: TFunction, module?: string | null): string {
  if (!module) return '-'
  return t(`system.auditLogs.modules.${module}`, { defaultValue: module })
}

export function getActionLabel(t: TFunction, action?: string | null): string {
  if (!action) return '-'
  return t(`system.auditLogs.actions.${action}`, { defaultValue: action })
}

export function getRoleLabel(t: TFunction, role?: string | null): string {
  if (!role) return '-'
  return t(`system.auditLogs.roles.${role}`, { defaultValue: role })
}

export function methodBadgeClass(method: string): string {
  switch (method.toUpperCase()) {
    case 'POST':
      return 'border-emerald-500/25 bg-emerald-500/12 text-emerald-700 dark:text-emerald-300'
    case 'PUT':
    case 'PATCH':
      return 'border-amber-500/25 bg-amber-500/12 text-amber-700 dark:text-amber-300'
    case 'DELETE':
      return 'border-rose-500/25 bg-rose-500/12 text-rose-700 dark:text-rose-300'
    default:
      return 'border-sky-500/25 bg-sky-500/12 text-sky-700 dark:text-sky-300'
  }
}

export function statusBadgeClass(ok: boolean): string {
  return ok
    ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
    : 'border-rose-500/25 bg-rose-500/10 text-rose-700 dark:text-rose-300'
}
