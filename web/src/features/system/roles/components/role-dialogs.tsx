import { useEffect, useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import type { TFunction } from 'i18next'
import { Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import type { PermissionNode, RoleItem } from '../../api'

const ROLE_CODE_PATTERN = /^[a-zA-Z0-9_:-]+$/

function roleMetaFields(t: TFunction) {
  return {
    name: z
      .string()
      .trim()
      .min(1, t('system.roles.validation.nameRequired'))
      .max(100, t('system.roles.validation.nameMax', { max: 100 })),
    description: z
      .string()
      .trim()
      .max(255, t('system.roles.validation.descriptionMax', { max: 255 })),
  }
}

function createRoleSchema(t: TFunction) {
  return z.object({
    code: z
      .string()
      .trim()
      .min(1, t('system.roles.validation.codeRequired'))
      .min(2, t('system.roles.validation.codeMin', { min: 2 }))
      .max(50, t('system.roles.validation.codeMax', { max: 50 }))
      .regex(ROLE_CODE_PATTERN, t('system.roles.validation.codeInvalid')),
    ...roleMetaFields(t),
  })
}

type CreateRoleFormValues = z.infer<ReturnType<typeof createRoleSchema>>

function editRoleSchema(t: TFunction) {
  return z.object({
    ...roleMetaFields(t),
    status: z.enum(['active', 'disabled']),
  })
}

type EditRoleFormValues = z.infer<ReturnType<typeof editRoleSchema>>

type CheckState = boolean | 'indeterminate'

function collectNodeIds(node: PermissionNode): string[] {
  return [node.id, ...node.children.flatMap(collectNodeIds)]
}

function indexPermissionNodes(nodes: PermissionNode[]) {
  const index = new Map<string, PermissionNode>()
  const visit = (node: PermissionNode) => {
    index.set(node.id, node)
    node.children.forEach(visit)
  }
  nodes.forEach(visit)
  return index
}

function filterPermissionTree(
  nodes: PermissionNode[],
  query: string
): PermissionNode[] {
  const normalizedQuery = query.trim().toLocaleLowerCase()
  if (!normalizedQuery) return nodes

  return nodes.flatMap((node) => {
    const matches = `${node.name} ${node.code}`
      .toLocaleLowerCase()
      .includes(normalizedQuery)
    const children = matches
      ? node.children
      : filterPermissionTree(node.children, normalizedQuery)

    return matches || children.length > 0 ? [{ ...node, children }] : []
  })
}

function computeCheckStates(
  nodes: PermissionNode[],
  selectedSet: ReadonlySet<string>
): Map<string, CheckState> {
  const states = new Map<string, CheckState>()

  // 自底向上一次遍历计算全部节点勾选态，避免渲染期重复遍历子树造成 O(N^2) 开销
  const visit = (node: PermissionNode): { total: number; selected: number } => {
    const isSelfSelected = selectedSet.has(node.id)
    if (node.children.length === 0) {
      states.set(node.id, isSelfSelected)
      return { total: 1, selected: isSelfSelected ? 1 : 0 }
    }

    let descTotal = 0
    let descSelected = 0
    for (const child of node.children) {
      const counts = visit(child)
      descTotal += counts.total
      descSelected += counts.selected
    }

    if (descSelected === descTotal) {
      states.set(node.id, isSelfSelected ? true : 'indeterminate')
    } else if (descSelected > 0) {
      states.set(node.id, 'indeterminate')
    } else {
      // 自身已选但没有任何子节点被选中时保持半选态，避免取消最后一个子节点后跳变为全选
      states.set(node.id, isSelfSelected ? 'indeterminate' : false)
    }

    return {
      total: descTotal + 1,
      selected: descSelected + (isSelfSelected ? 1 : 0),
    }
  }

  for (const node of nodes) {
    visit(node)
  }
  return states
}

function PermissionTreeCheckboxes({
  nodes,
  checkStates,
  allNodesById,
  readOnly,
  onToggle,
  ancestorIds = [],
  depth = 0,
}: {
  nodes: PermissionNode[]
  checkStates: ReadonlyMap<string, CheckState>
  allNodesById: ReadonlyMap<string, PermissionNode>
  readOnly: boolean
  onToggle: (ids: string[], checked: boolean) => void
  ancestorIds?: string[]
  depth?: number
}) {
  const { t } = useTranslation()
  return (
    <div className='space-y-1'>
      {nodes.map((node) => {
        const checkState = checkStates.get(node.id) ?? false
        return (
          <div key={node.id}>
            <label
              className={cn(
                'flex items-center gap-2 rounded px-2 py-1',
                readOnly
                  ? 'cursor-default opacity-80'
                  : 'cursor-pointer hover:bg-muted/50'
              )}
              style={{ paddingInlineStart: `${depth * 20 + 8}px` }}
            >
              <Checkbox
                checked={checkState}
                disabled={readOnly}
                onCheckedChange={(val) => {
                  const checked = Boolean(val)
                  const subtreeIds = collectNodeIds(
                    allNodesById.get(node.id) ?? node
                  )
                  // 勾选子节点时一并包含祖先节点，避免缺少父级菜单导致侧栏节点被提升为根节点
                  onToggle(
                    checked ? [...ancestorIds, ...subtreeIds] : subtreeIds,
                    checked
                  )
                }}
              />
              <span className='text-sm font-medium'>{node.name}</span>
              <span className='text-xs text-muted-foreground'>
                ({node.code})
              </span>
              {node.status === 'disabled' && (
                <Badge variant='secondary' className='ms-auto text-xs'>
                  {t('system.common.disabled')}
                </Badge>
              )}
            </label>
            {node.children.length > 0 && (
              <PermissionTreeCheckboxes
                nodes={node.children}
                checkStates={checkStates}
                allNodesById={allNodesById}
                readOnly={readOnly}
                onToggle={onToggle}
                ancestorIds={[...ancestorIds, node.id]}
                depth={depth + 1}
              />
            )}
          </div>
        )
      })}
    </div>
  )
}

export function CreateRoleDialog({
  open,
  onOpenChange,
  isPending,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  isPending: boolean
  onSubmit: (body: { code: string; name: string; description: string }) => void
}) {
  const { t } = useTranslation()
  const formSchema = useMemo(() => createRoleSchema(t), [t])

  const form = useForm<CreateRoleFormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      code: '',
      name: '',
      description: '',
    },
  })

  useEffect(() => {
    if (!open) {
      form.reset({
        code: '',
        name: '',
        description: '',
      })
    }
  }, [open, form])

  const handleSubmit = (values: CreateRoleFormValues) => {
    onSubmit(values)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>{t('system.roles.createTitle')}</DialogTitle>
        </DialogHeader>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit(handleSubmit)}
            className='grid gap-4 py-2'
            noValidate
          >
            <FormField
              control={form.control}
              name='code'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.roles.code')}</FormLabel>
                  <FormControl>
                    <Input autoComplete='off' {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.roles.name')}</FormLabel>
                  <FormControl>
                    <Input autoComplete='off' {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='description'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.roles.roleDescription')}</FormLabel>
                  <FormControl>
                    <Input autoComplete='off' {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <DialogFooter>
              <Button
                type='button'
                variant='outline'
                onClick={() => onOpenChange(false)}
              >
                {t('system.common.cancel')}
              </Button>
              <Button type='submit' disabled={isPending}>
                {t('system.common.create')}
              </Button>
            </DialogFooter>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  )
}

export function EditRoleDialog({
  role,
  onClose,
  isPending,
  onSubmit,
}: {
  role: RoleItem | null
  onClose: () => void
  isPending: boolean
  onSubmit: (
    id: string,
    body: { name: string; description: string; status: string }
  ) => void
}) {
  const { t } = useTranslation()
  const formSchema = useMemo(() => editRoleSchema(t), [t])
  const isSystem = !!role?.is_system

  const form = useForm<EditRoleFormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      name: role?.name ?? '',
      description: role?.description ?? '',
      status: role?.status ?? 'active',
    },
  })

  const handleSubmit = (values: EditRoleFormValues) => {
    if (!role) return
    onSubmit(role.id, {
      name: values.name,
      description: values.description,
      // 系统内置角色不可被禁用，提交时保留原状态避免触发 403 ROLE_SYSTEM_IMMUTABLE
      status: role.is_system ? role.status : values.status,
    })
  }

  return (
    <Dialog open={!!role} onOpenChange={(open) => !open && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>{t('system.roles.editTitle')}</DialogTitle>
        </DialogHeader>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit(handleSubmit)}
            className='grid gap-4 py-2'
            noValidate
          >
            <FormField
              control={form.control}
              name='name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.roles.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='description'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.roles.roleDescription')}</FormLabel>
                  <FormControl>
                    <Input {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='status'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.common.status')}</FormLabel>
                  <Select
                    value={field.value}
                    onValueChange={field.onChange}
                    disabled={isSystem}
                  >
                    <FormControl>
                      <SelectTrigger className='w-full'>
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      <SelectItem value='active'>
                        {t('system.common.active')}
                      </SelectItem>
                      <SelectItem value='disabled'>
                        {t('system.common.disabled')}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                  {isSystem && (
                    <FormDescription>
                      {t('system.roles.systemRoleReadonlyHint')}
                    </FormDescription>
                  )}
                  <FormMessage />
                </FormItem>
              )}
            />
            <DialogFooter>
              <Button type='button' variant='outline' onClick={onClose}>
                {t('system.common.cancel')}
              </Button>
              <Button type='submit' disabled={isPending}>
                {t('system.common.save')}
              </Button>
            </DialogFooter>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  )
}

