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
import { handleServerError } from '@/lib/handle-server-error'
import { PUBLIC_CONFIGS_QUERY_KEY } from '@/hooks/use-public-configs'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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

function fullCallbackUrl(callbackUrl: string): string {
  if (callbackUrl.startsWith('http://') || callbackUrl.startsWith('https://')) {
    return callbackUrl
  }
  return `${window.location.origin}${callbackUrl}`
}

async function copyToClipboard(text: string, successMessage: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(successMessage)
  } catch {
    toast.error(text)
  }
}

interface ProviderDialogProps {
  open: boolean
  mode: 'create' | 'edit'
  initial?: OAuthProviderAdminItem | null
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
    (
      initial?.scopes ??
      (type === 'github'
        ? ['read:user', 'user:email']
        : ['openid', 'email', 'profile'])
    ).join(', ')
  )
  const [sortOrder, setSortOrder] = useState(String(initial?.sort_order ?? 30))

  const effectiveKey = isEdit ? initial.id : providerKey.trim().toLowerCase()
  const previewCallback = isEdit
    ? fullCallbackUrl(initial.callback_url)
    : fullCallbackUrl(
        redirectUrl.trim() ||
          `/api/v1/auth/oauth/${effectiveKey || '<provider>'}/callback`
      )

  function handleSave(e: React.FormEvent) {
    e.preventDefault()
    if (!KEY_PATTERN.test(effectiveKey)) {
      toast.error(t('system.oauth.validation.keyInvalid'))
      return
    }
    if (!displayName.trim()) {
      toast.error(t('system.oauth.validation.displayNameRequired'))
      return
    }
    if (type === 'oidc' && !issuerUrl.trim() && effectiveKey !== 'google') {
      toast.error(t('system.oauth.validation.issuerRequired'))
      return
    }
    const scopes = scopesText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
    const parsedOrder = Number.parseInt(sortOrder, 10)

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
                onChange={(e) => setProviderKey(e.target.value)}
                placeholder='corp_sso'
              />
            </div>

            <div className='grid gap-2'>
              <Label htmlFor='oauth-type'>{t('system.oauth.type')}</Label>
              <Select
                value={type}
                disabled={isEdit && initial.is_builtin}
                onValueChange={(val) => setType(val as OAuthProviderType)}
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
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder='Corp SSO'
              />
            </div>
            <div className='grid gap-2'>
              <Label htmlFor='oauth-order'>{t('system.oauth.sortOrder')}</Label>
              <Input
                id='oauth-order'
                type='number'
                value={sortOrder}
                onChange={(e) => setSortOrder(e.target.value)}
              />
            </div>
          </div>

          <div className='flex items-center justify-between rounded-md border p-3'>
            <div>
              <p className='text-sm font-medium'>
                {t('system.oauth.enableProvider')}
              </p>
              <p className='text-xs text-muted-foreground'>
                {t('system.oauth.enableProviderDesc')}
              </p>
            </div>
            <Switch checked={enabled} onCheckedChange={setEnabled} />
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='oauth-client-id'>
              {t('system.oauth.clientId')}
            </Label>
            <Input
              id='oauth-client-id'
              value={clientId}
              onChange={(e) => setClientId(e.target.value)}
              placeholder='Client ID'
            />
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
                onChange={(e) => setIssuerUrl(e.target.value)}
                placeholder='https://accounts.google.com'
              />
            </div>
          )}

          <div className='grid gap-2'>
            <Label htmlFor='oauth-redirect'>
              {t('system.oauth.redirectUrl')}
            </Label>
            <Input
              id='oauth-redirect'
              value={redirectUrl}
              onChange={(e) => setRedirectUrl(e.target.value)}
              placeholder={t('system.oauth.redirectUrlPlaceholder')}
            />
            <div className='flex items-center gap-2 rounded-md bg-muted px-2.5 py-1.5 text-xs'>
              <span className='truncate font-mono text-muted-foreground'>
                {previewCallback}
              </span>
              <Button
                type='button'
                variant='ghost'
                size='icon'
                className='ml-auto h-6 w-6 shrink-0'
                onClick={() =>
                  void copyToClipboard(
                    previewCallback,
                    t('system.oauth.callbackCopied')
                  )
                }
              >
                <Copy className='h-3.5 w-3.5' />
              </Button>
            </div>
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='oauth-scopes'>{t('system.oauth.scopes')}</Label>
            <Input
              id='oauth-scopes'
              value={scopesText}
              onChange={(e) => setScopesText(e.target.value)}
              placeholder='openid, email, profile'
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
          <Button type='submit' form='oauth-provider-form' disabled={isPending}>
            {isPending && <Loader2 className='me-1.5 h-4 w-4 animate-spin' />}
            {t('system.common.save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}

interface AuthOAuthSettingsProps {
  configs: SysConfigItem[]
}

export function AuthOAuthSettings({ configs }: AuthOAuthSettingsProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canUpdate = usePermission('config:update')

  const [createOpen, setCreateOpen] = useState(false)
  const [editTarget, setEditTarget] = useState<OAuthProviderAdminItem | null>(
    null
  )
  const [deleteTarget, setDeleteTarget] =
    useState<OAuthProviderAdminItem | null>(null)

  const oauthQuery = useQuery({
    queryKey: OAUTH_ADMIN_QUERY_KEY,
    queryFn: oauthAdminApi.listProviders,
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
    onError: (err) => handleServerError(err),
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
    onError: (err) => handleServerError(err),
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
    onError: (err) => handleServerError(err),
  })

  const providers = oauthQuery.data?.items ?? []

  return (
    <div className='grid gap-6'>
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
              <p className='text-sm font-medium'>
                {t('system.oauth.registrationSwitch')}
              </p>
              <p className='text-xs text-muted-foreground'>
                {t('system.oauth.registrationSwitchDesc')}
              </p>
            </div>
            <Switch
              checked={registrationEnabled}
              disabled={!canUpdate || toggleConfigMutation.isPending}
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
              <p className='text-sm font-medium'>
                {t('system.oauth.oauthSwitch')}
              </p>
              <p className='text-xs text-muted-foreground'>
                {t('system.oauth.oauthSwitchDesc')}
              </p>
            </div>
            <Switch
              checked={oauthEnabled}
              disabled={!canUpdate || toggleConfigMutation.isPending}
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
              <AlertTriangle className='h-4 w-4' />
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
        <CardHeader className='flex flex-row flex-wrap items-center justify-between gap-3'>
          <div>
            <CardTitle>{t('system.oauth.providersTitle')}</CardTitle>
            <CardDescription>
              {t('system.oauth.providersDescription')}
            </CardDescription>
          </div>
          {canUpdate && (
            <Button size='sm' onClick={() => setCreateOpen(true)}>
              <Plus className='mr-1 h-4 w-4' />
              {t('system.oauth.addProvider')}
            </Button>
          )}
        </CardHeader>
        <CardContent className='grid gap-3'>
          {oauthQuery.isLoading ? (
            <p className='py-6 text-center text-sm text-muted-foreground'>
              {t('system.common.loading')}
            </p>
          ) : providers.length === 0 ? (
            <p className='py-6 text-center text-sm text-muted-foreground'>
              {t('system.oauth.empty')}
            </p>
          ) : (
            providers.map((item) => {
              const callback = fullCallbackUrl(item.callback_url)
              const canQuickToggle =
                canUpdate &&
                (item.enabled || (!!item.client_id && item.has_secret))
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
                        className='h-5 w-5 shrink-0'
                        onClick={() =>
                          void copyToClipboard(
                            callback,
                            t('system.oauth.callbackCopied')
                          )
                        }
                      >
                        <Copy className='h-3 w-3' />
                      </Button>
                    </div>
                  </div>

                  <div className='flex shrink-0 items-center gap-2'>
                    <Switch
                      checked={item.enabled}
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
                        onClick={() => setEditTarget(item)}
                      >
                        <Pencil className='h-4 w-4' />
                      </Button>
                    )}
                    {canUpdate && !item.is_builtin && (
                      <Button
                        variant='outline'
                        size='icon'
                        onClick={() => setDeleteTarget(item)}
                      >
                        <Trash2 className='h-4 w-4 text-destructive' />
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
