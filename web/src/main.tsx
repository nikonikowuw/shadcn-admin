import { StrictMode } from 'react'
import ReactDOM from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider, createRouter } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { setAccessToken, setAuthSessionMessageHandler } from '@/lib/api-client'
import {
  queryClient,
  resetSessionExpiredGuard,
  setSessionExpiredHandler,
} from '@/lib/query-client'
import { AppErrorBoundary } from './components/app-error-boundary'
import { DirectionProvider } from './context/direction-provider'
import { FontProvider } from './context/font-provider'
import { ThemeProvider } from './context/theme-provider'
// Initialize i18n before the first render
import './i18n'
// Generated Routes
import { routeTree } from './routeTree.gen'
// Styles
import './styles/index.css'

// Create a new router instance
const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0,
})

// Register the router instance for type safety
declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

// Session expiry needs router + auth-store; inject the side effects here while
// query-client keeps the deduped 401 handling and toast.
setSessionExpiredHandler(() => {
  useAuthStore.getState().auth.reset()
  const redirect = `${router.history.location.href}`
  void router.navigate({ to: '/sign-in', search: { redirect } })
})

const PUBLIC_AUTH_PATHS = ['/sign-in', '/sign-up', '/setup']

function isPublicAuthPath(href: string): boolean {
  const pathname = href.split(/[?#]/, 1)[0]
  return PUBLIC_AUTH_PATHS.some(
    (path) => pathname === path || pathname.startsWith(`${path}/`)
  )
}

setAuthSessionMessageHandler((session) => {
  const auth = useAuthStore.getState().auth
  const user = session?.user ?? null

  if (!session || !user) {
    if (session) setAccessToken(null)
    auth.setUser(null)
    queryClient.clear()
    if (!isPublicAuthPath(router.history.location.href)) {
      const redirect = `${router.history.location.href}`
      void router.navigate({ to: '/sign-in', search: { redirect } })
    }
    return
  }

  if (auth.user?.id !== user.id) queryClient.clear()
  resetSessionExpiredGuard()
  auth.setUser(user)
})

// Render the app
const rootElement = document.getElementById('root')!
if (!rootElement.innerHTML) {
  const root = ReactDOM.createRoot(rootElement)
  root.render(
    <StrictMode>
      <AppErrorBoundary>
        <QueryClientProvider client={queryClient}>
          <ThemeProvider>
            <FontProvider>
              <DirectionProvider>
                <RouterProvider router={router} />
              </DirectionProvider>
            </FontProvider>
          </ThemeProvider>
        </QueryClientProvider>
      </AppErrorBoundary>
    </StrictMode>
  )
}
