import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, Eye, Loader2, RefreshCw, Trash2, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { isApiError } from '@/lib/api-client'
import { formatDateTime } from '@/lib/datetime'
import { useAuthenticatedObjectUrl } from '@/hooks/use-authenticated-object-url'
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
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { usePermission } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import {
  deleteFile,
  downloadFile,
  type FileCategory,
  formatFileSize,
  listFiles,
  type StoredFileDTO,
  uploadFile,
} from './api'

const PAGE_SIZE = 20

const SAFE_PREVIEW_MIMES = new Set([
  'image/jpeg',
  'image/png',
  'image/gif',
  'image/webp',
])

function categoryVariant(
  category: FileCategory
): 'default' | 'secondary' | 'outline' {
  switch (category) {
    case 'avatar':
      return 'default'
    case 'export':
    case 'import':
      return 'secondary'
    default:
      return 'outline'
  }
}

function ImagePreviewBody({ file }: { file: StoredFileDTO }) {
  const { t } = useTranslation()
  const { url, isLoading, error } = useAuthenticatedObjectUrl(
    `${file.download_url}?inline=1`
  )
  if (isLoading) {
    return (
      <div className='flex h-64 items-center justify-center'>
        <Loader2 className='h-6 w-6 animate-spin text-muted-foreground' />
      </div>
    )
  }
  if (error || !url) {
    return (
      <div className='flex h-64 items-center justify-center rounded-md border bg-muted/30 px-4 text-center text-sm text-destructive'>
        {isApiError(error) ? error.message : t('system.files.previewFailed')}
      </div>
    )
  }
  return (
    <div className='flex max-h-[65vh] items-center justify-center overflow-auto rounded-md border bg-muted/30 p-2'>
      <img
        src={url}
        alt={file.original_name}
        className='max-h-[60vh] max-w-full rounded object-contain'
      />
    </div>
  )
}

