import { Alert, alertVariants } from '../../../../../../components/ui/alert'
import { Button } from '../../../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import type { ManagedFeaturesContext } from '../../../../../../server/private-ui-types'
import { loadManagedFeatures, managedFeaturesOptions, setManagedFeatureRestriction, type ManagedFeaturesView } from '../../../../../../server/managed-features'

type Locale = 'en' | 'es'
type Labels = Record<string, string>

const LABELS: Record<Locale, Labels> = {
  en: {
    title: 'Feature restrictions', managedTitle: 'Managed workspaces', home: 'Home',
    signedOut: 'Sign in to view feature restrictions.',
    denied: 'Feature restrictions not available',
    deniedBody: 'This workspace is not available with your current permissions.',
    invalidTarget: 'Target workspace not available',
    invalidTargetBody: 'This workspace is not managed here. It may have been removed or transferred.',
    workspace: 'Workspace: {{workspace}}.',
    explanation: 'Restrictions preserve feature data. An inherited restriction remains effective until its manager removes it.',
    failed: 'The restriction could not be changed. Check your current management rights and try again.',
    stale: 'The reviewed settings or your authority changed. Review this update again before submitting.',
    saved: 'Feature restriction updated.',
    blocked: 'Restricted', allowed: 'Available',
    source: 'Restricted by {{workspace}}',
    direct: 'direct', inherited: 'inherited, read-only',
    remove: 'Remove restriction on', restrict: 'Restrict',
    feature_clients: 'Clients', feature_catalog: 'Catalog', feature_transactions: 'Transactions', feature_files: 'Files',
  },
  es: {
    title: 'Restricciones de funciones', managedTitle: 'Espacios de trabajo gestionados', home: 'Inicio',
    signedOut: 'Inicia sesión para ver las restricciones de funciones.',
    denied: 'Restricciones de funciones no disponibles',
    deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    invalidTarget: 'Espacio de destino no disponible',
    invalidTargetBody: 'Este espacio no se gestiona aquí. Puede haberse eliminado o transferido.',
    workspace: 'Espacio de trabajo: {{workspace}}.',
    explanation: 'Las restricciones conservan los datos. Una restricción heredada sigue vigente hasta que la elimine su gestor.',
    failed: 'No se pudo cambiar la restricción. Comprueba tus permisos de gestión y vuelve a intentarlo.',
    stale: 'Los ajustes revisados o tu autoridad cambiaron. Vuelve a revisar esta actualización antes de enviarla.',
    saved: 'Restricción actualizada.',
    blocked: 'Restringida', allowed: 'Disponible',
    source: 'Restringida por {{workspace}}',
    direct: 'directa', inherited: 'heredada, de solo lectura',
    remove: 'Eliminar restricción de', restrict: 'Restringir',
    feature_clients: 'Clientes', feature_catalog: 'Catálogo', feature_transactions: 'Transacciones', feature_files: 'Archivos',
  },
}

const rootApi = getRouteApi('__root__')

// saved: '1' | 1 | true -> true, else false; catch+prefault keeps keys always present, as manual validator.
const managedFeaturesSearchSchema = z.object({
  saved: z.union([z.literal('1'), z.literal(1), z.literal(true), z.undefined()]).transform((value) => value === '1' || value === 1 || value === true).catch(false).prefault(undefined),
  error: z.string().optional().catch(undefined).prefault(undefined),
})

// ROUTER-16 pattern (audit/roles): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/$targetId/features')({
  pendingComponent: RoutePending,
  // Server-only dependencies must stay out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../../../server/managed-workspaces-native')).handleManagedWorkspaceForm(request, Number(params.workspaceId), Number(params.targetId), 'features') } },
  validateSearch: managedFeaturesSearchSchema,
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const targetId = Number(params.targetId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
      return { status: 'invalid-target' as const }
    }
    // QUERY-17: feature restrictions are critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as before.
    // QUERY-10: this await is the mandatory prefetch for the component's
    // useSuspenseQuery.
    return context.queryClient.query(managedFeaturesOptions({ workspaceId, targetId }))
  },
  component: ManagedFeaturesPage,
})

function ManagedFeaturesPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceId = Number(params.workspaceId)
  const targetId = Number(params.targetId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided invalid-target view here instead of querying. Valid
  // ids render via ManagedFeaturesContent below, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
    return <ManagedFeaturesStatusView data={loaderData} />
  }
  return <ManagedFeaturesContent workspaceId={workspaceId} targetId={targetId} />
}

