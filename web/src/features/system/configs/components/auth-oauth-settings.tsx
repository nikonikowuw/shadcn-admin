import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  Copy,
  Loader2,
  Pencil,
  Plus,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { PUBLIC_CONFIGS_QUERY_KEY } from '@/hooks/use-public-configs'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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
import { Switch } from '@/components/ui/switch'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { OAuthProviderIcon } from '@/components/oauth-provider-icon'
import { usePermission } from '@/components/permission-guard'
import {
  OAUTH_ADMIN_QUERY_KEY,
  type OAuthProviderAdminItem,
  type OAuthProviderType,
  oauthAdminApi,
} from '../../oauth-api'
import { type SysConfigItem, sysconfigApi } from '../../sysconfig-api'

const KEY_PATTERN = /^[a-z0-9][a-z0-9_-]{0,62}$/
const DEFAULT_GITHUB_SCOPES = 'read:user, user:email'
const DEFAULT_OIDC_SCOPES = 'openid, email, profile'

function defaultScopesForType(type: OAuthProviderType): string {
  return type === 'github' ? DEFAULT_GITHUB_SCOPES : DEFAULT_OIDC_SCOPES
}

function isValidHttpUrl(raw: string): boolean {
  try {
    const u = new URL(raw)
    return u.protocol === 'http:' || u.protocol === 'https:'
  } catch {
    return false
  }
}

function fullCallbackUrl(callbackUrl: string, baseUrl?: string): string {
  if (callbackUrl.startsWith('http://') || callbackUrl.startsWith('https://')) {
    return callbackUrl
  }
  const normalizedBase = (baseUrl || window.location.origin).replace(/\/+$/, '')
  return `${normalizedBase}${callbackUrl}`
}

async function copyToClipboard(
  text: string,
  successMessage: string,
  errorMessage: string
) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(successMessage)
  } catch {
    toast.error(errorMessage, { description: text })
  }
}

type ProviderField =
  | 'providerKey'
  | 'displayName'
  | 'sortOrder'
  | 'clientId'
  | 'issuerUrl'
  | 'redirectUrl'
type ProviderErrors = Partial<Record<ProviderField, string>>

interface ProviderDialogProps {
  open: boolean
  mode: 'create' | 'edit'
  initial?: OAuthProviderAdminItem | null
  callbackBaseUrl?: string
  isPending: boolean
  onClose: () => void
  onSubmit: (
    providerKey: string,
    payload: {
      type: OAuthProviderType
      display_name: string
      enabled: boolean
      client_id: string
      client_secret?: string
      clear_secret?: boolean
      issuer_url?: string
      redirect_url?: string
      scopes?: string[]
      sort_order?: number
    }
  ) => void
}

