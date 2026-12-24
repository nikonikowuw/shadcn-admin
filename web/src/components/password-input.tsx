import * as React from 'react'
import { Eye, EyeOff } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Button } from './ui/button'

type PasswordInputProps = Omit<
  React.InputHTMLAttributes<HTMLInputElement>,
  'type'
> & {
  ref?: React.Ref<HTMLInputElement>
  inputClassName?: string
  startIcon?: React.ReactNode
}

export function PasswordInput({
  className,
  inputClassName,
  startIcon,
  disabled,
  ref,
  ...props
}: PasswordInputProps) {
  const { t } = useTranslation()
  const [showPassword, setShowPassword] = React.useState(false)
  const toggleLabel = showPassword
    ? t('common.hidePassword', { defaultValue: 'Hide password' })
    : t('common.showPassword', { defaultValue: 'Show password' })

  return (
    <div className={cn('group relative rounded-md', className)}>
      {startIcon && (
        <span
          aria-hidden='true'
          className='pointer-events-none absolute inset-s-3 top-1/2 -translate-y-1/2 text-muted-foreground transition-colors group-focus-within:text-foreground [&_svg]:size-4'
        >
          {startIcon}
        </span>
      )}
      <input
        type={showPassword ? 'text' : 'password'}
        className={cn(
          'flex h-9 w-full min-w-0 rounded-md border border-input bg-transparent py-1 pe-11 text-base shadow-xs transition-[color,box-shadow] outline-none selection:bg-primary selection:text-primary-foreground file:inline-flex file:h-7 file:border-0 file:bg-transparent file:text-sm file:font-medium file:text-foreground placeholder:text-muted-foreground disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50 sm:pe-9 md:text-sm dark:bg-input/30',
          // Keep focus and validation ring states aligned with ui/input.tsx.
          'focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50',
          'aria-invalid:border-destructive aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40',
          startIcon ? 'ps-9' : 'ps-3',
          inputClassName
        )}
        ref={ref}
        disabled={disabled}
        {...props}
      />
      <Button
        type='button'
        size='icon'
        variant='ghost'
        disabled={disabled}
        aria-pressed={showPassword}
        className='absolute inset-e-1 top-1/2 size-9 -translate-y-1/2 touch-manipulation rounded-md text-muted-foreground transition-colors after:absolute after:-inset-1 after:content-[""] hover:text-foreground sm:inset-e-1.5 sm:size-7 sm:after:hidden'
        onClick={() => setShowPassword((prev) => !prev)}
      >
        {showPassword ? (
          <Eye size={16} aria-hidden='true' />
        ) : (
          <EyeOff size={16} aria-hidden='true' />
        )}
        {/* Use sr-only instead of aria-label so getByLabel('Password') matches only the input. */}
        <span className='sr-only'>{toggleLabel}</span>
      </Button>
    </div>
  )
}
