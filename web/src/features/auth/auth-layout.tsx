import { useTranslation } from 'react-i18next'
import { Logo } from '@/assets/logo'
import { LanguageSwitch } from '@/components/language-switch'
import { ThemeSwitch } from '@/components/theme-switch'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useTranslation()

  return (
    <div className='relative grid min-h-svh w-full items-center justify-center overflow-hidden bg-muted/30 px-4 py-8'>
      <div
        aria-hidden='true'
        className='pointer-events-none absolute -top-24 -left-24 h-96 w-96 rounded-full bg-indigo-500/15 blur-3xl'
      />
      <div
        aria-hidden='true'
        className='pointer-events-none absolute -right-24 -bottom-24 h-96 w-96 rounded-full bg-violet-500/15 blur-3xl'
      />

      <div className='absolute top-4 right-4 z-20 flex items-center gap-1.5'>
        <LanguageSwitch />
        <ThemeSwitch />
      </div>

      <div className='relative z-10 mx-auto flex w-full max-w-md flex-col justify-center space-y-4'>
        <div className='flex items-center justify-center gap-2.5'>
          <span className='flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-md shadow-indigo-500/25'>
            <Logo className='size-5' />
          </span>
          <h1 className='text-xl font-semibold tracking-tight'>
            {t('app.name')}
          </h1>
        </div>
        {children}
      </div>
    </div>
  )
}
