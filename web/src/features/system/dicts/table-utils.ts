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

export function matchesDictStatusFilter<T>(
  row: Row<T>,
  _id: string,
  value: unknown
): boolean {
  if (!Array.isArray(value) || value.length === 0) return true
  return value.includes(row.getValue('status'))
}
