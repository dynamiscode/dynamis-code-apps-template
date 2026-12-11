import { Alert, alertVariants } from '../../../../../../components/ui/alert'
import { Button } from '../../../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSelector } from '@tanstack/react-form'
import { useSuspenseQuery } from '@tanstack/react-query'
import { useAppForm } from '../../../../../../lib/app-form'
import { z } from 'zod'
import type { ManagedConnectionSummary } from '../../../../../../server/private-ui-types'
import {
  applyManagedConnection,
  loadManagedConnections,
  managedConnectionsOptions,
  removeManagedConnection,
  type ManagedConnectionsView,
} from '../../../../../../server/managed-connections'

type Locale = 'en' | 'es'
type Review = '' | 'apply' | 'remove'
type Labels = Record<string, string>

const LABELS: Record<Locale, Labels> = {
  en: {
    title: 'Connections', managedTitle: 'Managed workspaces', home: 'Home',
    signedOut: 'Sign in to view managed connections.', denied: 'Workspace not available',
    deniedBody: 'Only a managing owner or admin with the connections grant can manage this connection.',
    invalidTarget: 'Target workspace not available',
    invalidTargetBody: 'This workspace is not managed here. It may have been removed or transferred, so nothing was changed.',
    target: 'Target workspace: {{workspace}}',
    effective: 'Effective connection', applied: 'Your applied connection', source: 'Your saved workspace connection',
    unconfigured: 'No connection is configured.',
    provider: 'Provider', senderName: 'Sender name', senderAddress: 'Sender address',
    instance: 'Instance default', local: 'Local connection', locked: 'Locked', managedBy: 'Managed by {{workspace}}',
    deliveryFailed: 'The last delivery using this connection failed. Check the provider settings and credentials, then reapply the connection and retry. No fallback was used.',
    outdated: 'The source connection has changed. Review and reapply it to update this snapshot.',
    rotationWarning: 'Changing credentials does not update managed snapshots. Reapply the connection to each target after rotation.',
    reviewApply: 'Review application', reviewRemove: 'Review removal',
    fallback: 'After removal, the next authorized managed connection, local connection, or instance default becomes active.',
    edit: 'Edit email', apply: 'Apply connection', remove: 'Remove connection',
    saved: 'Connection updated.',
    stale: 'The connection or authority changed. Review the current configuration again before confirming.',
    forbidden: 'Your authority changed. Ask an owner to review your management grants.',
    unavailable: 'No valid source or fallback connection is available. Configure one and try again.',
    failed: 'The connection could not be updated. Check the source configuration and try again. Nothing was changed.',
  },
  es: {
    title: 'Conexiones', managedTitle: 'Espacios de trabajo gestionados', home: 'Inicio',
    signedOut: 'Inicia sesión para ver las conexiones gestionadas.', denied: 'Espacio de trabajo no disponible',
    deniedBody: 'Solo un propietario o administrador gestor con el derecho de conexiones puede gestionar esta conexión.',
    invalidTarget: 'Espacio de destino no disponible',
    invalidTargetBody: 'Este espacio no se gestiona aquí. Puede haberse eliminado o transferido, así que no se cambió nada.',
    target: 'Espacio de destino: {{workspace}}',
    effective: 'Conexión efectiva', applied: 'Tu conexión aplicada', source: 'La conexión guardada de tu espacio',
    unconfigured: 'No hay una conexión configurada.',
    provider: 'Proveedor', senderName: 'Nombre del remitente', senderAddress: 'Dirección del remitente',
    instance: 'Configuración predeterminada de la instancia', local: 'Conexión local', locked: 'Bloqueada', managedBy: 'Gestionada por {{workspace}}',
    deliveryFailed: 'Falló el último envío con esta conexión. Comprueba la configuración y las credenciales del proveedor, vuelve a aplicar la conexión e inténtalo de nuevo. No se usó una conexión alternativa.',
    outdated: 'La conexión de origen cambió. Revísala y vuelve a aplicarla para actualizar esta copia.',
    rotationWarning: 'Cambiar las credenciales no actualiza las copias gestionadas. Vuelve a aplicar la conexión a cada destino después de rotarlas.',
    reviewApply: 'Revisar aplicación', reviewRemove: 'Revisar eliminación',
    fallback: 'Al eliminarla, se activa la siguiente conexión gestionada autorizada, la conexión local o la configuración predeterminada de la instancia.',
    edit: 'Editar correo', apply: 'Aplicar conexión', remove: 'Eliminar conexión',
    saved: 'Conexión actualizada.',
    stale: 'La conexión o los permisos cambiaron. Revisa la configuración actual antes de confirmar.',
    forbidden: 'Tus permisos cambiaron. Pide a un propietario que revise tus permisos de gestión.',
    unavailable: 'No hay una conexión de origen o alternativa válida. Configura una y vuelve a intentarlo.',
    failed: 'No se pudo actualizar la conexión. Comprueba la configuración de origen y vuelve a intentarlo. No se cambió nada.',
  },
}

