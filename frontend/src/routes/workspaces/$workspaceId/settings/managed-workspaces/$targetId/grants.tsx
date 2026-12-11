import { Alert } from '../../../../../../components/ui/alert'
import { Button } from '../../../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { useSelector } from '@tanstack/react-form'
import { useAppForm } from '../../../../../../lib/app-form'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import type { ManagementGrants, ManagementRight } from '../../../../../../server/private-ui-types'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import { applyManagedGrants, managedGrantsOptions, previewManagedGrants, type ManagedGrantsView } from '../../../../../../server/managed-grants'
import { handleManagedControlsForm } from '../../../../../../server/managed-controls-form'

type Locale = 'en' | 'es'
type GrantCategory = 'limits' | 'features' | 'connections'

const CATEGORIES: GrantCategory[] = ['limits', 'features', 'connections']

type Labels = Record<string, string>

const LABELS: Record<Locale, Labels> = {
  en: {
    title: 'Management grants', home: 'Home', managedTitle: 'Managed workspaces',
    signedOut: 'Sign in to view management grants.', denied: 'Workspace not available',
    deniedBody: 'These grants are not available with your current permissions.',
    invalidTarget: 'Target workspace not available',
    invalidTargetBody: 'This workspace is not managed here. It may have been removed or transferred.',
    workspace: 'Workspace: {{workspace}}', manager: 'Managed by {{workspace}}.',
    direct: 'Direct grants', effective: 'Currently effective grants',
    restricted: "An ancestor's delegation restricts the effective grants.",
    sources: 'Inherited authority and sources (read only)',
    grants: 'Management grants', none: 'No management grants.',
    explanation: 'Exercise lets the manager change a category. Delegation lets it pass authority to managed descendants.',
    limits: 'Limits', features: 'Features', connections: 'Connections',
    exercise: 'Allow management', delegate: 'Allow delegation',
    exerciseYes: 'management allowed', exerciseNo: 'management not allowed',
    delegateYes: 'delegation allowed', delegateNo: 'delegation not allowed',
    pending: 'Approval requested', expired: 'This request has expired.',
    pendingStale: 'This request or your authority changed, or the request predates the current review. Review the current grants and submit a new request.',
    expires: 'Expires {{date}}',
    changes: 'Recent changes',
    changeRequested: 'Grants requested', changeUpdated: 'Grants updated',
    changeApproved: 'Grants approved', changeRejected: 'Grants rejected', changeExpired: 'Grants request expired',
    review: 'Review changes', edit: 'Edit grants', confirm: 'Confirm changes',
    changedRights: 'Rights in this change',
    pendingConsequences: 'Nothing changes until the owner approves the entire request. Applied settings remain. If downstream impact changes, the request must be reviewed again.',
    immediateConsequences: 'Changes take effect immediately. Applied settings remain.',
    downstreamNone: 'No downstream delegated authority is currently affected.',
    downstreamPending: 'If approved, downstream delegated authority currently affected would be lost in these areas:',
    downstreamImmediate: 'Downstream delegated authority affected immediately will be lost in these areas:',
    updated: 'The grants were updated.', requested: 'The owner has been asked to approve the changes.',
    stale: 'This request or your authority changed, or the request predates the current review. Review the current grants and submit a new request.',
    failed: 'The change could not be made. Check your authority and try again.',
  },
  es: {
    title: 'Derechos de gestión', home: 'Inicio', managedTitle: 'Espacios de trabajo gestionados',
    signedOut: 'Inicia sesión para ver los derechos de gestión.', denied: 'Espacio de trabajo no disponible',
    deniedBody: 'Estos derechos no están disponibles con tus permisos actuales.',
    invalidTarget: 'Espacio de destino no disponible',
    invalidTargetBody: 'Este espacio no se gestiona aquí. Puede haberse eliminado o transferido.',
    workspace: 'Espacio de trabajo: {{workspace}}', manager: 'Gestionado por {{workspace}}.',
    direct: 'Derechos directos', effective: 'Derechos efectivos actuales',
    restricted: 'La delegación de un espacio superior restringe los derechos efectivos.',
    sources: 'Autoridad heredada y fuentes (solo lectura)',
    grants: 'Derechos de gestión', none: 'No hay derechos de gestión.',
    explanation: 'Ejercer permite gestionar una categoría. Delegar permite pasar autoridad a espacios gestionados descendientes.',
    limits: 'Límites', features: 'Funciones', connections: 'Conexiones',
    exercise: 'Permitir gestión', delegate: 'Permitir delegación',
    exerciseYes: 'gestión permitida', exerciseNo: 'gestión no permitida',
    delegateYes: 'delegación permitida', delegateNo: 'delegación no permitida',
    pending: 'Aprobación solicitada', expired: 'Esta solicitud ha caducado.',
    pendingStale: 'Esta solicitud o tu autoridad cambiaron, o la solicitud es anterior a la revisión actual. Revisa los derechos actuales y envía una nueva solicitud.',
    expires: 'Caduca {{date}}',
    changes: 'Cambios recientes',
    changeRequested: 'Derechos solicitados', changeUpdated: 'Derechos actualizados',
    changeApproved: 'Derechos aprobados', changeRejected: 'Derechos rechazados', changeExpired: 'Solicitud de derechos caducada',
    review: 'Revisar cambios', edit: 'Editar derechos', confirm: 'Confirmar cambios',
    changedRights: 'Derechos en este cambio',
    pendingConsequences: 'Nada cambia hasta que el propietario apruebe toda la solicitud. Los ajustes aplicados permanecen. Si cambia el impacto en espacios inferiores, la solicitud debe revisarse de nuevo.',
    immediateConsequences: 'Los cambios entran en vigor inmediatamente. Los ajustes aplicados permanecen.',
    downstreamNone: 'Ninguna autoridad delegada inferior se ve afectada actualmente.',
    downstreamPending: 'Si se aprueba, se perdería la autoridad delegada inferior afectada actualmente en estas áreas:',
    downstreamImmediate: 'La autoridad delegada inferior afectada se perderá inmediatamente en estas áreas:',
    updated: 'Los derechos se actualizaron.', requested: 'Se ha pedido al propietario que apruebe los cambios.',
    stale: 'Esta solicitud o tu autoridad cambiaron, o la solicitud es anterior a la revisión actual. Revisa los derechos actuales y envía una nueva solicitud.',
    failed: 'No se pudo hacer el cambio. Revisa tu autoridad e inténtalo de nuevo.',
  },
}

