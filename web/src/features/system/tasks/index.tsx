import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ban, Download, RefreshCw, RotateCcw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'
import { formatDateTime } from '@/lib/datetime'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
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
  type AsyncTaskDTO,
  type AsyncTaskStatus,
  cancelTask,
  downloadTaskArtifact,
  listTasks,
  retryTask,
} from './api'
import { useTaskEvents } from './use-task-events'

const PAGE_SIZE = 20

function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function statusBadgeVariant(
  status: AsyncTaskStatus
): 'default' | 'secondary' | 'destructive' | 'outline' {
  switch (status) {
    case 'succeeded':
      return 'default'
    case 'running':
    case 'pending':
      return 'secondary'
    case 'failed':
      return 'destructive'
    default:
      return 'outline'
  }
}

export function SystemTasksPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canReadAll = usePermission('async_task:read_all')
  const canManage = usePermission('async_task:manage')
  const canDownloadAll = usePermission('async_task:download_all')

  const [scope, setScope] = useState<'mine' | 'all'>('mine')
  const [status, setStatus] = useState<AsyncTaskStatus | 'all'>('all')
  const [page, setPage] = useState(1)

  useTaskEvents(true)

  const queryKey = [
    'system',
    'tasks',
    { scope, status, page, limit: PAGE_SIZE },
  ] as const

  const tasksQuery = useQuery({
    queryKey,
    queryFn: () =>
      listTasks({
        scope,
        status: status === 'all' ? '' : status,
        page,
        limit: PAGE_SIZE,
      }),
  })

  const cancelMutation = useMutation({
    mutationFn: (id: string) => cancelTask(id),
    onSuccess: () => {
      toast.success(t('system.tasks.toast.cancelRequested'))
      void queryClient.invalidateQueries({ queryKey: ['system', 'tasks'] })
    },
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('system.tasks.toast.actionFailed')
      )
    },
  })

  const retryMutation = useMutation({
    mutationFn: (id: string) => retryTask(id),
    onSuccess: () => {
      toast.success(t('system.tasks.toast.retryQueued'))
      void queryClient.invalidateQueries({ queryKey: ['system', 'tasks'] })
    },
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('system.tasks.toast.actionFailed')
      )
    },
  })

  const handleDownload = async (task: AsyncTaskDTO) => {
    try {
      await downloadTaskArtifact(task)
    } catch (err) {
      toast.error(
        isApiError(err) ? err.message : t('system.tasks.toast.downloadFailed')
      )
    }
  }

  const items = tasksQuery.data?.items ?? []
  const total = tasksQuery.data?.total ?? 0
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
        <div className='flex flex-wrap items-end justify-between gap-3'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.tasks.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.tasks.description')}
            </p>
          </div>
          <Button
            variant='outline'
            size='sm'
            onClick={() => void tasksQuery.refetch()}
            disabled={tasksQuery.isFetching}
          >
            <RefreshCw className='me-2 h-4 w-4' />
            {t('system.tasks.actions.refresh')}
          </Button>
        </div>

        <div className='flex flex-wrap items-center justify-between gap-3'>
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
                  {t('system.tasks.scope.mine')}
                </TabsTrigger>
                <TabsTrigger value='all'>
                  {t('system.tasks.scope.all')}
                </TabsTrigger>
              </TabsList>
            </Tabs>
          ) : (
            <div />
          )}

          <Select
            value={status}
            onValueChange={(value) => {
              setStatus(value as AsyncTaskStatus | 'all')
              setPage(1)
            }}
          >
            <SelectTrigger className='w-44'>
              <SelectValue placeholder={t('system.tasks.filters.allStatus')} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='all'>
                {t('system.tasks.filters.allStatus')}
              </SelectItem>
              <SelectItem value='pending'>
                {t('system.tasks.status.pending')}
              </SelectItem>
              <SelectItem value='running'>
                {t('system.tasks.status.running')}
              </SelectItem>
              <SelectItem value='succeeded'>
                {t('system.tasks.status.succeeded')}
              </SelectItem>
              <SelectItem value='failed'>
                {t('system.tasks.status.failed')}
              </SelectItem>
              <SelectItem value='cancelled'>
                {t('system.tasks.status.cancelled')}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div className='overflow-hidden rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('system.tasks.columns.title')}</TableHead>
                <TableHead>{t('system.tasks.columns.status')}</TableHead>
                <TableHead className='w-44'>
                  {t('system.tasks.columns.progress')}
                </TableHead>
                <TableHead>{t('system.tasks.columns.queue')}</TableHead>
                <TableHead>{t('system.tasks.columns.artifact')}</TableHead>
                <TableHead>{t('system.common.createdAt')}</TableHead>
                <TableHead className='text-end'>
                  {t('system.common.actions')}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tasksQuery.isLoading ? (
                <TableRow>
                  <TableCell colSpan={7} className='py-8 text-center'>
                    {t('system.common.loading')}
                  </TableCell>
                </TableRow>
              ) : items.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={7}
                    className='py-8 text-center text-muted-foreground'
                  >
                    {t('system.tasks.empty')}
                  </TableCell>
                </TableRow>
              ) : (
                items.map((task) => {
                  const canCancel =
                    (task.status === 'pending' || task.status === 'running') &&
                    !task.cancel_requested &&
                    (scope === 'mine' || canManage)
                  const canRetry =
                    (task.status === 'failed' || task.status === 'cancelled') &&
                    (scope === 'mine' || canManage)
                  const canDownload =
                    task.has_artifact && (scope === 'mine' || canDownloadAll)

                  return (
                    <TableRow key={task.id}>
                      <TableCell>
                        <div className='font-medium'>{task.title}</div>
                        <div className='text-xs text-muted-foreground'>
                          {task.task_type}
                        </div>
                        {task.error_message ? (
                          <div className='mt-1 text-xs text-destructive'>
                            {task.error_message}
                          </div>
                        ) : null}
                      </TableCell>
                      <TableCell>
                        <Badge variant={statusBadgeVariant(task.status)}>
                          {t(`system.tasks.status.${task.status}`)}
                        </Badge>
                        {task.cancel_requested && task.status === 'running' ? (
                          <div className='mt-1 text-xs text-muted-foreground'>
                            {t('system.tasks.cancelling')}
                          </div>
                        ) : null}
                      </TableCell>
                      <TableCell>
                        <div className='flex items-center gap-2'>
                          <div className='h-2 w-full overflow-hidden rounded-full bg-muted'>
                            <div
                              className='h-full bg-primary transition-all duration-300'
                              style={{ width: `${task.progress}%` }}
                            />
                          </div>
                          <span className='w-9 text-end text-xs text-muted-foreground tabular-nums'>
                            {task.progress}%
                          </span>
                        </div>
                        {task.stage ? (
                          <div className='mt-1 text-xs text-muted-foreground'>
                            {task.stage}
                          </div>
                        ) : null}
                      </TableCell>
                      <TableCell className='text-xs'>
                        <div>{task.queue_name}</div>
                        <div className='text-muted-foreground'>
                          {task.attempt}/{task.max_attempts}
                        </div>
                      </TableCell>
                      <TableCell className='text-xs'>
                        {task.has_artifact ? (
                          <div>
                            <div className='max-w-44 truncate'>
                              {task.artifact_name}
                            </div>
                            <div className='text-muted-foreground'>
                              {formatBytes(task.artifact_size)}
                            </div>
                          </div>
                        ) : task.artifact_expired ? (
                          <span className='text-muted-foreground'>
                            {t('system.tasks.artifactExpired')}
                          </span>
                        ) : (
                          <span className='text-muted-foreground'>—</span>
                        )}
                      </TableCell>
                      <TableCell className='text-xs whitespace-nowrap text-muted-foreground'>
                        {formatDateTime(task.created_at)}
                      </TableCell>
                      <TableCell className='text-end'>
                        <div className='flex justify-end gap-1'>
                          {canDownload ? (
                            <Button
                              variant='outline'
                              size='sm'
                              onClick={() => void handleDownload(task)}
                              title={t('system.tasks.actions.download')}
                            >
                              <Download className='h-3.5 w-3.5' />
                            </Button>
                          ) : null}
                          {canCancel ? (
                            <Button
                              variant='outline'
                              size='sm'
                              onClick={() => cancelMutation.mutate(task.id)}
                              disabled={cancelMutation.isPending}
                              title={t('system.tasks.actions.cancel')}
                            >
                              <Ban className='h-3.5 w-3.5' />
                            </Button>
                          ) : null}
                          {canRetry ? (
                            <Button
                              variant='outline'
                              size='sm'
                              onClick={() => retryMutation.mutate(task.id)}
                              disabled={retryMutation.isPending}
                              title={t('system.tasks.actions.retry')}
                            >
                              <RotateCcw className='h-3.5 w-3.5' />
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

        <div className='flex items-center justify-between text-sm'>
          <span className='text-muted-foreground'>
            {t('system.tasks.pagination', { page, totalPages, total })}
          </span>
          <div className='flex gap-2'>
            <Button
              variant='outline'
              size='sm'
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              {t('system.tasks.actions.prev')}
            </Button>
            <Button
              variant='outline'
              size='sm'
              disabled={page >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            >
              {t('system.tasks.actions.next')}
            </Button>
          </div>
        </div>
      </Main>
    </>
  )
}
