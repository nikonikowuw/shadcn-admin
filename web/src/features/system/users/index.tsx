import { useEffect, useState } from 'react'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFiltersState,
  type PaginationState,
  type RowSelectionState,
  type SortingState,
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import {
  KeyRound,
  Loader2,
  LogOut,
  MoreHorizontal,
  Pencil,
  Plus,
  Shield,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { formatDateTime } from '@/lib/datetime'
import { cn } from '@/lib/utils'
import { usePublicConfigs } from '@/hooks/use-public-configs'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTableBulkActions,
  DataTableColumnHeader,
  DataTablePagination,
  DataTableToolbar,
} from '@/components/data-table'
import { Header } from '@/components/layout/header'
import { HeaderActions } from '@/components/layout/header-actions'
import { Main } from '@/components/layout/main'
import { PermissionGuard } from '@/components/permission-guard'
import { Search } from '@/components/search'
import { usePermission } from '@/components/use-permission'
import { ForbiddenError } from '@/features/errors/forbidden'
import { systemApi, type UserItem, type UserSortBy } from '../api'
import {
  AssignUserRolesDialog,
  CreateUserDialog,
  EditUserDialog,
  ResetPasswordDialog,
} from './components/user-dialogs'

function extractSingleStatusFilter(
  filters: ColumnFiltersState
): string | undefined {
  const entry = filters.find((f) => f.id === 'status')
  if (!entry || !Array.isArray(entry.value)) return undefined
  const values = entry.value.filter(
    (v): v is string => typeof v === 'string' && v.length > 0
  )
  return values.length === 1 ? values[0] : undefined
}

// 后端仅接受单值 status，多选时保留最后一次选择，避免徽标与实际查询条件不一致。
function normalizeSingleStatusFilter(
  filters: ColumnFiltersState
): ColumnFiltersState {
  const out: ColumnFiltersState = []
  for (const entry of filters) {
    if (entry.id !== 'status' || !Array.isArray(entry.value)) {
      out.push(entry)
      continue
    }
    const values = entry.value.filter(
      (v): v is string => typeof v === 'string' && v.length > 0
    )
    if (values.length > 0) {
      out.push({ ...entry, value: [values[values.length - 1]] })
    }
  }
  return out
}

function userStatusBadgeClass(status: UserItem['status']): string {
  return status === 'active'
    ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
    : 'border-rose-500/25 bg-rose-500/10 text-rose-700 dark:text-rose-300'
}

function summarizeBatch(results: PromiseSettledResult<unknown>[]) {
  let succeeded = 0
  for (const result of results) {
    if (result.status === 'fulfilled') succeeded++
  }
  return { succeeded, failed: results.length - succeeded }
}

export function SystemUsersPage() {
  const canRead = usePermission('user:read')
  if (!canRead) {
    return <ForbiddenError />
  }
  return <SystemUsersContent />
}

