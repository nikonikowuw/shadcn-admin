import { Logo } from '@/assets/logo'
import { usePublicConfigs } from '@/hooks/use-public-configs'
import { LanguageSwitch } from '@/components/language-switch'
import { ThemeSwitch } from '@/components/theme-switch'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { siteName } = usePublicConfigs()

  return (
    // Use flex rather than grid so the centered child keeps its full max-w-md width instead of shrinking to max-content.
    <div className='relative flex min-h-svh w-full flex-col items-center justify-center overflow-hidden bg-muted/30 px-4 pt-16 pb-8 sm:py-10'>
      <div
        aria-hidden='true'
        className='pointer-events-none absolute -top-24 -left-24 h-96 w-96 rounded-full bg-indigo-500/15 blur-3xl'
      />
      <div
        aria-hidden='true'
        className='pointer-events-none absolute -right-24 -bottom-24 h-96 w-96 rounded-full bg-violet-500/15 blur-3xl'
      />

      <header className='absolute top-4 right-4 z-20 flex items-center gap-1.5'>
        <LanguageSwitch />
        <ThemeSwitch />
      </header>

      <main className='relative z-10 mx-auto flex w-full max-w-md flex-col justify-center gap-6'>
        <div className='flex items-center justify-center gap-2.5'>
          <span
            aria-hidden='true'
            className='flex h-9 w-9 items-center justify-center rounded-lg bg-slate-900 text-amber-300 shadow-md ring-1 shadow-slate-900/15 ring-slate-900/10 dark:bg-slate-800/90 dark:ring-white/15'
          >
            <Logo className='size-5' />
          </span>
          <span className='text-xl font-semibold tracking-tight'>
            {siteName}
          </span>
        </div>
        {children}
      </main>
    </div>
  )
}
