import { type QueryClient } from '@tanstack/react-query'
import { HeadContent, Link, Outlet, Scripts, createRootRouteWithContext, useRouter } from '@tanstack/react-router'
import { lazy, Suspense, useEffect, useState } from 'react'
import { AppShell } from '../components/AppShell'
import { buttonVariants } from '../components/ui/button'
import { ToastHost } from '../components/ui/toast'
import { eyebrowClass, headingPageClass } from '../lib/table-classes'
import { loadShellContext } from '../server/shell'
import { useWebMCP } from '../webmcp'
import '../styles.css'

// DEV-01/DEV-02/DEV-03/DEV-04 + PACER-09: central devtools shell + router/query/pacer/form panel
// plugins (shell pattern: *DevtoolsPanel via plugins prop), DEV-only. Lazy imports keep all out of
// the prod bundle; mounted after hydration so SSR (Start+Nitro, DEV-05) never renders it. Requires
// @tanstack/react-router-devtools, @tanstack/react-query-devtools, @tanstack/react-pacer-devtools,
// @tanstack/react-form-devtools@0.2.35 (see report). DB/Store panels stay pending: no consumers.
// ReactQueryDevtoolsPanel resolves the nearest QueryClient (ssr-query integration provides the
// QueryClientProvider); PacerDevtoolsPanel takes no required props. FormDevtoolsPanel requires
// shell-supplied TanStackDevtoolsPluginProps (theme/devtoolsOpen), so use its formDevtoolsPlugin()
// factory, which forwards those props to the panel render.
const TanStackDevtools = import.meta.env.DEV
  ? lazy(async () => {
      const [
        { TanStackDevtools },
        { TanStackRouterDevtoolsPanel },
        { ReactQueryDevtoolsPanel },
        { PacerDevtoolsPanel },
        { formDevtoolsPlugin },
      ] = await Promise.all([
        import('@tanstack/react-devtools'),
        import('@tanstack/react-router-devtools'),
        import('@tanstack/react-query-devtools'),
        import('@tanstack/react-pacer-devtools'),
        import('@tanstack/react-form-devtools'),
      ])
      const formPlugin = formDevtoolsPlugin()
      return {
        default: function RouterDevtools() {
          const router = useRouter()
          return (
            <TanStackDevtools
              plugins={[
                { name: 'TanStack Router', render: <TanStackRouterDevtoolsPanel router={router} /> },
                { name: 'TanStack Query', render: <ReactQueryDevtoolsPanel /> },
                { name: 'TanStack Pacer', render: <PacerDevtoolsPanel /> },
                formPlugin,
              ]}
            />
          )
        },
      }
    })
  : null

function DevtoolsShell() {
  const [mounted, setMounted] = useState(false)
  useEffect(() => setMounted(true), [])
  if (!mounted || !TanStackDevtools) return null
  return (
    <Suspense fallback={null}>
      <TanStackDevtools />
    </Suspense>
  )
}

// Kept: root route has no workspaceId param, and this also serves non-workspace paths + ?workspaceId= search fallback. params.parse on $workspaceId layout only guarantees matched workspace routes.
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

function RootError() {
  return (
    <main id="main-content" className="mx-auto flex max-w-xl flex-col gap-4 p-6" role="alert">
      <div lang="en">
        <h1 className={headingPageClass}>Unable to load this page</h1>
        <p className="text-sm text-muted-foreground">Check your connection and try again.</p>
      </div>
      <div lang="es">
        <p className={headingPageClass}>No se pudo cargar la página</p>
        <p className="text-sm text-muted-foreground">Comprueba tu conexión y vuelve a intentarlo.</p>
      </div>
      <a className={buttonVariants({ className: 'mt-4' })} href="">
        <span lang="en">Try again</span><span aria-hidden="true"> / </span><span lang="es">Volver a intentar</span>
      </a>
    </main>
  )
}

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  head: () => ({
    meta: [{ charSet: 'utf-8' }, { title: 'Dynamis Code Apps Template' }, { name: 'viewport', content: 'width=device-width, initial-scale=1' }],
    links: [
      { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' },
      { rel: 'icon', type: 'image/png', sizes: '32x32', href: '/favicon-32.png' },
      { rel: 'shortcut icon', href: '/favicon.ico' },
      { rel: 'apple-touch-icon', sizes: '180x180', href: '/apple-touch-icon.png' },
      { rel: 'manifest', href: '/site.webmanifest' },
    ],
  }),
  loaderDeps: ({ search }: { search: Record<string, unknown> }) => ({ workspaceId: search.workspaceId }),
  beforeLoad: async ({ location, matches }) => {
    const previousWorkspaceId = loadedShellWorkspaceId(matches[0]?.loaderData)
    const shell = await loadShellContext({ data: { workspaceId: workspaceIdFrom(location.pathname, location.search) } })
    return { ...shell, shellWorkspaceChanged: previousWorkspaceId !== loadedShellWorkspaceId(shell) }
  },
  // Workspace path changes keep the same root match; reload the shell so the
  // header and assistant switch workspace without remounting AppShell.
  shouldReload: ({ context, preload }) => !preload && context.shellWorkspaceChanged,
  // Shell carries auth/permissions/CSRF: never paint stale shell while revalidating.
  // Trade-off (accepted): staleTime 0 + blocking reload refetches the shell on
  // every navigation and intent-preload. Skipping the root on preload
  // (preload: false) is unsafe: layout beforeLoads consume context.shell
  // (account/route.tsx, workspaces/$workspaceId/route.tsx) and would see
  // undefined during preload; preloadStaleTime would serve stale auth.
  staleTime: 0,
  loader: {
    staleReloadMode: 'blocking',
    handler: ({ context }) => ({ shell: context.shell, csrf: context.csrf, locale: context.locale }),
  },
  pendingComponent: () => (
    <main id="main-content" aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </main>
  ),
  errorComponent: RootError,
  notFoundComponent: () => (
    <main id="main-content" className="mx-auto flex max-w-xl flex-col items-start gap-4 p-6">
      <p className={eyebrowClass}>404</p>
      <h1 className={headingPageClass}>Page not found</h1>
      <p className="text-sm text-muted-foreground">The requested page is not available in this shell yet.</p>
      <Link className={buttonVariants()} to="/">Go to home</Link>
    </main>
  ),
  component: Root,
})

function Root() {
  useWebMCP()
  const { shell, csrf, locale } = Route.useLoaderData()
  const theme = shell?.user.theme
  // Brand is the only theme identity; Light/Dark/System are modes within
  // it, resolved server-side (no post-hydration flash): saved light/dark
  // force the brand light/dark blocks, system/absent follows the OS via
  // the brand media split. Legacy theme query params are ignored.
  const dataTheme = theme === 'light' ? 'brand-light' : theme === 'dark' ? 'brand-dark' : 'brand'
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
        <DevtoolsShell />
        <Scripts />
      </body>
    </html>
  )
}