const rootApi = getRouteApi('__root__')

// saved: '1' | 1 | true -> true, else false; catch+prefault keeps keys always present, as manual validator.
const managedConnectionsSearchSchema = z.object({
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/$targetId/connections')({
  pendingComponent: RoutePending,
  // Server-only dependencies must stay out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../../../server/managed-workspaces-native')).handleManagedWorkspaceForm(request, Number(params.workspaceId), Number(params.targetId), 'connections') } },
  validateSearch: managedConnectionsSearchSchema,
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const targetId = Number(params.targetId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
      return { status: 'invalid-target' as const }
    }
    // QUERY-17: managed connections are critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as before.
    // QUERY-10: this await is the mandatory prefetch for the component's
    // useSuspenseQuery.
    return context.queryClient.query(managedConnectionsOptions({ workspaceId, targetId }))
  },
  component: ManagedConnectionsPage,
})

function errorLabel(labels: Labels, code: string | undefined): string {
  switch (code) {
    case 'connection-stale':
      return labels.stale
    case 'connection-unavailable':
      return labels.unavailable
    case 'managed-connections-denied':
    case 'target-invalid':
      return labels.forbidden
    default:
      return labels.failed
  }
}

function ManagedConnectionsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceId = Number(params.workspaceId)
  const targetId = Number(params.targetId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided invalid-target view here instead of querying. Valid
  // ids render via ManagedConnectionsContent below, whose options the
  // loader already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
    return <ManagedConnectionsStatusView data={loaderData} workspaceId={workspaceId} />
  }
  return <ManagedConnectionsContent workspaceId={workspaceId} targetId={targetId} />
}

function ManagedConnectionsStatusView({ data, workspaceId }: { data: ManagedConnectionsView; workspaceId: number }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const invalid = data.status === 'invalid-target'
  return (
    <main role="alert">
      <h1 className="text-2xl font-bold">{invalid ? labels.invalidTarget : labels.denied}</h1>
      <p className="mt-2">{invalid ? labels.invalidTargetBody : labels.deniedBody}</p>
      <p className="mt-2">
        <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces" params={{ workspaceId: String(workspaceId) }}>{labels.managedTitle}</Link>
      </p>
    </main>
  )
}

