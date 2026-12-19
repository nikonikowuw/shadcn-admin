import { useEffect, useRef, useState, type DragEvent } from 'react'
import {
  AlertCircle,
  CheckCircle2,
  File as FileIcon,
  FileArchive,
  FileImage,
  FileSpreadsheet,
  FileText,
  Loader2,
  RotateCcw,
  Upload,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'
import { handleClientError } from '@/lib/query-client'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { formatFileSize, uploadFile } from './api'

type UploadItemStatus = 'pending' | 'uploading' | 'success' | 'error'

interface UploadQueueItem {
  id: string
  file: File
  previewUrl?: string
  status: UploadItemStatus
  error?: string
}

// 与 server/internal/modules/storage/policy.go 中 attachment 的 AllowedMIMEs 保持同步，
// 仅作为文件选择器的前端过滤引导；真实类型校验仍由服务端魔数嗅探负责。
const ATTACHMENT_ACCEPT =
  'image/jpeg,image/png,image/gif,image/webp,.pdf,.zip,.docx,.xlsx,.pptx,.csv,.txt,.json'

const IMAGE_PREVIEW_MIMES = new Set([
  'image/jpeg',
  'image/png',
  'image/gif',
  'image/webp',
])

const MAX_QUEUE_FILES = 20

function getFileKey(file: File): string {
  return `${file.name}:${file.size}:${file.lastModified}`
}

function getFileIcon(file: File) {
  const mime = file.type.toLowerCase()
  const ext = file.name.split('.').pop()?.toLowerCase() ?? ''
  if (mime.startsWith('image/')) return FileImage
  if (ext === 'zip' || mime === 'application/zip') return FileArchive
  if (ext === 'xlsx' || ext === 'csv' || mime.includes('spreadsheet')) {
    return FileSpreadsheet
  }
  if (ext === 'pdf' || ext === 'doc' || ext === 'docx' || ext === 'txt') {
    return FileText
  }
  return FileIcon
}

function revokePreview(item: UploadQueueItem) {
  if (item.previewUrl) {
    URL.revokeObjectURL(item.previewUrl)
  }
}

interface FileUploadDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onUploaded: () => void
}