const rootApi = getRouteApi('__root__')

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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants')({
  pendingComponent: RoutePending,
  server: { handlers: { POST: ({ request, params }) => handleManagedControlsForm(request, params.workspaceId, params.targetId, 'grants') } },
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const targetId = Number(params.targetId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
      return { status: 'invalid-target' as const }
    }
    // QUERY-17: critical page data, await (no .catch noop).
    // QUERY-10: this await is the mandatory prefetch for the component's
    // useSuspenseQuery.
    return context.queryClient.query(managedGrantsOptions({ workspaceId, targetId }))
  },
  component: ManagedGrantsPage,
})

const sameGrants = (a: ManagementGrants, b: ManagementGrants): boolean =>
  CATEGORIES.every((c) => a[c].exercise === b[c].exercise && a[c].delegate === b[c].delegate)

const expands = (draft: ManagementGrants, current: ManagementGrants): boolean =>
  CATEGORIES.some(
    (c) => (!current[c].exercise && draft[c].exercise) || (!current[c].delegate && draft[c].delegate),
  )

const emptyGrants = (g: ManagementGrants): boolean =>
  CATEGORIES.every((c) => !g[c].exercise && !g[c].delegate)

const EMPTY_GRANTS: ManagementGrants = {
  limits: { exercise: false, delegate: false },
  features: { exercise: false, delegate: false },
  connections: { exercise: false, delegate: false },
}

function GrantsSummary({ labels, grants }: { labels: Labels; grants: ManagementGrants }) {
  if (emptyGrants(grants)) return <p>{labels.none}</p>
  return (
    <ul className="mt-1 list-inside list-disc">
      {CATEGORIES.map((category) => (
        <li key={category}>
          {labels[category]}:{' '}
          {grants[category].exercise ? labels.exerciseYes : labels.exerciseNo}
          {'; '}
          {grants[category].delegate ? labels.delegateYes : labels.delegateNo}
        </li>
      ))}
    </ul>
  )
}

