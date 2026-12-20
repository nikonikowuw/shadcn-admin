import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFiltersState,
  type SortingState,
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  getFacetedRowModel,
  getFacetedUniqueValues,
  getFilteredRowModel,
  getPaginationRowModel,
  getSortedRowModel,
  useReactTable,
} from '@tanstack/react-table'
import {
  Eye,
  KeyRound,
  MoreHorizontal,
  Pencil,
  Plus,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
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
import { Header } from '@/components/layout/header'
import { HeaderActions } from '@/components/layout/header-actions'
import { Main } from '@/components/layout/main'
import { PermissionGuard } from '@/components/permission-guard'
import { Search } from '@/components/search'
import { usePermission } from '@/components/use-permission'
import { ForbiddenError } from '@/features/errors/forbidden'
import { systemApi, type RoleItem } from '../api'
import {
  AssignRolePermissionsDialog,
  CreateRoleDialog,
  EditRoleDialog,
} from './components/role-dialogs'

export function SystemRolesPage() {
  const canReadRole = usePermission('role:read')
  if (!canReadRole) {
    return <ForbiddenError />
  }
  return <SystemRolesContent />
}

function SystemRolesContent() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [globalFilter, setGlobalFilter] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [sorting, setSorting] = useState<SortingState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [createOpen, setCreateOpen] = useState(false)
  const [editRole, setEditRole] = useState<RoleItem | null>(null)
  const [deleteRole, setDeleteRole] = useState<RoleItem | null>(null)
  const [assignRole, setAssignRole] = useState<RoleItem | null>(null)

  const canAssignPermissions = usePermission('role:assign')
  const canUpdateRole = usePermission('role:update')
  const canDeleteRole = usePermission('role:delete')
  const hasRowActions = canAssignPermissions || canUpdateRole || canDeleteRole

  const {
    data: roles = [],
    isLoading,
    isError,
    refetch,
  } = useQuery({
    queryKey: ['system-roles'],
    queryFn: () => systemApi.listRoles(),
  })

  // 仅在具备分配权限且打开权限弹窗时按需加载权限树与当前角色权限，避免无意义请求与跨角色竞态
  const permTreeQuery = useQuery({
    queryKey: ['system-permissions-tree'],
    queryFn: () => systemApi.listPermissionTree(),
    enabled: canAssignPermissions && !!assignRole,
  })

  const rolePermissionsQuery = useQuery({
    queryKey: ['system-role-permissions', assignRole?.id],
    queryFn: () => systemApi.getRolePermissions(assignRole!.id),
    enabled: canAssignPermissions && !!assignRole,
  })

  const createMutation = useMutation({
    mutationFn: systemApi.createRole,
    onSuccess: () => {
      toast.success(t('system.roles.created'))
      setCreateOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['system-roles'] })
    },
  })

  const updateMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: { name: string; description: string; status: string }
    }) => systemApi.updateRole(id, body),
    onSuccess: (_data, variables) => {
      toast.success(t('system.roles.updated'))
      // 仅当当前打开的弹窗仍对应本次提交的角色时才关闭，避免慢请求误关其他角色弹窗
      setEditRole((curr) => (curr?.id === variables.id ? null : curr))
      void queryClient.invalidateQueries({ queryKey: ['system-roles'] })
    },
  })

  const deleteMutation = useMutation({
    mutationFn: systemApi.deleteRole,
    onSuccess: (_data, id) => {
      toast.success(t('system.roles.deleted'))
      setDeleteRole((curr) => (curr?.id === id ? null : curr))
      void queryClient.invalidateQueries({ queryKey: ['system-roles'] })
    },
  })

  const assignMutation = useMutation({
    mutationFn: ({ id, permIds }: { id: string; permIds: string[] }) =>
      systemApi.setRolePermissions(id, permIds),
    onSuccess: (_data, variables) => {
      toast.success(t('system.roles.permissionsUpdated'))
      void queryClient.invalidateQueries({
        queryKey: ['system-role-permissions', variables.id],
      })
      setAssignRole((curr) => (curr?.id === variables.id ? null : curr))
    },
  })

  const columns: ColumnDef<RoleItem>[] = [
    {
      accessorKey: 'code',
      enableSorting: true,
      meta: { label: t('system.roles.code') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('system.roles.code')} />
      ),
      cell: ({ row }) => (
        <code className='rounded-md bg-muted px-2 py-0.5 font-sans text-sm font-medium text-foreground'>
          {row.original.code}
        </code>
      ),
    },
    {
      accessorKey: 'name',
      enableSorting: true,
      meta: { label: t('system.roles.name') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('system.roles.name')} />
      ),
      cell: ({ row }) => (
        <span className='font-medium'>
          {row.original.name}{' '}
          {row.original.is_system && (
            <Badge variant='outline' className='ms-1'>
              {t('system.roles.systemBadge')}
            </Badge>
          )}
        </span>
      ),
    },
    {
      accessorKey: 'description',
      enableGlobalFilter: false,
      meta: { label: t('system.roles.roleDescription') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.roles.roleDescription')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-muted-foreground'>
          {row.original.description}
        </span>
      ),
    },
    {
      accessorKey: 'status',
      enableGlobalFilter: false,
      meta: { label: t('system.common.status') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.common.status')}
        />
      ),
      filterFn: (row, id, value: unknown) => {
        if (!Array.isArray(value) || value.length === 0) return true
        return value.includes(row.getValue<string>(id))
      },
      cell: ({ row }) => (
        <Badge
          variant={row.original.status === 'active' ? 'default' : 'secondary'}
        >
          {t(`system.common.${row.original.status}`)}
        </Badge>
      ),
    },
    ...(hasRowActions
      ? [
          {
            id: 'actions',
            cell: ({ row }) => {
              const r = row.original
              const canDeleteRow = canDeleteRole && !r.is_system
              if (!canAssignPermissions && !canUpdateRole && !canDeleteRow) {
                return null
              }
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
                    <DropdownMenuContent align='end' className='w-[180px]'>
                      <PermissionGuard code='role:assign'>
                        <DropdownMenuItem onClick={() => setAssignRole(r)}>
                          {r.is_system ? (
                            <>
                              <Eye className='mr-2 h-4 w-4' />
                              {t('system.roles.viewPermissions')}
                            </>
                          ) : (
                            <>
                              <KeyRound className='mr-2 h-4 w-4' />
                              {t('system.roles.assignPermissions')}
                            </>
                          )}
                        </DropdownMenuItem>
                      </PermissionGuard>
                      <PermissionGuard code='role:update'>
                        <DropdownMenuItem onClick={() => setEditRole(r)}>
                          <Pencil className='mr-2 h-4 w-4' />
                          {t('system.common.edit')}
                        </DropdownMenuItem>
                      </PermissionGuard>
                      {canDeleteRow && (
                        <>
                          {(canAssignPermissions || canUpdateRole) && (
                            <DropdownMenuSeparator />
                          )}
                          <DropdownMenuItem
                            className='text-destructive focus:text-destructive'
                            onClick={() => setDeleteRole(r)}
                          >
                            <Trash2 className='mr-2 h-4 w-4' />
                            {t('system.common.delete')}
                          </DropdownMenuItem>
                        </>
                      )}
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              )
            },
          } satisfies ColumnDef<RoleItem>,
        ]
      : []),
  ]

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table's table instance is intentionally excluded from compiler memoization.
  const table = useReactTable({
    data: roles,
    columns,
    defaultColumn: { enableSorting: false },
    state: { globalFilter, columnFilters, sorting, columnVisibility },
    onGlobalFilterChange: setGlobalFilter,
    onColumnFiltersChange: setColumnFilters,
    onSortingChange: setSorting,
    onColumnVisibilityChange: setColumnVisibility,
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    getFacetedRowModel: getFacetedRowModel(),
    getFacetedUniqueValues: getFacetedUniqueValues(),
  })

  return (
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.roles.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.roles.description')}
            </p>
          </div>
          <PermissionGuard code='role:create'>
            <Button onClick={() => setCreateOpen(true)} className='space-x-1'>
              <span>{t('system.roles.newRole')}</span>
              <Plus size={18} />
            </Button>
          </PermissionGuard>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          <DataTableToolbar
            table={table}
            searchPlaceholder={t('system.roles.searchPlaceholder')}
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
                {isLoading ? (
                  <TableRow>
                    <TableCell
                      colSpan={columns.length}
                      className='h-24 text-center'
                    >
                      {t('system.common.loading')}
                    </TableCell>
                  </TableRow>
                ) : isError ? (
                  <TableRow>
                    <TableCell
                      colSpan={columns.length}
                      className='h-24 text-center'
                    >
                      <div className='flex flex-col items-center gap-2'>
                        <p className='text-sm text-destructive'>
                          {t('system.roles.loadError')}
                        </p>
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => void refetch()}
                        >
                          {t('system.roles.retry')}
                        </Button>
                      </div>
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
                      {t('system.roles.empty')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>

          <DataTablePagination table={table} className='mt-auto' />
        </div>

        <CreateRoleDialog
          open={createOpen}
          onOpenChange={setCreateOpen}
          isPending={createMutation.isPending}
          onSubmit={(body) => createMutation.mutate(body)}
        />

        <EditRoleDialog
          key={editRole?.id ?? 'edit-none'}
          role={editRole}
          onClose={() => setEditRole(null)}
          isPending={updateMutation.isPending}
          onSubmit={(id, body) => updateMutation.mutate({ id, body })}
        />

        <AssignRolePermissionsDialog
          key={assignRole?.id ?? 'assign-none'}
          role={assignRole}
          permTree={permTreeQuery.data ?? []}
          initialPermIds={rolePermissionsQuery.data}
          isLoading={permTreeQuery.isPending || rolePermissionsQuery.isPending}
          isError={permTreeQuery.isError || rolePermissionsQuery.isError}
          onRetry={() => {
            if (permTreeQuery.isError) void permTreeQuery.refetch()
            if (rolePermissionsQuery.isError)
              void rolePermissionsQuery.refetch()
          }}
          onClose={() => setAssignRole(null)}
          isPending={assignMutation.isPending}
          onSave={(id, permIds) => assignMutation.mutate({ id, permIds })}
        />

        <ConfirmDialog
          open={!!deleteRole}
          onOpenChange={(open) => !open && setDeleteRole(null)}
          title={t('system.common.delete')}
          desc={t('system.roles.confirmDelete', {
            name: deleteRole?.name ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteMutation.isPending}
          handleConfirm={() => {
            if (deleteRole) {
              deleteMutation.mutate(deleteRole.id)
            }
          }}
        />
      </Main>
    </>
  )
}
