import { useState } from 'react'
import { Logo } from '@/assets/logo'
import { cn } from '@/lib/utils'
import { usePublicConfigs } from '@/hooks/use-public-configs'

interface BrandLogoProps {
  className?: string
  iconClassName?: string
  logoUrl?: string
  alt?: string
}

/**
 * Renders the dynamic custom site logo when configured, falling back seamlessly
 * to the built-in vector mark whenever no custom logo exists or loading fails.
 */
export function BrandLogo({
  className,
  iconClassName,
  logoUrl,
  alt,
}: BrandLogoProps) {
  const { siteName, siteLogoUrl } = usePublicConfigs()
  const resolvedUrl = logoUrl !== undefined ? logoUrl : siteLogoUrl
  const [failedUrl, setFailedUrl] = useState<string | null>(null)

  const showCustomImage = Boolean(resolvedUrl) && failedUrl !== resolvedUrl

  return (
    <span
      aria-hidden={showCustomImage ? undefined : true}
      className={cn(
        'flex shrink-0 items-center justify-center overflow-hidden rounded-lg',
        showCustomImage
          ? 'bg-background/90 p-1 ring-1 ring-border/70'
          : 'bg-slate-900 text-amber-300 dark:bg-slate-800',
        className
      )}
    >
      {showCustomImage ? (
        <img
          src={resolvedUrl}
          alt={alt ?? siteName}
          className='size-full object-contain'
          onError={() => setFailedUrl(resolvedUrl)}
        />
      ) : (
        <Logo className={cn('size-4', iconClassName)} />
      )}
    </span>
  )
}