function SystemUsersContent() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const currentUserId = useAuthStore((state) => state.auth.user?.id)
  const { passwordMinLength, passwordPolicy } = usePublicConfigs()
  const [globalFilter, setGlobalFilter] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [sorting, setSorting] = useState<SortingState>([])
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })
  const [createOpen, setCreateOpen] = useState(false)
  const [editUser, setEditUser] = useState<UserItem | null>(null)
  const [resetUser, setResetUser] = useState<UserItem | null>(null)
  const [revokeSessionsUser, setRevokeSessionsUser] = useState<UserItem | null>(
    null
  )
  const [deleteUser, setDeleteUser] = useState<UserItem | null>(null)
  const [assignUser, setAssignUser] = useState<UserItem | null>(null)
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false)
  const [bulkRevokeOpen, setBulkRevokeOpen] = useState(false)

  const canAssignRoles = usePermission('user:assign')
  const canReadRoles = usePermission('role:read')
  const canUpdateUser = usePermission('user:update')
  const canDeleteUser = usePermission('user:delete')
  const hasRowActions = canAssignRoles || canUpdateUser || canDeleteUser
  const canBulkAct = canUpdateUser || canDeleteUser

  useEffect(() => {
    const trimmed = globalFilter.trim()
    if (!trimmed) {
      setDebouncedSearch('')
      return
    }
    const timer = window.setTimeout(() => {
      setDebouncedSearch(trimmed)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [globalFilter])

  const statusFilter = extractSingleStatusFilter(columnFilters)
  const activeSort = sorting[0]
  const sortParam = activeSort?.id as UserSortBy | undefined
  const orderParam: 'asc' | 'desc' | undefined = activeSort
    ? activeSort.desc
      ? 'desc'
      : 'asc'
    : undefined

  const usersQuery = useQuery({
    queryKey: [
      'system-users',
      debouncedSearch,
      statusFilter,
      sortParam ?? '',
      orderParam ?? '',
      pagination.pageIndex,
      pagination.pageSize,
    ],
    queryFn: () =>
      systemApi.listUsers({
        search: debouncedSearch || undefined,
        status: statusFilter,
        sort: sortParam,
        order: orderParam,
        page: pagination.pageIndex + 1,
        page_size: pagination.pageSize,
      }),
    placeholderData: keepPreviousData,
  })

  // 仅在具备分配权限与角色读取权限且打开分配弹窗时按需加载，避免无 role:read 权限的查看者页面加载即触发 403
  const rolesQuery = useQuery({
    queryKey: ['system-roles'],
    queryFn: () => systemApi.listRoles(),
    enabled: canAssignRoles && canReadRoles && !!assignUser,
  })

  const userRolesQuery = useQuery({
    queryKey: ['system-user-roles', assignUser?.id],
    queryFn: () => systemApi.getUserRoles(assignUser!.id),
    enabled: canAssignRoles && !!assignUser,
  })

  // 删除或后端数据变化导致 total 缩小时回收越界页码，避免停留在空页
  const totalUsers = usersQuery.data?.pagination.total
  useEffect(() => {
    if (totalUsers === undefined) return
    const maxPageIndex = Math.max(
      0,
      Math.ceil(totalUsers / pagination.pageSize) - 1
    )
    if (pagination.pageIndex > maxPageIndex) {
      setPagination((prev) => ({ ...prev, pageIndex: maxPageIndex }))
    }
  }, [totalUsers, pagination.pageIndex, pagination.pageSize])

  const createMutation = useMutation({
    mutationFn: systemApi.createUser,
    onSuccess: () => {
      toast.success(t('system.users.created'))
      setCreateOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
    },
  })

  const updateMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: { display_name: string; status: string }
    }) => systemApi.updateUser(id, body),
    onSuccess: () => {
      toast.success(t('system.users.updated'))
      setEditUser(null)
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
    },
  })

  const deleteMutation = useMutation({
    mutationFn: systemApi.deleteUser,
    onSuccess: () => {
      toast.success(t('system.users.deleted'))
      setDeleteUser(null)
      setRowSelection({})
      const visibleCount = usersQuery.data?.items.length ?? 0
      if (visibleCount === 1 && pagination.pageIndex > 0) {
        setPagination((prev) => ({
          ...prev,
          pageIndex: Math.max(0, prev.pageIndex - 1),
        }))
      }
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
    },
  })

  const assignRolesMutation = useMutation({
    mutationFn: ({ id, roleIds }: { id: string; roleIds: string[] }) =>
      systemApi.setUserRoles(id, roleIds),
    onSuccess: (_data, variables) => {
      toast.success(t('system.users.rolesAssigned'))
      void queryClient.invalidateQueries({
        queryKey: ['system-user-roles', variables.id],
      })
      // 列表展示 role_codes，分配后必须同步失效避免角色列陈旧
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
      setAssignUser(null)
    },
  })

  const resetPasswordMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: { new_password: string }
    }) => systemApi.resetUserPassword(id, body),
    onSuccess: () => {
      toast.success(t('system.users.passwordResetSuccess'))
      setResetUser(null)
    },
  })

  const revokeSessionsMutation = useMutation({
    mutationFn: (id: string) => systemApi.revokeUserSessions(id),
    onSuccess: () => {
      toast.success(t('system.users.sessionsRevoked'))
      setRevokeSessionsUser(null)
    },
  })

  // 后端未提供批量端点，批量操作以 allSettled 并发调用单条接口并汇总部分失败。
  const bulkStatusMutation = useMutation({
    mutationFn: async ({
      users,
      status,
    }: {
      users: UserItem[]
      status: 'active' | 'disabled'
    }) => {
      const results = await Promise.allSettled(
        users.map((u) =>
          systemApi.updateUser(u.id, {
            display_name: u.display_name,
            status,
          })
        )
      )
      return summarizeBatch(results)
    },
    onSuccess: (summary) => {
      setRowSelection({})
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
      if (summary.failed > 0) {
        toast.error(
          t('system.users.bulk.partialFailed', {
            failed: summary.failed,
            total: summary.succeeded + summary.failed,
          })
        )
      } else {
        toast.success(t('system.users.bulk.done', { count: summary.succeeded }))
      }
    },
  })

  const bulkDeleteMutation = useMutation({
    mutationFn: async (ids: string[]) => {
      const results = await Promise.allSettled(
        ids.map((id) => systemApi.deleteUser(id))
      )
      return summarizeBatch(results)
    },
    onSuccess: (summary) => {
      setBulkDeleteOpen(false)
      setRowSelection({})
      const visibleCount = usersQuery.data?.items.length ?? 0
      if (
        summary.succeeded > 0 &&
        summary.succeeded >= visibleCount &&
        pagination.pageIndex > 0
      ) {
        setPagination((prev) => ({
          ...prev,
          pageIndex: Math.max(0, prev.pageIndex - 1),
        }))
      }
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
      if (summary.failed > 0) {
        toast.error(
          t('system.users.bulk.partialFailed', {
            failed: summary.failed,
            total: summary.succeeded + summary.failed,
          })
        )
      } else {
        toast.success(t('system.users.bulk.done', { count: summary.succeeded }))
      }
    },
  })

  const bulkRevokeMutation = useMutation({
    mutationFn: async (ids: string[]) => {
      const results = await Promise.allSettled(
        ids.map((id) => systemApi.revokeUserSessions(id))
      )
      return summarizeBatch(results)
    },
    onSuccess: (summary) => {
      setBulkRevokeOpen(false)
      setRowSelection({})
      if (summary.failed > 0) {
        toast.error(
          t('system.users.bulk.partialFailed', {
            failed: summary.failed,
            total: summary.succeeded + summary.failed,
          })
        )
      } else {
        toast.success(t('system.users.bulk.done', { count: summary.succeeded }))
      }
    },
  })

  const columns: ColumnDef<UserItem>[] = [
    ...(canBulkAct
      ? [
          {
            id: 'select',
            header: ({ table }) => (
              <Checkbox
                checked={
                  table.getIsAllPageRowsSelected() ||
                  (table.getIsSomePageRowsSelected() && 'indeterminate')
                }
                onCheckedChange={(value) =>
                  table.toggleAllPageRowsSelected(!!value)
                }
                aria-label={t('system.users.selectAll')}
                className='translate-y-[2px]'
              />
            ),
            cell: ({ row }) => (
              <Checkbox
                checked={row.getIsSelected()}
                disabled={!row.getCanSelect()}
                onCheckedChange={(value) => row.toggleSelected(!!value)}
                aria-label={t('system.users.selectRow')}
                className='translate-y-[2px]'
              />
            ),
            enableSorting: false,
            enableHiding: false,
            meta: { className: 'w-9' },
          } satisfies ColumnDef<UserItem>,
        ]
      : []),
    {
      accessorKey: 'email',
      enableSorting: true,
      meta: { label: t('system.users.email') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.users.email')}
        />
      ),
      cell: ({ row }) => (
        <span className='font-medium'>{row.original.email}</span>
      ),
    },
    {
      accessorKey: 'display_name',
      meta: { label: t('system.users.displayName') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.users.displayName')}
        />
      ),
    },
    {
      id: 'role_codes',
      meta: { label: t('system.users.roles') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.users.roles')}
        />
      ),
      enableSorting: false,
      cell: ({ row }) => {
        const codes = row.original.role_codes?.length
          ? row.original.role_codes
          : row.original.role
            ? [row.original.role]
            : []
        return (
          <div className='flex flex-wrap gap-1'>
            {codes.map((code) => (
              <Badge key={code} variant='outline'>
                {code}
              </Badge>
            ))}
          </div>
        )
      },
    },
    {
      accessorKey: 'status',
      meta: { label: t('system.common.status') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.common.status')}
        />
      ),
      cell: ({ row }) => (
        <Badge
          variant='outline'
          className={userStatusBadgeClass(row.original.status)}
        >
          {t(`system.common.${row.original.status}`)}
        </Badge>
      ),
    },
    {
      accessorKey: 'created_at',
      enableSorting: true,
      meta: { label: t('system.common.createdAt') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.common.createdAt')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-muted-foreground'>
          {formatDateTime(row.original.created_at)}
        </span>
      ),
    },
    {
      accessorKey: 'updated_at',
      meta: { label: t('system.common.updatedAt') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.common.updatedAt')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-muted-foreground'>
          {formatDateTime(row.original.updated_at)}
        </span>
      ),
    },
    ...(hasRowActions
      ? [
          {
            id: 'actions',
            cell: ({ row }) => {
              const u = row.original
              const isSelf = !!currentUserId && u.id === currentUserId
              return (
                <div className='flex justify-end'>
                  <DropdownMenu modal={false}>
                    <DropdownMenuTrigger asChild>
                      <Button variant='ghost' className='h-8 w-8 p-0'>
                        <MoreHorizontal className='h-4 w-4' />
                        <span className='sr-only'>
                          {t('system.common.actions')}
                        </span>
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align='end' className='w-[190px]'>
                      {isSelf ? (
                        <DropdownMenuLabel className='text-xs font-normal text-muted-foreground'>
                          {t('system.users.selfAccount')}
                        </DropdownMenuLabel>
                      ) : null}
                      <PermissionGuard code='user:assign'>
                        <DropdownMenuItem
                          disabled={isSelf}
                          onClick={() => setAssignUser(u)}
                        >
                          <Shield className='mr-2 h-4 w-4' />
                          {t('system.users.assignRoles')}
                        </DropdownMenuItem>
                      </PermissionGuard>
                      <PermissionGuard code='user:update'>
                        <DropdownMenuItem onClick={() => setEditUser(u)}>
                          <Pencil className='mr-2 h-4 w-4' />
                          {t('system.common.edit')}
                        </DropdownMenuItem>
                        <DropdownMenuItem
                          disabled={isSelf}
                          onClick={() => setResetUser(u)}
                        >
                          <KeyRound className='mr-2 h-4 w-4' />
                          {t('system.users.resetPassword')}
                        </DropdownMenuItem>
                        <DropdownMenuItem
                          disabled={isSelf}
                          onClick={() => setRevokeSessionsUser(u)}
                        >
                          <LogOut className='mr-2 h-4 w-4' />
                          {t('system.users.revokeSessions')}
                        </DropdownMenuItem>
                      </PermissionGuard>
                      <PermissionGuard code='user:delete'>
                        {(canAssignRoles || canUpdateUser) && (
                          <DropdownMenuSeparator />
                        )}
                        <DropdownMenuItem
                          disabled={isSelf}
                          className='text-destructive focus:text-destructive'
                          onClick={() => setDeleteUser(u)}
                        >
                          <Trash2 className='mr-2 h-4 w-4' />
                          {t('system.common.delete')}
                        </DropdownMenuItem>
                      </PermissionGuard>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              )
            },
          } satisfies ColumnDef<UserItem>,
        ]
      : []),
  ]

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table's table instance is intentionally excluded from compiler memoization.
  const table = useReactTable({
    data: usersQuery.data?.items ?? [],
    columns,
    defaultColumn: { enableSorting: false },
    rowCount: usersQuery.data?.pagination.total ?? 0,
    getRowId: (row) => row.id,
    enableRowSelection: (row) =>
      canBulkAct && row.original.id !== currentUserId,
    state: {
      pagination,
      globalFilter,
      columnFilters,
      columnVisibility,
      sorting,
      rowSelection,
    },
    manualPagination: true,
    manualFiltering: true,
    manualSorting: true,
    onPaginationChange: (updater) => {
      setPagination(updater)
      setRowSelection({})
    },
    onSortingChange: (updater) => {
      setSorting(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
      setRowSelection({})
    },
    onRowSelectionChange: setRowSelection,
    onColumnVisibilityChange: setColumnVisibility,
    onColumnFiltersChange: (updater) => {
      setColumnFilters((prev) =>
        normalizeSingleStatusFilter(
          typeof updater === 'function' ? updater(prev) : updater
        )
      )
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
      setRowSelection({})
    },
    onGlobalFilterChange: (updater) => {
      setGlobalFilter(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
      setRowSelection({})
    },
    getCoreRowModel: getCoreRowModel(),
  })

  const selectedUsers = table
    .getFilteredSelectedRowModel()
    .rows.map((row) => row.original)
  const selectedUserIds = selectedUsers.map((u) => u.id)

  const rolesDenied = canAssignRoles && !canReadRoles
  const bulkPending =
    bulkStatusMutation.isPending ||
    bulkDeleteMutation.isPending ||
    bulkRevokeMutation.isPending

  return (
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <div className='flex items-center gap-2'>
              <h2 className='text-2xl font-bold tracking-tight'>
                {t('system.users.title')}
              </h2>
              {usersQuery.isFetching ? (
                <Loader2
                  className='h-4 w-4 animate-spin text-muted-foreground'
                  aria-hidden='true'
                />
              ) : null}
            </div>
            <p className='text-muted-foreground'>
              {t('system.users.description')}
            </p>
          </div>
          <PermissionGuard code='user:create'>
            <Button onClick={() => setCreateOpen(true)} className='space-x-1'>
              <span>{t('system.users.newUser')}</span>
              <Plus size={18} />
            </Button>
          </PermissionGuard>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          <DataTableToolbar
            table={table}
            searchPlaceholder={t('system.users.searchPlaceholder')}
            searchMaxLength={100}
            filters={[
              {
                columnId: 'status',
                title: t('system.common.status'),
                options: [
                  { label: t('system.common.active'), value: 'active' },
                  { label: t('system.common.disabled'), value: 'disabled' },
                ],
              },
            ]}
          />

          <div
            className={cn(
              'overflow-hidden rounded-md border transition-opacity',
              usersQuery.isFetching && !usersQuery.isLoading && 'opacity-60'
            )}
            aria-busy={usersQuery.isFetching}
          >
            <Table>
              <TableHeader>
                {table.getHeaderGroups().map((headerGroup) => (
                  <TableRow key={headerGroup.id}>
                    {headerGroup.headers.map((header) => (
                      <TableHead
                        key={header.id}
                        colSpan={header.colSpan}
                        className='first:ps-2.5'
                      >
                        {header.isPlaceholder
                          ? null
                          : flexRender(
                              header.column.columnDef.header,
                              header.getContext()
                            )}
                      </TableHead>
                    ))}
                  </TableRow>
                ))}
              </TableHeader>
              <TableBody>
                {usersQuery.isLoading ? (
                  <TableRow>
                    <TableCell
                      colSpan={columns.length}
                      className='h-24 text-center'
                    >
                      {t('system.common.loading')}
                    </TableCell>
                  </TableRow>
                ) : usersQuery.isError ? (
                  <TableRow>
                    <TableCell
                      colSpan={columns.length}
                      className='h-24 text-center'
                    >
                      <div className='flex flex-col items-center gap-2'>
                        <p className='text-sm text-destructive'>
                          {t('system.users.loadError')}
                        </p>
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => void usersQuery.refetch()}
                        >
                          {t('system.users.retry')}
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ) : table.getRowModel().rows.length ? (
                  table.getRowModel().rows.map((row) => (
                    <TableRow
                      key={row.id}
                      data-state={row.getIsSelected() ? 'selected' : undefined}
                    >
                      {row.getVisibleCells().map((cell) => (
                        <TableCell key={cell.id} className='first:ps-2.5'>
                          {flexRender(
                            cell.column.columnDef.cell,
                            cell.getContext()
                          )}
                        </TableCell>
                      ))}
                    </TableRow>
                  ))
                ) : (
                  <TableRow>
                    <TableCell
                      colSpan={columns.length}
                      className='h-24 text-center'
                    >
                      {t('system.users.empty')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>

          <DataTablePagination table={table} className='mt-auto' />
        </div>

        {canBulkAct ? (
          <DataTableBulkActions table={table} entityName='user'>
            {canUpdateUser ? (
              <>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={bulkPending}
                  onClick={() =>
                    bulkStatusMutation.mutate({
                      users: selectedUsers,
                      status: 'active',
                    })
                  }
                >
                  {t('system.users.bulk.activate')}
                </Button>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={bulkPending}
                  onClick={() =>
                    bulkStatusMutation.mutate({
                      users: selectedUsers,
                      status: 'disabled',
                    })
                  }
                >
                  {t('system.users.bulk.disable')}
                </Button>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={bulkPending}
                  onClick={() => setBulkRevokeOpen(true)}
                >
                  {t('system.users.bulk.revokeSessions')}
                </Button>
              </>
            ) : null}
            {canDeleteUser ? (
              <Button
                variant='destructive'
                size='sm'
                disabled={bulkPending}
                onClick={() => setBulkDeleteOpen(true)}
              >
                {t('system.users.bulk.delete')}
              </Button>
            ) : null}
          </DataTableBulkActions>
        ) : null}

        <CreateUserDialog
          open={createOpen}
          onOpenChange={setCreateOpen}
          isPending={createMutation.isPending}
          passwordMinLength={passwordMinLength}
          passwordPolicy={passwordPolicy}
          onSubmit={(body) => createMutation.mutate(body)}
        />

        <EditUserDialog
          key={editUser?.id ?? 'edit-none'}
          user={editUser}
          isSelf={!!currentUserId && editUser?.id === currentUserId}
          onClose={() => setEditUser(null)}
          isPending={updateMutation.isPending}
          onSubmit={(id, body) => updateMutation.mutate({ id, body })}
        />

        <AssignUserRolesDialog
          key={assignUser?.id ?? 'assign-none'}
          user={assignUser}
          roles={rolesQuery.data ?? []}
          initialRoleIds={userRolesQuery.data?.role_ids}
          isLoading={
            (canReadRoles ? rolesQuery.isPending : false) ||
            userRolesQuery.isPending
          }
          rolesError={rolesQuery.isError}
          rolesDenied={rolesDenied}
          userRolesError={userRolesQuery.isError}
          onClose={() => setAssignUser(null)}
          isPending={assignRolesMutation.isPending}
          onSave={(id, roleIds) => assignRolesMutation.mutate({ id, roleIds })}
        />

        <ResetPasswordDialog
          key={resetUser?.id ?? 'reset-none'}
          user={resetUser}
          onClose={() => setResetUser(null)}
          isPending={resetPasswordMutation.isPending}
          passwordMinLength={passwordMinLength}
          passwordPolicy={passwordPolicy}
          onSubmit={(id, body) => resetPasswordMutation.mutate({ id, body })}
        />

        <ConfirmDialog
          open={!!revokeSessionsUser}
          onOpenChange={(open) => !open && setRevokeSessionsUser(null)}
          title={t('system.users.revokeSessionsTitle')}
          desc={t('system.users.revokeSessionsConfirm', {
            email: revokeSessionsUser?.email ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.users.revokeSessionsBtn')}
          destructive
          isLoading={revokeSessionsMutation.isPending}
          handleConfirm={() => {
            if (revokeSessionsUser) {
              revokeSessionsMutation.mutate(revokeSessionsUser.id)
            }
          }}
        />

        <ConfirmDialog
          open={!!deleteUser}
          onOpenChange={(open) => !open && setDeleteUser(null)}
          title={t('system.common.delete')}
          desc={t('system.users.confirmDeleteDesc', {
            email: deleteUser?.email ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteMutation.isPending}
          handleConfirm={() => {
            if (deleteUser) {
              deleteMutation.mutate(deleteUser.id)
            }
          }}
        />

        <ConfirmDialog
          open={bulkDeleteOpen}
          onOpenChange={setBulkDeleteOpen}
          title={t('system.users.bulk.deleteConfirmTitle')}
          desc={t('system.users.bulk.deleteConfirmDesc', {
            count: selectedUserIds.length,
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.users.bulk.delete')}
          destructive
          isLoading={bulkDeleteMutation.isPending}
          handleConfirm={() => {
            if (selectedUserIds.length > 0) {
              bulkDeleteMutation.mutate(selectedUserIds)
            }
          }}
        />

        <ConfirmDialog
          open={bulkRevokeOpen}
          onOpenChange={setBulkRevokeOpen}
          title={t('system.users.bulk.revokeConfirmTitle')}
          desc={t('system.users.bulk.revokeConfirmDesc', {
            count: selectedUserIds.length,
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.users.bulk.revokeSessions')}
          destructive
          isLoading={bulkRevokeMutation.isPending}
          handleConfirm={() => {
            if (selectedUserIds.length > 0) {
              bulkRevokeMutation.mutate(selectedUserIds)
            }
          }}
        />
      </Main>
    </>
  )
}
