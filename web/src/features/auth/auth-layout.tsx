import { usePublicConfigs } from '@/hooks/use-public-configs'
import { BrandLogo } from '@/components/brand-logo'
import { LanguageSwitch } from '@/components/language-switch'
import { ThemeSwitch } from '@/components/theme-switch'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { siteName } = usePublicConfigs()

  return (
    // Use flex rather than grid so the centered child keeps its full max-w-md width instead of shrinking to max-content.
    <div className='relative flex min-h-svh w-full flex-col items-center justify-center overflow-x-clip bg-muted/30 px-4 pt-16 pb-8 sm:py-10'>
      <div
        aria-hidden='true'
        className='pointer-events-none absolute inset-0 overflow-hidden'
      >
        <div className='absolute -top-24 -left-24 h-96 w-96 rounded-full bg-primary/10 blur-3xl' />
        <div className='absolute -right-24 -bottom-24 h-96 w-96 rounded-full bg-primary/5 blur-3xl' />
      </div>

      <header className='absolute top-4 right-4 z-20 flex items-center gap-1.5'>
        <LanguageSwitch />
        <ThemeSwitch />
      </header>

      <main className='relative z-10 mx-auto flex w-full max-w-md flex-col justify-center gap-6'>
        <div className='flex items-center justify-center gap-2.5'>
          <BrandLogo
            className='size-9 shadow-md ring-1 shadow-slate-900/15 ring-slate-900/10 dark:ring-white/15'
            iconClassName='size-5'
          />
          <span className='text-xl font-semibold tracking-tight'>
            {siteName}
          </span>
        </div>
        {children}
      </main>
    </div>
  )
}
