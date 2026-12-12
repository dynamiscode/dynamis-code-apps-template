import { createFileRoute, getRouteApi, redirect } from '@tanstack/react-router'
import { loadClientWriteResult } from '../../../../server/client-write-result'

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

export const Route = createFileRoute('/workspaces/$workspaceId/clients/result')({
  head: () => ({ meta: [{ title: 'The request was processed.' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/result`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadClientWriteResult({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: ClientWriteResultPage,
})

function ClientWriteResultPage() {
  const data = Route.useLoaderData()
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
        <a className="underline underline-offset-4" href="/">
          {labels.home}
        </a>
      </p>
    </div>
  )
}
