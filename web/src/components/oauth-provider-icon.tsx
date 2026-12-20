import { KeyRound } from 'lucide-react'
import { cn } from '@/lib/utils'

function GitHubIcon({ className }: { className?: string }) {
  return (
    <svg
      viewBox='0 0 24 24'
      className={cn('size-4 shrink-0 fill-current', className)}
      aria-hidden='true'
    >
      <path d='M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.57.1.78-.25.78-.55v-1.94c-3.2.7-3.87-1.54-3.87-1.54-.52-1.33-1.28-1.69-1.28-1.69-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.76 2.7 1.25 3.36.96.1-.75.4-1.25.73-1.54-2.55-.29-5.24-1.28-5.24-5.68 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.04 0 0 .97-.31 3.17 1.18a11 11 0 0 1 5.77 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.58.23 2.75.11 3.04.74.81 1.19 1.83 1.19 3.09 0 4.41-2.69 5.38-5.25 5.67.41.36.78 1.06.78 2.14v3.17c0 .3.21.66.79.55A11.5 11.5 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5Z' />
    </svg>
  )
}

function GoogleIcon({ className }: { className?: string }) {
  return (
    <svg
      viewBox='0 0 24 24'
      className={cn('size-4 shrink-0', className)}
      aria-hidden='true'
    >
      <path
        fill='#4285F4'
        d='M23.5 12.27c0-.85-.08-1.67-.22-2.45H12v4.64h6.45a5.52 5.52 0 0 1-2.39 3.62v3h3.87c2.26-2.08 3.57-5.15 3.57-8.81Z'
      />
      <path
        fill='#34A853'
        d='M12 24c3.24 0 5.95-1.07 7.93-2.92l-3.87-3c-1.07.72-2.45 1.15-4.06 1.15-3.12 0-5.77-2.11-6.71-4.95H1.29v3.11A12 12 0 0 0 12 24Z'
      />
      <path
        fill='#FBBC05'
        d='M5.29 14.28A7.2 7.2 0 0 1 4.91 12c0-.79.14-1.56.38-2.28V6.61H1.29A12 12 0 0 0 0 12c0 1.94.46 3.77 1.29 5.39l4-3.11Z'
      />
      <path
        fill='#EA4335'
        d='M12 4.77c1.76 0 3.34.61 4.58 1.8l3.44-3.44C17.95 1.19 15.24 0 12 0A12 12 0 0 0 1.29 6.61l4 3.11c.94-2.84 3.59-4.95 6.71-4.95Z'
      />
    </svg>
  )
}

interface OAuthProviderIconProps {
  id: string
  type: string
  className?: string
}

export function OAuthProviderIcon({
  id,
  type,
  className,
}: OAuthProviderIconProps) {
  const normId = id.toLowerCase()
  const normType = type.toLowerCase()
  if (normId === 'github' || normType === 'github') {
    return <GitHubIcon className={className} />
  }
  if (normId === 'google') {
    return <GoogleIcon className={className} />
  }
  return (
    <KeyRound
      className={cn('size-4 shrink-0 text-muted-foreground', className)}
      aria-hidden='true'
    />
  )
}
