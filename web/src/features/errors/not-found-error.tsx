import { useNavigate, useRouter } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'

export function NotFoundError() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { history } = useRouter()

  return (
    <div className='relative flex h-svh items-center justify-center overflow-hidden bg-muted/20 px-4'>
      <div
        aria-hidden='true'
        className='pointer-events-none absolute -top-24 -left-24 h-96 w-96 rounded-full bg-indigo-500/10 blur-3xl'
      />
      <div
        aria-hidden='true'
        className='pointer-events-none absolute -right-24 -bottom-24 h-96 w-96 rounded-full bg-violet-500/10 blur-3xl'
      />

      <div className='relative z-10 flex max-w-md flex-col items-center justify-center text-center'>
        <h1 className='bg-gradient-to-br from-indigo-500 to-violet-600 bg-clip-text text-[7rem] leading-none font-bold tracking-tight text-transparent select-none'>
          404
        </h1>
        <h2 className='mt-3 text-xl font-semibold tracking-tight'>
          {t('errors.notFoundTitle')}
        </h2>
        <p className='mt-2 text-sm leading-relaxed text-muted-foreground'>
          {t('errors.notFoundDesc')}
        </p>
        <div className='mt-6 flex flex-wrap justify-center gap-3'>
          <Button variant='outline' onClick={() => history.go(-1)}>
            {t('errors.goBack')}
          </Button>
          <Button onClick={() => navigate({ to: '/' })}>
            {t('errors.backHome')}
          </Button>
        </div>
      </div>
    </div>
  )
}
