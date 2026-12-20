import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2, RotateCcw, Save, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import {
  PUBLIC_CONFIGS_QUERY_KEY,
  usePublicConfigs,
} from '@/hooks/use-public-configs'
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
import { BrandLogo } from '@/components/brand-logo'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { usePermission } from '@/components/permission-guard'
import { type SysConfigItem, sysconfigApi } from '../../sysconfig-api'

interface BrandingSettingsProps {
  configs: SysConfigItem[]
  configsLoading?: boolean
  configsError?: boolean
  onRetryConfigs?: () => void
}

const ACCEPTED_LOGO_MIME_TYPES = new Set([
  'image/png',
  'image/jpeg',
  'image/gif',
  'image/webp',
])
const ACCEPTED_LOGO_TYPES = Array.from(ACCEPTED_LOGO_MIME_TYPES).join(',')
const DEFAULT_MAX_AVATAR_BYTES = 2 * 1024 * 1024

function formatByteLimit(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    const mib = bytes / (1024 * 1024)
    return `${Number.isInteger(mib) ? mib : Number(mib.toFixed(2))} MiB`
  }
  return `${Math.max(1, Math.round(bytes / 1024))} KiB`
}

export function BrandingSettings({
  configs,
  configsLoading = false,
  configsError = false,
  onRetryConfigs,
}: BrandingSettingsProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canUpdate = usePermission('config:update')
  const { siteName: publicSiteName, siteLogoUrl } = usePublicConfigs()
  const inputRef = useRef<HTMLInputElement>(null)

  const siteNameConfig = configs.find(
    (c) => c.key.toLowerCase() === 'site.name'
  )
  const siteLogoConfig = configs.find(
    (c) => c.key.toLowerCase() === 'site.logo_file_id'
  )
  const maxAvatarConfig = configs.find(
    (c) => c.key.toLowerCase() === 'storage.max_avatar_bytes'
  )
  const parsedMaxBytes = Number(maxAvatarConfig?.value)
  const maxLogoBytes =
    Number.isFinite(parsedMaxBytes) && parsedMaxBytes >= 1024
      ? parsedMaxBytes
      : DEFAULT_MAX_AVATAR_BYTES
  const maxLogoLabel = formatByteLimit(maxLogoBytes)

  const currentSiteName = siteNameConfig?.value ?? publicSiteName
  const [siteNameDraft, setSiteNameDraft] = useState<string | null>(null)
  const [nameError, setNameError] = useState<string | null>(null)
  const [resetConfirmOpen, setResetConfirmOpen] = useState(false)

  const siteNameInput = siteNameDraft ?? currentSiteName
  const hasCustomLogo = Boolean(siteLogoUrl || siteLogoConfig?.value?.trim())
  const configsBlocked = configsLoading || configsError

  const invalidateBranding = () => {
    void queryClient.invalidateQueries({ queryKey: ['system-configs'] })
    void queryClient.invalidateQueries({ queryKey: PUBLIC_CONFIGS_QUERY_KEY })
  }

  const saveNameMutation = useMutation({
    mutationFn: async (nextName: string) => {
      if (siteNameConfig) {
        return sysconfigApi.updateConfig(siteNameConfig.id, {
          value: nextName,
          value_type: 'string',
          group_name: siteNameConfig.group_name,
          description: siteNameConfig.description,
          is_public: true,
        })
      }
      return sysconfigApi.createConfig({
        key: 'site.name',
        value: nextName,
        value_type: 'string',
        group_name: 'general',
        description: 'Workspace display name',
        is_public: true,
      })
    },
    onSuccess: () => {
      toast.success(t('system.configs.branding.nameSaved'))
      setSiteNameDraft(null)
      setNameError(null)
      invalidateBranding()
    },
  })

  const uploadLogoMutation = useMutation({
    mutationFn: (file: File) => sysconfigApi.uploadSiteLogo(file),
    onSuccess: () => {
      toast.success(t('system.configs.branding.logoUploaded'))
      invalidateBranding()
    },
    onSettled: () => {
      if (inputRef.current) {
        inputRef.current.value = ''
      }
    },
  })

  const resetLogoMutation = useMutation({
    mutationFn: () => sysconfigApi.deleteSiteLogo(),
    onSuccess: () => {
      toast.success(t('system.configs.branding.logoReset'))
      setResetConfirmOpen(false)
      invalidateBranding()
    },
  })

  const logoBusy = uploadLogoMutation.isPending || resetLogoMutation.isPending

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    if (file.type && !ACCEPTED_LOGO_MIME_TYPES.has(file.type)) {
      toast.error(t('system.configs.branding.logoInvalidType'))
      e.target.value = ''
      return
    }
    if (file.size > maxLogoBytes) {
      toast.error(
        t('system.configs.branding.logoTooLarge', { max: maxLogoLabel })
      )
      e.target.value = ''
      return
    }
    uploadLogoMutation.mutate(file)
  }

  const handleSaveSiteName = (e: React.FormEvent) => {
    e.preventDefault()
    if (configsBlocked) return
    const trimmed = siteNameInput.trim()
    if (!trimmed) {
      setNameError(t('system.configs.branding.siteNameRequired'))
      return
    }
    if (trimmed.length > 80) {
      setNameError(t('system.configs.branding.siteNameMax'))
      return
    }
    setNameError(null)
    saveNameMutation.mutate(trimmed)
  }

  return (
    <div className='space-y-4'>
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

      <div className='grid gap-6 lg:grid-cols-2'>
        <Card>
          <CardHeader>
            <CardTitle>{t('system.configs.branding.logoTitle')}</CardTitle>
            <CardDescription>
              {t('system.configs.branding.logoDescription')}
            </CardDescription>
            <CardAction>
              <Badge variant='outline'>
                {hasCustomLogo
                  ? t('system.configs.branding.statusCustom')
                  : t('system.configs.branding.statusDefault')}
              </Badge>
            </CardAction>
          </CardHeader>
          <CardContent className='space-y-5'>
            <div className='flex flex-col gap-4 rounded-lg border bg-muted/30 p-4 sm:flex-row sm:items-center'>
              <BrandLogo
                className='size-14 shadow-sm'
                iconClassName='size-7'
                alt={siteNameInput.trim() || publicSiteName}
              />
              <div className='min-w-0 flex-1 space-y-1'>
                <p className='truncate text-base font-semibold'>
                  {siteNameInput.trim() || publicSiteName}
                </p>
                <p className='text-xs text-muted-foreground'>
                  {t('system.configs.branding.logoHint', { max: maxLogoLabel })}
                </p>
              </div>
            </div>

            {canUpdate ? (
              <div className='flex flex-wrap items-center gap-2'>
                <input
                  ref={inputRef}
                  type='file'
                  accept={ACCEPTED_LOGO_TYPES}
                  aria-label={t('system.configs.branding.uploadLogo')}
                  disabled={logoBusy || configsBlocked}
                  tabIndex={-1}
                  className='hidden'
                  onChange={handleFileChange}
                />
                <Button
                  type='button'
                  variant='outline'
                  disabled={logoBusy || configsBlocked}
                  onClick={() => inputRef.current?.click()}
                >
                  {uploadLogoMutation.isPending ? (
                    <Loader2
                      className='me-2 h-4 w-4 animate-spin'
                      aria-hidden='true'
                    />
                  ) : (
                    <Upload className='me-2 h-4 w-4' aria-hidden='true' />
                  )}
                  {hasCustomLogo
                    ? t('system.configs.branding.replaceLogo')
                    : t('system.configs.branding.uploadLogo')}
                </Button>
                {hasCustomLogo ? (
                  <Button
                    type='button'
                    variant='ghost'
                    disabled={logoBusy || configsBlocked}
                    onClick={() => setResetConfirmOpen(true)}
                  >
                    {resetLogoMutation.isPending ? (
                      <Loader2
                        className='me-2 h-4 w-4 animate-spin'
                        aria-hidden='true'
                      />
                    ) : (
                      <RotateCcw className='me-2 h-4 w-4' aria-hidden='true' />
                    )}
                    {t('system.configs.branding.resetLogo')}
                  </Button>
                ) : null}
              </div>
            ) : null}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('system.configs.branding.siteNameTitle')}</CardTitle>
            <CardDescription>
              {t('system.configs.branding.siteNameDescription')}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleSaveSiteName} className='space-y-4'>
              <div className='space-y-2'>
                <Label htmlFor='branding-site-name'>
                  {t('system.configs.branding.siteNameLabel')}
                </Label>
                <Input
                  id='branding-site-name'
                  value={siteNameInput}
                  disabled={
                    !canUpdate || configsBlocked || saveNameMutation.isPending
                  }
                  maxLength={80}
                  aria-invalid={Boolean(nameError)}
                  aria-describedby={
                    nameError
                      ? 'branding-site-name-error'
                      : 'branding-site-name-hint'
                  }
                  placeholder={t('system.configs.branding.siteNamePlaceholder')}
                  onChange={(e) => {
                    setSiteNameDraft(e.target.value)
                    if (nameError) setNameError(null)
                  }}
                />
                {nameError ? (
                  <p
                    id='branding-site-name-error'
                    role='alert'
                    className='text-xs text-destructive'
                  >
                    {nameError}
                  </p>
                ) : (
                  <p
                    id='branding-site-name-hint'
                    className='text-xs text-muted-foreground'
                  >
                    {t('system.configs.branding.siteNameHint')}
                  </p>
                )}
              </div>

              {canUpdate ? (
                <Button
                  type='submit'
                  disabled={
                    configsBlocked ||
                    saveNameMutation.isPending ||
                    siteNameInput.trim() === currentSiteName.trim()
                  }
                >
                  {saveNameMutation.isPending ? (
                    <Loader2
                      className='me-2 h-4 w-4 animate-spin'
                      aria-hidden='true'
                    />
                  ) : (
                    <Save className='me-2 h-4 w-4' aria-hidden='true' />
                  )}
                  {t('system.common.save')}
                </Button>
              ) : null}
            </form>
          </CardContent>
        </Card>
      </div>

      <ConfirmDialog
        open={resetConfirmOpen}
        onOpenChange={setResetConfirmOpen}
        title={t('system.configs.branding.confirmResetLogoTitle')}
        desc={t('system.configs.branding.confirmResetLogoDesc')}
        cancelBtnText={t('system.common.cancel')}
        confirmText={t('system.configs.branding.resetLogo')}
        destructive
        isLoading={resetLogoMutation.isPending}
        handleConfirm={() => resetLogoMutation.mutate()}
      />
    </div>
  )
}
