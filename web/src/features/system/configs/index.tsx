import { useEffect, useState } from 'react'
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
import { MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { PUBLIC_CONFIGS_QUERY_KEY } from '@/hooks/use-public-configs'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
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
import {
  MANAGED_SITE_LOGO_KEYS,
  type SysConfigItem,
  isSensitiveConfigKey,
  sysconfigApi,
} from '../sysconfig-api'
import { AuthOAuthSettings } from './components/auth-oauth-settings'
import { BrandingSettings } from './components/branding-settings'
import { ConfigDialog } from './components/config-dialog'
import { PolicySettings } from './components/policy-settings'
import {
  type ConfigsTab,
  SYSTEM_BADGE_CLASS,
  configTypeBadgeClass,
  visibilityBadgeClass,
} from './config-meta'

const EMPTY_GROUPS: string[] = []
const EMPTY_CONFIGS: SysConfigItem[] = []

interface SystemConfigsPageProps {
  initialTab?: ConfigsTab
  onTabChange?: (tab: ConfigsTab) => void
}

export function SystemConfigsPage({
  initialTab,
  onTabChange,
}: SystemConfigsPageProps = {}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canRead = usePermission('config:read')
  const canUpdate = usePermission('config:update')
  const canDelete = usePermission('config:delete')

  const [localTab, setLocalTab] = useState<ConfigsTab>(
    initialTab ?? 'parameters'
  )
  const activeTab = initialTab ?? localTab

  const [visitedTabs, setVisitedTabs] = useState<Set<ConfigsTab>>(
    () => new Set([initialTab ?? 'parameters'])
  )

  const handleTabChange = (val: string) => {
    const next = val as ConfigsTab
    setLocalTab(next)
    setVisitedTabs((prev) => {
      if (prev.has(next)) return prev
      const copy = new Set(prev)
      copy.add(next)
      return copy
    })
    onTabChange?.(next)
  }

  const isTabMounted = (tab: ConfigsTab) =>
    activeTab === tab || visitedTabs.has(tab)

  const [globalFilter, setGlobalFilter] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [sorting, setSorting] = useState<SortingState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [createOpen, setCreateOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<SysConfigItem | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<SysConfigItem | null>(null)

  const groupsQuery = useQuery({
    queryKey: ['system-configs', 'groups'],
    queryFn: () => sysconfigApi.listConfigGroups(),
    enabled: canRead,
  })

  const configsQuery = useQuery({
    queryKey: ['system-configs', 'list'],
    queryFn: () => sysconfigApi.listConfigs(),
    enabled: canRead,
  })

  const groups = groupsQuery.data ?? EMPTY_GROUPS
  const items = configsQuery.data ?? EMPTY_CONFIGS
  const showActions = canUpdate || canDelete

  const retryConfigs = () => {
    void configsQuery.refetch()
    void groupsQuery.refetch()
  }

  // 分组筛选可能引用已被删除的分组（例如外部刷新后 groups 变化），此时清理失效选项避免出现空结果
  useEffect(() => {
    if (!groupsQuery.isSuccess) return
    setColumnFilters((prev) => {
      const entry = prev.find((f) => f.id === 'group_name')
      if (!entry || !Array.isArray(entry.value)) return prev
      const valid = entry.value.filter(
        (v): v is string => typeof v === 'string' && groups.includes(v)
      )
      if (valid.length === entry.value.length) return prev
      if (valid.length === 0) return prev.filter((f) => f.id !== 'group_name')
      return prev.map((f) =>
        f.id === 'group_name' ? { ...f, value: valid } : f
      )
    })
  }, [groups, groupsQuery.isSuccess])

  const invalidateConfigs = () => {
    void queryClient.invalidateQueries({ queryKey: ['system-configs'] })
    void queryClient.invalidateQueries({ queryKey: PUBLIC_CONFIGS_QUERY_KEY })
  }

  const createMutation = useMutation({
    mutationFn: sysconfigApi.createConfig,
    onSuccess: () => {
      toast.success(t('system.configs.created'))
      setCreateOpen(false)
      invalidateConfigs()
    },
  })

  const updateMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: Parameters<typeof sysconfigApi.updateConfig>[1]
    }) => sysconfigApi.updateConfig(id, body),
    onSuccess: () => {
      toast.success(t('system.configs.updated'))
      setEditTarget(null)
      invalidateConfigs()
    },
  })

  const deleteMutation = useMutation({
    mutationFn: sysconfigApi.deleteConfig,
    onSuccess: () => {
      toast.success(t('system.configs.deleted'))
      setDeleteTarget(null)
      invalidateConfigs()
    },
  })

  const columns: ColumnDef<SysConfigItem>[] = [
    {
      accessorKey: 'key',
      enableSorting: true,
      meta: { label: t('system.configs.key') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.configs.key')}
        />
      ),
      cell: ({ row }) => (
        <div className='flex items-center gap-1.5'>
          <code className='font-mono text-xs font-medium'>
            {row.original.key}
          </code>
          {row.original.is_system && (
            <Badge
              variant='outline'
              className={`text-[10px] ${SYSTEM_BADGE_CLASS}`}
            >
              {t('system.configs.systemBadge')}
            </Badge>
          )}
        </div>
      ),
    },
    {
      accessorKey: 'value',
      meta: { label: t('system.configs.value') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.configs.value')}
        />
      ),
      cell: ({ row }) => {
        const isSensitive = isSensitiveConfigKey(row.original.key)
        if (isSensitive) {
          return (
            <span
              className='font-mono text-xs text-muted-foreground'
              aria-label={t('system.configs.sensitiveValueMasked')}
            >
              {row.original.value ? '••••••••' : '-'}
            </span>
          )
        }
        const val = row.original.value
        if (val.length > 36) {
          return (
            <Tooltip>
              <TooltipTrigger asChild>
                <code className='block max-w-[220px] cursor-help truncate font-mono text-xs'>
                  {val}
                </code>
              </TooltipTrigger>
              <TooltipContent className='max-w-sm font-mono text-xs break-all'>
                {val}
              </TooltipContent>
            </Tooltip>
          )
        }
        return (
          <code className='block max-w-[220px] truncate font-mono text-xs'>
            {val}
          </code>
        )
      },
    },
    {
      accessorKey: 'value_type',
      meta: { label: t('system.configs.type') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.configs.type')}
        />
      ),
      cell: ({ row }) => (
        <Badge
          variant='outline'
          className={configTypeBadgeClass(row.original.value_type)}
        >
          {t(`system.configs.types.${row.original.value_type}`)}
        </Badge>
      ),
    },
    {
      accessorKey: 'group_name',
      enableSorting: true,
      meta: { label: t('system.configs.group') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.configs.group')}
        />
      ),
      filterFn: (row, id, value: unknown) => {
        if (!Array.isArray(value) || value.length === 0) return true
        return value.includes(row.getValue<string>(id))
      },
      cell: ({ row }) => (
        <Badge variant='outline' className='font-normal text-muted-foreground'>
          {row.original.group_name}
        </Badge>
      ),
    },
    {
      accessorKey: 'is_public',
      meta: { label: t('system.configs.visibility') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.configs.visibility')}
        />
      ),
      cell: ({ row }) => (
        <Badge
          variant='outline'
          className={visibilityBadgeClass(row.original.is_public)}
        >
          {row.original.is_public
            ? t('system.configs.public')
            : t('system.configs.internal')}
        </Badge>
      ),
    },
    {
      accessorKey: 'description',
      meta: { label: t('system.configs.configDescription') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.configs.configDescription')}
        />
      ),
      cell: ({ row }) => (
        <span className='block max-w-[240px] truncate text-xs text-muted-foreground'>
          {row.original.description || '-'}
        </span>
      ),
    },
    ...(showActions
      ? [
          {
            id: 'actions',
            cell: ({ row }) => {
              const item = row.original
              const isManagedLogo = MANAGED_SITE_LOGO_KEYS.has(
                item.key.toLowerCase()
              )
              const canEditRow = canUpdate && !isManagedLogo
              const canDeleteRow = canDelete && !item.is_system
              if (!canEditRow && !canDeleteRow) return null
              return (
                <div className='flex justify-end'>
                  <DropdownMenu modal={false}>
                    <DropdownMenuTrigger asChild>
                      <Button variant='ghost' className='h-8 w-8 p-0'>
                        <MoreHorizontal
                          className='h-4 w-4'
                          aria-hidden='true'
                        />
                        <span className='sr-only'>
                          {t('system.common.actions')}
                        </span>
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align='end' className='w-[160px]'>
                      {canEditRow ? (
                        <DropdownMenuItem onClick={() => setEditTarget(item)}>
                          <Pencil className='me-2 h-4 w-4' aria-hidden='true' />
                          {t('system.common.edit')}
                        </DropdownMenuItem>
                      ) : null}
                      {canDeleteRow ? (
                        <>
                          {canEditRow && <DropdownMenuSeparator />}
                          <DropdownMenuItem
                            className='text-destructive focus:text-destructive'
                            onClick={() => setDeleteTarget(item)}
                          >
                            <Trash2
                              className='me-2 h-4 w-4'
                              aria-hidden='true'
                            />
                            {t('system.common.delete')}
                          </DropdownMenuItem>
                        </>
                      ) : null}
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              )
            },
          } satisfies ColumnDef<SysConfigItem>,
        ]
      : []),
  ]

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table's table instance is intentionally excluded from compiler memoization.
  const table = useReactTable({
    data: items,
    columns,
    defaultColumn: { enableSorting: false },
    state: { globalFilter, columnFilters, sorting, columnVisibility },
    onGlobalFilterChange: setGlobalFilter,
    onColumnFiltersChange: setColumnFilters,
    onSortingChange: setSorting,
    onColumnVisibilityChange: setColumnVisibility,
    globalFilterFn: (row, _columnId, filterValue) => {
      const q = String(filterValue ?? '')
        .trim()
        .toLowerCase()
      if (!q) return true
      return (
        row.original.key.toLowerCase().includes(q) ||
        row.original.description.toLowerCase().includes(q)
      )
    },
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    getFacetedRowModel: getFacetedRowModel(),
    getFacetedUniqueValues: getFacetedUniqueValues(),
  })

  if (!canRead) {
    return <ForbiddenError />
  }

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
              {t('system.configs.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.configs.description')}
            </p>
          </div>
          {activeTab === 'parameters' && (
            <PermissionGuard code='config:create'>
              <Button onClick={() => setCreateOpen(true)} className='gap-1'>
                <span>{t('system.configs.newConfig')}</span>
                <Plus size={18} aria-hidden='true' />
              </Button>
            </PermissionGuard>
          )}
        </div>

        <Tabs
          value={activeTab}
          onValueChange={handleTabChange}
          className='flex flex-1 flex-col gap-4'
        >
          <TabsList className='max-w-full justify-start overflow-x-auto'>
            <TabsTrigger value='parameters'>
              {t('system.configs.tabs.parameters')}
            </TabsTrigger>
            <TabsTrigger value='branding'>
              {t('system.configs.tabs.branding')}
            </TabsTrigger>
            <TabsTrigger value='policies'>
              {t('system.configs.tabs.policies')}
            </TabsTrigger>
            <TabsTrigger value='auth'>
              {t('system.configs.tabs.auth')}
            </TabsTrigger>
          </TabsList>

          {/* 首次访问后保留挂载以维持筛选与未保存草稿状态；未访问标签页延迟挂载避免无谓请求与隐藏弹窗节点 */}
          <TabsContent
            value='parameters'
            forceMount
            hidden={activeTab !== 'parameters'}
            className='flex flex-1 flex-col gap-4 data-[state=inactive]:hidden'
          >
            {isTabMounted('parameters') && (
              <>
                <DataTableToolbar
                  table={table}
                  searchPlaceholder={t('system.configs.searchPlaceholder')}
                  filters={[
                    {
                      columnId: 'group_name',
                      title: t('system.configs.group'),
                      options: groups.map((group) => ({
                        label: group,
                        value: group,
                      })),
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
                      {configsQuery.isLoading ? (
                        <TableRow>
                          <TableCell
                            colSpan={columns.length}
                            className='h-24 text-center'
                          >
                            {t('system.common.loading')}
                          </TableCell>
                        </TableRow>
                      ) : configsQuery.isError ? (
                        <TableRow>
                          <TableCell
                            colSpan={columns.length}
                            className='h-24 text-center'
                          >
                            <div className='flex flex-col items-center gap-2'>
                              <p className='text-sm text-destructive'>
                                {t('system.configs.loadError')}
                              </p>
                              <Button
                                size='sm'
                                variant='outline'
                                onClick={retryConfigs}
                              >
                                {t('system.configs.retry')}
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
                            {t('system.configs.empty')}
                          </TableCell>
                        </TableRow>
                      )}
                    </TableBody>
                  </Table>
                </div>

                <DataTablePagination table={table} className='mt-auto' />
              </>
            )}
          </TabsContent>

          <TabsContent
            value='branding'
            forceMount
            hidden={activeTab !== 'branding'}
            className='data-[state=inactive]:hidden'
          >
            {isTabMounted('branding') && (
              <BrandingSettings
                configs={items}
                configsLoading={configsQuery.isLoading}
                configsError={configsQuery.isError}
                onRetryConfigs={retryConfigs}
              />
            )}
          </TabsContent>

          <TabsContent
            value='policies'
            forceMount
            hidden={activeTab !== 'policies'}
            className='data-[state=inactive]:hidden'
          >
            {isTabMounted('policies') && (
              <PolicySettings
                configs={items}
                configsLoading={configsQuery.isLoading}
                configsError={configsQuery.isError}
                onRetryConfigs={retryConfigs}
              />
            )}
          </TabsContent>

          <TabsContent
            value='auth'
            forceMount
            hidden={activeTab !== 'auth'}
            className='data-[state=inactive]:hidden'
          >
            {isTabMounted('auth') && (
              <AuthOAuthSettings
                configs={items}
                configsLoading={configsQuery.isLoading}
                configsError={configsQuery.isError}
                onRetryConfigs={retryConfigs}
                queryEnabled={activeTab === 'auth'}
              />
            )}
          </TabsContent>
        </Tabs>

        {createOpen && (
          <ConfigDialog
            open
            mode='create'
            isPending={createMutation.isPending}
            onClose={() => setCreateOpen(false)}
            onCreate={(body) => createMutation.mutate(body)}
            onUpdate={() => undefined}
          />
        )}

        {editTarget && (
          <ConfigDialog
            key={editTarget.id}
            open
            mode='edit'
            initial={editTarget}
            isPending={updateMutation.isPending}
            onClose={() => setEditTarget(null)}
            onCreate={() => undefined}
            onUpdate={(id, body) => updateMutation.mutate({ id, body })}
          />
        )}

        <ConfirmDialog
          open={!!deleteTarget}
          onOpenChange={(open) => !open && setDeleteTarget(null)}
          title={t('system.common.delete')}
          desc={t('system.configs.confirmDelete', {
            key: deleteTarget?.key ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteMutation.isPending}
          handleConfirm={() => {
            if (deleteTarget) {
              deleteMutation.mutate(deleteTarget.id)
            }
          }}
        />
      </Main>
    </>
  )
}
