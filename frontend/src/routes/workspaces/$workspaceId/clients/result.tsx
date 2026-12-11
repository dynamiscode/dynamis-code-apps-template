import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { clientWriteResultOptions, type ClientWriteResultView } from '../../../../server/client-write-result'

type Locale = 'en' | 'es'

// Legacy client write-result strings, kept word for word in both locales
// (clients.write_processed, navigation.home, and the workspace-denied
// pair the sibling new-client page uses).
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    processed: 'The request was processed.', home: 'Home',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
  },
  es: {
    processed: 'La solicitud se procesó.', home: 'Inicio',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/clients/result')({
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'The request was processed.' }] }),
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/result`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    const result = await context.queryClient.query(clientWriteResultOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  component: ClientWriteResultPage,
})

function ClientWriteResultPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via the suspense child below, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <ClientWriteResultViewComponent data={loaderData} />
  }
  return <ClientWriteResultContent workspaceId={routeWorkspaceId} loaderData={loaderData} />
}

function ClientWriteResultContent({ workspaceId, loaderData }: { workspaceId: number; loaderData: ClientWriteResultView }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). 'signed-out' cannot arrive
  // from the loader (it redirects), so a refetch returning it keeps the
  // loader-provided view, as before. Any cold suspend is covered by the
  // route pendingComponent inside the shell.
  const { data: queryData } = useSuspenseQuery(clientWriteResultOptions({ workspaceId }))
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  return <ClientWriteResultViewComponent data={data} />
}

function ClientWriteResultViewComponent({ data }: { data: ClientWriteResultView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  // The legacy page is one static privacy-safe message: it confirms the
  // write was processed without naming the client, and a direct visit
  // (a missing or expired result) shows the same page. There is no
  // result token to expire.
  return (
    <div>
      <h1 className="text-2xl font-bold">{labels.processed}</h1>
      <p className="mt-4">
        <Link className="underline underline-offset-2" to="/">
          {labels.home}
        </Link>
      </p>
    </div>
  )
}