function OAuthProviderDialog({
  open,
  mode,
  initial,
  callbackBaseUrl,
  isPending,
  onClose,
  onSubmit,
}: ProviderDialogProps) {
  const { t } = useTranslation()
  const isEdit = mode === 'edit' && !!initial

  const [providerKey, setProviderKey] = useState(initial?.id ?? '')
  const [type, setType] = useState<OAuthProviderType>(initial?.type ?? 'oidc')
  const [displayName, setDisplayName] = useState(initial?.display_name ?? '')
  const [enabled, setEnabled] = useState(initial?.enabled ?? false)
  const [clientId, setClientId] = useState(initial?.client_id ?? '')
  const [clientSecret, setClientSecret] = useState('')
  const [issuerUrl, setIssuerUrl] = useState(initial?.issuer_url ?? '')
  const [redirectUrl, setRedirectUrl] = useState(initial?.redirect_url ?? '')
  const [scopesText, setScopesText] = useState(
    initial?.scopes ? initial.scopes.join(', ') : defaultScopesForType(type)
  )
  const [sortOrder, setSortOrder] = useState(String(initial?.sort_order ?? 30))
  const [touched, setTouched] = useState<
    Partial<Record<ProviderField, boolean>>
  >({})
  const [errors, setErrors] = useState<ProviderErrors>({})

  const effectiveKey = isEdit ? initial.id : providerKey.trim().toLowerCase()
  const previewCallback = isEdit
    ? fullCallbackUrl(initial.callback_url, callbackBaseUrl)
    : fullCallbackUrl(
        redirectUrl.trim() ||
          `/api/v1/auth/oauth/${effectiveKey || '<provider>'}/callback`,
        callbackBaseUrl
      )

  const validate = (vals: {
    providerKey: string
    type: OAuthProviderType
    displayName: string
    enabled: boolean
    clientId: string
    issuerUrl: string
    redirectUrl: string
    sortOrder: string
  }): ProviderErrors => {
    const next: ProviderErrors = {}
    const key = isEdit ? initial.id : vals.providerKey.trim().toLowerCase()
    if (!KEY_PATTERN.test(key)) {
      next.providerKey = t('system.oauth.validation.keyInvalid')
    }
    if (!vals.displayName.trim()) {
      next.displayName = t('system.oauth.validation.displayNameRequired')
    }
    if (vals.enabled && !vals.clientId.trim()) {
      next.clientId = t('system.oauth.validation.clientIdRequired')
    }
    const trimmedIssuer = vals.issuerUrl.trim()
    if (vals.type === 'oidc' && !trimmedIssuer && key !== 'google') {
      next.issuerUrl = t('system.oauth.validation.issuerRequired')
    } else if (trimmedIssuer && !isValidHttpUrl(trimmedIssuer)) {
      next.issuerUrl = t('system.oauth.validation.urlInvalid')
    }
    const trimmedRedirect = vals.redirectUrl.trim()
    if (trimmedRedirect && !isValidHttpUrl(trimmedRedirect)) {
      next.redirectUrl = t('system.oauth.validation.urlInvalid')
    }
    const trimmedOrder = vals.sortOrder.trim()
    if (trimmedOrder && !/^-?\d+$/.test(trimmedOrder)) {
      next.sortOrder = t('system.oauth.validation.sortOrderInvalid')
    }
    return next
  }

  const currentVals = {
    providerKey,
    type,
    displayName,
    enabled,
    clientId,
    issuerUrl,
    redirectUrl,
    sortOrder,
  }

  const revalidateIfTouched = (
    field: ProviderField,
    overrides?: Partial<typeof currentVals>
  ) => {
    if (!touched[field]) return
    const nextErrs = validate({ ...currentVals, ...overrides })
    setErrors((prev) => ({ ...prev, [field]: nextErrs[field] }))
  }

  const handleBlur = (field: ProviderField, rawValue: string) => {
    if (!rawValue.trim()) return
    setTouched((prev) => ({ ...prev, [field]: true }))
    const nextErrs = validate(currentVals)
    setErrors((prev) => ({ ...prev, [field]: nextErrs[field] }))
  }

  const handleTypeChange = (nextType: OAuthProviderType) => {
    const prevDefault = defaultScopesForType(type)
    setType(nextType)
    if (!isEdit && (!scopesText.trim() || scopesText.trim() === prevDefault)) {
      setScopesText(defaultScopesForType(nextType))
    }
    revalidateIfTouched('issuerUrl', { type: nextType })
  }

  function handleSave(e: React.FormEvent) {
    e.preventDefault()
    const nextErrs = validate(currentVals)
    setTouched({
      providerKey: true,
      displayName: true,
      sortOrder: true,
      clientId: true,
      issuerUrl: true,
      redirectUrl: true,
    })
    setErrors(nextErrs)
    if (Object.values(nextErrs).some(Boolean)) return

    const scopes = scopesText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
    const parsedOrder = Number.parseInt(sortOrder.trim(), 10)

    onSubmit(effectiveKey, {
      type,
      display_name: displayName.trim(),
      enabled,
      client_id: clientId.trim(),
      ...(clientSecret.trim() ? { client_secret: clientSecret.trim() } : {}),
      issuer_url: issuerUrl.trim(),
      redirect_url: redirectUrl.trim(),
      scopes,
      sort_order: Number.isFinite(parsedOrder) ? parsedOrder : 30,
    })
  }

  return (
    <Sheet
      open={open}
      onOpenChange={(next) => {
        if (!next && !isPending) onClose()
      }}
    >
      <SheetContent className='flex flex-col gap-0 sm:max-w-lg'>
        <SheetHeader className='border-b text-start'>
          <SheetTitle className='flex items-center gap-2'>
            {isEdit && (
              <OAuthProviderIcon id={initial.id} type={initial.type} />
            )}
            <span>
              {isEdit
                ? t('system.oauth.editTitle', { name: initial.display_name })
                : t('system.oauth.createTitle')}
            </span>
          </SheetTitle>
          <SheetDescription>
            {t('system.oauth.dialogDescription')}
          </SheetDescription>
        </SheetHeader>

        <form
          id='oauth-provider-form'
          noValidate
          onSubmit={handleSave}
          className='flex-1 space-y-4 overflow-y-auto px-4 py-4'
        >
          <div className='grid grid-cols-1 gap-4 sm:grid-cols-2'>
            <div className='grid gap-2'>
              <Label htmlFor='oauth-key'>{t('system.oauth.providerKey')}</Label>
              <Input
                id='oauth-key'
                value={providerKey}
                disabled={isEdit}
                maxLength={63}
                aria-invalid={Boolean(errors.providerKey)}
                aria-describedby={
                  errors.providerKey ? 'oauth-key-error' : undefined
                }
                onChange={(e) => {
                  const val = e.target.value
                  setProviderKey(val)
                  revalidateIfTouched('providerKey', { providerKey: val })
                }}
                onBlur={() => handleBlur('providerKey', providerKey)}
                placeholder='corp_sso'
                className='font-mono'
              />
              {errors.providerKey && (
                <p
                  id='oauth-key-error'
                  role='alert'
                  className='text-xs text-destructive'
                >
                  {errors.providerKey}
                </p>
              )}
            </div>

            <div className='grid gap-2'>
              <Label htmlFor='oauth-type'>{t('system.oauth.type')}</Label>
              <Select
                value={type}
                disabled={isEdit && initial.is_builtin}
                onValueChange={(val) =>
                  handleTypeChange(val as OAuthProviderType)
                }
              >
                <SelectTrigger id='oauth-type' className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='oidc'>OIDC</SelectItem>
                  <SelectItem value='github'>GitHub</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>

          <div className='grid grid-cols-1 gap-4 sm:grid-cols-2'>
            <div className='grid gap-2'>
              <Label htmlFor='oauth-name'>
                {t('system.oauth.displayName')}
              </Label>
              <Input
                id='oauth-name'
                value={displayName}
                aria-invalid={Boolean(errors.displayName)}
                aria-describedby={
                  errors.displayName ? 'oauth-name-error' : undefined
                }
                onChange={(e) => {
                  const val = e.target.value
                  setDisplayName(val)
                  revalidateIfTouched('displayName', { displayName: val })
                }}
                onBlur={() => handleBlur('displayName', displayName)}
                placeholder='Corp SSO'
              />
              {errors.displayName && (
                <p
                  id='oauth-name-error'
                  role='alert'
                  className='text-xs text-destructive'
                >
                  {errors.displayName}
                </p>
              )}
            </div>
            <div className='grid gap-2'>
              <Label htmlFor='oauth-order'>{t('system.oauth.sortOrder')}</Label>
              <Input
                id='oauth-order'
                type='number'
                value={sortOrder}
                aria-invalid={Boolean(errors.sortOrder)}
                aria-describedby={
                  errors.sortOrder ? 'oauth-order-error' : undefined
                }
                onChange={(e) => {
                  const val = e.target.value
                  setSortOrder(val)
                  revalidateIfTouched('sortOrder', { sortOrder: val })
                }}
                onBlur={() => handleBlur('sortOrder', sortOrder)}
              />
              {errors.sortOrder && (
                <p
                  id='oauth-order-error'
                  role='alert'
                  className='text-xs text-destructive'
                >
                  {errors.sortOrder}
                </p>
              )}
            </div>
          </div>

          <div className='flex items-center justify-between gap-4 rounded-md border p-3'>
            <div>
              <Label
                htmlFor='oauth-enabled'
                className='cursor-pointer text-sm font-medium'
              >
                {t('system.oauth.enableProvider')}
              </Label>
              <p className='text-xs text-muted-foreground'>
                {t('system.oauth.enableProviderDesc')}
              </p>
            </div>
            <Switch
              id='oauth-enabled'
              checked={enabled}
              onCheckedChange={(checked) => {
                setEnabled(checked)
                revalidateIfTouched('clientId', { enabled: checked })
              }}
            />
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='oauth-client-id'>
              {t('system.oauth.clientId')}
            </Label>
            <Input
              id='oauth-client-id'
              value={clientId}
              aria-invalid={Boolean(errors.clientId)}
              aria-describedby={
                errors.clientId ? 'oauth-client-id-error' : undefined
              }
              onChange={(e) => {
                const val = e.target.value
                setClientId(val)
                revalidateIfTouched('clientId', { clientId: val })
              }}
              onBlur={() => handleBlur('clientId', clientId)}
              placeholder='Client ID'
            />
            {errors.clientId && (
              <p
                id='oauth-client-id-error'
                role='alert'
                className='text-xs text-destructive'
              >
                {errors.clientId}
              </p>
            )}
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='oauth-client-secret'>
              {t('system.oauth.clientSecret')}
            </Label>
            <Input
              id='oauth-client-secret'
              type='password'
              autoComplete='new-password'
              value={clientSecret}
              onChange={(e) => setClientSecret(e.target.value)}
              placeholder={
                initial?.has_secret
                  ? t('system.oauth.secretKeepPlaceholder', {
                      hint: initial.secret_hint || '••••',
                    })
                  : t('system.oauth.secretEnterPlaceholder')
              }
            />
          </div>

          {type === 'oidc' && (
            <div className='grid gap-2'>
              <Label htmlFor='oauth-issuer'>
                {t('system.oauth.issuerUrl')}
              </Label>
              <Input
                id='oauth-issuer'
                value={issuerUrl}
                aria-invalid={Boolean(errors.issuerUrl)}
                aria-describedby={
                  errors.issuerUrl ? 'oauth-issuer-error' : undefined
                }
                onChange={(e) => {
                  const val = e.target.value
                  setIssuerUrl(val)
                  revalidateIfTouched('issuerUrl', { issuerUrl: val })
                }}
                onBlur={() => handleBlur('issuerUrl', issuerUrl)}
                placeholder='https://accounts.google.com'
              />
              {errors.issuerUrl && (
                <p
                  id='oauth-issuer-error'
                  role='alert'
                  className='text-xs text-destructive'
                >
                  {errors.issuerUrl}
                </p>
              )}
            </div>
          )}

          <div className='grid gap-2'>
            <Label htmlFor='oauth-redirect'>
              {t('system.oauth.redirectUrl')}
            </Label>
            <Input
              id='oauth-redirect'
              value={redirectUrl}
              aria-invalid={Boolean(errors.redirectUrl)}
              aria-describedby={
                errors.redirectUrl ? 'oauth-redirect-error' : undefined
              }
              onChange={(e) => {
                const val = e.target.value
                setRedirectUrl(val)
                revalidateIfTouched('redirectUrl', { redirectUrl: val })
              }}
              onBlur={() => handleBlur('redirectUrl', redirectUrl)}
              placeholder={t('system.oauth.redirectUrlPlaceholder')}
            />
            {errors.redirectUrl && (
              <p
                id='oauth-redirect-error'
                role='alert'
                className='text-xs text-destructive'
              >
                {errors.redirectUrl}
              </p>
            )}
            <div className='flex items-center gap-2 rounded-md bg-muted px-2.5 py-1.5 text-xs'>
              <span className='truncate font-mono text-muted-foreground'>
                {previewCallback}
              </span>
              <Button
                type='button'
                variant='ghost'
                size='icon'
                aria-label={t('system.oauth.copyCallbackAria')}
                className='ms-auto h-6 w-6 shrink-0'
                onClick={() =>
                  void copyToClipboard(
                    previewCallback,
                    t('system.oauth.callbackCopied'),
                    t('system.oauth.copyFailed')
                  )
                }
              >
                <Copy className='h-3.5 w-3.5' aria-hidden='true' />
              </Button>
            </div>
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='oauth-scopes'>{t('system.oauth.scopes')}</Label>
            <Input
              id='oauth-scopes'
              value={scopesText}
              onChange={(e) => setScopesText(e.target.value)}
              placeholder={defaultScopesForType(type)}
            />
          </div>
        </form>

        <SheetFooter className='flex-row justify-end gap-2 border-t'>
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
            form='oauth-provider-form'
            disabled={isPending}
            onMouseDown={(e) => e.preventDefault()}
          >
            {isPending && (
              <Loader2
                className='me-1.5 h-4 w-4 animate-spin'
                aria-hidden='true'
              />
            )}
            {t('system.common.save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}

interface AuthOAuthSettingsProps {
  configs: SysConfigItem[]
  configsLoading?: boolean
  configsError?: boolean
  onRetryConfigs?: () => void
  queryEnabled?: boolean
}

export function AuthOAuthSettings({
  configs,
  configsLoading = false,
  configsError = false,
  onRetryConfigs,
  queryEnabled = true,
}: AuthOAuthSettingsProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canUpdate = usePermission('config:update')
  const configsBlocked = configsLoading || configsError

  const [createOpen, setCreateOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<OAuthProviderAdminItem | null>(
    null
  )
  const [deleteTarget, setDeleteTarget] =
    useState<OAuthProviderAdminItem | null>(null)

  const oauthQuery = useQuery({
    queryKey: OAUTH_ADMIN_QUERY_KEY,
    queryFn: oauthAdminApi.listProviders,
    enabled: queryEnabled,
  })

  const regConfig = configs.find(
    (c) => c.key.toLowerCase() === 'feature.registration_enabled'
  )
  const oauthConfig = configs.find(
    (c) => c.key.toLowerCase() === 'feature.oauth_enabled'
  )
  const registrationEnabled =
    (regConfig?.value ?? 'true').trim().toLowerCase() === 'true'
  const oauthEnabled =
    oauthQuery.data?.oauth_enabled ??
    (oauthConfig?.value ?? 'false').trim().toLowerCase() === 'true'

  const toggleConfigMutation = useMutation({
    mutationFn: async ({
      key,
      existing,
      enabled,
      description,
    }: {
      key: string
      existing?: SysConfigItem
      enabled: boolean
      description: string
    }) => {
      if (existing) {
        return sysconfigApi.updateConfig(existing.id, {
          value: String(enabled),
          value_type: 'boolean',
          group_name: existing.group_name,
          description: existing.description,
          is_public: existing.is_public,
        })
      }
      return sysconfigApi.createConfig({
        key,
        value: String(enabled),
        value_type: 'boolean',
        group_name: 'feature',
        description,
        is_public: true,
      })
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['system-configs'] })
      void queryClient.invalidateQueries({ queryKey: PUBLIC_CONFIGS_QUERY_KEY })
      void queryClient.invalidateQueries({ queryKey: OAUTH_ADMIN_QUERY_KEY })
      void queryClient.invalidateQueries({
        queryKey: ['auth', 'oauth-providers'],
      })
      toast.success(t('system.configs.updated'))
    },
  })

  const upsertProviderMutation = useMutation({
    mutationFn: ({
      providerKey,
      payload,
    }: {
      providerKey: string
      payload: Parameters<typeof oauthAdminApi.upsertProvider>[1]
    }) => oauthAdminApi.upsertProvider(providerKey, payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: OAUTH_ADMIN_QUERY_KEY })
      void queryClient.invalidateQueries({
        queryKey: ['auth', 'oauth-providers'],
      })
      setCreateOpen(false)
      setEditTarget(null)
      toast.success(t('system.oauth.saved'))
    },
  })

  const deleteProviderMutation = useMutation({
    mutationFn: (providerKey: string) =>
      oauthAdminApi.deleteProvider(providerKey),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: OAUTH_ADMIN_QUERY_KEY })
      void queryClient.invalidateQueries({
        queryKey: ['auth', 'oauth-providers'],
      })
      setDeleteTarget(null)
      toast.success(t('system.oauth.deleted'))
    },
  })

  const providers = oauthQuery.data?.items ?? []
  const callbackBaseUrl = oauthQuery.data?.callback_base_url

  return (
    <div className='grid gap-6'>
      {configsError && (
        <div
          role='alert'
          className='flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive'
        >
          <span>{t('system.configs.loadError')}</span>
          {onRetryConfigs && (
            <Button size='sm' variant='outline' onClick={onRetryConfigs}>
              {t('system.configs.retry')}
            </Button>
          )}
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle>{t('system.oauth.accessTitle')}</CardTitle>
          <CardDescription>
            {t('system.oauth.accessDescription')}
          </CardDescription>
        </CardHeader>
        <CardContent className='grid gap-4'>
          <div className='flex items-center justify-between gap-4 rounded-md border p-4'>
            <div className='space-y-0.5'>
              <Label
                htmlFor='oauth-registration-switch'
                className='cursor-pointer text-sm font-medium'
              >
                {t('system.oauth.registrationSwitch')}
              </Label>
              <p className='text-xs text-muted-foreground'>
                {t('system.oauth.registrationSwitchDesc')}
              </p>
            </div>
            <Switch
              id='oauth-registration-switch'
              checked={registrationEnabled}
              disabled={
                !canUpdate || configsBlocked || toggleConfigMutation.isPending
              }
              onCheckedChange={(checked) =>
                toggleConfigMutation.mutate({
                  key: 'feature.registration_enabled',
                  existing: regConfig,
                  enabled: checked,
                  description: 'Feature switch for self-service registration',
                })
              }
            />
          </div>

          <div className='flex items-center justify-between gap-4 rounded-md border p-4'>
            <div className='space-y-0.5'>
              <Label
                htmlFor='oauth-global-switch'
                className='cursor-pointer text-sm font-medium'
              >
                {t('system.oauth.oauthSwitch')}
              </Label>
              <p className='text-xs text-muted-foreground'>
                {t('system.oauth.oauthSwitchDesc')}
              </p>
            </div>
            <Switch
              id='oauth-global-switch'
              checked={oauthEnabled}
              disabled={
                !canUpdate || configsBlocked || toggleConfigMutation.isPending
              }
              onCheckedChange={(checked) =>
                toggleConfigMutation.mutate({
                  key: 'feature.oauth_enabled',
                  existing: oauthConfig,
                  enabled: checked,
                  description:
                    'Global switch for third-party OAuth/OIDC sign-in',
                })
              }
            />
          </div>

          {oauthQuery.data && !oauthQuery.data.encryption_configured && (
            <Alert variant='destructive'>
              <AlertTriangle className='h-4 w-4' aria-hidden='true' />
              <AlertTitle>
                {t('system.oauth.encryptionMissingTitle')}
              </AlertTitle>
              <AlertDescription>
                {t('system.oauth.encryptionMissingDesc')}
              </AlertDescription>
            </Alert>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t('system.oauth.providersTitle')}</CardTitle>
          <CardDescription>
            {t('system.oauth.providersDescription')}
          </CardDescription>
          {canUpdate && (
            <CardAction>
              <Button size='sm' onClick={() => setCreateOpen(true)}>
                <Plus className='me-1 h-4 w-4' aria-hidden='true' />
                {t('system.oauth.addProvider')}
              </Button>
            </CardAction>
          )}
        </CardHeader>
        <CardContent className='grid gap-3'>
          {oauthQuery.isLoading ? (
            <p className='py-6 text-center text-sm text-muted-foreground'>
              {t('system.common.loading')}
            </p>
          ) : oauthQuery.isError ? (
            <div className='flex flex-col items-center gap-2 py-6'>
              <p className='text-sm text-destructive'>
                {t('system.oauth.loadError')}
              </p>
              <Button
                size='sm'
                variant='outline'
                onClick={() => void oauthQuery.refetch()}
              >
                {t('system.oauth.retry')}
              </Button>
            </div>
          ) : providers.length === 0 ? (
            <p className='py-6 text-center text-sm text-muted-foreground'>
              {t('system.oauth.empty')}
            </p>
          ) : (
            providers.map((item) => {
              const callback = fullCallbackUrl(
                item.callback_url,
                callbackBaseUrl
              )
              const hasRequiredIssuer =
                item.type !== 'oidc' ||
                item.id === 'google' ||
                Boolean(item.issuer_url.trim())
              const isComplete =
                Boolean(item.client_id.trim()) &&
                item.has_secret &&
                hasRequiredIssuer
              const canQuickToggle = canUpdate && (item.enabled || isComplete)
              return (
                <div
                  key={item.id}
                  className='flex flex-col gap-3 rounded-md border p-4 sm:flex-row sm:items-center sm:justify-between'
                >
                  <div className='min-w-0 space-y-1'>
                    <div className='flex flex-wrap items-center gap-2'>
                      <OAuthProviderIcon id={item.id} type={item.type} />
                      <span className='font-medium'>{item.display_name}</span>
                      <Badge variant='outline' className='font-mono text-xs'>
                        {item.id}
                      </Badge>
                      <Badge variant='secondary' className='text-xs uppercase'>
                        {item.type}
                      </Badge>
                      <Badge
                        variant={item.has_secret ? 'default' : 'outline'}
                        className='text-xs'
                      >
                        {item.has_secret
                          ? `${t('system.oauth.secretConfigured')} ${item.secret_hint}`
                          : t('system.oauth.secretMissing')}
                      </Badge>
                    </div>
                    <div className='flex items-center gap-1.5 text-xs text-muted-foreground'>
                      <span className='truncate font-mono'>{callback}</span>
                      <Button
                        type='button'
                        variant='ghost'
                        size='icon'
                        aria-label={t('system.oauth.copyCallbackAria')}
                        className='h-6 w-6 shrink-0'
                        onClick={() =>
                          void copyToClipboard(
                            callback,
                            t('system.oauth.callbackCopied'),
                            t('system.oauth.copyFailed')
                          )
                        }
                      >
                        <Copy className='h-3 w-3' aria-hidden='true' />
                      </Button>
                    </div>
                  </div>

                  <div className='flex shrink-0 items-center gap-2'>
                    <Switch
                      checked={item.enabled}
                      aria-label={t('system.oauth.toggleProviderAria', {
                        name: item.display_name,
                      })}
                      title={
                        !item.enabled && !isComplete
                          ? t('system.oauth.incompleteProviderHint')
                          : undefined
                      }
                      disabled={!canUpdate || upsertProviderMutation.isPending}
                      onCheckedChange={(checked) => {
                        if (!canQuickToggle && checked) {
                          setEditTarget(item)
                          return
                        }
                        upsertProviderMutation.mutate({
                          providerKey: item.id,
                          payload: {
                            type: item.type,
                            display_name: item.display_name,
                            enabled: checked,
                            client_id: item.client_id,
                            issuer_url: item.issuer_url,
                            redirect_url: item.redirect_url,
                            scopes: item.scopes,
                            sort_order: item.sort_order,
                          },
                        })
                      }}
                    />
                    {canUpdate && (
                      <Button
                        variant='outline'
                        size='icon'
                        aria-label={t('system.oauth.editProviderAria', {
                          name: item.display_name,
                        })}
                        onClick={() => setEditTarget(item)}
                      >
                        <Pencil className='h-4 w-4' aria-hidden='true' />
                      </Button>
                    )}
                    {canUpdate && !item.is_builtin && (
                      <Button
                        variant='outline'
                        size='icon'
                        aria-label={t('system.oauth.deleteProviderAria', {
                          name: item.display_name,
                        })}
                        onClick={() => setDeleteTarget(item)}
                      >
                        <Trash2
                          className='h-4 w-4 text-destructive'
                          aria-hidden='true'
                        />
                      </Button>
                    )}
                  </div>
                </div>
              )
            })
          )}
        </CardContent>
      </Card>

      {createOpen && (
        <OAuthProviderDialog
          open
          mode='create'
          callbackBaseUrl={callbackBaseUrl}
          isPending={upsertProviderMutation.isPending}
          onClose={() => setCreateOpen(false)}
          onSubmit={(providerKey, payload) =>
            upsertProviderMutation.mutate({ providerKey, payload })
          }
        />
      )}

      {editTarget && (
        <OAuthProviderDialog
          key={editTarget.id}
          open
          mode='edit'
          initial={editTarget}
          callbackBaseUrl={callbackBaseUrl}
          isPending={upsertProviderMutation.isPending}
          onClose={() => setEditTarget(null)}
          onSubmit={(providerKey, payload) =>
            upsertProviderMutation.mutate({ providerKey, payload })
          }
        />
      )}

      <ConfirmDialog
        open={!!deleteTarget}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={t('system.common.delete')}
        desc={t('system.oauth.confirmDelete', {
          name: deleteTarget?.display_name ?? '',
        })}
        cancelBtnText={t('system.common.cancel')}
        confirmText={t('system.common.delete')}
        destructive
        isLoading={deleteProviderMutation.isPending}
        handleConfirm={() => {
          if (deleteTarget) {
            deleteProviderMutation.mutate(deleteTarget.id)
          }
        }}
      />
    </div>
  )
}