function ManagedFeaturesStatusView({ data }: { data: ManagedFeaturesView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  return (
    <main role="alert">
      <h1 className="text-2xl font-bold">{labels.invalidTarget}</h1>
      <p className="mt-2">{labels.invalidTargetBody}</p>
    </main>
  )
}

function ManagedFeaturesContent({ workspaceId, targetId }: { workspaceId: number; targetId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). The suspense read resolves
  // synchronously on SSR (dehydrated entry) and on client navigation
  // (loader awaits the same key before commit); any cold suspend is
  // covered by the route pendingComponent inside the shell.
  // signed-out/denied/invalid-target arrive as resolved values, not
  // throws, so the branches below render them unchanged.
  const { data } = useSuspenseQuery(managedFeaturesOptions({ workspaceId, targetId }))
  const search = Route.useSearch()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const [context, setContext] = useState<ManagedFeaturesContext | null>(data.status === 'ok' ? data.context : null)
  const [pendingFeature, setPendingFeature] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  if (data.status === 'invalid-target' || !context) {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.invalidTarget}</h1>
        <p className="mt-2">{labels.invalidTargetBody}</p>
      </main>
    )
  }

  const csrf = data.status === 'ok' ? data.csrf : null
  const featureLabel = (name: string): string => labels[`feature_${name}`] ?? name

  const toggle = async (name: string, restricted: boolean, revision: number) => {
    if (!csrf || pendingFeature) return
    setPendingFeature(name)
    setError(null)
    setNotice(null)
    const outcome = await setManagedFeatureRestriction({
      data: { workspaceId, targetId, feature: name, restricted, revision, csrf },
    })
    setPendingFeature(null)
    if (outcome.context) {
      setContext(outcome.context)
      setNotice(labels.saved)
      return
    }
    // Resync from Go so the next attempt uses current revisions and state.
    const fresh = await loadManagedFeatures({ data: { workspaceId, targetId } })
    if (fresh.status === 'ok') setContext(fresh.context)
    if (outcome.problem?.code === 'managed-feature-stale') {
      setError(labels.stale)
    } else if (outcome.problem?.code === 'managed-feature-unavailable') {
      setError(labels.failed)
    } else {
      setError(outcome.problem?.detail ?? labels.failed)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <header>
        <h1 tabIndex={-1} className="text-2xl font-bold outline-none">{labels.title}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces" params={{ workspaceId: String(workspaceId) }}>{labels.managedTitle}</Link>
        </p>
        {context.targetName ? (
          <p className="mt-2">{labels.workspace.replace('{{workspace}}', context.targetName)}</p>
        ) : null}
        <p className="mt-1 text-sm opacity-80">{labels.explanation}</p>
      </header>

      {search.error ? <p role="alert" className={alertVariants({ variant: 'destructive' })}>{search.error === 'managed-feature-stale' ? labels.stale : labels.failed}</p> : null}
      {search.saved ? <p role="status" className={alertVariants({ variant: 'success' })}>{labels.saved}</p> : null}
      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {notice ? (
        <Alert variant="success" role="status" >
          <span>{notice}</span>
        </Alert>
      ) : null}

      {context.features.map((feature) => (
        <section key={feature.name} aria-labelledby={`feature-${feature.name}`}>
          <h2 id={`feature-${feature.name}`} className="text-lg font-semibold">{featureLabel(feature.name)}</h2>
          {feature.restricted ? (
            <>
              <p className="mt-1">{labels.blocked}</p>
              <ul className="mt-1 list-inside list-disc">
                {feature.restrictions.map((restriction, index) => (
                  <li key={`${restriction.managingWorkspaceId}-${index}`}>
                    {labels.source.replace('{{workspace}}', restriction.managingWorkspaceName)} (
                    {restriction.direct ? labels.direct : labels.inherited})
                  </li>
                ))}
              </ul>
            </>
          ) : (
            <p className="mt-1">{labels.allowed}</p>
          )}
          {context.manager ? (
            <form method="post" className="mt-2" onSubmit={(event) => { event.preventDefault(); void toggle(feature.name, !feature.direct, feature.revision) }}>
              <input type="hidden" name="csrf" value={csrf ?? ''} />
              <input type="hidden" name="feature" value={feature.name} />
              <input type="hidden" name="restricted" value={String(!feature.direct)} />
              <input type="hidden" name="revision" value={feature.revision} />
              <Button type="submit" variant="outline" disabled={pendingFeature !== null || !csrf} aria-busy={pendingFeature === feature.name}>
                {feature.direct ? `${labels.remove} ${featureLabel(feature.name)}` : `${labels.restrict} ${featureLabel(feature.name)}`}
              </Button>
            </form>
          ) : null}
        </section>
      ))}
    </div>
  )
}