export function SystemFilesPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const currentUserId = useAuthStore((state) => state.auth.user?.id)
  const canReadAll = usePermission('file:read_all')
  const canDownloadAll = usePermission('file:download_all')
  const canManage = usePermission('file:manage')

  const [scope, setScope] = useState<'mine' | 'all'>('mine')
  const [category, setCategory] = useState<FileCategory | 'all'>('all')
  const [search, setSearch] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [page, setPage] = useState(1)

  useEffect(() => {
    if (search === debouncedSearch) return
    const timer = window.setTimeout(() => {
      setDebouncedSearch(search)
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [search, debouncedSearch])

  const [uploadOpen, setUploadOpen] = useState(false)
  const [uploadCategory, setUploadCategory] =
    useState<FileCategory>('attachment')
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)

  const resetUploadDialog = () => {
    setUploadCategory('attachment')
    setSelectedFile(null)
    if (fileInputRef.current) fileInputRef.current.value = ''
  }

  const [previewTarget, setPreviewTarget] = useState<StoredFileDTO | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<StoredFileDTO | null>(null)

  const effectiveScope = canReadAll ? scope : 'mine'

  const queryKey = [
    'system',
    'files',
    {
      scope: effectiveScope,
      category,
      search: debouncedSearch,
      page,
      page_size: PAGE_SIZE,
    },
  ] as const

  const filesQuery = useQuery({
    queryKey,
    queryFn: () =>
      listFiles({
        scope: effectiveScope,
        category: category === 'all' ? '' : category,
        search: debouncedSearch,
        page,
        page_size: PAGE_SIZE,
      }),
  })

  const uploadMutation = useMutation({
    mutationFn: ({
      file,
      targetCategory,
    }: {
      file: File
      targetCategory: FileCategory
    }) => uploadFile(file, targetCategory),
    onSuccess: () => {
      toast.success(t('system.files.toast.uploadSuccess'))
      setUploadOpen(false)
      resetUploadDialog()
      void queryClient.invalidateQueries({ queryKey: ['system', 'files'] })
    },
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('system.files.toast.uploadFailed')
      )
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => deleteFile(id),
    onSuccess: () => {
      toast.success(t('system.files.toast.deleteSuccess'))
      setDeleteTarget(null)
      if ((filesQuery.data?.items.length ?? 0) === 1 && page > 1) {
        setPage((p) => Math.max(1, p - 1))
      }
      void queryClient.invalidateQueries({ queryKey: ['system', 'files'] })
    },
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('system.files.toast.deleteFailed')
      )
    },
  })

  const handleDownload = async (file: StoredFileDTO) => {
    try {
      await downloadFile(file)
    } catch (err) {
      toast.error(
        isApiError(err) ? err.message : t('system.files.toast.downloadFailed')
      )
    }
  }

  const items = filesQuery.data?.items ?? []
  const total = filesQuery.data?.pagination.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <>
      <Header fixed>
        <Search />
        <div className='ms-auto flex items-center space-x-4'>
          <LanguageSwitch />
          <ThemeSwitch />
          <ProfileDropdown />
        </div>
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.files.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.files.description')}
            </p>
          </div>
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              onClick={() => void filesQuery.refetch()}
              disabled={filesQuery.isFetching}
            >
              <RefreshCw
                className={`me-1.5 h-4 w-4 ${filesQuery.isFetching ? 'animate-spin' : ''}`}
              />
              {t('system.files.actions.refresh')}
            </Button>
            <Button size='sm' onClick={() => setUploadOpen(true)}>
              <Upload className='me-1.5 h-4 w-4' />
              {t('system.files.actions.upload')}
            </Button>
          </div>
        </div>

        <div className='flex flex-wrap items-center gap-3'>
          {canReadAll ? (
            <Tabs
              value={scope}
              onValueChange={(value) => {
                setScope(value as 'mine' | 'all')
                setPage(1)
              }}
            >
              <TabsList>
                <TabsTrigger value='mine'>
                  {t('system.files.scope.mine')}
                </TabsTrigger>
                <TabsTrigger value='all'>
                  {t('system.files.scope.all')}
                </TabsTrigger>
              </TabsList>
            </Tabs>
          ) : null}

          <Select
            value={category}
            onValueChange={(value) => {
              setCategory(value as FileCategory | 'all')
              setPage(1)
            }}
          >
            <SelectTrigger className='w-40'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='all'>
                {t('system.files.filters.allCategories')}
              </SelectItem>
              <SelectItem value='attachment'>
                {t('system.files.category.attachment')}
              </SelectItem>
              <SelectItem value='avatar'>
                {t('system.files.category.avatar')}
              </SelectItem>
              <SelectItem value='import'>
                {t('system.files.category.import')}
              </SelectItem>
              <SelectItem value='export'>
                {t('system.files.category.export')}
              </SelectItem>
            </SelectContent>
          </Select>

          <Input
            className='max-w-xs'
            placeholder={t('system.files.filters.searchPlaceholder')}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>

        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('system.files.columns.name')}</TableHead>
                <TableHead>{t('system.files.columns.category')}</TableHead>
                <TableHead>{t('system.files.columns.typeSize')}</TableHead>
                <TableHead>{t('system.files.columns.visibility')}</TableHead>
                <TableHead>{t('system.files.columns.createdAt')}</TableHead>
                <TableHead className='text-end'>
                  {t('system.files.columns.actions')}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filesQuery.isLoading ? (
                <TableRow>
                  <TableCell colSpan={6} className='py-10 text-center'>
                    <Loader2 className='mx-auto h-5 w-5 animate-spin text-muted-foreground' />
                  </TableCell>
                </TableRow>
              ) : items.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={6}
                    className='py-10 text-center text-muted-foreground'
                  >
                    {t('system.files.empty')}
                  </TableCell>
                </TableRow>
              ) : (
                items.map((file) => {
                  const isOwner =
                    !!currentUserId && file.uploaded_by === currentUserId
                  const canDownload =
                    !file.expired &&
                    (file.visibility === 'authenticated' ||
                      isOwner ||
                      canDownloadAll)
                  const canDelete = isOwner || canManage
                  const canPreview =
                    canDownload && SAFE_PREVIEW_MIMES.has(file.mime_type)

                  return (
                    <TableRow key={file.id}>
                      <TableCell className='max-w-[260px]'>
                        <div className='truncate font-medium'>
                          {file.original_name}
                        </div>
                        <div className='font-mono text-xs text-muted-foreground'>
                          {file.sha256.slice(0, 12)}
                        </div>
                      </TableCell>
                      <TableCell>
                        <Badge variant={categoryVariant(file.category)}>
                          {t(`system.files.category.${file.category}`)}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <div className='text-xs text-muted-foreground'>
                          {file.mime_type}
                        </div>
                        <div className='text-sm'>
                          {formatFileSize(file.size_bytes)}
                        </div>
                      </TableCell>
                      <TableCell>
                        <div className='flex flex-col gap-1'>
                          <Badge variant='outline' className='w-fit'>
                            {t(`system.files.visibility.${file.visibility}`)}
                          </Badge>
                          {file.expired ? (
                            <Badge variant='destructive' className='w-fit'>
                              {t('system.files.expired')}
                            </Badge>
                          ) : null}
                        </div>
                      </TableCell>
                      <TableCell className='text-sm whitespace-nowrap text-muted-foreground'>
                        {formatDateTime(file.created_at)}
                      </TableCell>
                      <TableCell className='text-end'>
                        <div className='flex justify-end gap-1'>
                          {canPreview ? (
                            <Button
                              variant='ghost'
                              size='icon'
                              title={t('system.files.actions.preview')}
                              onClick={() => setPreviewTarget(file)}
                            >
                              <Eye className='h-4 w-4' />
                            </Button>
                          ) : null}
                          <Button
                            variant='ghost'
                            size='icon'
                            title={t('system.files.actions.download')}
                            disabled={!canDownload}
                            onClick={() => void handleDownload(file)}
                          >
                            <Download className='h-4 w-4' />
                          </Button>
                          {canDelete ? (
                            <Button
                              variant='ghost'
                              size='icon'
                              title={t('system.files.actions.delete')}
                              onClick={() => setDeleteTarget(file)}
                            >
                              <Trash2 className='h-4 w-4 text-destructive' />
                            </Button>
                          ) : null}
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })
              )}
            </TableBody>
          </Table>
        </div>

        <div className='flex items-center justify-between text-sm text-muted-foreground'>
          <span>
            {t('system.files.pagination', { page, totalPages, total })}
          </span>
          <div className='flex gap-2'>
            <Button
              variant='outline'
              size='sm'
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              {t('system.files.actions.prev')}
            </Button>
            <Button
              variant='outline'
              size='sm'
              disabled={page >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            >
              {t('system.files.actions.next')}
            </Button>
          </div>
        </div>
      </Main>

      <Dialog
        open={uploadOpen}
        onOpenChange={(open) => {
          setUploadOpen(open)
          if (!open) {
            resetUploadDialog()
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('system.files.uploadDialog.title')}</DialogTitle>
            <DialogDescription>
              {t('system.files.uploadDialog.description')}
            </DialogDescription>
          </DialogHeader>
          <div className='space-y-4'>
            <div className='space-y-2'>
              <Label>{t('system.files.columns.category')}</Label>
              <Select
                value={uploadCategory}
                onValueChange={(value) =>
                  setUploadCategory(value as FileCategory)
                }
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='attachment'>
                    {t('system.files.category.attachment')}
                  </SelectItem>
                  <SelectItem value='avatar'>
                    {t('system.files.category.avatar')}
                  </SelectItem>
                  <SelectItem value='import'>
                    {t('system.files.category.import')}
                  </SelectItem>
                  <SelectItem value='export'>
                    {t('system.files.category.export')}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className='space-y-2'>
              <Label htmlFor='storage-file-input'>
                {t('system.files.uploadDialog.fileLabel')}
              </Label>
              <Input
                id='storage-file-input'
                ref={fileInputRef}
                type='file'
                onChange={(e) => setSelectedFile(e.target.files?.[0] ?? null)}
              />
            </div>
          </div>
          <DialogFooter>
            <Button
              variant='outline'
              onClick={() => {
                setUploadOpen(false)
                resetUploadDialog()
              }}
              disabled={uploadMutation.isPending}
            >
              {t('common.cancel')}
            </Button>
            <Button
              disabled={!selectedFile || uploadMutation.isPending}
              onClick={() => {
                if (selectedFile) {
                  uploadMutation.mutate({
                    file: selectedFile,
                    targetCategory: uploadCategory,
                  })
                }
              }}
            >
              {uploadMutation.isPending ? (
                <Loader2 className='me-1.5 h-4 w-4 animate-spin' />
              ) : null}
              {t('system.files.actions.upload')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={!!previewTarget}
        onOpenChange={(open) => {
          if (!open) setPreviewTarget(null)
        }}
      >
        <DialogContent className='max-w-2xl'>
          <DialogHeader>
            <DialogTitle className='truncate'>
              {previewTarget?.original_name}
            </DialogTitle>
            <DialogDescription>
              {previewTarget
                ? `${previewTarget.mime_type} · ${formatFileSize(previewTarget.size_bytes)}`
                : ''}
            </DialogDescription>
          </DialogHeader>
          {previewTarget ? <ImagePreviewBody file={previewTarget} /> : null}
        </DialogContent>
      </Dialog>

      <Dialog
        open={!!deleteTarget}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null)
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('system.files.deleteDialog.title')}</DialogTitle>
            <DialogDescription>
              {t('system.files.deleteDialog.description', {
                name: deleteTarget?.original_name ?? '',
              })}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant='outline'
              onClick={() => setDeleteTarget(null)}
              disabled={deleteMutation.isPending}
            >
              {t('common.cancel')}
            </Button>
            <Button
              variant='destructive'
              disabled={!deleteTarget || deleteMutation.isPending}
              onClick={() => {
                if (deleteTarget) {
                  deleteMutation.mutate(deleteTarget.id)
                }
              }}
            >
              {deleteMutation.isPending ? (
                <Loader2 className='me-1.5 h-4 w-4 animate-spin' />
              ) : null}
              {t('system.files.actions.delete')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
