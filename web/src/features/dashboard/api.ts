import { apiRequest } from '@/lib/api-client'

export type TrendDays = 7 | 14 | 30

export interface UserStats {
  total: number
  active: number
  disabled: number
}

export interface LoginStats {
  total: number
  success: number
  failed: number
}

export interface OperationTrendPoint {
  date: string
  total: number
  success: number
  failed: number
}

export interface RecentLoginItem {
  id: string
  email: string
  event: 'login' | 'logout' | 'register' | 'setup' | 'refresh_failed'
  status: 'success' | 'failed'
  client_ip: string
  fail_reason: string
  created_at: string
}

export interface DashboardOverviewResponse {
  days: TrendDays
  time_zone: string
  generated_at: string
  users?: UserStats
  active_api_keys?: number
  today_logins?: LoginStats
  operation_trend?: OperationTrendPoint[]
  recent_logins?: RecentLoginItem[]
}

export const dashboardApi = {
  getOverview: (params: { days: TrendDays; tz: string }) => {
    const sp = new URLSearchParams({
      days: String(params.days),
      tz: params.tz,
    })
    return apiRequest<DashboardOverviewResponse>(
      `/dashboard/overview?${sp.toString()}`
    )
  },
}
