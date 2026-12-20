import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ChevronsDownUp,
  ChevronsUpDown,
  Plus,
  Search as SearchIcon,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Header } from '@/components/layout/header'
import { HeaderActions } from '@/components/layout/header-actions'
import { Main } from '@/components/layout/main'
import { PermissionGuard } from '@/components/permission-guard'
import { Search } from '@/components/search'
import { usePermission } from '@/components/use-permission'
import { systemApi, type PermissionNode } from '../api'
import { PermissionFormDialog } from './components/permission-dialog'
import { PermissionTreeRows } from './components/permission-tree-table'

type TypeFilter = 'all' | 'menu' | 'button' | 'api'
type StatusFilter = 'all' | 'active' | 'disabled'
type FormDialogState =
  | { mode: 'create'; parentId: string | null }
  | { mode: 'edit'; node: PermissionNode }
  | null

const SKELETON_ROWS = 5

function collectExpandableIds(nodes: PermissionNode[]): string[] {
  const ids: string[] = []
  const visit = (list: PermissionNode[]) => {
    for (const node of list) {
      if (node.children.length > 0) {
        ids.push(node.id)
        visit(node.children)
      }
    }
  }
  visit(nodes)
  return ids
}

function filterPermissionTree(
  nodes: PermissionNode[],
  criteria: { query: string; type: TypeFilter; status: StatusFilter }
): PermissionNode[] {
  const normalizedQuery = criteria.query.trim().toLocaleLowerCase()
  const { type, status } = criteria
  if (!normalizedQuery && type === 'all' && status === 'all') {
    return nodes
  }

  return nodes.flatMap((node) => {
    const matchesQuery =
      !normalizedQuery ||
      `${node.name} ${node.code} ${node.path}`
        .toLocaleLowerCase()
        .includes(normalizedQuery)
    const matchesType = type === 'all' || node.type === type
    const matchesStatus = status === 'all' || node.status === status
    const selfMatches = matchesQuery && matchesType && matchesStatus

    const children =
      selfMatches && type === 'all' && status === 'all'
        ? node.children
        : filterPermissionTree(node.children, criteria)

    return selfMatches || children.length > 0 ? [{ ...node, children }] : []
  })
}

