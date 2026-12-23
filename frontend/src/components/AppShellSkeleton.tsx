const APP_PATH_ROOTS = ['/workspaces', '/account'] as const

export function isAppShellPath(pathname: string): boolean {
  return pathname === '/' || APP_PATH_ROOTS.some((root) => pathname === root || pathname.startsWith(`${root}/`))
}

function PendingStatus() {
  return (
    <span role="status" className="sr-only">
      <span lang="en">Loading…</span>
      <span aria-hidden="true"> / </span>
      <span lang="es">Cargando…</span>
    </span>
  )
}

export function ShellLessPending() {
  return (
    <main id="main-content" aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <PendingStatus />
    </main>
  )
}

export function AppShellSkeleton() {
  return (
    <>
      <PendingStatus />
      <div aria-busy="true" className="min-h-screen bg-muted text-foreground">
        <header className="relative z-30 flex min-h-14 items-center justify-between bg-background px-3 shadow-sm sm:sticky sm:top-0">
          <div className="flex items-center gap-2" aria-hidden="true">
            <span className="block h-8 w-28 animate-pulse rounded-md bg-muted" />
          </div>
          <div className="flex items-center gap-2" aria-hidden="true">
            <span className="block h-8 w-8 animate-pulse rounded-full bg-muted" />
            <span className="block h-8 w-16 animate-pulse rounded-md bg-muted" />
          </div>
        </header>
        <div className="flex items-start">
          <aside id="app-sidebar" aria-label="Sidebar / Barra lateral" className="hidden w-64 shrink-0 overflow-y-auto bg-background p-3 lg:block">
            <div className="space-y-2" aria-hidden="true">
              {Array.from({ length: 6 }, (_, index) => (
                <span key={index} className="block h-10 animate-pulse rounded-md bg-muted" />
              ))}
            </div>
          </aside>
          <div className="min-w-0 flex-1 px-3 py-2 sm:px-5">
            <main id="main-content" aria-busy="true" className="mx-auto w-full max-w-5xl space-y-4 py-4">
              <div className="h-8 w-56 max-w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="h-28 animate-pulse rounded-lg bg-muted" aria-hidden="true" />
                <div className="h-28 animate-pulse rounded-lg bg-muted" aria-hidden="true" />
              </div>
              <div className="h-40 animate-pulse rounded-lg bg-muted" aria-hidden="true" />
            </main>
          </div>
        </div>
      </div>
    </>
  )
}

export function RootPending({ pathname }: { pathname: string }) {
  return isAppShellPath(pathname) ? <AppShellSkeleton /> : <ShellLessPending />
}