function ManagedConnectionsContent({ workspaceId, targetId }: { workspaceId: number; targetId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). The suspense read resolves
  // synchronously on SSR (dehydrated entry) and on client navigation
  // (loader awaits the same key before commit); any cold suspend is
  // covered by the route pendingComponent inside the shell.
  // signed-out/denied/invalid-target arrive as resolved values, not
  // throws, so the branches below render them unchanged.
  const { data } = useSuspenseQuery(managedConnectionsOptions({ workspaceId, targetId }))
  const search = Route.useSearch()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const [view, setView] = useState(data.status === 'ok' ? data.context : null)
  const [review, setReview] = useState<Review>('')
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const reviewRef = useRef<HTMLElement>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])
  useEffect(() => {
    if (review) reviewRef.current?.focus()
  }, [review])
  useEffect(() => {
    if (!error) headingRef.current?.focus()
    // Run once on mount, like the legacy page's heading autofocus.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  async function submitReview(action: 'apply' | 'remove', reviewToken: string) {
    const csrf = data.status === 'ok' ? data.csrf : null
    if (!csrf || !reviewToken) return
    setError(null)
    setNotice(null)
    const mutate = action === 'apply' ? applyManagedConnection : removeManagedConnection
    const outcome = await mutate({ data: { workspaceId, targetId, reviewToken, csrf } })
    setReview('')
    if (outcome.result) {
      const fresh = await loadManagedConnections({ data: { workspaceId, targetId } })
      if (fresh.status === 'ok') setView(fresh.context)
      setNotice(labels.saved)
    } else {
      setError(errorLabel(labels, outcome.problem?.code))
    }
  }

  const applyForm = useAppForm({
    defaultValues: { reviewToken: '' },
    onSubmit: async ({ value }) => submitReview('apply', value.reviewToken),
  })
  const removeForm = useAppForm({
    defaultValues: { reviewToken: '' },
    onSubmit: async ({ value }) => submitReview('remove', value.reviewToken),
  })
  const applying = useSelector(applyForm.store, (state) => state.isSubmitting)
  const removing = useSelector(removeForm.store, (state) => state.isSubmitting)
  const busy = applying || removing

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
  if (data.status === 'denied' || data.status === 'invalid-target') {
    const invalid = data.status === 'invalid-target'
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{invalid ? labels.invalidTarget : labels.denied}</h1>
        <p className="mt-2">{invalid ? labels.invalidTargetBody : labels.deniedBody}</p>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces" params={{ workspaceId: String(workspaceId) }}>{labels.managedTitle}</Link>
        </p>
      </main>
    )
  }
  if (!view) return null

  const summary = (item: ManagedConnectionSummary) => (
    <>
      {!item.configured ? (
        <p>{labels.unconfigured}</p>
      ) : (
        <>
          <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-4">
            <dt className="font-semibold">{labels.provider}</dt>
            <dd className="min-w-0 break-all">{item.provider}</dd>
            <dt className="font-semibold">{labels.senderName}</dt>
            <dd className="min-w-0 break-all">{item.senderName}</dd>
            <dt className="font-semibold">{labels.senderAddress}</dt>
            <dd className="min-w-0 break-all">{item.senderAddress}</dd>
          </dl>
          {item.instanceDefault ? (
            <p className="mt-2">{labels.instance}</p>
          ) : item.managerName ? (
            <p className="mt-2">{labels.managedBy.replace('{{workspace}}', item.managerName)}</p>
          ) : (
            <p className="mt-2">{labels.local}</p>
          )}
          {item.locked ? <p className="mt-2">{labels.locked}</p> : null}
        </>
      )}
    </>
  )


  return (
    <div className="flex flex-col gap-6">
      <header>
        <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-bold outline-none">{labels.title}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces" params={{ workspaceId: String(workspaceId) }}>{labels.managedTitle}</Link>
        </p>
        <p className="mt-2">{labels.target.replace('{{workspace}}', view.targetName)}</p>
      </header>

      {search.error ? <p role="alert" className={alertVariants({ variant: 'destructive' })}>{errorLabel(labels, search.error)}</p> : null}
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

      <section>
        <h2 className="text-lg font-semibold">{labels.effective}</h2>
        {summary(view.effective)}
      </section>

      <section>
        <h2 className="text-lg font-semibold">{labels.applied}</h2>
        {view.applied ? summary(view.applied) : <p className="mt-2">{labels.unconfigured}</p>}
      </section>

      {view.deliveryFailed ? (
        <Alert variant="destructive" role="alert" >
          <span>{labels.deliveryFailed}</span>
        </Alert>
      ) : null}
      {view.appliedOutdated ? (
        <Alert role="status" >
          <span>{labels.outdated}</span>
        </Alert>
      ) : null}

      <section>
        <h2 className="text-lg font-semibold">{labels.source}</h2>
        {summary(view.source)}
      </section>

      <p>{labels.rotationWarning}</p>
      <noscript>
        {view.source.configured ? <details><summary>{labels.reviewApply}</summary>{summary(view.afterApply)}
          <form method="post">
            <input type="hidden" name="csrf" value={data.csrf ?? ''} />
            <input type="hidden" name="action" value="apply" />
            <input type="hidden" name="reviewToken" value={view.reviewToken} />
            <Button type="submit" disabled={!data.csrf}>{labels.apply}</Button>
          </form>
        </details> : null}
        {view.applied ? <details><summary>{labels.reviewRemove}</summary><p>{labels.fallback}</p>{summary(view.afterRemoval)}
          <form method="post">
            <input type="hidden" name="csrf" value={data.csrf ?? ''} />
            <input type="hidden" name="action" value="remove" />
            <input type="hidden" name="reviewToken" value={view.reviewToken} />
            <Button type="submit" disabled={!data.csrf || !view.afterRemoval.configured}>{labels.remove}</Button>
          </form>
        </details> : null}
      </noscript>

      {review === 'apply' ? (
        <section ref={reviewRef} tabIndex={-1} aria-labelledby="connection-review-apply-title" className="outline-none">
          <h2 id="connection-review-apply-title" className="text-lg font-semibold">{labels.reviewApply}</h2>
          {summary(view.afterApply)}
          <form method="post" onSubmit={(event) => { event.preventDefault(); void applyForm.handleSubmit() }} aria-busy={applying} className="mt-4 flex flex-wrap gap-2">
            <input type="hidden" name="csrf" value={data.csrf ?? ''} />
            <applyForm.AppField name="reviewToken">
              {(field) => <input type="hidden" name="reviewToken" value={field.state.value} onChange={(event) => field.handleChange(event.target.value)} />}
            </applyForm.AppField>
            <Button type="button" variant="outline" className="min-h-11" disabled={busy} onClick={() => setReview('')}>{labels.edit}</Button>
            <applyForm.SubmitButton className="min-h-11" disabled={busy}>{labels.apply}</applyForm.SubmitButton>
          </form>
        </section>
      ) : review === 'remove' ? (
        <section ref={reviewRef} tabIndex={-1} aria-labelledby="connection-review-remove-title" className="outline-none">
          <h2 id="connection-review-remove-title" className="text-lg font-semibold">{labels.reviewRemove}</h2>
          <p className="mt-2">{labels.fallback}</p>
          {summary(view.afterRemoval)}
          {!view.afterRemoval.configured ? (
            <Alert variant="destructive" role="alert" className="mt-2">
              <span>{labels.unavailable}</span>
            </Alert>
          ) : null}
          <form method="post" onSubmit={(event) => { event.preventDefault(); void removeForm.handleSubmit() }} aria-busy={removing} className="mt-4 flex flex-wrap gap-2">
            <input type="hidden" name="csrf" value={data.csrf ?? ''} />
            <removeForm.AppField name="reviewToken">
              {(field) => <input type="hidden" name="reviewToken" value={field.state.value} onChange={(event) => field.handleChange(event.target.value)} />}
            </removeForm.AppField>
            <Button type="button" variant="outline" className="min-h-11" disabled={busy} onClick={() => setReview('')}>{labels.edit}</Button>
            <removeForm.SubmitButton className="min-h-11" disabled={busy || !view.afterRemoval.configured}>{labels.remove}</removeForm.SubmitButton>
          </form>
        </section>
      ) : (
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            className="min-h-11"
            disabled={!view.source.configured}
            onClick={() => { setError(null); setNotice(null); applyForm.setFieldValue('reviewToken', view.reviewToken); setReview('apply') }}
          >
            {labels.reviewApply}
          </Button>
          {view.applied ? (
            <Button
              type="button"
              variant="outline" className="min-h-11"
              onClick={() => { setError(null); setNotice(null); removeForm.setFieldValue('reviewToken', view.reviewToken); setReview('remove') }}
            >
              {labels.reviewRemove}
            </Button>
          ) : null}
        </div>
      )}
    </div>
  )
}