export function AssignRolePermissionsDialog({
  role,
  permTree,
  initialPermIds,
  isLoading,
  isError,
  onRetry,
  onClose,
  isPending,
  onSave,
}: {
  role: RoleItem | null
  permTree: PermissionNode[]
  initialPermIds?: string[]
  isLoading: boolean
  isError: boolean
  onRetry?: () => void
  onClose: () => void
  isPending: boolean
  onSave: (roleId: string, permIds: string[]) => void
}) {
  const { t } = useTranslation()
  // 使用局部草稿态隔离角色切换前的未加载状态，防止旧角色权限残留或误覆盖
  const [draftPermIds, setDraftPermIds] = useState<string[] | null>(null)
  const [searchTerm, setSearchTerm] = useState('')
  const allNodesById = useMemo(() => indexPermissionNodes(permTree), [permTree])
  const selectedPermIds = useMemo(
    () =>
      // 过滤已从权限树移除的陈旧缓存 ID，避免计数越界或提交触发外键错误
      (draftPermIds ?? initialPermIds ?? []).filter((id) =>
        allNodesById.has(id)
      ),
    [draftPermIds, initialPermIds, allNodesById]
  )
  const selectedSet = useMemo(() => new Set(selectedPermIds), [selectedPermIds])
  const visiblePermTree = useMemo(
    () => filterPermissionTree(permTree, searchTerm),
    [permTree, searchTerm]
  )
  const checkStates = useMemo(
    () => computeCheckStates(permTree, selectedSet),
    [permTree, selectedSet]
  )
  const isReadOnly = !!role?.is_system
  const canSave =
    !isReadOnly &&
    !isPending &&
    !isLoading &&
    !isError &&
    initialPermIds !== undefined

  const handleToggle = (ids: string[], checked: boolean) => {
    if (isReadOnly) return
    if (checked) {
      setDraftPermIds(Array.from(new Set([...selectedPermIds, ...ids])))
      return
    }
    const removeSet = new Set(ids)
    setDraftPermIds(selectedPermIds.filter((id) => !removeSet.has(id)))
  }

  return (
    <Sheet open={!!role} onOpenChange={(open) => !open && onClose()}>
      <SheetContent
        side='right'
        className='flex flex-col gap-0 p-0 sm:max-w-lg'
      >
        <SheetHeader className='shrink-0 space-y-2 border-b px-6 py-5 text-start'>
          <SheetTitle>
            {isReadOnly
              ? t('system.roles.viewPermissions')
              : t('system.roles.assignPermissions')}{' '}
            — {role?.name}
          </SheetTitle>
          <SheetDescription className='flex flex-wrap items-center gap-x-2 gap-y-1'>
            <code className='rounded bg-muted px-1.5 py-0.5 font-sans text-xs text-foreground'>
              {role?.code}
            </code>
            {!isLoading && !isError && (
              <span>
                {t('system.roles.selectedPermissionCount', {
                  selected: selectedPermIds.length,
                  total: allNodesById.size,
                })}
              </span>
            )}
            {isReadOnly && (
              <span>{t('system.roles.systemRoleReadonlyHint')}</span>
            )}
          </SheetDescription>
        </SheetHeader>
        <div className='flex min-h-0 flex-1 flex-col gap-3 overflow-hidden px-6 py-4'>
          {!isLoading && !isError && permTree.length > 0 && (
            <div className='relative shrink-0'>
              <Search
                aria-hidden='true'
                className='absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground'
              />
              <Input
                aria-label={t('system.roles.permissionSearch')}
                className='ps-9'
                placeholder={t('system.roles.permissionSearch')}
                value={searchTerm}
                onChange={(event) => setSearchTerm(event.target.value)}
              />
            </div>
          )}
          <div className='min-h-48 flex-1 overflow-y-auto rounded-md border p-2'>
            {isLoading ? (
              <p className='py-6 text-center text-sm text-muted-foreground'>
                {t('system.common.loading')}
              </p>
            ) : isError ? (
              <div className='flex flex-col items-center gap-2 py-6'>
                <p className='text-sm text-destructive'>
                  {t('system.roles.loadPermissionsError')}
                </p>
                {onRetry && (
                  <Button size='sm' variant='outline' onClick={onRetry}>
                    {t('system.roles.retry')}
                  </Button>
                )}
              </div>
            ) : permTree.length === 0 ? (
              <p className='py-6 text-center text-sm text-muted-foreground'>
                {t('system.roles.noPermissions')}
              </p>
            ) : visiblePermTree.length === 0 ? (
              <p className='py-6 text-center text-sm text-muted-foreground'>
                {t('system.roles.noMatchingPermissions')}
              </p>
            ) : (
              <PermissionTreeCheckboxes
                nodes={visiblePermTree}
                checkStates={checkStates}
                allNodesById={allNodesById}
                readOnly={isReadOnly}
                onToggle={handleToggle}
              />
            )}
          </div>
        </div>
        <SheetFooter className='shrink-0 flex-row justify-end gap-2 border-t px-6 py-4'>
          <Button type='button' variant='outline' onClick={onClose}>
            {isReadOnly ? t('system.roles.close') : t('system.common.cancel')}
          </Button>
          {!isReadOnly && (
            <Button
              type='button'
              disabled={!canSave}
              onClick={() => role && onSave(role.id, selectedPermIds)}
            >
              {t('system.roles.savePermissions')}
            </Button>
          )}
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
