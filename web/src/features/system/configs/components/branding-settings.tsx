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
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { BrandLogo } from '@/components/brand-logo'
import { usePermission } from '@/components/permission-guard'
import { type SysConfigItem, sysconfigApi } from '../../sysconfig-api'

interface BrandingSettingsProps {
  configs: SysConfigItem[]
}

const ACCEPTED_LOGO_TYPES = 'image/png,image/jpeg,image/gif,image/webp'

export function BrandingSettings({ configs }: BrandingSettingsProps) {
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

  const currentSiteName = siteNameConfig?.value ?? publicSiteName
  const [siteNameDraft, setSiteNameDraft] = useState<string | null>(null)
  const [nameError, setNameError] = useState<string | null>(null)

  const siteNameInput = siteNameDraft ?? currentSiteName
  const hasCustomLogo = Boolean(siteLogoUrl || siteLogoConfig?.value?.trim())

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
      invalidateBranding()
    },
  })

  const logoBusy = uploadLogoMutation.isPending || resetLogoMutation.isPending

  const handleSaveSiteName = (e: React.FormEvent) => {
    e.preventDefault()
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
    <div className='grid gap-6 lg:grid-cols-2'>
      <Card>
        <CardHeader>
          <div className='flex items-center justify-between gap-2'>
            <div>
              <CardTitle>{t('system.configs.branding.logoTitle')}</CardTitle>
              <CardDescription className='mt-1'>
                {t('system.configs.branding.logoDescription')}
              </CardDescription>
            </div>
            <Badge variant='outline'>
              {hasCustomLogo
                ? t('system.configs.branding.statusCustom')
                : t('system.configs.branding.statusDefault')}
            </Badge>
          </div>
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
                {t('system.configs.branding.logoHint')}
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
                className='hidden'
                onChange={(e) => {
                  const file = e.target.files?.[0]
                  if (file) {
                    uploadLogoMutation.mutate(file)
                  }
                }}
              />
              <Button
                type='button'
                variant='outline'
                disabled={logoBusy}
                onClick={() => inputRef.current?.click()}
              >
                {uploadLogoMutation.isPending ? (
                  <Loader2 className='me-2 h-4 w-4 animate-spin' />
                ) : (
                  <Upload className='me-2 h-4 w-4' />
                )}
                {hasCustomLogo
                  ? t('system.configs.branding.replaceLogo')
                  : t('system.configs.branding.uploadLogo')}
              </Button>
              {hasCustomLogo ? (
                <Button
                  type='button'
                  variant='ghost'
                  disabled={logoBusy}
                  onClick={() => resetLogoMutation.mutate()}
                >
                  {resetLogoMutation.isPending ? (
                    <Loader2 className='me-2 h-4 w-4 animate-spin' />
                  ) : (
                    <RotateCcw className='me-2 h-4 w-4' />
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
                disabled={!canUpdate || saveNameMutation.isPending}
                maxLength={80}
                placeholder={t('system.configs.branding.siteNamePlaceholder')}
                onChange={(e) => {
                  setSiteNameDraft(e.target.value)
                  if (nameError) setNameError(null)
                }}
              />
              {nameError ? (
                <p className='text-xs text-destructive'>{nameError}</p>
              ) : (
                <p className='text-xs text-muted-foreground'>
                  {t('system.configs.branding.siteNameHint')}
                </p>
              )}
            </div>

            {canUpdate ? (
              <Button
                type='submit'
                disabled={
                  saveNameMutation.isPending ||
                  siteNameInput.trim() === currentSiteName.trim()
                }
              >
                {saveNameMutation.isPending ? (
                  <Loader2 className='me-2 h-4 w-4 animate-spin' />
                ) : (
                  <Save className='me-2 h-4 w-4' />
                )}
                {t('system.common.save')}
              </Button>
            ) : null}
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
