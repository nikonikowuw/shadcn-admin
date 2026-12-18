import { useEffect, useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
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
import type { PermissionNode } from '../../api'

const ROOT_PARENT_VALUE = '__root__'

interface ParentOption {
  id: string
  label: string
}

function flattenParentOptions(
  nodes: PermissionNode[],
  excludedId?: string,
  depth = 0
): ParentOption[] {
  const options: ParentOption[] = []
  for (const node of nodes) {
    if (node.id === excludedId) continue
    const prefix = depth > 0 ? `${'— '.repeat(depth)}` : ''
    options.push({
      id: node.id,
      label: `${prefix}${node.name} (${node.code})`,
    })
    if (node.children.length > 0) {
      options.push(
        ...flattenParentOptions(node.children, excludedId, depth + 1)
      )
    }
  }
  return options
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
    icon: editing?.icon ?? '',
    sort_order: String(editing?.sort_order ?? 0),
    status: editing?.status ?? 'active',
  }
}

export function PermissionFormDialog({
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
  const parentOptions = useMemo(
    () => flattenParentOptions(tree, editing?.id),
    [tree, editing?.id]
  )
  const parentNode = useMemo(
    () => findNodeById(tree, parentId),
    [tree, parentId]
  )

  const form = useForm<PermissionFormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: buildDefaults(editing, parentId),
  })

  useEffect(() => {
    if (open) {
      form.reset(buildDefaults(editing, parentId))
    }
  }, [open, editing, parentId, form])

  const handleSave = (values: PermissionFormValues) => {
    const resolvedParentId =
      values.parent_id === ROOT_PARENT_VALUE ? null : values.parent_id
    const resolvedSortOrder =
      values.sort_order.trim() === '' ? 0 : Number(values.sort_order.trim())

    if (editing) {
      onUpdate(editing.id, {
        parent_id: resolvedParentId,
        name: values.name.trim(),
        type: values.type,
        path: values.path.trim(),
        icon: values.icon.trim(),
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
        icon: values.icon.trim(),
        sort_order: resolvedSortOrder,
        status: values.status,
      })
    }
  }

  const title = editing
    ? t('system.permissions.editTitle', { name: editing.name })
    : parentNode
      ? t('system.permissions.createChildTitle', { parent: parentNode.name })
      : t('system.permissions.createTitle')

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit(handleSave)}
            className='grid gap-3 py-2'
            noValidate
          >
            <FormField
              control={form.control}
              name='parent_id'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.permissions.parent')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger className='w-full'>
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      <SelectItem value={ROOT_PARENT_VALUE}>
                        {t('system.permissions.rootNode')}
                      </SelectItem>
                      {parentOptions.map((option) => (
                        <SelectItem key={option.id} value={option.id}>
                          {option.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  <FormMessage />
                </FormItem>
              )}
            />

            {!editing && (
              <FormField
                control={form.control}
                name='code'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('system.permissions.code')}</FormLabel>
                    <FormControl>
                      <Input
                        placeholder={t('system.permissions.codePlaceholder')}
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            )}

            <FormField
              control={form.control}
              name='name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.permissions.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <div className='grid grid-cols-2 gap-3'>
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
                      <Input type='number' step={1} {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>

            <FormField
              control={form.control}
              name='path'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.permissions.path')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t('system.permissions.pathPlaceholder')}
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <div className='grid grid-cols-2 gap-3'>
              <FormField
                control={form.control}
                name='icon'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('system.permissions.icon')}</FormLabel>
                    <FormControl>
                      <Input
                        placeholder={t('system.permissions.iconPlaceholder')}
                        {...field}
                      />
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
            </div>

            <DialogFooter>
              <Button
                type='button'
                variant='outline'
                onClick={() => onOpenChange(false)}
              >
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
