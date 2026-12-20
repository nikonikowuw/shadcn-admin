import { useEffect, useMemo, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import type { TFunction } from 'i18next'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import {
  type PasswordPolicyValues,
  applyPasswordPolicyIssues,
  resolvePasswordPolicy,
} from '@/hooks/use-public-configs'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Form,
  FormControl,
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
import { PasswordInput } from '@/components/password-input'
import type { RoleItem, UserItem } from '../../api'

function createUserSchema(t: TFunction, passwordPolicy: PasswordPolicyValues) {
  const passwordMinLength = passwordPolicy.minLength
  return z.object({
    email: z
      .string()
      .trim()
      .min(1, t('system.users.validation.emailRequired'))
      .max(255, t('system.users.validation.emailMax', { max: 255 }))
      .pipe(z.email(t('system.users.validation.emailInvalid'))),
    display_name: z
      .string()
      .trim()
      .min(1, t('system.users.validation.displayNameRequired'))
      .max(100, t('system.users.validation.displayNameMax', { max: 100 })),
    password: z
      .string()
      .min(1, t('system.users.validation.passwordRequired'))
      .refine((value) => Array.from(value).length >= passwordMinLength, {
        message: t('system.users.validation.passwordMin', {
          min: passwordMinLength,
        }),
      })
      .refine((value) => Array.from(value).length <= 72, {
        message: t('system.users.validation.passwordMax', { max: 72 }),
      })
      .superRefine((val, ctx) => {
        applyPasswordPolicyIssues(
          val,
          passwordPolicy,
          (message) => ctx.addIssue({ code: 'custom', message }),
          t
        )
      }),
  })
}

type CreateUserFormValues = z.infer<ReturnType<typeof createUserSchema>>

function editUserSchema(t: TFunction) {
  return z.object({
    display_name: z
      .string()
      .trim()
      .min(1, t('system.users.validation.displayNameRequired'))
      .max(100, t('system.users.validation.displayNameMax', { max: 100 })),
    status: z.enum(['active', 'disabled']),
  })
}

type EditUserFormValues = z.infer<ReturnType<typeof editUserSchema>>

export function CreateUserDialog({
  open,
  onOpenChange,
  isPending,
  passwordMinLength = 8,
  passwordPolicy,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  isPending: boolean
  passwordMinLength?: number
  passwordPolicy?: PasswordPolicyValues
  onSubmit: (body: {
    email: string
    password: string
    display_name: string
  }) => void
}) {
  const { t } = useTranslation()
  const effectivePolicy = useMemo(
    () => resolvePasswordPolicy(passwordPolicy, passwordMinLength),
    [passwordMinLength, passwordPolicy]
  )
  const formSchema = useMemo(
    () => createUserSchema(t, effectivePolicy),
    [t, effectivePolicy]
  )

  const form = useForm<CreateUserFormValues>({
    resolver: zodResolver(formSchema),
    mode: 'onTouched',
    defaultValues: {
      email: '',
      display_name: '',
      password: '',
    },
  })

  // 关闭或创建完成后立即清空表单状态，避免残留明文密码或上次输入
  useEffect(() => {
    if (!open) {
      form.reset({
        email: '',
        display_name: '',
        password: '',
      })
    }
  }, [open, form])

  const handleSubmit = (values: CreateUserFormValues) => {
    onSubmit({
      email: values.email.trim(),
      display_name: values.display_name.trim(),
      password: values.password,
    })
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        // 提交中禁止关闭，避免请求成功前用户误以为已取消
        if (!next && isPending) return
        onOpenChange(next)
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('system.users.createTitle')}</DialogTitle>
          <DialogDescription>{t('system.users.createDesc')}</DialogDescription>
        </DialogHeader>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit(handleSubmit)}
            className='grid gap-4 py-2'
            noValidate
          >
            <FormField
              control={form.control}
              name='email'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.users.email')}</FormLabel>
                  <FormControl>
                    <Input type='email' autoComplete='off' {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='display_name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.users.displayName')}</FormLabel>
                  <FormControl>
                    <Input autoComplete='off' {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='password'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.users.password')}</FormLabel>
                  <FormControl>
                    <PasswordInput autoComplete='new-password' {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <DialogFooter>
              <Button
                type='button'
                variant='outline'
                disabled={isPending}
                onClick={() => onOpenChange(false)}
              >
                {t('system.common.cancel')}
              </Button>
              <Button
                type='submit'
                disabled={isPending}
                // 阻止提交按钮在 mousedown 阶段提前抢走焦点，避免 onBlur 错误文案撑开表单导致按钮位移、吞掉本次 click
                onMouseDown={(e) => e.preventDefault()}
              >
                {isPending ? (
                  <Loader2
                    className='me-1.5 h-4 w-4 animate-spin'
                    aria-hidden='true'
                  />
                ) : null}
                {t('system.common.create')}
              </Button>
            </DialogFooter>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  )
}

