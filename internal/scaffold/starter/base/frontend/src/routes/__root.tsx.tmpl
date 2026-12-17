import { type QueryClient } from '@tanstack/react-query'
import { buttonVariants } from '../components/ui/button'
import { ToastHost } from '../components/ui/toast'
import { HeadContent, Outlet, Scripts, createRootRouteWithContext } from '@tanstack/react-router'
import { AppShell } from '../components/AppShell'
import { loadShellContext as loadShell } from '../server/shell'
import { useWebMCP } from '../webmcp'
import '../styles.css'

function workspaceIdFrom(pathname: string, search: Record<string, unknown>): number | undefined {
  const routeMatch = pathname.match(/^\/workspaces\/(\d+)/)
  if (routeMatch) return Number(routeMatch[1])
  const parsed = Number(search.workspaceId)
  return Number.isInteger(parsed) && parsed > 0 ? parsed : undefined
}

function loadedShellWorkspaceId(loaderData: unknown): number | null {
  const shell = (loaderData as { shell?: { currentWorkspace?: { id?: number } | null } | null } | undefined)?.shell
  return typeof shell?.currentWorkspace?.id === 'number' ? shell.currentWorkspace.id : null
}

function RootError({ error, reset }: { error: Error; reset?: () => void }) {
  return (
    <main id="main-content" className="mx-auto max-w-xl p-6" role="alert">
      <h1>Something went wrong</h1>
      <p>{error.message || 'Unable to load this page. Please try again.'}</p>
      {reset ? (
        <button type="button" className={buttonVariants({ variant: 'default', className: 'mt-4' })} onClick={reset}>
          Try again
        </button>
      ) : null}
    </main>
  )
}

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  head: () => ({
    meta: [{ charSet: 'utf-8' }, { title: 'Cue Ledger' }, { name: 'viewport', content: 'width=device-width, initial-scale=1' }],
  }),
  loaderDeps: ({ search }) => ({ search }),
  beforeLoad: async ({ location, matches }) => {
    const previousWorkspaceId = loadedShellWorkspaceId(matches[0]?.loaderData)
    try {
      const shell = await loadShell({ data: { workspaceId: workspaceIdFrom(location.pathname, location.search as Record<string, unknown>) } })
      return { ...shell, shellWorkspaceChanged: previousWorkspaceId !== loadedShellWorkspaceId(shell) }
    } catch (error) {
      if (error instanceof Error && error.message.includes('server configuration is missing')) {
        return { shell: null, csrf: null, shellWorkspaceChanged: previousWorkspaceId !== null }
      }
      throw error
    }
  },
  // Workspace path changes keep the same root match; reload the shell so the
  // header and assistant switch workspace without remounting AppShell.
  shouldReload: ({ context, preload }) => !preload && context.shellWorkspaceChanged,
  loader: ({ context }) => ({ shell: context.shell, csrf: context.csrf }),
  pendingComponent: () => (
    <main id="main-content" aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="animate-pulse rounded-sm bg-muted h-8 w-48" aria-hidden="true" />
      <div className="animate-pulse rounded-sm bg-muted mt-4 h-24 w-full" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </main>
  ),
  errorComponent: ({ error, reset }) => <RootError error={error instanceof Error ? error : new Error('Unable to load this page.')} reset={reset} />,
  notFoundComponent: () => (
    <main id="main-content" className="mx-auto max-w-xl p-6">
      <h1>Page not found</h1>
      <p>The requested page is not available in this shell yet.</p>
      <a className="underline underline-offset-4" href="/">Go to home</a>
    </main>
  ),
  component: Root,
})

function Root() {
  useWebMCP()
  const { shell, csrf } = Route.useLoaderData()
  const locale = shell?.user.locale === 'es' ? 'es' : 'en'
  const theme = shell?.user.theme
  const dataTheme = theme === 'light' || theme === 'dark' ? theme : 'cue-ledger'
  return (
    <html lang={locale} data-theme={dataTheme}>
      <head>
        <HeadContent />
      </head>
      <body>
        {shell ? (
          <AppShell shell={shell} csrf={csrf}>
            <Outlet />
          </AppShell>
        ) : (
          <main id="main-content">
            <Outlet />
          </main>
        )}
        <ToastHost />
        <Scripts />
      </body>
    </html>
  )
}
