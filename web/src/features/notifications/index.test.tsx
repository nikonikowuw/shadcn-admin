import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { isSafeInternalPath, notificationsApi } from './api'
import { AnnouncementBanner } from './components/announcement-banner'
import { NotificationsPage } from './index'

const navigateMock = vi.fn()

vi.mock('@tanstack/react-router', () => ({
  Link: ({
    to,
    children,
    ...rest
  }: {
    to: string
    children: React.ReactNode
  }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
  useNavigate: () => navigateMock,
}))

vi.mock('@/components/layout/header', () => ({
  Header: ({ children }: { children: React.ReactNode }) => (
    <header>{children}</header>
  ),
}))

vi.mock('@/components/layout/header-actions', () => ({
  HeaderActions: () => null,
}))

vi.mock('@/components/search', () => ({
  Search: () => null,
}))

vi.mock('./api', async () => {
  const actual = await vi.importActual<typeof import('./api')>('./api')
  return {
    ...actual,
    notificationsApi: {
      list: vi.fn(),
      unreadCount: vi.fn(),
      markRead: vi.fn(),
      markAllRead: vi.fn(),
      remove: vi.fn(),
      listActiveAnnouncements: vi.fn(),
      markAnnouncementRead: vi.fn(),
    },
  }
})

async function renderWithQuery(ui: React.ReactNode) {
  const client = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

describe('notifications feature', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(notificationsApi.unreadCount).mockResolvedValue({
      total: 2,
      notifications: 1,
      announcements: 1,
    })
    vi.mocked(notificationsApi.list).mockResolvedValue({
      items: [
        {
          id: 'n-1',
          category: 'task',
          severity: 'info',
          title_key: 'notifications.templates.taskSucceeded.title',
          body_key: 'notifications.templates.taskSucceeded.bodyWithArtifact',
          params: { title: 'Audit Export' },
          action_url: '/system/tasks',
          read_at: null,
          created_at: '2026-04-01T08:00:00Z',
        },
      ],
      pagination: {
        total: 1,
        page: 1,
        page_size: 20,
      },
    })
    vi.mocked(notificationsApi.listActiveAnnouncements).mockResolvedValue([
      {
        id: 'a-1',
        title: 'Scheduled Maintenance',
        content: 'Downtime at 23:00.',
        severity: 'critical',
        pinned: true,
        is_read: false,
        created_at: '2026-04-01T07:00:00Z',
        updated_at: '2026-04-01T07:00:00Z',
      },
    ])
    vi.mocked(notificationsApi.markRead).mockResolvedValue(undefined)
    vi.mocked(notificationsApi.markAllRead).mockResolvedValue(undefined)
    vi.mocked(notificationsApi.markAnnouncementRead).mockResolvedValue(
      undefined
    )
    vi.mocked(notificationsApi.remove).mockResolvedValue(undefined)
  })

  it('validates safe internal action URLs', () => {
    expect(isSafeInternalPath('/system/tasks')).toBe(true)
    expect(isSafeInternalPath('/settings/sessions?tab=1')).toBe(true)
    expect(isSafeInternalPath('//evil.example')).toBe(false)
    expect(isSafeInternalPath('https://evil.example')).toBe(false)
    expect(isSafeInternalPath('javascript:alert(1)')).toBe(false)
    expect(isSafeInternalPath('')).toBe(false)
  })

  it('renders notifications and active announcements in inbox and handles mark-all-read', async () => {
    const screen = await renderWithQuery(<NotificationsPage />)

    await expect
      .element(screen.getByText('Scheduled Maintenance'))
      .toBeVisible()
    await expect.element(screen.getByText('Downtime at 23:00.')).toBeVisible()
    await expect.element(screen.getByText(/Audit Export/)).toBeVisible()

    const markAllBtn = screen.getByRole('button', {
      name: /全部已读|Mark all read/,
    })
    await userEvent.click(markAllBtn)

    await vi.waitFor(() => {
      expect(notificationsApi.markAllRead).toHaveBeenCalledTimes(1)
    })
  })

  it('renders critical pinned announcement banner and dismisses it by marking read', async () => {
    const screen = await renderWithQuery(<AnnouncementBanner />)

    await expect
      .element(screen.getByText('Scheduled Maintenance'))
      .toBeVisible()
    const dismissBtn = screen.getByRole('button', {
      name: /关闭公告|Dismiss announcement/,
    })
    await userEvent.click(dismissBtn)

    await vi.waitFor(() => {
      expect(notificationsApi.markAnnouncementRead).toHaveBeenCalledWith('a-1')
    })
  })
})