export function SystemPermissionsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const [filterExpanded, setFilterExpanded] = useState<Record<string, boolean>>(
    {}
  )
  const [searchQuery, setSearchQuery] = useState('')
  const [typeFilter, setTypeFilter] = useState<TypeFilter>('all')
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all')
  const [formDialog, setFormDialog] = useState<FormDialogState>(null)
  const [deleting, setDeleting] = useState<PermissionNode | null>(null)

  const canCreate = usePermission('permission:create')
  const canUpdate = usePermission('permission:update')
  const canDelete = usePermission('permission:delete')
  const hasRowActions = canCreate || canUpdate || canDelete

  const {
    data: tree = [],
    isLoading,
    isError,
    refetch,
  } = useQuery({
    queryKey: ['system-permissions-tree'],
    queryFn: () => systemApi.listPermissionTree(),
  })

  const hasActiveFilters =
    searchQuery.trim().length > 0 ||
    typeFilter !== 'all' ||
    statusFilter !== 'all'

  const visibleTree = useMemo(
    () =>
      filterPermissionTree(tree, {
        query: searchQuery,
        type: typeFilter,
        status: statusFilter,
      }),
    [tree, searchQuery, typeFilter, statusFilter]
  )

  const expandableIds = useMemo(
    () => collectExpandableIds(visibleTree),
    [visibleTree]
  )
  const activeExpanded = hasActiveFilters ? filterExpanded : expanded
  const allExpanded =
    expandableIds.length > 0 &&
    expandableIds.every((id) => activeExpanded[id] ?? true)

  const createMutation = useMutation({
    mutationFn: systemApi.createPermission,
    onSuccess: (_data, variables) => {
      toast.success(t('system.permissions.created'))
      if (variables.parent_id) {
        const targetParentId = variables.parent_id
        setExpanded((prev) => ({ ...prev, [targetParentId]: true }))
        setFilterExpanded((prev) => ({ ...prev, [targetParentId]: true }))
      }
      setFormDialog((curr) => (curr?.mode === 'create' ? null : curr))
      void queryClient.invalidateQueries({
        queryKey: ['system-permissions-tree'],
      })
    },
  })

  const updateMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: Parameters<typeof systemApi.updatePermission>[1]
    }) => systemApi.updatePermission(id, body),
    onSuccess: (_data, variables) => {
      toast.success(t('system.permissions.updated'))
      // 仅当当前打开的弹窗仍对应本次提交的节点时才关闭，避免慢请求误关其他节点弹窗
      setFormDialog((curr) =>
        curr?.mode === 'edit' && curr.node.id === variables.id ? null : curr
      )
      void queryClient.invalidateQueries({
        queryKey: ['system-permissions-tree'],
      })
    },
  })

  const deleteMutation = useMutation({
    mutationFn: systemApi.deletePermission,
    onSuccess: (_data, id) => {
      toast.success(t('system.permissions.deleted'))
      setDeleting((curr) => (curr?.id === id ? null : curr))
      void queryClient.invalidateQueries({
        queryKey: ['system-permissions-tree'],
      })
      // 删除权限会级联清理 role_permissions，同步失效角色权限缓存避免保存时携带已删 ID
      void queryClient.invalidateQueries({
        queryKey: ['system-role-permissions'],
      })
    },
  })

  const openCreate = (parent: PermissionNode | null) => {
    setFormDialog({ mode: 'create', parentId: parent ? parent.id : null })
  }

  const openEdit = (node: PermissionNode) => {
    setFormDialog({ mode: 'edit', node })
  }

  const handleToggleExpand = (id: string) => {
    const updater = (prev: Record<string, boolean>) => ({
      ...prev,
      [id]: !(prev[id] ?? true),
    })
    if (hasActiveFilters) {
      setFilterExpanded(updater)
    } else {
      setExpanded(updater)
    }
  }

  const handleToggleAll = () => {
    const nextValue = !allExpanded
    const nextState: Record<string, boolean> = {}
    for (const id of expandableIds) {
      nextState[id] = nextValue
    }
    if (hasActiveFilters) {
      setFilterExpanded(nextState)
    } else {
      setExpanded((prev) => ({ ...prev, ...nextState }))
    }
  }

  const resetFilters = () => {
    setSearchQuery('')
    setTypeFilter('all')
    setStatusFilter('all')
    setFilterExpanded({})
  }

  const editing = formDialog?.mode === 'edit' ? formDialog.node : null
  const parentId =
    formDialog?.mode === 'edit'
      ? formDialog.node.parent_id
      : (formDialog?.parentId ?? null)
  const colCount = hasRowActions ? 7 : 6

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
              {t('system.permissions.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.permissions.description')}
            </p>
          </div>
          <PermissionGuard code='permission:create'>
            <Button onClick={() => openCreate(null)}>
              <span>{t('system.permissions.newRoot')}</span>
              <Plus aria-hidden='true' size={18} />
            </Button>
          </PermissionGuard>
        </div>

        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='flex flex-1 flex-wrap items-center gap-2'>
            <div className='relative w-full sm:max-w-xs'>
              <SearchIcon
                aria-hidden='true'
                className='pointer-events-none absolute inset-s-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground'
              />
              <Input
                aria-label={t('system.permissions.searchPlaceholder')}
                placeholder={t('system.permissions.searchPlaceholder')}
                value={searchQuery}
                onChange={(event) => {
                  setSearchQuery(event.target.value)
                  setFilterExpanded({})
                }}
                className='h-8 ps-9'
              />
            </div>

            <Select
              value={typeFilter}
              onValueChange={(value) => {
                setTypeFilter(value as TypeFilter)
                setFilterExpanded({})
              }}
            >
              <SelectTrigger
                aria-label={t('system.permissions.type')}
                className='h-8 w-[140px]'
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>
                  {t('system.permissions.allTypes')}
                </SelectItem>
                <SelectItem value='menu'>
                  {t('system.permissions.types.menu')}
                </SelectItem>
                <SelectItem value='button'>
                  {t('system.permissions.types.button')}
                </SelectItem>
                <SelectItem value='api'>
                  {t('system.permissions.types.api')}
                </SelectItem>
              </SelectContent>
            </Select>

            <Select
              value={statusFilter}
              onValueChange={(value) => {
                setStatusFilter(value as StatusFilter)
                setFilterExpanded({})
              }}
            >
              <SelectTrigger
                aria-label={t('system.common.status')}
                className='h-8 w-[140px]'
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>
                  {t('system.permissions.allStatuses')}
                </SelectItem>
                <SelectItem value='active'>
                  {t('system.common.active')}
                </SelectItem>
                <SelectItem value='disabled'>
                  {t('system.common.disabled')}
                </SelectItem>
              </SelectContent>
            </Select>

            {hasActiveFilters && (
              <Button
                type='button'
                variant='ghost'
                size='sm'
                className='h-8 px-2.5'
                onClick={resetFilters}
              >
                {t('system.permissions.resetFilters')}
                <X aria-hidden='true' className='h-4 w-4' />
              </Button>
            )}
          </div>

          {expandableIds.length > 0 && (
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-8'
              onClick={handleToggleAll}
            >
              {allExpanded ? (
                <>
                  <ChevronsDownUp aria-hidden='true' className='h-4 w-4' />
                  {t('system.permissions.collapseAll')}
                </>
              ) : (
                <>
                  <ChevronsUpDown aria-hidden='true' className='h-4 w-4' />
                  {t('system.permissions.expandAll')}
                </>
              )}
            </Button>
          )}
        </div>

        <div className='overflow-hidden rounded-md border'>
          <Table aria-busy={isLoading}>
            <TableHeader>
              <TableRow>
                <TableHead>{t('system.permissions.name')}</TableHead>
                <TableHead>{t('system.permissions.code')}</TableHead>
                <TableHead>{t('system.permissions.type')}</TableHead>
                <TableHead>{t('system.permissions.path')}</TableHead>
                <TableHead>{t('system.permissions.sort')}</TableHead>
                <TableHead>{t('system.common.status')}</TableHead>
                {hasRowActions && (
                  <TableHead className='text-end'>
                    {t('system.common.actions')}
                  </TableHead>
                )}
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading ? (
                Array.from({ length: SKELETON_ROWS }).map((_, rowIndex) => (
                  <TableRow key={`skeleton-${rowIndex}`}>
                    <TableCell>
                      <Skeleton className='h-4 w-36' />
                    </TableCell>
                    <TableCell>
                      <Skeleton className='h-4 w-28' />
                    </TableCell>
                    <TableCell>
                      <Skeleton className='h-5 w-14 rounded-md' />
                    </TableCell>
                    <TableCell>
                      <Skeleton className='h-4 w-32' />
                    </TableCell>
                    <TableCell>
                      <Skeleton className='h-4 w-8' />
                    </TableCell>
                    <TableCell>
                      <Skeleton className='h-5 w-14 rounded-md' />
                    </TableCell>
                    {hasRowActions && (
                      <TableCell className='text-end'>
                        <Skeleton className='ms-auto h-8 w-8 rounded-md' />
                      </TableCell>
                    )}
                  </TableRow>
                ))
              ) : isError ? (
                <TableRow>
                  <TableCell colSpan={colCount} className='h-24 text-center'>
                    <div
                      role='alert'
                      className='flex flex-col items-center gap-2'
                    >
                      <p className='text-sm text-destructive'>
                        {t('system.permissions.loadError')}
                      </p>
                      <Button
                        type='button'
                        size='sm'
                        variant='outline'
                        onClick={() => void refetch()}
                      >
                        {t('system.permissions.retry')}
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ) : tree.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={colCount} className='h-24 text-center'>
                    {t('system.permissions.empty')}
                  </TableCell>
                </TableRow>
              ) : visibleTree.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={colCount} className='h-24 text-center'>
                    <div className='flex flex-col items-center gap-2'>
                      <p className='text-sm text-muted-foreground'>
                        {t('system.permissions.noMatching')}
                      </p>
                      <Button
                        type='button'
                        size='sm'
                        variant='outline'
                        onClick={resetFilters}
                      >
                        {t('system.permissions.resetFilters')}
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ) : (
                <PermissionTreeRows
                  nodes={visibleTree}
                  expanded={activeExpanded}
                  canCreate={canCreate}
                  canUpdate={canUpdate}
                  canDelete={canDelete}
                  hasRowActions={hasRowActions}
                  onToggleExpand={handleToggleExpand}
                  onAddChild={(node) => openCreate(node)}
                  onEdit={openEdit}
                  onDelete={(node) => setDeleting(node)}
                />
              )}
            </TableBody>
          </Table>
        </div>

        <PermissionFormDialog
          key={`${editing?.id ?? 'new'}-${parentId ?? 'root'}`}
          open={!!formDialog}
          onOpenChange={(open) => {
            if (!open) setFormDialog(null)
          }}
          editing={editing}
          parentId={parentId}
          tree={tree}
          isPending={createMutation.isPending || updateMutation.isPending}
          onCreate={(body) => createMutation.mutate(body)}
          onUpdate={(id, body) => updateMutation.mutate({ id, body })}
        />

        <ConfirmDialog
          open={!!deleting}
          onOpenChange={(open) => !open && setDeleting(null)}
          title={t('system.common.delete')}
          desc={t('system.permissions.confirmDelete', {
            name: deleting?.name ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteMutation.isPending}
          handleConfirm={() => {
            if (deleting) {
              deleteMutation.mutate(deleting.id)
            }
          }}
        />
      </Main>
    </>
  )
}