function rightDifference(labels: Labels, title: string, before: ManagementRight, after: ManagementRight) {
  if (before.exercise === after.exercise && before.delegate === after.delegate) return null
  const parts: string[] = []
  if (before.exercise !== after.exercise) {
    parts.push(`${before.exercise ? labels.exerciseYes : labels.exerciseNo} → ${after.exercise ? labels.exerciseYes : labels.exerciseNo}`)
  }
  if (before.delegate !== after.delegate) {
    parts.push(`${before.delegate ? labels.delegateYes : labels.delegateNo} → ${after.delegate ? labels.delegateYes : labels.delegateNo}`)
  }
  return (
    <li key={title}>
      {title}: {parts.join('; ')}
    </li>
  )
}

function ManagedGrantsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceId = Number(params.workspaceId)
  const targetId = Number(params.targetId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided invalid-target view here instead of querying. Valid
  // ids render via ManagedGrantsContent below, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
    return <ManagedGrantsStatusView data={loaderData} workspaceId={workspaceId} />
  }
  return <ManagedGrantsContent workspaceId={workspaceId} targetId={targetId} />
}

function ManagedGrantsStatusView({ data, workspaceId }: { data: ManagedGrantsView; workspaceId: number }) {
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

function ManagedGrantsContent({ workspaceId, targetId }: { workspaceId: number; targetId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). The suspense read resolves
  // synchronously on SSR (dehydrated entry) and on client navigation
  // (loader awaits the same key before commit); any cold suspend is
  // covered by the route pendingComponent inside the shell.
  // signed-out/denied/invalid-target arrive as resolved values, not
  // throws, so the branches below render them unchanged.
  const { data } = useSuspenseQuery(managedGrantsOptions({ workspaceId, targetId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()

  const [reviewToken, setReviewToken] = useState<string | null>(null)
  const [impact, setImpact] = useState<ManagementGrants | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const reviewRef = useRef<HTMLElement>(null)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])
  useEffect(() => {
    if (reviewToken) reviewRef.current?.focus()
  }, [reviewToken])

  const failWith = (code: string | undefined) => {
    setReviewToken(null)
    setImpact(null)
    if (code === 'grants-stale') {
      setError(labels.stale)
      void queryClient.invalidateQueries({ queryKey: ['managed-grants', { workspaceId, targetId }] })
    } else {
      setError(labels.failed)
    }
  }

  const reviewForm = useAppForm({
    defaultValues: data.status === 'ok' ? data.context.direct : EMPTY_GRANTS,
    onSubmit: async ({ value }) => {
      const csrf = data.status === 'ok' ? data.csrf : null
      const revision = data.status === 'ok' ? data.context.revision : null
      if (!csrf || revision === null) {
        setError(labels.failed)
        return
      }
      setError(null)
      setNotice(null)
      const outcome = await previewManagedGrants({
        data: { workspaceId, targetId, revision, grants: value, csrf },
      })
      if (outcome.review) {
        setImpact(outcome.review.impact)
        setReviewToken(outcome.review.reviewToken)
      } else {
        failWith(outcome.problem?.code)
      }
    },
  })
  const applyForm = useAppForm({
    defaultValues: { reviewToken: '' },
    onSubmit: async ({ value }) => {
      const csrf = data.status === 'ok' ? data.csrf : null
      const revision = data.status === 'ok' ? data.context.revision : null
      if (!value.reviewToken || !reviewToken || !csrf || revision === null) return
      setError(null)
      const outcome = await applyManagedGrants({
        data: { workspaceId, targetId, revision, grants: reviewForm.state.values, reviewToken: value.reviewToken, csrf },
      })
      setReviewToken(null)
      setImpact(null)
      if (outcome.result) {
        setNotice(outcome.result.status === 'pending-approval' ? labels.requested : labels.updated)
        void queryClient.invalidateQueries({ queryKey: ['managed-grants', { workspaceId, targetId }] })
      } else {
        failWith(outcome.problem?.code)
      }
    },
  })
  const submittingReview = useSelector(reviewForm.store, (state) => state.isSubmitting)
  const submittingApply = useSelector(applyForm.store, (state) => state.isSubmitting)
  const busy = submittingReview || submittingApply
  const currentDraft = useSelector(reviewForm.store, (state) => state.values)

  useEffect(() => {
    if (reviewToken) applyForm.setFieldValue('reviewToken', reviewToken)
  }, [reviewToken])
  useEffect(() => {
    if (data.status === 'ok' && !reviewToken) reviewForm.reset(data.context.direct)
  }, [data, reviewToken])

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

  const context = data.context
  const csrf = data.csrf
  const formatDate = (value: string) =>
    new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
  const reviewing = reviewToken !== null && impact !== null
  const draftExpands = expands(currentDraft, context.direct)
  const changeLabel = (action: string): string => {
    const key = {
      'managed_workspace.grants_requested': 'changeRequested',
      'managed_workspace.grants_updated': 'changeUpdated',
      'managed_workspace.grants_approved': 'changeApproved',
      'managed_workspace.grants_rejected': 'changeRejected',
      'managed_workspace.grants_expired': 'changeExpired',
    }[action]
    return key ? labels[key] : action
  }

  return (
    <div className="flex flex-col gap-6">
      <header>
        <h1 tabIndex={-1} className="text-2xl font-bold outline-none">{labels.title}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces" params={{ workspaceId: String(workspaceId) }}>{labels.managedTitle}</Link>
        </p>
        <p className="mt-2">{labels.workspace.replace('{{workspace}}', context.targetName)}</p>
        <p className="mt-1">{labels.manager.replace('{{workspace}}', context.managingWorkspaceName)}</p>
      </header>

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

      <section aria-labelledby="grants-direct-title">
        <h2 id="grants-direct-title" className="text-lg font-semibold">{labels.direct}</h2>
        <GrantsSummary labels={labels} grants={context.direct} />
      </section>

      <section aria-labelledby="grants-effective-title">
        <h2 id="grants-effective-title" className="text-lg font-semibold">{labels.effective}</h2>
        <GrantsSummary labels={labels} grants={context.effective} />
        {!sameGrants(context.direct, context.effective) ? <p className="mt-1">{labels.restricted}</p> : null}
      </section>

      {context.sources.length > 0 ? (
        <section aria-labelledby="grants-sources-title">
          <h2 id="grants-sources-title" className="text-lg font-semibold">{labels.sources}</h2>
          {context.sources.map((source) => (
            <div key={source.workspaceId} className="mt-2">
              <h3 className="font-semibold">{source.workspaceName}</h3>
              <GrantsSummary labels={labels} grants={source.grants} />
            </div>
          ))}
        </section>
      ) : null}

      {context.pending ? (
        <section aria-labelledby="grants-pending-title">
          <h2 id="grants-pending-title" className="text-lg font-semibold">{labels.pending}</h2>
          <GrantsSummary labels={labels} grants={context.pending.grants} />
          {context.pending.controls ? (
            <p className="mt-1">
              {labels.grants}:{' '}
              {CATEGORIES.map((category) =>
                category === 'limits'
                  ? labels.limits
                  : category === 'features'
                    ? labels.features
                    : labels.connections,
              ).join(', ')}
            </p>
          ) : null}
          {context.pending.expiresAt ? (
            <p className="mt-1">{labels.expires.replace('{{date}}', formatDate(context.pending.expiresAt))}</p>
          ) : null}
          {context.pending.expired ? (
            <p className="mt-1">{labels.expired}</p>
          ) : context.pending.stale ? (
            <p className="mt-1">{labels.pendingStale}</p>
          ) : null}
        </section>
      ) : null}

      {context.changes.length > 0 ? (
        <section aria-labelledby="grants-changes-title">
          <h2 id="grants-changes-title" className="text-lg font-semibold">{labels.changes}</h2>
          <ul className="mt-1 list-inside list-disc">
            {context.changes.map((change, index) => (
              <li key={`${change.action}-${change.createdAt}-${index}`}>
                {changeLabel(change.action)} — {change.managingWorkspace} — {formatDate(change.createdAt)}
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {context.manager ? (
        reviewing ? (
          <section ref={reviewRef} tabIndex={-1} aria-labelledby="grants-review-title" className="outline-none">
            <h2 id="grants-review-title" className="text-lg font-semibold">{labels.review}</h2>
            <GrantsSummary labels={labels} grants={currentDraft} />
            {!sameGrants(currentDraft, context.direct) ? (
              <>
                <h3 className="mt-3 font-semibold">{labels.changedRights}</h3>
                <ul className="mt-1 list-inside list-disc">
                  {CATEGORIES.map((category) =>
                    rightDifference(labels, labels[category], context.direct[category], currentDraft[category]),
                  )}
                </ul>
              </>
            ) : null}
            <p className="mt-2">{draftExpands ? labels.pendingConsequences : labels.immediateConsequences}</p>
            {emptyGrants(impact) ? (
              <p className="mt-1">{labels.downstreamNone}</p>
            ) : (
              <>
                <p className="mt-1">{draftExpands ? labels.downstreamPending : labels.downstreamImmediate}</p>
                <ul className="mt-1 list-inside list-disc">
                  {CATEGORIES.filter((category) => impact[category].exercise).map((category) => (
                    <li key={category}>{labels[category]}</li>
                  ))}
                </ul>
              </>
            )}
            <form method="post" onSubmit={(event) => { event.preventDefault(); void applyForm.handleSubmit() }} aria-busy={submittingApply} className="mt-4">
              <input type="hidden" name="csrf" value={csrf ?? ''} />
              <input type="hidden" name="revision" value={context.revision} />
              {CATEGORIES.flatMap((category) =>
                (['exercise', 'delegate'] as const)
                  .filter((right) => currentDraft[category][right])
                  .map((right) => <input key={`${category}.${right}`} type="hidden" name={`${category}.${right}`} value="on" />),
              )}
              <applyForm.AppField name="reviewToken">
                {(field) => <input type="hidden" name="reviewToken" value={field.state.value} onChange={(event) => field.handleChange(event.target.value)} />}
              </applyForm.AppField>
              <div className="flex flex-wrap gap-3">
                <Button
                  type="button"
                  variant="outline" className="min-h-11"
                  disabled={busy}
                  onClick={() => {
                    setReviewToken(null)
                    setImpact(null)
                    setError(null)
                  }}
                >
                  {labels.edit}
                </Button>
                <applyForm.SubmitButton name="action" value="apply" className="min-h-11" disabled={busy}>
                  {labels.confirm}
                </applyForm.SubmitButton>
              </div>
            </form>
          </section>
        ) : (
          <form method="post" onSubmit={(event) => { event.preventDefault(); void reviewForm.handleSubmit() }} className="flex flex-col gap-4" aria-busy={busy}>
            <input type="hidden" name="csrf" value={csrf ?? ''} />
            <input type="hidden" name="revision" value={context.revision} />
            <fieldset className="grid gap-1">
              <legend className="py-2 text-sm font-semibold">{labels.grants}</legend>
              <p className="text-sm opacity-80">{labels.explanation}</p>
              {CATEGORIES.map((category) => (
                <fieldset key={category} className="grid gap-1">
                  <legend className="py-2 text-sm font-semibold">{labels[category]}</legend>
                  <reviewForm.AppField name={`${category}.exercise`}>
                    {(field) => <field.CheckboxField id={`grants-${category}-exercise`} label={labels.exercise} disabled={busy} />}
                  </reviewForm.AppField>
                  <reviewForm.AppField name={`${category}.delegate`}>
                    {(field) => <field.CheckboxField id={`grants-${category}-delegate`} label={labels.delegate} disabled={busy} />}
                  </reviewForm.AppField>
                </fieldset>
              ))}
            </fieldset>
            <div>
              <reviewForm.SubmitButton className="min-h-11" disabled={busy}>
                {labels.review}
              </reviewForm.SubmitButton>
            </div>
          </form>
        )
      ) : null}
    </div>
  )
}
