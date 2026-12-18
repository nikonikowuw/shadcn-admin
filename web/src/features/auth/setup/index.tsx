import { useEffect, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiRequest } from '@/lib/api-client'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { AuthLayout } from '../auth-layout'

export function Setup() {
  const navigate = useNavigate()
  const login = useAuthStore((s) => s.auth.login)
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('Super Admin')
  const [password, setPassword] = useState('')
  const [isLoading, setIsLoading] = useState(false)

  useEffect(() => {
    let active = true
    apiRequest<{ initialized: boolean }>('/auth/setup-status')
      .then((res) => {
        if (active && res.initialized) {
          void navigate({ to: '/sign-in', replace: true })
        }
      })
      .catch(() => {
        // Ignore transient network errors on initial check.
      })
    return () => {
      active = false
    }
  }, [navigate])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setIsLoading(true)
    try {
      await apiRequest('/auth/setup', {
        method: 'POST',
        body: JSON.stringify({
          email: email.trim(),
          display_name: displayName.trim(),
          password,
        }),
      })
      await login({ email: email.trim(), password })
      toast.success('System initialized successfully')
      await navigate({ to: '/', replace: true })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Setup failed')
    } finally {
      setIsLoading(false)
    }
  }

  return (
    <AuthLayout>
      <Card className='gap-4'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>
            System Initialization
          </CardTitle>
          <CardDescription>
            Create the initial Super Admin account to get started.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className='grid gap-4'>
            <div className='grid gap-2'>
              <Label htmlFor='setup-email'>Email</Label>
              <Input
                id='setup-email'
                type='email'
                placeholder='admin@example.com'
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
              />
            </div>
            <div className='grid gap-2'>
              <Label htmlFor='setup-name'>Display Name</Label>
              <Input
                id='setup-name'
                type='text'
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                required
              />
            </div>
            <div className='grid gap-2'>
              <Label htmlFor='setup-password'>Password</Label>
              <Input
                id='setup-password'
                type='password'
                placeholder='At least 8 characters'
                minLength={8}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </div>
            <Button type='submit' className='w-full' disabled={isLoading}>
              {isLoading ? 'Initializing...' : 'Initialize & Sign In'}
            </Button>
          </form>
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
