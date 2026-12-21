import { Fragment, useEffect, useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import type { TFunction } from 'i18next'
import {
  Check,
  ChevronDown,
  ChevronRight,
  ChevronsUpDown,
  Loader2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { MENU_ICON_MAP } from '@/lib/menu-icons'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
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
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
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
import type { PermissionNode } from '../../api'

const ROOT_PARENT_VALUE = '__root__'
const NO_ICON_VALUE = '__none__'
const MENU_ICON_NAMES = Object.keys(MENU_ICON_MAP)

function pruneExcludedSubtree(
  nodes: PermissionNode[],
  excludedId?: string
): PermissionNode[] {
  if (!excludedId) return nodes
  return nodes
    .filter((node) => node.id !== excludedId)
    .map((node) =>
      node.children.length > 0
        ? {
            ...node,
            children: pruneExcludedSubtree(node.children, excludedId),
          }
        : node
    )
}

function filterParentTree(
  nodes: PermissionNode[],
  query: string
): PermissionNode[] {
  const normalized = query.trim().toLocaleLowerCase()
  if (!normalized) return nodes
  return nodes.flatMap((node) => {
    const matches = `${node.name} ${node.code} ${node.path}`
      .toLocaleLowerCase()
      .includes(normalized)
    const children = matches
      ? node.children
      : filterParentTree(node.children, normalized)
    return matches || children.length > 0 ? [{ ...node, children }] : []
  })
}

function findNodePath(nodes: PermissionNode[], id: string): string[] | null {
  for (const node of nodes) {
    if (node.id === id) return [node.name]
    const childPath = findNodePath(node.children, id)
    if (childPath) return [node.name, ...childPath]
  }
  return null
}

function ParentNodePicker({
  value,
  onChange,
  tree,
  rootLabel,
  searchPlaceholder,
  emptyText,
  expandLabel,
  collapseLabel,
  ...triggerProps
}: {
  value: string
  onChange: (value: string) => void
  tree: PermissionNode[]
  rootLabel: string
  searchPlaceholder: string
  emptyText: string
  expandLabel: (name: string) => string
  collapseLabel: (name: string) => string
} & Omit<React.ComponentProps<typeof Button>, 'value' | 'onChange'>) {
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({})

  const isSearching = search.trim().length > 0
  const visibleTree = useMemo(
    () => filterParentTree(tree, search),
    [tree, search]
  )
  const selectedLabel = useMemo(() => {
    if (value === ROOT_PARENT_VALUE) return rootLabel
    const path = findNodePath(tree, value)
    return path ? path.join(' / ') : rootLabel
  }, [tree, value, rootLabel])

  const handleOpenChange = (next: boolean) => {
    setOpen(next)
    if (!next) setSearch('')
  }

  const handleSelect = (nextValue: string) => {
    onChange(nextValue)
    handleOpenChange(false)
  }

  const toggleNode = (id: string) => {
    setCollapsed((prev) => ({ ...prev, [id]: !prev[id] }))
  }

  const renderNodes = (nodes: PermissionNode[]) =>
    nodes.map((node) => {
      const hasChildren = node.children.length > 0
      const isExpanded = isSearching || !collapsed[node.id]
      const isSelected = value === node.id
      const NodeIcon = node.icon ? MENU_ICON_MAP[node.icon] : undefined

      return (
        <Fragment key={node.id}>
          <div className='flex items-center'>
            {hasChildren ? (
              <button
                type='button'
                aria-expanded={isExpanded}
                aria-label={
                  isExpanded ? collapseLabel(node.name) : expandLabel(node.name)
                }
                onMouseDown={(e) => {
                  // 避免点击展开箭头时抢走输入框焦点或关闭弹层
                  e.preventDefault()
                }}
                onClick={() => toggleNode(node.id)}
                className='inline-flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground'
              >
                {isExpanded ? (
                  <ChevronDown aria-hidden='true' className='h-3.5 w-3.5' />
                ) : (
                  <ChevronRight aria-hidden='true' className='h-3.5 w-3.5' />
                )}
              </button>
            ) : (
              <span
                aria-hidden='true'
                className='inline-block size-6 shrink-0'
              />
            )}
            <CommandItem
              value={node.id}
              aria-label={`${node.name} (${node.code})`}
              onSelect={() => handleSelect(node.id)}
              className='min-w-0 flex-1 gap-1.5 py-1.5'
            >
              {NodeIcon && (
                <NodeIcon
                  aria-hidden='true'
                  className='h-3.5 w-3.5 shrink-0 text-muted-foreground'
                />
              )}
              <span className='truncate'>{node.name}</span>{' '}
              <span className='truncate font-mono text-xs text-muted-foreground'>
                ({node.code})
              </span>
              <Check
                aria-hidden='true'
                className={cn(
                  'ms-auto h-4 w-4 shrink-0',
                  isSelected ? 'opacity-100' : 'opacity-0'
                )}
              />
            </CommandItem>
          </div>
          {hasChildren && isExpanded && (
            <div className='ms-3 border-s border-border/70 ps-1'>
              {renderNodes(node.children)}
            </div>
          )}
        </Fragment>
      )
    })

  return (
    <Popover modal open={open} onOpenChange={handleOpenChange}>
      <PopoverTrigger asChild>
        <Button
          {...triggerProps}
          type='button'
          variant='outline'
          role='combobox'
          aria-expanded={open}
          className={cn(
            'w-full justify-between font-normal',
            triggerProps.className
          )}
        >
          <span className='truncate'>{selectedLabel}</span>
          <ChevronsUpDown
            aria-hidden='true'
            className='ms-2 h-4 w-4 shrink-0 opacity-50'
          />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align='start'
        className='w-(--radix-popover-trigger-width) p-0'
      >
        <Command shouldFilter={false}>
          <CommandInput
            placeholder={searchPlaceholder}
            value={search}
            onValueChange={setSearch}
          />
          <CommandList className='max-h-64 p-1'>
            {!isSearching && (
              <CommandItem
                value={ROOT_PARENT_VALUE}
                onSelect={() => handleSelect(ROOT_PARENT_VALUE)}
                className='gap-1.5 py-1.5 ps-6 font-medium'
              >
                <span className='truncate'>{rootLabel}</span>
                <Check
                  aria-hidden='true'
                  className={cn(
                    'ms-auto h-4 w-4 shrink-0',
                    value === ROOT_PARENT_VALUE ? 'opacity-100' : 'opacity-0'
                  )}
                />
              </CommandItem>
            )}
            {visibleTree.length > 0 ? (
              renderNodes(visibleTree)
            ) : (
              <CommandEmpty>{emptyText}</CommandEmpty>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}

function findNodeById(
  nodes: PermissionNode[],
  id: string | null
): PermissionNode | null {
  if (!id) return null
  for (const node of nodes) {
    if (node.id === id) return node
    const found = findNodeById(node.children, id)
    if (found) return found
  }
  return null
}

function permissionSchema(t: TFunction, isEditing: boolean) {
  return z.object({
    parent_id: z.string(),
    code: isEditing
      ? z.string()
      : z
          .string()
          .trim()
          .min(1, t('system.permissions.validation.codeRequired'))
          .min(2, t('system.permissions.validation.codeMin', { min: 2 }))
          .max(100, t('system.permissions.validation.codeMax', { max: 100 }))
          .regex(
            /^[a-z0-9_\-:.]+$/i,
            t('system.permissions.validation.codePattern')
          ),
    name: z
      .string()
      .trim()
      .min(1, t('system.permissions.validation.nameRequired'))
      .max(100, t('system.permissions.validation.nameMax', { max: 100 })),
    type: z.enum(['menu', 'button', 'api']),
    path: z
      .string()
      .trim()
      .max(255, t('system.permissions.validation.pathMax', { max: 255 })),
    icon: z
      .string()
      .trim()
      .max(100, t('system.permissions.validation.iconMax', { max: 100 })),
    sort_order: z
      .string()
      .trim()
      .refine((val) => {
        if (val === '') return true
        if (!/^-?\d+$/.test(val)) return false
        const num = Number(val)
        return (
          Number.isSafeInteger(num) && num >= -2147483648 && num <= 2147483647
        )
      }, t('system.permissions.validation.sortInvalid')),
    status: z.enum(['active', 'disabled']),
  })
}

type PermissionFormValues = z.infer<ReturnType<typeof permissionSchema>>

function buildDefaults(
  editing: PermissionNode | null,
  parentId: string | null
): PermissionFormValues {
  return {
    parent_id: parentId ?? ROOT_PARENT_VALUE,
    code: editing?.code ?? '',
    name: editing?.name ?? '',
    type: editing?.type ?? (parentId ? 'button' : 'menu'),
    path: editing?.path ?? '',
    icon: editing?.icon || NO_ICON_VALUE,
    sort_order: String(editing?.sort_order ?? 0),
    status: editing?.status ?? 'active',
  }
}

export function PermissionFormSheet({
  open,
  onOpenChange,
  editing,
  parentId,
  tree,
  isPending,
  onCreate,
  onUpdate,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing: PermissionNode | null
  parentId: string | null
  tree: PermissionNode[]
  isPending: boolean
  onCreate: (body: {
    parent_id?: string | null
    code: string
    name: string
    type: 'menu' | 'button' | 'api'
    path?: string
    icon?: string
    sort_order?: number
    status?: string
  }) => void
  onUpdate: (
    id: string,
    body: {
      parent_id?: string | null
      name: string
      type: 'menu' | 'button' | 'api'
      path?: string
      icon?: string
      sort_order?: number
      status: string
    }
  ) => void
}) {
  const { t } = useTranslation()
  const isEditing = !!editing
  const formSchema = useMemo(
    () => permissionSchema(t, isEditing),
    [t, isEditing]
  )
  const parentTree = useMemo(
    () => pruneExcludedSubtree(tree, editing?.id),
    [tree, editing?.id]
  )
  const iconOptions = useMemo(() => {
    const existingIcon = editing?.icon?.trim()
    if (existingIcon && !MENU_ICON_MAP[existingIcon]) {
      return [existingIcon, ...MENU_ICON_NAMES]
    }
    return MENU_ICON_NAMES
  }, [editing?.icon])

  const form = useForm<PermissionFormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: buildDefaults(editing, parentId),
  })

  useEffect(() => {
    if (open) {
      form.reset(buildDefaults(editing, parentId))
    }
  }, [open, editing, parentId, form])

  const selectedParentId = useWatch({
    control: form.control,
    name: 'parent_id',
  })
  const selectedParentNode = useMemo(
    () =>
      findNodeById(
        tree,
        selectedParentId === ROOT_PARENT_VALUE ? null : selectedParentId
      ),
    [tree, selectedParentId]
  )

  const handleSave = (values: PermissionFormValues) => {
    const resolvedParentId =
      values.parent_id === ROOT_PARENT_VALUE ? null : values.parent_id
    const resolvedIcon = values.icon === NO_ICON_VALUE ? '' : values.icon.trim()
    const resolvedSortOrder =
      values.sort_order.trim() === '' ? 0 : Number(values.sort_order.trim())

    if (editing) {
      onUpdate(editing.id, {
        parent_id: resolvedParentId,
        name: values.name.trim(),
        type: values.type,
        path: values.path.trim(),
        icon: resolvedIcon,
        sort_order: resolvedSortOrder,
        status: editing.is_system ? editing.status : values.status,
      })
    } else {
      onCreate({
        parent_id: resolvedParentId,
        code: values.code.trim().toLowerCase(),
        name: values.name.trim(),
        type: values.type,
        path: values.path.trim(),
        icon: resolvedIcon,
        sort_order: resolvedSortOrder,
        status: values.status,
      })
    }
  }

  const title = editing
    ? t('system.permissions.editTitle', { name: editing.name })
    : selectedParentNode
      ? t('system.permissions.createChildTitle', {
          parent: selectedParentNode.name,
        })
      : t('system.permissions.createTitle')

  const description = editing
    ? t('system.permissions.editDesc')
    : t('system.permissions.createDesc')

  return (
    <Sheet
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && isPending) return
        onOpenChange(nextOpen)
      }}
    >
      <SheetContent className='flex flex-col gap-0 sm:max-w-lg'>
        <SheetHeader className='border-b text-start'>
          <SheetTitle>{title}</SheetTitle>
          <SheetDescription>{description}</SheetDescription>
        </SheetHeader>
        <Form {...form}>
          <form
            id='permission-form'
            onSubmit={form.handleSubmit(handleSave)}
            className='flex-1 space-y-4 overflow-y-auto px-4 py-4'
            noValidate
          >
            <FormField
              control={form.control}
              name='parent_id'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.permissions.parent')}</FormLabel>
                  <FormControl>
                    <ParentNodePicker
                      value={field.value}
                      onChange={field.onChange}
                      tree={parentTree}
                      rootLabel={t('system.permissions.rootNode')}
                      searchPlaceholder={t(
                        'system.permissions.searchPlaceholder'
                      )}
                      emptyText={t('table.noResultsFound')}
                      expandLabel={(name) =>
                        t('system.permissions.expandNode', { name })
                      }
                      collapseLabel={(name) =>
                        t('system.permissions.collapseNode', { name })
                      }
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='code'
              render={({ field }) => (
                <FormItem>
                  <FormLabel className='gap-1'>
                    {t('system.permissions.code')}
                    {!isEditing && (
                      <span aria-hidden='true' className='text-destructive'>
                        *
                      </span>
                    )}
                  </FormLabel>
                  <FormControl>
                    <Input
                      autoComplete='off'
                      readOnly={isEditing}
                      aria-readonly={isEditing || undefined}
                      placeholder={
                        isEditing
                          ? undefined
                          : t('system.permissions.codePlaceholder')
                      }
                      className={
                        isEditing
                          ? 'bg-muted/50 font-mono text-muted-foreground'
                          : 'font-mono'
                      }
                      {...field}
                    />
                  </FormControl>
                  {isEditing && (
                    <FormDescription>
                      {t('system.permissions.codeReadonlyHint')}
                    </FormDescription>
                  )}
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel className='gap-1'>
                    {t('system.permissions.name')}
                    <span aria-hidden='true' className='text-destructive'>
                      *
                    </span>
                  </FormLabel>
                  <FormControl>
                    <Input autoComplete='off' {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='type'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.permissions.type')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger className='w-full'>
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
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
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='sort_order'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.permissions.sort')}</FormLabel>
                  <FormControl>
                    <Input
                      type='text'
                      inputMode='numeric'
                      autoComplete='off'
                      className='tabular-nums'
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='path'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.permissions.path')}</FormLabel>
                  <FormControl>
                    <Input
                      autoComplete='off'
                      className='font-mono'
                      placeholder={t('system.permissions.pathPlaceholder')}
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='icon'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.permissions.icon')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger className='w-full'>
                        <SelectValue
                          placeholder={t('system.permissions.iconPlaceholder')}
                        />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent className='max-h-60'>
                      <SelectItem value={NO_ICON_VALUE}>
                        {t('system.permissions.iconNone')}
                      </SelectItem>
                      {iconOptions.map((iconName) => {
                        const IconComp = MENU_ICON_MAP[iconName]
                        return (
                          <SelectItem key={iconName} value={iconName}>
                            <span className='inline-flex items-center gap-2'>
                              {IconComp && (
                                <IconComp
                                  aria-hidden='true'
                                  className='h-4 w-4 text-muted-foreground'
                                />
                              )}
                              <span>{iconName}</span>
                            </span>
                          </SelectItem>
                        )
                      })}
                    </SelectContent>
                  </Select>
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
                    disabled={editing?.is_system}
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
                  {editing?.is_system && (
                    <FormDescription>
                      {t('system.permissions.systemStatusLocked')}
                    </FormDescription>
                  )}
                  <FormMessage />
                </FormItem>
              )}
            />
          </form>
        </Form>

        <SheetFooter className='flex-row justify-end gap-2 border-t'>
          <Button
            type='button'
            variant='outline'
            disabled={isPending}
            onClick={() => onOpenChange(false)}
          >
            {t('system.common.cancel')}
          </Button>
          <Button type='submit' form='permission-form' disabled={isPending}>
            {isPending && (
              <Loader2 aria-hidden='true' className='h-4 w-4 animate-spin' />
            )}
            {isPending
              ? t('system.permissions.saving')
              : t('system.common.save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
