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
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import {
  KeyRound,
  LogOut,
  MoreHorizontal,
  Pencil,
  Plus,
  Shield,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatDateTime } from '@/lib/datetime'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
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
  DataTableColumnHeader,
  DataTablePagination,
  DataTableToolbar,
} from '@/components/data-table'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { PermissionGuard, usePermission } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { systemApi, type UserItem } from '../api'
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
  // 同时勾选 active 与 disabled 等价于不限状态
  return values.length === 1 ? values[0] : undefined
}

export function SystemUsersPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [globalFilter, setGlobalFilter] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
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

  const canAssignRoles = usePermission('user:assign')
  const canUpdateUser = usePermission('user:update')
  const canDeleteUser = usePermission('user:delete')
  const hasRowActions = canAssignRoles || canUpdateUser || canDeleteUser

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

  const usersQuery = useQuery({
    queryKey: [
      'system-users',
      debouncedSearch,
      statusFilter,
      pagination.pageIndex,
      pagination.pageSize,
    ],
    queryFn: () =>
      systemApi.listUsers({
        search: debouncedSearch || undefined,
        status: statusFilter,
        page: pagination.pageIndex + 1,
        page_size: pagination.pageSize,
      }),
    placeholderData: keepPreviousData,
  })

  // 仅在具备分配权限且打开分配弹窗时按需加载，避免无 role:read 权限的查看者页面加载即触发 403
  const rolesQuery = useQuery({
    queryKey: ['system-roles'],
    queryFn: () => systemApi.listRoles(),
    enabled: canAssignRoles && !!assignUser,
  })

  const userRolesQuery = useQuery({
    queryKey: ['system-user-roles', assignUser?.id],
    queryFn: () => systemApi.getUserRoles(assignUser!.id),
    enabled: canAssignRoles && !!assignUser,
  })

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

  const columns: ColumnDef<UserItem>[] = [
    {
      accessorKey: 'email',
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
          variant={row.original.status === 'active' ? 'default' : 'secondary'}
        >
          {t(`system.common.${row.original.status}`)}
        </Badge>
      ),
    },
    {
      accessorKey: 'created_at',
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
    ...(hasRowActions
      ? [
          {
            id: 'actions',
            cell: ({ row }) => {
              const u = row.original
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
                    <DropdownMenuContent align='end' className='w-[160px]'>
                      <PermissionGuard code='user:assign'>
                        <DropdownMenuItem onClick={() => setAssignUser(u)}>
                          <Shield className='mr-2 h-4 w-4' />
                          {t('system.users.assignRoles')}
                        </DropdownMenuItem>
                      </PermissionGuard>
                      <PermissionGuard code='user:update'>
                        <DropdownMenuItem onClick={() => setEditUser(u)}>
                          <Pencil className='mr-2 h-4 w-4' />
                          {t('system.common.edit')}
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => setResetUser(u)}>
                          <KeyRound className='mr-2 h-4 w-4' />
                          {t('system.users.resetPassword')}
                        </DropdownMenuItem>
                        <DropdownMenuItem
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

  const table = useReactTable({
    data: usersQuery.data?.items ?? [],
    columns,
    defaultColumn: { enableSorting: false },
    rowCount: usersQuery.data?.pagination.total ?? 0,
    state: { pagination, globalFilter, columnFilters, columnVisibility },
    manualPagination: true,
    manualFiltering: true,
    onPaginationChange: setPagination,
    onColumnVisibilityChange: setColumnVisibility,
    onColumnFiltersChange: (updater) => {
      setColumnFilters(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    onGlobalFilterChange: (updater) => {
      setGlobalFilter(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    getCoreRowModel: getCoreRowModel(),
  })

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
              {t('system.users.title')}
            </h2>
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

          <div className='overflow-hidden rounded-md border'>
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
                ) : table.getRowModel().rows.length ? (
                  table.getRowModel().rows.map((row) => (
                    <TableRow key={row.id}>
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

        <CreateUserDialog
          open={createOpen}
          onOpenChange={setCreateOpen}
          isPending={createMutation.isPending}
          onSubmit={(body) => createMutation.mutate(body)}
        />

        <EditUserDialog
          key={editUser?.id ?? 'edit-none'}
          user={editUser}
          onClose={() => setEditUser(null)}
          isPending={updateMutation.isPending}
          onSubmit={(id, body) => updateMutation.mutate({ id, body })}
        />

        <AssignUserRolesDialog
          key={assignUser?.id ?? 'assign-none'}
          user={assignUser}
          roles={rolesQuery.data ?? []}
          initialRoleIds={userRolesQuery.data?.role_ids}
          isLoading={rolesQuery.isPending || userRolesQuery.isPending}
          isError={rolesQuery.isError || userRolesQuery.isError}
          onClose={() => setAssignUser(null)}
          isPending={assignRolesMutation.isPending}
          onSave={(id, roleIds) => assignRolesMutation.mutate({ id, roleIds })}
        />

        <ResetPasswordDialog
          key={resetUser?.id ?? 'reset-none'}
          user={resetUser}
          onClose={() => setResetUser(null)}
          isPending={resetPasswordMutation.isPending}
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
          desc={t('system.users.confirmDelete', {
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
      </Main>
    </>
  )
}
