import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import type { SysConfigItem } from '../../sysconfig-api'
import { PolicySettings } from './policy-settings'

const { batchUpsertMock, toastSuccessMock, toastInfoMock } = vi.hoisted(() => ({
  batchUpsertMock: vi.fn(),
  toastSuccessMock: vi.fn(),
  toastInfoMock: vi.fn(),
}))

vi.mock('sonner', () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccessMock(...args),
    info: (...args: unknown[]) => toastInfoMock(...args),
    error: vi.fn(),
  },
}))

vi.mock('../../sysconfig-api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../sysconfig-api')>()
  return {
    ...actual,
    sysconfigApi: {
      ...actual.sysconfigApi,
      batchUpsertConfigs: (...args: unknown[]) => batchUpsertMock(...args),
    },
  }
})

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (
    selector: (state: {
      auth: { user: { roles: string[]; permissions: string[] } }
    }) => unknown
  ) =>
    selector({
      auth: {
        user: { roles: ['super_admin'], permissions: [] },
      },
    }),
}))

function makeConfig(
  key: string,
  value: string,
  valueType: SysConfigItem['value_type'] = 'number',
  groupName = 'storage'
): SysConfigItem {
  return {
    id: `id-${key}`,
    key,
    value,
    value_type: valueType,
    group_name: groupName,
    description: key,
    is_public: false,
    is_system: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

describe('PolicySettings', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('displays small valid byte limits without collapsing to 0.00 MiB', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const configs: SysConfigItem[] = [
      makeConfig('storage.max_upload_bytes', '10240'),
      makeConfig('storage.max_avatar_bytes', '1024'),
      makeConfig('storage.default_export_ttl_hours', '168'),
      makeConfig('task.artifact_ttl_hours', '24', 'number', 'task'),
    ]

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <PolicySettings configs={configs} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByLabelText('Max Upload Size (MiB)'))
      .toHaveValue(0.009766)
    await expect
      .element(screen.getByLabelText('Max Avatar Size (MiB)'))
      .toHaveValue(0.000977)
  })

  it('saves storage changes via one atomic batch call and preserves unedited byte counts', async () => {
    batchUpsertMock.mockResolvedValueOnce([])
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')

    const configs: SysConfigItem[] = [
      makeConfig('storage.max_upload_bytes', '10240'),
      makeConfig('storage.max_avatar_bytes', '1024'),
      makeConfig('storage.default_export_ttl_hours', '168'),
      makeConfig('task.artifact_ttl_hours', '24', 'number', 'task'),
    ]

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <PolicySettings configs={configs} />
      </QueryClientProvider>
    )

    const artifactInput = screen.getByLabelText('Task Artifact TTL (hours)')
    await userEvent.clear(artifactInput)
    await userEvent.type(artifactInput, '48')

    // Click Save Changes on the Storage & Async Task card (second card).
    const saveButtons = screen.getByRole('button', { name: 'Save Changes' })
    await saveButtons.nth(1).click()

    await expect.poll(() => batchUpsertMock.mock.calls.length).toBe(1)
    expect(batchUpsertMock).toHaveBeenCalledWith([
      expect.objectContaining({
        key: 'task.artifact_ttl_hours',
        value: '48',
      }),
    ])
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['system-configs'] })
  })

  it('invalidates cached configs even when batch save fails', async () => {
    batchUpsertMock.mockRejectedValueOnce(new Error('network error'))
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')

    const configs: SysConfigItem[] = [
      makeConfig('retention.audit_log_days', '90', 'number', 'retention'),
      makeConfig('retention.notification_days', '90', 'number', 'retention'),
    ]

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <PolicySettings configs={configs} />
      </QueryClientProvider>
    )

    const auditInput = screen.getByLabelText(
      'Audit Log Retention (days, min 30)'
    )
    await userEvent.clear(auditInput)
    await userEvent.type(auditInput, '120')

    const saveButtons = screen.getByRole('button', { name: 'Save Changes' })
    await saveButtons.nth(2).click()

    await expect
      .poll(() =>
        invalidateSpy.mock.calls.some(
          (call) =>
            JSON.stringify(call[0]) ===
            JSON.stringify({ queryKey: ['system-configs'] })
        )
      )
      .toBe(true)
  })

  it('saves password complexity switches with is_public=true and preserves unsaved edits across refetches', async () => {
    batchUpsertMock.mockResolvedValueOnce([])
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const initialConfigs: SysConfigItem[] = [
      makeConfig('security.password_min_length', '8', 'number', 'security'),
      makeConfig(
        'security.password_require_uppercase',
        'false',
        'boolean',
        'security'
      ),
      makeConfig(
        'security.password_require_lowercase',
        'false',
        'boolean',
        'security'
      ),
      makeConfig(
        'security.password_require_digit',
        'false',
        'boolean',
        'security'
      ),
      makeConfig(
        'security.password_require_symbol',
        'false',
        'boolean',
        'security'
      ),
      makeConfig('security.login_max_attempts', '5', 'number', 'security'),
      makeConfig(
        'security.login_lock_base_seconds',
        '30',
        'number',
        'security'
      ),
      makeConfig(
        'security.login_lock_max_seconds',
        '900',
        'number',
        'security'
      ),
      makeConfig('security.allowed_email_domains', '[]', 'json', 'security'),
      makeConfig('auth.refresh_token_ttl_hours', '168', 'number', 'security'),
    ].map((c) =>
      c.key.startsWith('security.password_') ? { ...c, is_public: true } : c
    )

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <PolicySettings configs={initialConfigs} />
      </QueryClientProvider>
    )

    await userEvent.click(screen.getByLabelText('Uppercase letter'))

    // Simulate a background refetch updating another field while the draft is unsaved.
    const refetchedConfigs = initialConfigs.map((c) =>
      c.key === 'auth.refresh_token_ttl_hours' ? { ...c, value: '72' } : c
    )
    await screen.rerender(
      <QueryClientProvider client={queryClient}>
        <PolicySettings configs={refetchedConfigs} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByLabelText('Uppercase letter'))
      .toBeChecked()
    await expect
      .element(screen.getByLabelText('Refresh Session TTL (hours)'))
      .toHaveValue(72)

    await screen.getByRole('button', { name: 'Save Changes' }).nth(0).click()

    await expect.poll(() => batchUpsertMock.mock.calls.length).toBe(1)
    expect(batchUpsertMock).toHaveBeenCalledWith([
      expect.objectContaining({
        key: 'security.password_require_uppercase',
        value: 'true',
        is_public: true,
      }),
    ])
  })

  it('does not write unseeded TTL keys when saving an unrelated field', async () => {
    batchUpsertMock.mockResolvedValueOnce([])
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    // auth.refresh_token_ttl_hours and task.artifact_ttl_hours are intentionally absent (unseeded).
    const configs: SysConfigItem[] = [
      makeConfig('security.password_min_length', '8', 'number', 'security'),
      makeConfig('storage.max_upload_bytes', '20971520', 'number', 'storage'),
    ]

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <PolicySettings configs={configs} />
      </QueryClientProvider>
    )

    const pwMinInput = screen.getByLabelText('Password Min Length (8-72)')
    await userEvent.clear(pwMinInput)
    await userEvent.type(pwMinInput, '12')
    await screen.getByRole('button', { name: 'Save Changes' }).nth(0).click()

    await expect.poll(() => batchUpsertMock.mock.calls.length).toBe(1)
    expect(batchUpsertMock).toHaveBeenCalledWith([
      expect.objectContaining({
        key: 'security.password_min_length',
        value: '12',
      }),
    ])

    const uploadInput = screen.getByLabelText('Max Upload Size (MiB)')
    await userEvent.clear(uploadInput)
    await userEvent.type(uploadInput, '30')
    await screen.getByRole('button', { name: 'Save Changes' }).nth(1).click()

    await expect.poll(() => batchUpsertMock.mock.calls.length).toBe(2)
    expect(batchUpsertMock).toHaveBeenLastCalledWith([
      expect.objectContaining({
        key: 'storage.max_upload_bytes',
        value: String(30 * 1024 * 1024),
      }),
    ])
  })

  it('does not show saved toast or invalidate when reverting a draft back to its baseline value', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')
    const configs: SysConfigItem[] = [
      makeConfig('retention.audit_log_days', '90', 'number', 'retention'),
      makeConfig('retention.notification_days', '90', 'number', 'retention'),
    ]

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <PolicySettings configs={configs} />
      </QueryClientProvider>
    )

    const auditInput = screen.getByLabelText(
      'Audit Log Retention (days, min 30)'
    )
    await userEvent.clear(auditInput)
    await userEvent.type(auditInput, '120')
    await userEvent.clear(auditInput)
    await userEvent.type(auditInput, '90')

    await screen.getByRole('button', { name: 'Save Changes' }).nth(2).click()

    await expect.poll(() => toastInfoMock.mock.calls.length).toBe(1)
    expect(batchUpsertMock).not.toHaveBeenCalled()
    expect(toastSuccessMock).not.toHaveBeenCalled()
    expect(invalidateSpy).not.toHaveBeenCalled()
  })

  it('renders inline validation error, corrupt JSON notice, and localized domain remove label', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const configs: SysConfigItem[] = [
      makeConfig('security.password_min_length', '8', 'number', 'security'),
      makeConfig(
        'security.allowed_email_domains',
        '{not-json',
        'json',
        'security'
      ),
    ]

    const screen = await render(
      <QueryClientProvider client={queryClient}>
        <PolicySettings configs={configs} />
      </QueryClientProvider>
    )

    await expect
      .element(screen.getByText(/Stored domain allowlist JSON is invalid/))
      .toBeVisible()

    const pwMinInput = screen.getByLabelText('Password Min Length (8-72)')
    await userEvent.clear(pwMinInput)
    await userEvent.type(pwMinInput, '4')
    await screen.getByRole('button', { name: 'Save Changes' }).nth(0).click()

    await expect.element(pwMinInput).toHaveAttribute('aria-invalid', 'true')
    await expect
      .element(
        screen.getByText(
          'Password minimum length must be an integer between 8 and 72.'
        )
      )
      .toBeVisible()
    expect(batchUpsertMock).not.toHaveBeenCalled()

    const domainInput = screen.getByLabelText(
      'Allowed Registration Email Domains'
    )
    await userEvent.fill(domainInput, 'corp.com')
    await userEvent.click(screen.getByRole('button', { name: 'Add' }))
    await expect
      .element(screen.getByRole('button', { name: 'Remove domain corp.com' }))
      .toBeVisible()
  })
})