export function FileUploadDialog({
  open,
  onOpenChange,
  onUploaded,
}: FileUploadDialogProps) {
  const { t } = useTranslation()
  const inputRef = useRef<HTMLInputElement>(null)
  const itemsRef = useRef<UploadQueueItem[]>([])

  const [items, setItems] = useState<UploadQueueItem[]>([])
  const [isDragging, setIsDragging] = useState(false)
  const [isUploading, setIsUploading] = useState(false)
  const [progress, setProgress] = useState({ done: 0, total: 0 })

  useEffect(() => {
    itemsRef.current = items
  }, [items])

  // 组件卸载时兜底释放缩略图 ObjectURL，避免反复打开弹窗造成内存泄漏。
  useEffect(() => {
    return () => {
      itemsRef.current.forEach(revokePreview)
    }
  }, [])

  const resetState = () => {
    itemsRef.current.forEach(revokePreview)
    setItems([])
    setIsDragging(false)
    setIsUploading(false)
    setProgress({ done: 0, total: 0 })
    if (inputRef.current) inputRef.current.value = ''
  }

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && isUploading) return
    onOpenChange(nextOpen)
    if (!nextOpen) {
      resetState()
    }
  }

  const addFiles = (incoming: FileList | File[]) => {
    const fileList = Array.from(incoming)
    if (fileList.length === 0) return

    setItems((prev) => {
      const existingKeys = new Set(prev.map((item) => getFileKey(item.file)))
      const next = [...prev]
      let truncated = false

      for (const file of fileList) {
        if (next.length >= MAX_QUEUE_FILES) {
          truncated = true
          break
        }
        const key = getFileKey(file)
        if (existingKeys.has(key)) continue
        existingKeys.add(key)

        const isEmpty = file.size === 0
        next.push({
          id: `${key}-${Math.random().toString(36).slice(2, 8)}`,
          file,
          previewUrl:
            !isEmpty && IMAGE_PREVIEW_MIMES.has(file.type)
              ? URL.createObjectURL(file)
              : undefined,
          status: isEmpty ? 'error' : 'pending',
          error: isEmpty ? t('system.files.uploadDialog.emptyFile') : undefined,
        })
      }

      if (truncated) {
        toast.warning(
          t('system.files.uploadDialog.maxFilesReached', {
            max: MAX_QUEUE_FILES,
          })
        )
      }
      return next
    })

    if (inputRef.current) inputRef.current.value = ''
  }

  const removeItem = (id: string) => {
    if (isUploading) return
    setItems((prev) => {
      const target = prev.find((item) => item.id === id)
      if (target) revokePreview(target)
      return prev.filter((item) => item.id !== id)
    })
  }

  const clearItems = () => {
    if (isUploading) return
    itemsRef.current.forEach(revokePreview)
    setItems([])
    setProgress({ done: 0, total: 0 })
    if (inputRef.current) inputRef.current.value = ''
  }

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    event.stopPropagation()
    setIsDragging(false)
    if (isUploading) return
    if (event.dataTransfer.files?.length) {
      addFiles(event.dataTransfer.files)
    }
  }

  const runUpload = async (mode: 'all' | 'retry') => {
    const queue = items.filter((item) =>
      mode === 'retry'
        ? item.status === 'error' && item.file.size > 0
        : item.status === 'pending'
    )
    if (queue.length === 0) return

    setIsUploading(true)
    setProgress({ done: 0, total: queue.length })

    let succeeded = 0
    let failed = 0
    let unauthorized = false

    for (let i = 0; i < queue.length; i += 1) {
      const current = queue[i]
      setItems((prev) =>
        prev.map((item) =>
          item.id === current.id
            ? { ...item, status: 'uploading', error: undefined }
            : item
        )
      )

      try {
        await uploadFile(current.file, 'attachment')
        succeeded += 1
        setItems((prev) =>
          prev.map((item) =>
            item.id === current.id
              ? { ...item, status: 'success', error: undefined }
              : item
          )
        )
      } catch (err) {
        if (isApiError(err) && err.status === 401) {
          unauthorized = true
          handleClientError(err)
          break
        }
        failed += 1
        const message = isApiError(err)
          ? err.message
          : t('system.files.toast.uploadFailed')
        setItems((prev) =>
          prev.map((item) =>
            item.id === current.id
              ? { ...item, status: 'error', error: message }
              : item
          )
        )
      } finally {
        setProgress({ done: i + 1, total: queue.length })
      }
    }

    setIsUploading(false)

    if (succeeded > 0) {
      onUploaded()
    }
    if (unauthorized) return

    if (failed === 0 && succeeded > 0) {
      toast.success(
        succeeded === 1
          ? t('system.files.toast.uploadSuccess')
          : t('system.files.uploadDialog.batchSuccess', { count: succeeded })
      )
      onOpenChange(false)
      resetState()
    } else if (succeeded > 0 && failed > 0) {
      toast.warning(
        t('system.files.uploadDialog.partialSuccess', { succeeded, failed })
      )
    }
  }

  const pendingCount = items.filter((item) => item.status === 'pending').length
  const retryableErrorCount = items.filter(
    (item) => item.status === 'error' && item.file.size > 0
  ).length
  const totalSize = items.reduce((sum, item) => sum + item.file.size, 0)
  const progressPercent =
    progress.total > 0 ? Math.round((progress.done / progress.total) * 100) : 0

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>{t('system.files.uploadDialog.title')}</DialogTitle>
          <DialogDescription>
            {t('system.files.uploadDialog.description')}
          </DialogDescription>
        </DialogHeader>

        <div className='space-y-4'>
          <div className='space-y-2'>
            <div
              role='button'
              tabIndex={isUploading ? -1 : 0}
              aria-label={t('system.files.uploadDialog.dropzoneTitle')}
              onClick={() => {
                if (!isUploading) inputRef.current?.click()
              }}
              onKeyDown={(e) => {
                if (!isUploading && (e.key === 'Enter' || e.key === ' ')) {
                  e.preventDefault()
                  inputRef.current?.click()
                }
              }}
              onDragEnter={(e) => {
                e.preventDefault()
                e.stopPropagation()
                if (!isUploading) setIsDragging(true)
              }}
              onDragOver={(e) => {
                e.preventDefault()
                e.stopPropagation()
                if (!isUploading) setIsDragging(true)
              }}
              onDragLeave={(e) => {
                e.preventDefault()
                e.stopPropagation()
                if (e.currentTarget.contains(e.relatedTarget as Node | null)) {
                  return
                }
                setIsDragging(false)
              }}
              onDrop={handleDrop}
              className={cn(
                'flex cursor-pointer flex-col items-center justify-center gap-2 rounded-lg border-2 border-dashed px-4 py-8 text-center transition-colors',
                'focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
                isDragging
                  ? 'border-primary bg-primary/5'
                  : 'border-muted-foreground/25 hover:border-primary/50 hover:bg-muted/30',
                isUploading && 'pointer-events-none opacity-60'
              )}
            >
              <div className='flex h-10 w-10 items-center justify-center rounded-full bg-muted'>
                <Upload className='h-5 w-5 text-muted-foreground' />
              </div>
              <div className='space-y-1'>
                <p className='text-sm font-medium'>
                  {isDragging
                    ? t('system.files.uploadDialog.dropzoneActive')
                    : t('system.files.uploadDialog.dropzoneTitle')}
                </p>
                <p className='text-xs text-muted-foreground'>
                  {t('system.files.uploadDialog.dropzoneSubtitle', {
                    max: MAX_QUEUE_FILES,
                  })}
                </p>
              </div>
              <input
                ref={inputRef}
                type='file'
                multiple
                accept={ATTACHMENT_ACCEPT}
                className='hidden'
                onChange={(e) => {
                  if (e.target.files?.length) addFiles(e.target.files)
                }}
              />
            </div>
            <p className='text-xs text-muted-foreground'>
              {t('system.files.uploadDialog.supportedFormats')}
            </p>
          </div>

          {items.length > 0 ? (
            <div className='space-y-2'>
              <div className='flex items-center justify-between text-xs text-muted-foreground'>
                <span>
                  {t('system.files.uploadDialog.selectedSummary', {
                    count: items.length,
                    size: formatFileSize(totalSize),
                  })}
                </span>
                {!isUploading ? (
                  <button
                    type='button'
                    onClick={clearItems}
                    className='font-medium text-muted-foreground transition-colors hover:text-foreground'
                  >
                    {t('system.files.uploadDialog.clearAll')}
                  </button>
                ) : null}
              </div>

              {isUploading && progress.total > 0 ? (
                <div className='space-y-1'>
                  <div className='flex justify-between text-xs text-muted-foreground'>
                    <span>
                      {t('system.files.uploadDialog.uploadingProgress', {
                        done: progress.done,
                        total: progress.total,
                      })}
                    </span>
                    <span>{progressPercent}%</span>
                  </div>
                  <div className='h-1.5 overflow-hidden rounded-full bg-muted'>
                    <div
                      className='h-full rounded-full bg-primary transition-all duration-200'
                      style={{ width: `${progressPercent}%` }}
                    />
                  </div>
                </div>
              ) : null}

              <ul className='max-h-56 space-y-2 overflow-y-auto pe-1'>
                {items.map((item) => {
                  const Icon = getFileIcon(item.file)
                  return (
                    <li
                      key={item.id}
                      className={cn(
                        'flex items-center gap-3 rounded-md border p-2',
                        item.status === 'error' &&
                          'border-destructive/50 bg-destructive/5',
                        item.status === 'success' &&
                          'border-emerald-500/40 bg-emerald-500/5'
                      )}
                    >
                      {item.previewUrl ? (
                        <img
                          src={item.previewUrl}
                          alt={item.file.name}
                          className='h-9 w-9 shrink-0 rounded border object-cover'
                        />
                      ) : (
                        <div className='flex h-9 w-9 shrink-0 items-center justify-center rounded border bg-muted/50'>
                          <Icon className='h-4 w-4 text-muted-foreground' />
                        </div>
                      )}
                      <div className='min-w-0 flex-1'>
                        <div
                          className='truncate text-sm font-medium'
                          title={item.file.name}
                        >
                          {item.file.name}
                        </div>
                        <div className='flex items-center gap-2 text-xs text-muted-foreground'>
                          <span>{formatFileSize(item.file.size)}</span>
                          {item.status === 'error' && item.error ? (
                            <span
                              className='truncate text-destructive'
                              title={item.error}
                            >
                              {item.error}
                            </span>
                          ) : null}
                        </div>
                      </div>
                      <div className='flex shrink-0 items-center gap-1.5'>
                        {item.status === 'uploading' ? (
                          <Loader2 className='h-4 w-4 animate-spin text-primary' />
                        ) : item.status === 'success' ? (
                          <CheckCircle2 className='h-4 w-4 text-emerald-600 dark:text-emerald-400' />
                        ) : item.status === 'error' ? (
                          <AlertCircle className='h-4 w-4 text-destructive' />
                        ) : (
                          <Badge variant='secondary' className='text-[10px]'>
                            {t('system.files.uploadDialog.statusPending')}
                          </Badge>
                        )}
                        {!isUploading && item.status !== 'uploading' ? (
                          <Button
                            type='button'
                            variant='ghost'
                            size='icon'
                            className='h-6 w-6'
                            onClick={() => removeItem(item.id)}
                            aria-label={t(
                              'system.files.uploadDialog.removeFile'
                            )}
                          >
                            <X className='h-3.5 w-3.5' />
                          </Button>
                        ) : null}
                      </div>
                    </li>
                  )
                })}
              </ul>
            </div>
          ) : null}
        </div>

        <DialogFooter className='gap-2 sm:gap-2'>
          <Button
            variant='outline'
            onClick={() => handleOpenChange(false)}
            disabled={isUploading}
          >
            {t('common.cancel')}
          </Button>
          {retryableErrorCount > 0 && pendingCount === 0 ? (
            <Button
              disabled={isUploading}
              onClick={() => void runUpload('retry')}
            >
              {isUploading ? (
                <Loader2 className='me-1.5 h-4 w-4 animate-spin' />
              ) : (
                <RotateCcw className='me-1.5 h-4 w-4' />
              )}
              {t('system.files.uploadDialog.retryFailed', {
                count: retryableErrorCount,
              })}
            </Button>
          ) : (
            <Button
              disabled={pendingCount === 0 || isUploading}
              onClick={() => void runUpload('all')}
            >
              {isUploading ? (
                <Loader2 className='me-1.5 h-4 w-4 animate-spin' />
              ) : (
                <Upload className='me-1.5 h-4 w-4' />
              )}
              {pendingCount > 1
                ? t('system.files.uploadDialog.uploadCount', {
                    count: pendingCount,
                  })
                : t('system.files.actions.upload')}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
