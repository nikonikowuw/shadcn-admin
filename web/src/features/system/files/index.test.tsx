import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { StoredFileDTO } from './api'
import { SystemFilesPage } from './index'

const { listFilesMock, deleteFileMock, batchDeleteFilesMock, authState } =
  vi.hoisted(() => ({
    listFilesMock: vi.fn(),
    deleteFileMock: vi.fn(),
    batchDeleteFilesMock: vi.fn(),
    authState: {
      id: 'user-1',
      roles: [] as string[],
      permissions: [] as string[],
    },
  }))

vi.mock('./api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./api')>()
  return {
    ...actual,
    listFiles: (...args: unknown[]) => listFilesMock(...args),
    deleteFile: (...args: unknown[]) => deleteFileMock(...args),
    batchDeleteFiles: (...args: unknown[]) => batchDeleteFilesMock(...args),
  }
})

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>()
  return {
    ...actual,
    useNavigate: () => vi.fn(),
    useRouter: () => ({ history: { go: vi.fn() } }),
  }
})

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (
    selector: (state: {
      auth: {
        user: { id: string; roles: string[]; permissions: string[] } | null
      }
    }) => unknown
  ) =>
    selector({
      auth: {
        user: {
          id: authState.id,
          roles: authState.roles,
          permissions: authState.permissions,
        },
      },
    }),
}))

vi.mock('@/components/layout/header', () => ({
  Header: ({ children }: { children?: React.ReactNode }) => (
    <header>{children}</header>
  ),
}))

vi.mock('@/components/layout/main', () => ({
  Main: ({ children }: { children?: React.ReactNode }) => (
    <main>{children}</main>
  ),
}))

vi.mock('@/components/search', () => ({
  Search: () => null,
}))

vi.mock('@/components/layout/header-actions', () => ({
  HeaderActions: () => null,
}))

const sampleFiles: StoredFileDTO[] = [
  {
    id: 'file-1',
    storage_driver: 'local',
    category: 'attachment',
    original_name: 'report.pdf',
    ext: '.pdf',
    mime_type: 'application/pdf',
    size_bytes: 2048,
    sha256: 'abcdef1234567890abcdef1234567890',
    visibility: 'private',
    uploaded_by: 'user-1',
    expired: true,
    download_url: '/files/file-1/download',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'file-2',
    storage_driver: 'local',
    category: 'export',
    original_name: 'users.csv',
    ext: '.csv',
    mime_type: 'text/csv',
    size_bytes: 1024,
    sha256: '123456abcdef7890123456abcdef7890',
    visibility: 'authenticated',
    uploaded_by: 'user-2',
    expired: false,
    download_url: '/files/file-2/download',
    created_at: '2026-01-02T00:00:00Z',
    updated_at: '2026-01-02T00:00:00Z',
  },
]

function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
  })
}

describe('SystemFilesPage', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
    authState.id = 'user-1'
    authState.roles = []
    authState.permissions = []
    listFilesMock.mockResolvedValue({
      items: sampleFiles,
      pagination: { total: 2, page: 1, page_size: 20 },
    })
  })

  it('renders an error state with retry when loading files fails', async () => {
    listFilesMock.mockRejectedValueOnce(new Error('network error'))
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Failed to load files.'))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))

    await expect.element(screen.getByText('report.pdf')).toBeInTheDocument()
  })

  it('uses localized checkbox labels, applies selection highlight, and toggles scope tabs', async () => {
    authState.permissions = ['file:read_all', 'file:manage']
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('report.pdf')).toBeInTheDocument()

    // Verify localized aria-labels and compact w-9 select header cell
    const selectAllHeader = screen.container.querySelector('thead th')
    expect(selectAllHeader).toHaveClass('w-9')
    await expect
      .element(screen.getByRole('checkbox', { name: 'Select all' }))
      .toBeInTheDocument()

    const firstRowCheckbox = screen
      .getByRole('checkbox', { name: 'Select row' })
      .nth(0)
    await userEvent.click(firstRowCheckbox)

    await expect
      .element(screen.getByRole('row').nth(1))
      .toHaveAttribute('data-state', 'selected')

    // Switch scope to all files and confirm query params + selection reset
    await userEvent.click(screen.getByRole('tab', { name: 'All Files' }))
    await vi.waitFor(() =>
      expect(listFilesMock).toHaveBeenLastCalledWith({
        scope: 'all',
        category: '',
        search: '',
        sort_by: undefined,
        sort_order: undefined,
        page: 1,
        page_size: 20,
      })
    )
    await expect
      .element(screen.getByRole('row').nth(1))
      .not.toHaveAttribute('data-state', 'selected')
  })

  it('renders localized zh-CN checkbox labels and error message', async () => {
    await setAppLocale('zh-CN')
    listFilesMock.mockRejectedValueOnce(new Error('boom'))
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('文件列表加载失败。'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: '重试' }))
      .toBeInTheDocument()
  })

  it('sorts server-side only by indexed created_at column', async () => {
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('report.pdf')).toBeInTheDocument()

    await expect
      .element(screen.getByRole('button', { name: 'Size' }))
      .not.toBeInTheDocument()
    await expect
      .element(screen.getByRole('button', { name: 'File', exact: true }))
      .not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Uploaded' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Asc' }))

    await vi.waitFor(() =>
      expect(listFilesMock).toHaveBeenLastCalledWith({
        scope: 'mine',
        category: '',
        search: '',
        sort_by: 'created_at',
        sort_order: 'asc',
        page: 1,
        page_size: 20,
      })
    )

    await userEvent.click(screen.getByRole('button', { name: 'Uploaded' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Desc' }))

    await vi.waitFor(() =>
      expect(listFilesMock).toHaveBeenLastCalledWith({
        scope: 'mine',
        category: '',
        search: '',
        sort_by: 'created_at',
        sort_order: 'desc',
        page: 1,
        page_size: 20,
      })
    )
  })

  it('renders outline semantic badges for category, visibility, and expired state', async () => {
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('Expired', { exact: true }))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Expired', { exact: true }))
      .toHaveClass('border-rose-500/25')
    await expect
      .element(screen.getByText('Private', { exact: true }))
      .toHaveClass('border-amber-500/25')
    await expect
      .element(screen.getByText('Authenticated', { exact: true }))
      .toHaveClass('border-teal-500/25')
  })
})
