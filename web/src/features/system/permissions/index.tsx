import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { PermissionGuard, usePermission } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { systemApi, type PermissionNode } from '../api'
import { PermissionFormDialog } from './components/permission-dialog'
import { PermissionTreeRows } from './components/permission-tree-table'

export function SystemPermissionsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<PermissionNode | null>(null)
  const [deleting, setDeleting] = useState<PermissionNode | null>(null)
  const [parentId, setParentId] = useState<string | null>(null)

  const canCreate = usePermission('permission:create')
  const canUpdate = usePermission('permission:update')
  const canDelete = usePermission('permission:delete')
  const hasRowActions = canCreate || canUpdate || canDelete

  const { data: tree = [], isLoading } = useQuery({
    queryKey: ['system-permissions-tree'],
    queryFn: () => systemApi.listPermissionTree(),
  })

  const createMutation = useMutation({
    mutationFn: systemApi.createPermission,
    onSuccess: (_data, variables) => {
      toast.success(t('system.permissions.created'))
      if (variables.parent_id) {
        const targetParentId = variables.parent_id
        setExpanded((prev) => ({ ...prev, [targetParentId]: true }))
      }
      setDialogOpen(false)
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
    onSuccess: () => {
      toast.success(t('system.permissions.updated'))
      setDialogOpen(false)
      void queryClient.invalidateQueries({
        queryKey: ['system-permissions-tree'],
      })
    },
  })

  const deleteMutation = useMutation({
    mutationFn: systemApi.deletePermission,
    onSuccess: () => {
      toast.success(t('system.permissions.deleted'))
      setDeleting(null)
      void queryClient.invalidateQueries({
        queryKey: ['system-permissions-tree'],
      })
    },
  })

  const openCreate = (parent: PermissionNode | null) => {
    setEditing(null)
    setParentId(parent ? parent.id : null)
    setDialogOpen(true)
  }

  const openEdit = (node: PermissionNode) => {
    setEditing(node)
    setParentId(node.parent_id)
    setDialogOpen(true)
  }

  const colCount = hasRowActions ? 7 : 6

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
              {t('system.permissions.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.permissions.description')}
            </p>
          </div>
          <PermissionGuard code='permission:create'>
            <Button onClick={() => openCreate(null)} className='space-x-1'>
              <span>{t('system.permissions.newRoot')}</span>
              <Plus size={18} />
            </Button>
          </PermissionGuard>
        </div>

        <div className='overflow-hidden rounded-md border'>
          <Table>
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
                <TableRow>
                  <TableCell colSpan={colCount} className='h-24 text-center'>
                    {t('system.common.loading')}
                  </TableCell>
                </TableRow>
              ) : tree.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={colCount} className='h-24 text-center'>
                    {t('system.permissions.empty')}
                  </TableCell>
                </TableRow>
              ) : (
                <PermissionTreeRows
                  nodes={tree}
                  expanded={expanded}
                  hasRowActions={hasRowActions}
                  onToggleExpand={(id) =>
                    setExpanded((prev) => ({
                      ...prev,
                      [id]: !(prev[id] ?? true),
                    }))
                  }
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
          open={dialogOpen}
          onOpenChange={setDialogOpen}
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
