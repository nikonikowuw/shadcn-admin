import type { Row } from '@tanstack/react-table'
import type { DictColor } from '../sysconfig-api'

export const STATUS_FILTER_VALUES = ['active', 'disabled'] as const

export const DICT_COLOR_OPTIONS: Exclude<DictColor, ''>[] = [
  'slate',
  'blue',
  'emerald',
  'amber',
  'rose',
  'violet',
]

export const DICT_COLOR_DOT_CLASSES: Record<Exclude<DictColor, ''>, string> = {
  slate: 'bg-slate-500',
  blue: 'bg-blue-500',
  emerald: 'bg-emerald-500',
  amber: 'bg-amber-500',
  rose: 'bg-rose-500',
  violet: 'bg-violet-500',
}

export const DICT_COLOR_BADGE_CLASSES: Record<
  Exclude<DictColor, ''>,
  string
> = {
  slate:
    'border-slate-500/25 bg-slate-500/10 text-slate-700 dark:text-slate-300',
  blue: 'border-blue-500/25 bg-blue-500/10 text-blue-700 dark:text-blue-300',
  emerald:
    'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  amber:
    'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300',
  rose: 'border-rose-500/25 bg-rose-500/10 text-rose-700 dark:text-rose-300',
  violet:
    'border-violet-500/25 bg-violet-500/10 text-violet-700 dark:text-violet-300',
}

export function dictStatusBadgeClass(status: 'active' | 'disabled'): string {
  return status === 'active'
    ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
    : 'border-border bg-muted/60 text-muted-foreground'
}

export function dictStatusDotClass(status: 'active' | 'disabled'): string {
  return status === 'active' ? 'bg-emerald-500' : 'bg-muted-foreground/60'
}

export function matchesDictStatusFilter<T>(
  row: Row<T>,
  _id: string,
  value: unknown
): boolean {
  if (!Array.isArray(value) || value.length === 0) return true
  return value.includes(row.getValue('status'))
}
