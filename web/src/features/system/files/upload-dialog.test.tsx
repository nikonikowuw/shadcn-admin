import { StrictMode } from 'react'
import { setAppLocale } from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { ApiError } from '@/lib/api-client'
import { FileUploadDialog } from './upload-dialog'

const {
  uploadFileMock,
  handleClientErrorMock,
  toastSuccessMock,
  toastWarningMock,
} = vi.hoisted(() => ({
  uploadFileMock: vi.fn(),
  handleClientErrorMock: vi.fn(),
  toastSuccessMock: vi.fn(),
  toastWarningMock: vi.fn(),
}))

vi.mock('./api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./api')>()
  return {
    ...actual,
    uploadFile: (...args: unknown[]) => uploadFileMock(...args),
  }
})

vi.mock('@/lib/query-client', () => ({
  handleClientError: (...args: unknown[]) => handleClientErrorMock(...args),
}))

vi.mock('sonner', () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccessMock(...args),
    warning: (...args: unknown[]) => toastWarningMock(...args),
    error: vi.fn(),
  },
}))

function createFile(name: string, content: string, type: string): File {
  return new File([content], name, { type, lastModified: 1700000000000 })
}

describe('FileUploadDialog', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    await setAppLocale('en-US')
  })

  it('validates empty and unsupported files, creates single ObjectURL under StrictMode, and uses named remove labels', async () => {
    const createUrlSpy = vi
      .spyOn(URL, 'createObjectURL')
      .mockReturnValue('blob:preview-1')
    const revokeUrlSpy = vi
      .spyOn(URL, 'revokeObjectURL')
      .mockImplementation(() => {})

    const screen = await render(
      <StrictMode>
        <FileUploadDialog open onOpenChange={vi.fn()} onUploaded={vi.fn()} />
      </StrictMode>
    )

    const input = document.querySelector<HTMLInputElement>('input[type="file"]')
    expect(input).not.toBeNull()

    const img = createFile('photo.png', 'png-bytes', 'image/png')
    const empty = createFile('empty.txt', '', 'text/plain')
    const exe = createFile(
      'installer.exe',
      'mz-bytes',
      'application/octet-stream'
    )

    await userEvent.upload(input!, [img, empty, exe])

    await expect.element(screen.getByText('photo.png')).toBeInTheDocument()
    await expect
      .element(screen.getByText('Empty files cannot be uploaded.'))
      .toBeInTheDocument()
    await expect
      .element(screen.getByText('Unsupported file format.'))
      .toBeInTheDocument()

    // StrictMode must not duplicate URL.createObjectURL side effects.
    expect(createUrlSpy).toHaveBeenCalledTimes(1)

    const removePhotoBtn = screen.getByRole('button', {
      name: 'Remove photo.png',
    })
    await expect.element(removePhotoBtn).toBeInTheDocument()
    await userEvent.click(removePhotoBtn)

    expect(revokeUrlSpy).toHaveBeenCalledWith('blob:preview-1')
    await expect.element(screen.getByText('photo.png')).not.toBeInTheDocument()

    createUrlSpy.mockRestore()
    revokeUrlSpy.mockRestore()
  })

  it('caps queue at 20 files and emits warning toast only once under StrictMode', async () => {
    await render(
      <StrictMode>
        <FileUploadDialog open onOpenChange={vi.fn()} onUploaded={vi.fn()} />
      </StrictMode>
    )

    const input = document.querySelector<HTMLInputElement>('input[type="file"]')
    const files = Array.from({ length: 22 }, (_, i) =>
      createFile(`doc-${i}.txt`, `content-${i}`, 'text/plain')
    )

    await userEvent.upload(input!, files)

    expect(toastWarningMock).toHaveBeenCalledTimes(1)
    expect(toastWarningMock).toHaveBeenCalledWith(
      'You can queue up to 20 files at a time.'
    )
  })

  it('keeps dialog open when a mixed queue still has error items after pending upload succeeds', async () => {
    uploadFileMock.mockResolvedValueOnce({ id: 'file-1' })
    const onOpenChange = vi.fn()
    const onUploaded = vi.fn()

    const screen = await render(
      <FileUploadDialog
        open
        onOpenChange={onOpenChange}
        onUploaded={onUploaded}
      />
    )

    const input = document.querySelector<HTMLInputElement>('input[type="file"]')
    const valid = createFile('notes.txt', 'hello', 'text/plain')
    const empty = createFile('blank.txt', '', 'text/plain')

    await userEvent.upload(input!, [valid, empty])
    await userEvent.click(screen.getByRole('button', { name: 'Upload File' }))

    await vi.waitFor(() => expect(onUploaded).toHaveBeenCalledTimes(1))
    expect(onOpenChange).not.toHaveBeenCalledWith(false)
    expect(toastWarningMock).toHaveBeenCalledWith(
      'Uploaded 1 file(s), 1 failed.'
    )
    await expect
      .element(screen.getByText('Empty files cannot be uploaded.'))
      .toBeInTheDocument()
  })

  it('exposes progressbar ARIA during upload, hides close button, and supports retrying failed uploads', async () => {
    let resolveFirst!: () => void
    uploadFileMock.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveFirst = () => resolve({ id: 'file-1' })
        })
    )
    uploadFileMock.mockRejectedValueOnce(
      new ApiError(500, { code: 'INTERNAL_ERROR', message: 'Disk busy' })
    )
    uploadFileMock.mockResolvedValueOnce({ id: 'file-2' })

    const onOpenChange = vi.fn()
    const onUploaded = vi.fn()

    const screen = await render(
      <FileUploadDialog
        open
        onOpenChange={onOpenChange}
        onUploaded={onUploaded}
      />
    )

    const input = document.querySelector<HTMLInputElement>('input[type="file"]')
    const f1 = createFile('a.txt', 'aaa', 'text/plain')
    const f2 = createFile('b.txt', 'bbb', 'text/plain')

    await userEvent.upload(input!, [f1, f2])
    await userEvent.click(
      screen.getByRole('button', { name: 'Upload 2 files' })
    )

    const progressbar = screen.getByRole('progressbar', {
      name: 'Upload progress',
    })
    await expect.element(progressbar).toBeInTheDocument()
    await expect.element(progressbar).toHaveAttribute('aria-valuenow', '0')
    expect(document.querySelector('[data-slot="dialog-close"]')).toBeNull()

    resolveFirst()

    await expect.element(screen.getByText('Disk busy')).toBeInTheDocument()
    const retryBtn = screen.getByRole('button', { name: 'Retry 1 failed' })
    await expect.element(retryBtn).toBeInTheDocument()
    expect(onOpenChange).not.toHaveBeenCalledWith(false)

    await userEvent.click(retryBtn)

    await vi.waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false))
    expect(toastSuccessMock).toHaveBeenCalledWith('File uploaded.')
  })

  it('routes 401 errors to handleClientError and stops remaining uploads', async () => {
    uploadFileMock.mockRejectedValueOnce(
      new ApiError(401, { code: 'UNAUTHORIZED', message: 'Session expired' })
    )

    const screen = await render(
      <FileUploadDialog open onOpenChange={vi.fn()} onUploaded={vi.fn()} />
    )

    const input = document.querySelector<HTMLInputElement>('input[type="file"]')
    await userEvent.upload(input!, [
      createFile('one.txt', '111', 'text/plain'),
      createFile('two.txt', '222', 'text/plain'),
    ])
    await userEvent.click(
      screen.getByRole('button', { name: 'Upload 2 files' })
    )

    await vi.waitFor(() =>
      expect(handleClientErrorMock).toHaveBeenCalledTimes(1)
    )
    expect(uploadFileMock).toHaveBeenCalledTimes(1)
  })
})