export function EditUserDialog({
  user,
  isSelf = false,
  onClose,
  isPending,
  onSubmit,
}: {
  user: UserItem | null
  isSelf?: boolean
  onClose: () => void
  isPending: boolean
  onSubmit: (id: string, body: { display_name: string; status: string }) => void
}) {
  const { t } = useTranslation()
  const formSchema = useMemo(() => editUserSchema(t), [t])

  const form = useForm<EditUserFormValues>({
    resolver: zodResolver(formSchema),
    mode: 'onTouched',
    defaultValues: {
      display_name: user?.display_name ?? '',
      status: user?.status ?? 'active',
    },
  })

  const handleSubmit = (values: EditUserFormValues) => {
    if (!user) return
    onSubmit(user.id, {
      display_name: values.display_name.trim(),
      status: values.status,
    })
  }

  return (
    <Dialog
      open={!!user}
      onOpenChange={(open) => {
        if (!open && !isPending) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('system.users.editTitle')}</DialogTitle>
          <DialogDescription>{t('system.users.editDesc')}</DialogDescription>
        </DialogHeader>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit(handleSubmit)}
            className='grid gap-4 py-2'
            noValidate
          >
            <FormField
              control={form.control}
              name='display_name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.users.displayName')}</FormLabel>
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
                    disabled={isSelf}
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
                  {isSelf ? (
                    <p className='text-xs text-muted-foreground'>
                      {t('system.users.cannotDisableSelf')}
                    </p>
                  ) : null}
                  <FormMessage />
                </FormItem>
              )}
            />
            <DialogFooter>
              <Button
                type='button'
                variant='outline'
                disabled={isPending}
                onClick={onClose}
              >
                {t('system.common.cancel')}
              </Button>
              <Button
                type='submit'
                disabled={isPending}
                // 阻止提交按钮在 mousedown 阶段提前抢走焦点，避免 onBlur 错误文案撑开表单导致按钮位移、吞掉本次 click
                onMouseDown={(e) => e.preventDefault()}
              >
                {isPending ? (
                  <Loader2
                    className='me-1.5 h-4 w-4 animate-spin'
                    aria-hidden='true'
                  />
                ) : null}
                {t('system.common.save')}
              </Button>
            </DialogFooter>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  )
}

