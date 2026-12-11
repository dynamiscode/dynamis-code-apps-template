import { HeadContent, Outlet, Scripts, createRootRoute } from '@tanstack/react-router'
import { AppShell } from '../components/AppShell'
import { Button } from '../components/ui/button'
import { loadShellContext } from '../server/shell'
import { useWebMCP } from '../webmcp'
import '../styles.css'

function workspaceIdFrom(pathname: string, search: Record<string, unknown>): number | undefined {
  const routeMatch = pathname.match(/^\/workspaces\/(\d+)/)
  if (routeMatch) return Number(routeMatch[1])
  const parsed = Number(search.workspaceId)
  return Number.isInteger(parsed) && parsed > 0 ? parsed : undefined
}

function RootError({ error, reset }: { error: Error; reset?: () => void }) {
  return (
    <main id="main-content" className="mx-auto max-w-xl p-6" role="alert">
      <h1>Something went wrong</h1>
      <p>{error.message || 'Unable to load this page. Please try again.'}</p>
      {reset ? (
        <Button type="button" className="mt-4" onClick={reset}>
          Try again
        </Button>
      ) : null}
    </main>
  )
}

export const Route = createRootRoute({
  head: () => ({
    meta: [{ charSet: 'utf-8' }, { title: 'Dynamis Code Apps Template' }, { name: 'viewport', content: 'width=device-width, initial-scale=1' }],
  }),
  loaderDeps: ({ search }) => ({ search }),
  loader: ({ deps, location }) => loadShellContext({ data: { workspaceId: workspaceIdFrom(location.pathname, deps.search as Record<string, unknown>) } }),
  pendingComponent: () => (
    <main id="main-content" aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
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
  const dataTheme = theme === 'light' || theme === 'dark' ? theme : undefined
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
        <Scripts />
      </body>
    </html>
  )
}
