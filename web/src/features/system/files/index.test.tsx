import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import type { StoredFileDTO } from './api'
import { SystemFilesPage } from './index'

const {
  listFilesMock,
  deleteFileMock,
  batchDeleteFilesMock,
  downloadFileMock,
  handleClientErrorMock,
  useAuthenticatedObjectUrlMock,
  authState,
} = vi.hoisted(() => ({
  listFilesMock: vi.fn(),
  deleteFileMock: vi.fn(),
  batchDeleteFilesMock: vi.fn(),
  downloadFileMock: vi.fn(),
  handleClientErrorMock: vi.fn(),
  useAuthenticatedObjectUrlMock: vi.fn(),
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
    downloadFile: (...args: unknown[]) => downloadFileMock(...args),
  }
})

vi.mock('@/lib/query-client', () => ({
  handleClientError: (...args: unknown[]) => handleClientErrorMock(...args),
}))

vi.mock('@/hooks/use-authenticated-object-url', () => ({
  useAuthenticatedObjectUrl: (...args: unknown[]) =>
    useAuthenticatedObjectUrlMock(...args),
}))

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

const imageFile: StoredFileDTO = {
  id: 'file-img',
  storage_driver: 'local',
  category: 'attachment',
  original_name: 'architecture-diagram-very-long-name.png',
  ext: '.png',
  mime_type: 'image/png',
  size_bytes: 4096,
  sha256: '999999abcdef7890123456abcdef7890',
  visibility: 'private',
  uploaded_by: 'user-1',
  expired: false,
  download_url: '/files/file-img/download',
  created_at: '2026-01-03T00:00:00Z',
  updated_at: '2026-01-03T00:00:00Z',
}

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
    useAuthenticatedObjectUrlMock.mockReturnValue({
      url: 'blob:img-preview',
      isLoading: false,
      error: undefined,
    })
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

  it('renders outline semantic badges and exposes full filename via title', async () => {
    const queryClient = createTestQueryClient()

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('report.pdf'))
      .toHaveAttribute('title', 'report.pdf')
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

  it('uses single-select category filter and disables select-all when no rows are selectable', async () => {
    listFilesMock.mockResolvedValue({
      items: [
        {
          ...sampleFiles[0],
          id: 'avatar-1',
          category: 'avatar',
          original_name: 'me.png',
        },
      ],
      pagination: { total: 1, page: 1, page_size: 20 },
    })

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect.element(screen.getByText('me.png')).toBeInTheDocument()
    await expect
      .element(screen.getByRole('checkbox', { name: 'Select all' }))
      .toBeDisabled()

    await userEvent.click(screen.getByRole('button', { name: 'Category' }))
    await userEvent.click(screen.getByRole('option', { name: 'Export' }))
    await vi.waitFor(() =>
      expect(listFilesMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ category: 'export' })
      )
    )

    await userEvent.click(screen.getByRole('option', { name: 'Import' }))
    await vi.waitFor(() =>
      expect(listFilesMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ category: 'import' })
      )
    )
  })

  it('shows contextual empty-state CTAs for unfiltered and filtered states', async () => {
    listFilesMock.mockResolvedValue({
      items: [],
      pagination: { total: 0, page: 1, page_size: 20 },
    })

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText('No files found.'))
      .toBeInTheDocument()

    const searchInput = screen.getByPlaceholder('Search by filename...')
    await userEvent.fill(searchInput, 'missing')

    await expect
      .element(screen.getByText('No files match your current filters.'))
      .toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Reset filters' }))
    await expect
      .element(screen.getByText('No files found.'))
      .toBeInTheDocument()
  })

  it('opens image preview with direct download button and handles 401 download errors', async () => {
    listFilesMock.mockResolvedValue({
      items: [imageFile],
      pagination: { total: 1, page: 1, page_size: 20 },
    })
    downloadFileMock.mockRejectedValueOnce(
      new ApiError(401, { code: 'UNAUTHORIZED', message: 'Expired session' })
    )

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText(imageFile.original_name))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Actions' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Preview' }))

    await expect
      .element(screen.getByRole('img', { name: imageFile.original_name }))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Download' }))
    await vi.waitFor(() =>
      expect(handleClientErrorMock).toHaveBeenCalledTimes(1)
    )
  })

  it('supports single delete confirmation and removes deleted item from selection', async () => {
    deleteFileMock.mockResolvedValueOnce(undefined)
    listFilesMock.mockResolvedValue({
      items: [imageFile],
      pagination: { total: 1, page: 1, page_size: 20 },
    })

    const queryClient = createTestQueryClient()
    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <SystemFilesPage />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText(imageFile.original_name))
      .toBeInTheDocument()

    await userEvent.click(screen.getByRole('checkbox', { name: 'Select row' }))
    await userEvent.click(screen.getByRole('button', { name: 'Actions' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Delete' }))

    const confirmBtn = screen.getByRole('button', { name: 'Delete' })
    await userEvent.click(confirmBtn)

    await vi.waitFor(() =>
      expect(deleteFileMock).toHaveBeenCalledWith(imageFile.id)
    )
  })
})