export function AssignUserRolesDialog({
  user,
  roles,
  initialRoleIds,
  isLoading,
  rolesError,
  rolesDenied,
  userRolesError,
  onClose,
  isPending,
  onSave,
}: {
  user: UserItem | null
  roles: RoleItem[]
  initialRoleIds?: string[]
  isLoading: boolean
  rolesError: boolean
  rolesDenied: boolean
  userRolesError: boolean
  onClose: () => void
  isPending: boolean
  onSave: (userId: string, roleIds: string[]) => void
}) {
  const { t } = useTranslation()
  // 使用局部草稿态隔离用户切换前的未加载状态，避免将上一个用户的角色或空数组误写入当前用户
  const [draftRoleIds, setDraftRoleIds] = useState<string[] | null>(null)
  const selectedRoleIds = useMemo(
    () => draftRoleIds ?? initialRoleIds ?? [],
    [draftRoleIds, initialRoleIds]
  )

  const errorMessage = rolesDenied
    ? t('system.users.loadRolesListError')
    : rolesError
      ? t('system.users.loadRolesOptionsError')
      : userRolesError
        ? t('system.users.loadRolesError')
        : null

  // 仅当选择与已加载的初始角色不一致时才允许保存，避免无意义 PUT
  const isDirty = useMemo(() => {
    if (initialRoleIds === undefined) return false
    if (initialRoleIds.length !== selectedRoleIds.length) return true
    const initial = new Set(initialRoleIds)
    return selectedRoleIds.some((id) => !initial.has(id))
  }, [initialRoleIds, selectedRoleIds])

  const canSave =
    !isPending &&
    !isLoading &&
    !errorMessage &&
    initialRoleIds !== undefined &&
    isDirty

  return (
    <Dialog
      open={!!user}
      onOpenChange={(open) => {
        if (!open && !isPending) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {t('system.users.assignRoles')} — {user?.email}
          </DialogTitle>
          <DialogDescription>
            {t('system.users.assignDesc', { email: user?.email ?? '' })}
          </DialogDescription>
        </DialogHeader>
        <div className='grid max-h-72 gap-2 overflow-y-auto py-2'>
          {isLoading ? (
            <p className='py-6 text-center text-sm text-muted-foreground'>
              {t('system.common.loading')}
            </p>
          ) : errorMessage ? (
            <p className='py-6 text-center text-sm text-destructive'>
              {errorMessage}
            </p>
          ) : roles.length === 0 ? (
            <p className='py-6 text-center text-sm text-muted-foreground'>
              {t('system.users.noRoles')}
            </p>
          ) : (
            roles.map((role) => {
              const checked = selectedRoleIds.includes(role.id)
              const disabledRole = role.status === 'disabled'
              // 禁用角色不可新分配；若历史上已分配则保留可取消勾选，避免无法清理
              const checkboxDisabled = disabledRole && !checked
              return (
                <label
                  key={role.id}
                  className={cn(
                    'flex cursor-pointer items-center gap-2 rounded-md border p-2',
                    checkboxDisabled && 'cursor-not-allowed opacity-60'
                  )}
                >
                  <Checkbox
                    aria-label={role.name}
                    checked={checked}
                    disabled={checkboxDisabled}
                    onCheckedChange={(val) =>
                      setDraftRoleIds(
                        val
                          ? [...selectedRoleIds, role.id]
                          : selectedRoleIds.filter((id) => id !== role.id)
                      )
                    }
                  />
                  <div className='min-w-0 flex-1'>
                    <div className='flex items-center gap-2 text-sm font-medium'>
                      <span className='truncate'>{role.name}</span>
                      {disabledRole ? (
                        <Badge
                          variant='outline'
                          className='border-rose-500/25 bg-rose-500/10 text-rose-700 dark:text-rose-300'
                        >
                          {t('system.common.disabled')}
                        </Badge>
                      ) : null}
                    </div>
                    <div className='text-xs text-muted-foreground'>
                      {role.code}
                    </div>
                    {role.description ? (
                      <div className='text-xs text-muted-foreground'>
                        {role.description}
                      </div>
                    ) : null}
                  </div>
                </label>
              )
            })
          )}
        </div>
        <DialogFooter>
          <Button
            type='button'
            variant='outline'
            disabled={isPending}
            onClick={onClose}
          >
            {t('system.common.cancel')}
          </Button>
          <Button
            type='button'
            disabled={!canSave}
            onClick={() => user && onSave(user.id, selectedRoleIds)}
          >
            {isPending ? (
              <Loader2
                className='me-1.5 h-4 w-4 animate-spin'
                aria-hidden='true'
              />
            ) : null}
            {t('system.users.saveRoles')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function resetPasswordSchema(
  t: TFunction,
  passwordPolicy: PasswordPolicyValues
) {
  const passwordMinLength = passwordPolicy.minLength
  return z
    .object({
      new_password: z
        .string()
        .min(1, t('system.users.validation.passwordRequired'))
        .refine((value) => Array.from(value).length >= passwordMinLength, {
          message: t('system.users.validation.passwordMin', {
            min: passwordMinLength,
          }),
        })
        .refine((value) => Array.from(value).length <= 72, {
          message: t('system.users.validation.passwordMax', { max: 72 }),
        })
        .superRefine((val, ctx) => {
          applyPasswordPolicyIssues(
            val,
            passwordPolicy,
            (message) => ctx.addIssue({ code: 'custom', message }),
            t
          )
        }),
      confirm_password: z
        .string()
        .min(1, t('system.users.validation.confirmPasswordRequired')),
    })
    .refine((data) => data.new_password === data.confirm_password, {
      message: t('system.users.validation.passwordMismatch'),
      path: ['confirm_password'],
    })
}

type ResetPasswordFormValues = z.infer<ReturnType<typeof resetPasswordSchema>>

export function ResetPasswordDialog({
  user,
  onClose,
  isPending,
  passwordMinLength = 8,
  passwordPolicy,
  onSubmit,
}: {
  user: UserItem | null
  onClose: () => void
  isPending: boolean
  passwordMinLength?: number
  passwordPolicy?: PasswordPolicyValues
  onSubmit: (id: string, body: { new_password: string }) => void
}) {
  const { t } = useTranslation()
  const effectivePolicy = useMemo(
    () => resolvePasswordPolicy(passwordPolicy, passwordMinLength),
    [passwordMinLength, passwordPolicy]
  )
  const schema = useMemo(
    () => resetPasswordSchema(t, effectivePolicy),
    [t, effectivePolicy]
  )

  const form = useForm<ResetPasswordFormValues>({
    resolver: zodResolver(schema),
    mode: 'onTouched',
    defaultValues: {
      new_password: '',
      confirm_password: '',
    },
  })

  // 关闭后清空两份明文密码，避免残留在组件状态中
  useEffect(() => {
    if (!user) {
      form.reset({
        new_password: '',
        confirm_password: '',
      })
    }
  }, [user, form])

  return (
    <Dialog
      open={!!user}
      onOpenChange={(open) => {
        if (!open && !isPending) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('system.users.resetPasswordTitle')}</DialogTitle>
          <DialogDescription>
            {t('system.users.resetPasswordDesc', {
              email: user?.email ?? '',
            })}
          </DialogDescription>
        </DialogHeader>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit((data) => {
              if (!user) return
              onSubmit(user.id, { new_password: data.new_password })
            })}
            className='grid gap-4 py-2'
            noValidate
          >
            <FormField
              control={form.control}
              name='new_password'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.users.newPassword')}</FormLabel>
                  <FormControl>
                    <PasswordInput
                      autoComplete='new-password'
                      placeholder='********'
                      {...field}
                      onChange={(e) => {
                        field.onChange(e)
                        // confirm_password 已触碰时，修改 new_password 后需同步重校验，确保失配提示实时更新/消除
                        if (form.getFieldState('confirm_password').isTouched) {
                          void form.trigger('confirm_password')
                        }
                      }}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='confirm_password'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('system.users.confirmPassword')}</FormLabel>
                  <FormControl>
                    <PasswordInput
                      autoComplete='new-password'
                      placeholder='********'
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <DialogFooter>
              <Button
                type='button'
                variant='outline'
                disabled={isPending}
                onClick={onClose}
              >
                {t('system.common.cancel')}
              </Button>
              <Button
                type='submit'
                disabled={isPending}
                // 阻止提交按钮在 mousedown 阶段提前抢走焦点，避免 onBlur 错误文案撑开表单导致按钮位移、吞掉本次 click
                onMouseDown={(e) => e.preventDefault()}
              >
                {isPending ? (
                  <Loader2
                    className='me-1.5 h-4 w-4 animate-spin'
                    aria-hidden='true'
                  />
                ) : null}
                {t('system.users.resetPasswordBtn')}
              </Button>
            </DialogFooter>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  )
}
