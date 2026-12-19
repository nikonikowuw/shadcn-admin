import { useAuthenticatedObjectUrl } from '@/hooks/use-authenticated-object-url'
import { AvatarImage } from '@/components/ui/avatar'

type AuthAvatarImageProps = {
  src?: string | null
  alt: string
}

export function AuthAvatarImage({ src, alt }: AuthAvatarImageProps) {
  const { url } = useAuthenticatedObjectUrl(src)
  if (!url) return null
  return <AvatarImage src={url} alt={alt} />
}
