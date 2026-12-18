import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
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
import { ConfirmDialog } from '@/components/confirm-dialog'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { PermissionGuard, usePermission } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { ForbiddenError } from '@/features/errors/forbidden'
import {
  type DictColor,
  type DictItem,
  type DictTypeItem,
  sysconfigApi,
} from '../sysconfig-api'
import { DictItemDialog, DictTypeDialog } from './components/dict-dialogs'

// Static color class allowlist prevents dynamic Tailwind class generation issues.
const COLOR_DOT_CLASSES: Record<Exclude<DictColor, ''>, string> = {
  slate: 'bg-slate-500',
  blue: 'bg-blue-500',
  emerald: 'bg-emerald-500',
  amber: 'bg-amber-500',
  rose: 'bg-rose-500',
  violet: 'bg-violet-500',
}

export function SystemDictsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canRead = usePermission('dict:read')
  const canUpdate = usePermission('dict:update')
  const canDelete = usePermission('dict:delete')

  const [typeSearch, setTypeSearch] = useState('')
  const [typeStatusFilter, setTypeStatusFilter] = useState<
    'all' | 'active' | 'disabled'
  >('all')
  const [selectedTypeId, setSelectedTypeId] = useState<string | null>(null)
  const [createTypeOpen, setCreateTypeOpen] = useState(false)
  const [editType, setEditType] = useState<DictTypeItem | null>(null)
  const [deleteType, setDeleteType] = useState<DictTypeItem | null>(null)
  const [createItemOpen, setCreateItemOpen] = useState(false)
  const [editItem, setEditItem] = useState<DictItem | null>(null)
  const [deleteItem, setDeleteItem] = useState<DictItem | null>(null)

  const typesQuery = useQuery({
    queryKey: ['system-dict-types'],
    queryFn: () => sysconfigApi.listDictTypes(),
    enabled: canRead,
  })

  const filteredTypes = useMemo(() => {
    const q = typeSearch.trim().toLowerCase()
    return (typesQuery.data ?? []).filter((item) => {
      if (typeStatusFilter !== 'all' && item.status !== typeStatusFilter) {
        return false
      }
      if (!q) return true
      return (
        item.code.toLowerCase().includes(q) ||
        item.name.toLowerCase().includes(q)
      )
    })
  }, [typesQuery.data, typeSearch, typeStatusFilter])

  const activeType = useMemo(() => {
    if (selectedTypeId) {
      const matched = filteredTypes.find((item) => item.id === selectedTypeId)
      if (matched) return matched
    }
    return filteredTypes[0] ?? null
  }, [filteredTypes, selectedTypeId])

  const showItemActions = canUpdate || canDelete
  const itemColCount = 5 + (showItemActions ? 1 : 0)

  const itemsQuery = useQuery({
    queryKey: ['system-dict-items', activeType?.id],
    queryFn: () => sysconfigApi.listDictItems(activeType!.id),
    enabled: canRead && !!activeType,
  })

  const createTypeMutation = useMutation({
    mutationFn: sysconfigApi.createDictType,
    onSuccess: (created) => {
      toast.success(t('system.dicts.typeCreated'))
      setCreateTypeOpen(false)
      setSelectedTypeId(created.id)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
    },
  })

  const updateTypeMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: Parameters<typeof sysconfigApi.updateDictType>[1]
    }) => sysconfigApi.updateDictType(id, body),
    onSuccess: () => {
      toast.success(t('system.dicts.typeUpdated'))
      setEditType(null)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
    },
  })

  const deleteTypeMutation = useMutation({
    mutationFn: sysconfigApi.deleteDictType,
    onSuccess: (_data, id) => {
      toast.success(t('system.dicts.typeDeleted'))
      setDeleteType(null)
      if (selectedTypeId === id) setSelectedTypeId(null)
      queryClient.removeQueries({ queryKey: ['system-dict-items', id] })
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
    },
  })

  const createItemMutation = useMutation({
    mutationFn: ({
      typeId,
      body,
    }: {
      typeId: string
      body: Parameters<typeof sysconfigApi.createDictItem>[1]
    }) => sysconfigApi.createDictItem(typeId, body),
    onSuccess: (_data, vars) => {
      toast.success(t('system.dicts.itemCreated'))
      setCreateItemOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
      void queryClient.invalidateQueries({
        queryKey: ['system-dict-items', vars.typeId],
      })
    },
  })

  const updateItemMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: Parameters<typeof sysconfigApi.updateDictItem>[1]
    }) => sysconfigApi.updateDictItem(id, body),
    onSuccess: (updated) => {
      toast.success(t('system.dicts.itemUpdated'))
      setEditItem(null)
      void queryClient.invalidateQueries({
        queryKey: ['system-dict-items', updated.type_id],
      })
    },
  })

  const deleteItemMutation = useMutation({
    mutationFn: ({ id }: { id: string; typeId: string }) =>
      sysconfigApi.deleteDictItem(id),
    onSuccess: (_data, vars) => {
      toast.success(t('system.dicts.itemDeleted'))
      setDeleteItem(null)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
      void queryClient.invalidateQueries({
        queryKey: ['system-dict-items', vars.typeId],
      })
    },
  })

  if (!canRead) {
    return <ForbiddenError />
  }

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
              {t('system.dicts.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.dicts.description')}
            </p>
          </div>
          <PermissionGuard code='dict:create'>
            <Button
              onClick={() => setCreateTypeOpen(true)}
              className='space-x-1'
            >
              <span>{t('system.dicts.newType')}</span>
              <Plus size={18} />
            </Button>
          </PermissionGuard>
        </div>

        <div className='grid flex-1 grid-cols-1 gap-4 lg:grid-cols-12'>
          <Card className='lg:col-span-4'>
            <CardHeader className='space-y-3 pb-3'>
              <div className='flex items-center gap-2'>
                <Input
                  value={typeSearch}
                  onChange={(e) => setTypeSearch(e.target.value)}
                  placeholder={t('system.dicts.searchTypePlaceholder')}
                  className='min-w-0 flex-1'
                />
                <Select
                  value={typeStatusFilter}
                  onValueChange={(v) =>
                    setTypeStatusFilter(v as 'all' | 'active' | 'disabled')
                  }
                >
                  <SelectTrigger
                    className='w-28 shrink-0'
                    aria-label={t('system.common.status')}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='all'>
                      {t('system.dicts.allStatuses')}
                    </SelectItem>
                    <SelectItem value='active'>
                      {t('system.common.active')}
                    </SelectItem>
                    <SelectItem value='disabled'>
                      {t('system.common.disabled')}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </CardHeader>
            <CardContent className='space-y-2'>
              {typesQuery.isLoading ? (
                <p className='py-6 text-center text-sm text-muted-foreground'>
                  {t('system.common.loading')}
                </p>
              ) : typesQuery.isError ? (
                <div className='flex flex-col items-center gap-2 py-6 text-center'>
                  <p className='text-sm text-destructive'>
                    {t('system.dicts.loadError')}
                  </p>
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() => void typesQuery.refetch()}
                  >
                    {t('system.dicts.retry')}
                  </Button>
                </div>
              ) : filteredTypes.length === 0 ? (
                <p className='py-6 text-center text-sm text-muted-foreground'>
                  {t('system.dicts.emptyTypes')}
                </p>
              ) : (
                filteredTypes.map((dt) => {
                  const isActive = activeType?.id === dt.id
                  const isDisabled = dt.status === 'disabled'
                  return (
                    <div
                      key={dt.id}
                      role='button'
                      tabIndex={0}
                      aria-pressed={isActive}
                      onClick={() => setSelectedTypeId(dt.id)}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter' || e.key === ' ') {
                          e.preventDefault()
                          setSelectedTypeId(dt.id)
                        }
                      }}
                      className={cn(
                        'flex cursor-pointer items-center justify-between gap-2 rounded-md border p-3 transition-colors',
                        isActive
                          ? 'border-primary bg-primary/5'
                          : 'hover:bg-muted/50',
                        isDisabled && 'opacity-70'
                      )}
                    >
                      <div className='min-w-0 flex-1 space-y-0.5'>
                        <div className='flex flex-wrap items-center gap-1.5'>
                          <span className='truncate text-sm font-medium'>
                            {dt.name}
                          </span>
                          {dt.is_system && (
                            <Badge variant='outline' className='text-[10px]'>
                              {t('system.dicts.systemBadge')}
                            </Badge>
                          )}
                          {isDisabled && (
                            <Badge variant='secondary' className='text-[10px]'>
                              {t('system.common.disabled')}
                            </Badge>
                          )}
                        </div>
                        <div className='flex items-center gap-2 text-xs text-muted-foreground'>
                          <code className='truncate font-mono'>{dt.code}</code>
                          <span>·</span>
                          <span>
                            {t('system.dicts.itemCount', {
                              count: dt.item_count,
                            })}
                          </span>
                        </div>
                      </div>
                      <div
                        className='flex shrink-0 items-center gap-0.5'
                        onClick={(e) => e.stopPropagation()}
                      >
                        {canUpdate && (
                          <Button
                            size='icon'
                            variant='ghost'
                            className='h-7 w-7'
                            onClick={() => setEditType(dt)}
                            aria-label={t('system.common.edit')}
                          >
                            <Pencil className='h-3.5 w-3.5' />
                          </Button>
                        )}
                        {canDelete && !dt.is_system && (
                          <Button
                            size='icon'
                            variant='ghost'
                            className='h-7 w-7'
                            onClick={() => setDeleteType(dt)}
                            aria-label={t('system.common.delete')}
                          >
                            <Trash2 className='h-3.5 w-3.5 text-destructive' />
                          </Button>
                        )}
                      </div>
                    </div>
                  )
                })
              )}
            </CardContent>
          </Card>

          <Card className='lg:col-span-8'>
            <CardHeader className='flex flex-row items-start justify-between gap-2 space-y-0'>
              <div className='space-y-1'>
                <div className='flex items-center gap-2'>
                  <CardTitle>
                    {activeType ? activeType.name : t('system.dicts.title')}
                  </CardTitle>
                  {activeType?.status === 'disabled' && (
                    <Badge variant='secondary'>
                      {t('system.common.disabled')}
                    </Badge>
                  )}
                </div>
                <CardDescription>
                  {activeType
                    ? `${activeType.code}${activeType.description ? ` · ${activeType.description}` : ''}`
                    : t('system.dicts.selectTypeHint')}
                </CardDescription>
              </div>
              {activeType && (
                <PermissionGuard code='dict:create'>
                  <Button size='sm' onClick={() => setCreateItemOpen(true)}>
                    <Plus className='me-1 h-4 w-4' />
                    {t('system.dicts.newItem')}
                  </Button>
                </PermissionGuard>
              )}
            </CardHeader>
            <CardContent>
              {!activeType ? (
                <div className='flex h-40 items-center justify-center rounded-md border border-dashed text-sm text-muted-foreground'>
                  {t('system.dicts.selectTypeHint')}
                </div>
              ) : (
                <div className='overflow-hidden rounded-md border'>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t('system.dicts.label')}</TableHead>
                        <TableHead>{t('system.dicts.value')}</TableHead>
                        <TableHead>{t('system.dicts.sortOrder')}</TableHead>
                        <TableHead>{t('system.common.status')}</TableHead>
                        <TableHead>{t('system.dicts.remark')}</TableHead>
                        {(canUpdate || canDelete) && (
                          <TableHead className='text-end'>
                            {t('system.common.actions')}
                          </TableHead>
                        )}
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {itemsQuery.isLoading ? (
                        <TableRow>
                          <TableCell
                            colSpan={itemColCount}
                            className='h-24 text-center'
                          >
                            {t('system.common.loading')}
                          </TableCell>
                        </TableRow>
                      ) : itemsQuery.isError ? (
                        <TableRow>
                          <TableCell
                            colSpan={itemColCount}
                            className='h-24 text-center'
                          >
                            <div className='flex flex-col items-center gap-2'>
                              <p className='text-sm text-destructive'>
                                {t('system.dicts.loadError')}
                              </p>
                              <Button
                                size='sm'
                                variant='outline'
                                onClick={() => void itemsQuery.refetch()}
                              >
                                {t('system.dicts.retry')}
                              </Button>
                            </div>
                          </TableCell>
                        </TableRow>
                      ) : (itemsQuery.data ?? []).length === 0 ? (
                        <TableRow>
                          <TableCell
                            colSpan={itemColCount}
                            className='h-24 text-center text-muted-foreground'
                          >
                            {t('system.dicts.emptyItems')}
                          </TableCell>
                        </TableRow>
                      ) : (
                        (itemsQuery.data ?? []).map((item) => (
                          <TableRow key={item.id}>
                            <TableCell>
                              <div className='flex items-center gap-2'>
                                {item.color && (
                                  <span
                                    className={cn(
                                      'h-2.5 w-2.5 rounded-full',
                                      COLOR_DOT_CLASSES[item.color]
                                    )}
                                  />
                                )}
                                <span className='font-medium'>
                                  {item.label}
                                </span>
                                {item.is_system && (
                                  <Badge
                                    variant='outline'
                                    className='text-[10px]'
                                  >
                                    {t('system.dicts.systemBadge')}
                                  </Badge>
                                )}
                              </div>
                            </TableCell>
                            <TableCell>
                              <code className='font-mono text-xs'>
                                {item.value}
                              </code>
                            </TableCell>
                            <TableCell className='text-xs tabular-nums'>
                              {item.sort_order}
                            </TableCell>
                            <TableCell>
                              <Badge
                                variant={
                                  item.status === 'active'
                                    ? 'default'
                                    : 'secondary'
                                }
                              >
                                {t(`system.common.${item.status}`)}
                              </Badge>
                            </TableCell>
                            <TableCell
                              className='max-w-[200px] truncate text-xs text-muted-foreground'
                              title={item.remark || undefined}
                            >
                              {item.remark || '-'}
                            </TableCell>
                            {(canUpdate || canDelete) && (
                              <TableCell className='text-end'>
                                <div className='inline-flex items-center gap-1'>
                                  {canUpdate && (
                                    <Button
                                      size='icon'
                                      variant='ghost'
                                      onClick={() => setEditItem(item)}
                                      aria-label={t('system.common.edit')}
                                    >
                                      <Pencil className='h-4 w-4' />
                                    </Button>
                                  )}
                                  {canDelete && !item.is_system && (
                                    <Button
                                      size='icon'
                                      variant='ghost'
                                      onClick={() => setDeleteItem(item)}
                                      aria-label={t('system.common.delete')}
                                    >
                                      <Trash2 className='h-4 w-4 text-destructive' />
                                    </Button>
                                  )}
                                </div>
                              </TableCell>
                            )}
                          </TableRow>
                        ))
                      )}
                    </TableBody>
                  </Table>
                </div>
              )}
            </CardContent>
          </Card>
        </div>

        {createTypeOpen && (
          <DictTypeDialog
            open
            mode='create'
            isPending={createTypeMutation.isPending}
            onClose={() => setCreateTypeOpen(false)}
            onCreate={(body) => createTypeMutation.mutate(body)}
            onUpdate={() => undefined}
          />
        )}

        {editType && (
          <DictTypeDialog
            key={editType.id}
            open
            mode='edit'
            initial={editType}
            isPending={updateTypeMutation.isPending}
            onClose={() => setEditType(null)}
            onCreate={() => undefined}
            onUpdate={(id, body) => updateTypeMutation.mutate({ id, body })}
          />
        )}

        {createItemOpen && (
          <DictItemDialog
            open
            mode='create'
            isPending={createItemMutation.isPending}
            onClose={() => setCreateItemOpen(false)}
            onCreate={(body) => {
              if (activeType) {
                createItemMutation.mutate({ typeId: activeType.id, body })
              }
            }}
            onUpdate={() => undefined}
          />
        )}

        {editItem && (
          <DictItemDialog
            key={editItem.id}
            open
            mode='edit'
            initial={editItem}
            isPending={updateItemMutation.isPending}
            onClose={() => setEditItem(null)}
            onCreate={() => undefined}
            onUpdate={(id, body) => updateItemMutation.mutate({ id, body })}
          />
        )}

        <ConfirmDialog
          open={!!deleteType}
          onOpenChange={(open) => !open && setDeleteType(null)}
          title={t('system.common.delete')}
          desc={t('system.dicts.confirmDeleteType', {
            name: deleteType?.name ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteTypeMutation.isPending}
          handleConfirm={() => {
            if (deleteType) deleteTypeMutation.mutate(deleteType.id)
          }}
        />

        <ConfirmDialog
          open={!!deleteItem}
          onOpenChange={(open) => !open && setDeleteItem(null)}
          title={t('system.common.delete')}
          desc={t('system.dicts.confirmDeleteItem', {
            label: deleteItem?.label ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteItemMutation.isPending}
          handleConfirm={() => {
            if (deleteItem) {
              deleteItemMutation.mutate({
                id: deleteItem.id,
                typeId: deleteItem.type_id,
              })
            }
          }}
        />
      </Main>
    </>
  )
}
