import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { PUBLIC_CONFIGS_QUERY_KEY } from '@/hooks/use-public-configs'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { PermissionGuard, usePermission } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { ForbiddenError } from '@/features/errors/forbidden'
import { type SysConfigItem, sysconfigApi } from '../sysconfig-api'
import { ConfigDialog } from './components/config-dialog'

const ALL_GROUPS = '__all__'

export function SystemConfigsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canRead = usePermission('config:read')
  const canUpdate = usePermission('config:update')
  const canDelete = usePermission('config:delete')

  const [group, setGroup] = useState<string>(ALL_GROUPS)
  const [search, setSearch] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [createOpen, setCreateOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<SysConfigItem | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<SysConfigItem | null>(null)

  useEffect(() => {
    const trimmed = search.trim()
    if (trimmed === debouncedSearch) return
    const timer = window.setTimeout(() => {
      setDebouncedSearch(trimmed)
    }, 200)
    return () => window.clearTimeout(timer)
  }, [search, debouncedSearch])

  const groupsQuery = useQuery({
    queryKey: ['system-configs', 'groups'],
    queryFn: () => sysconfigApi.listConfigGroups(),
    enabled: canRead,
  })

  const groups = groupsQuery.data ?? []
  const effectiveGroup =
    group !== ALL_GROUPS && groupsQuery.isSuccess && !groups.includes(group)
      ? ALL_GROUPS
      : group
  const activeGroup = effectiveGroup === ALL_GROUPS ? undefined : effectiveGroup

  const configsQuery = useQuery({
    queryKey: ['system-configs', 'list', activeGroup ?? '', debouncedSearch],
    queryFn: () =>
      sysconfigApi.listConfigs({
        group: activeGroup,
        search: debouncedSearch || undefined,
      }),
    enabled: canRead,
  })

  const items = configsQuery.data ?? []
  const showActions = canUpdate || canDelete
  const colCount = 6 + (showActions ? 1 : 0)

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
              {t('system.configs.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.configs.description')}
            </p>
          </div>
          <PermissionGuard code='config:create'>
            <Button onClick={() => setCreateOpen(true)} className='space-x-1'>
              <span>{t('system.configs.newConfig')}</span>
              <Plus size={18} />
            </Button>
          </PermissionGuard>
        </div>

        <div className='flex flex-wrap items-center justify-between gap-3'>
          <Tabs value={effectiveGroup} onValueChange={setGroup}>
            <TabsList>
              <TabsTrigger value={ALL_GROUPS}>
                {t('system.configs.allGroups')}
              </TabsTrigger>
              {groups.map((g) => (
                <TabsTrigger key={g} value={g}>
                  {g}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('system.configs.searchPlaceholder')}
            className='max-w-xs'
          />
        </div>

        <div className='overflow-hidden rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('system.configs.key')}</TableHead>
                <TableHead>{t('system.configs.value')}</TableHead>
                <TableHead>{t('system.configs.type')}</TableHead>
                <TableHead>{t('system.configs.group')}</TableHead>
                <TableHead>{t('system.configs.visibility')}</TableHead>
                <TableHead>{t('system.configs.configDescription')}</TableHead>
                {(canUpdate || canDelete) && (
                  <TableHead className='text-end'>
                    {t('system.common.actions')}
                  </TableHead>
                )}
              </TableRow>
            </TableHeader>
            <TableBody>
              {configsQuery.isLoading ? (
                <TableRow>
                  <TableCell colSpan={colCount} className='h-24 text-center'>
                    {t('system.common.loading')}
                  </TableCell>
                </TableRow>
              ) : items.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={colCount}
                    className='h-24 text-center text-muted-foreground'
                  >
                    {t('system.configs.empty')}
                  </TableCell>
                </TableRow>
              ) : (
                items.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell>
                      <div className='flex items-center gap-1.5'>
                        <code className='font-mono text-xs font-medium'>
                          {item.key}
                        </code>
                        {item.is_system && (
                          <Badge variant='outline' className='text-[10px]'>
                            {t('system.configs.systemBadge')}
                          </Badge>
                        )}
                      </div>
                    </TableCell>
                    <TableCell>
                      {item.value_type === 'boolean' ? (
                        <Badge
                          variant={
                            item.value === 'true' ? 'default' : 'secondary'
                          }
                        >
                          {item.value}
                        </Badge>
                      ) : (
                        <code className='block max-w-[220px] truncate font-mono text-xs'>
                          {item.value}
                        </code>
                      )}
                    </TableCell>
                    <TableCell>
                      <Badge variant='secondary'>
                        {t(`system.configs.types.${item.value_type}`)}
                      </Badge>
                    </TableCell>
                    <TableCell className='text-xs text-muted-foreground'>
                      {item.group_name}
                    </TableCell>
                    <TableCell>
                      <Badge variant={item.is_public ? 'outline' : 'secondary'}>
                        {item.is_public
                          ? t('system.configs.public')
                          : t('system.configs.internal')}
                      </Badge>
                    </TableCell>
                    <TableCell className='max-w-[240px] truncate text-xs text-muted-foreground'>
                      {item.description || '-'}
                    </TableCell>
                    {(canUpdate || canDelete) && (
                      <TableCell className='text-end'>
                        <div className='inline-flex items-center gap-1'>
                          {canUpdate && (
                            <Button
                              size='icon'
                              variant='ghost'
                              onClick={() => setEditTarget(item)}
                              aria-label={t('system.common.edit')}
                            >
                              <Pencil className='h-4 w-4' />
                            </Button>
                          )}
                          {canDelete && !item.is_system && (
                            <Button
                              size='icon'
                              variant='ghost'
                              onClick={() => setDeleteTarget(item)}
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

        {createOpen && (
          <ConfigDialog
            open
            mode='create'
            existingGroups={groups}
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
            existingGroups={groups}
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
