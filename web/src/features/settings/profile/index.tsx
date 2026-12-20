import { useTranslation } from 'react-i18next'
import { usePublicConfigs } from '@/hooks/use-public-configs'
import { Separator } from '@/components/ui/separator'
import { ContentSection } from '../components/content-section'
import { AvatarUpload } from './avatar-upload'
import { ChangePasswordForm } from './change-password-form'
import { ProfileForm } from './profile-form'

export function SettingsProfile() {
  const { t } = useTranslation()
  const { passwordMinLength, passwordPolicy } = usePublicConfigs()

  return (
    <ContentSection
      title={t('settings.profile.title')}
      desc={t('settings.profile.description')}
    >
      <div className='space-y-8'>
        <AvatarUpload />
        <Separator />
        <ProfileForm />
        <Separator />
        <div className='space-y-4'>
          <div>
            <h4 className='text-base font-medium'>
              {t('settings.security.title')}
            </h4>
            <p className='text-sm text-muted-foreground'>
              {t('settings.security.description')}
            </p>
          </div>
          <ChangePasswordForm
            passwordMinLength={passwordMinLength}
            passwordPolicy={passwordPolicy}
          />
        </div>
      </div>
    </ContentSection>
  )
}
