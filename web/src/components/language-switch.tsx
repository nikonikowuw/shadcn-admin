import { getActiveLocale, setAppLocale } from '@/i18n'
import { Languages } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'

export function LanguageSwitch() {
  const { t } = useTranslation()
  const activeLocale = getActiveLocale()
  const nextLocale = activeLocale === 'zh-CN' ? 'en-US' : 'zh-CN'

  return (
    <Button
      variant='ghost'
      size='sm'
      className='h-10 touch-manipulation gap-1.5 px-2.5 sm:h-8 sm:px-2'
      onClick={() => void setAppLocale(nextLocale)}
      aria-label={t('nav.language')}
      title={t('nav.language')}
    >
      <Languages className='h-4 w-4' />
      <span className='text-xs font-medium'>
        {activeLocale === 'zh-CN' ? 'EN' : '中文'}
      </span>
    </Button>
  )
}
