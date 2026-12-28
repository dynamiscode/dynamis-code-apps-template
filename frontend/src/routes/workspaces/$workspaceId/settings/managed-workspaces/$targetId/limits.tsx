import { defineSettingsPage } from '../../../../../../settings/types'
import { Alert } from '../../../../../../components/ui/alert'
import { Button } from '../../../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { useSelector } from '@tanstack/react-form'
import { busyFormOptions, useAppForm } from '../../../../../../lib/app-form'
import { parseRouteId } from '../../../../../../lib/route-id'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending } from '../../../../../../lib/route-boundaries'
import { DeniedScreen } from '../../../../../../lib/status-screen'
import { withCommonLabels, useLabels } from '../../../../../../lib/locale'
import { useErrorNotice } from '../../../../../../lib/use-error-notice'
import type { ManagedLimits, ManagedLimitsContext } from '../../../../../../server/private-ui-types'
import { useSuspenseQuery } from '@tanstack/react-query'
import { applyManagedLimits, loadManagedLimits, managedLimitsOptions, previewManagedLimits } from '../../../../../../server/managed-limits'
import type { ManagedLimitsDraft, ManagedLimitsPreviewResult } from '../../../../../../server/managed-limits'
import { headingPageClass, headingSectionClass, pageStackClass, textLinkClass } from '../../../../../../lib/table-classes'

type LimitName = 'descendants' | 'memberships' | 'clients' | 'retainedBytes'

const ALL_LIMITS: LimitName[] = ['descendants', 'memberships', 'clients', 'retainedBytes']

type Labels = Record<string, string>

const LABELS = withCommonLabels({
    title: 'Limits',signedOut: 'Sign in to view these limits.',
    deniedBody: 'These limits are not available with your current permissions.',
    invalidTarget: 'Target workspace not available',
    invalidTargetBody: 'This workspace is not managed here. It may have been removed or transferred.',
    workspace: 'Workspace', direct: 'Direct limits',
    descendants: 'Descendant workspaces', memberships: 'Active memberships',
    clients: 'Clients (including archived)', retainedBytes: 'Retained file storage (bytes)',
    unlimited: 'Unlimited',
    help: 'Enter a non-negative whole number, or leave blank for Unlimited. Ancestor limits still apply.',
    retainedHelp: 'Retained versions and copies count. Deleting or archiving a file may not free capacity until retained versions and temporary data are permanently removed.',
    inherited: 'Inherited limits and sources',
    shared: 'Every listed limit applies to its own workspace and descendants. Capacity is shared, not reserved.',
    none: 'No inherited limits.',
    review: 'Review limits', save: 'Save limits', edit: 'Edit changes',
    warning: 'If a limit is below current usage, existing resources remain. Further growth is blocked until capacity is available.',
    invalid: 'Enter a non-negative whole number or leave the field blank.',
    checkFields: 'Check the highlighted fields, then try again.',
    authority: 'Limits could not be saved. Your management authority may have changed; contact the manager and try again.',
    saved: 'Limits saved.',
    stale: 'The reviewed settings or your authority changed. Review this update again before submitting.',
    failed: 'Limits could not be saved. Try again.',
    saving: 'Saving…',
}, {
    title: 'Límites',signedOut: 'Inicia sesión para ver estos límites.',
    deniedBody: 'Estos límites no están disponibles con tus permisos actuales.',
    invalidTarget: 'Espacio de destino no disponible',
    invalidTargetBody: 'Este espacio no se gestiona aquí. Puede haberse eliminado o transferido.',
    workspace: 'Espacio de trabajo', direct: 'Límites directos',
    descendants: 'Espacios descendientes', memberships: 'Membresías activas',
    clients: 'Clientes (incluidos los archivados)', retainedBytes: 'Almacenamiento de archivos retenidos (bytes)',
    unlimited: 'Sin límite',
    help: 'Introduce un número entero no negativo o deja el campo vacío para indicar que no hay límite. Los límites superiores siguen vigentes.',
    retainedHelp: 'Las versiones retenidas y las copias cuentan. Eliminar o archivar un archivo puede no liberar capacidad hasta que se eliminen permanentemente las versiones retenidas y los datos temporales.',
    inherited: 'Límites heredados y sus fuentes',
    shared: 'Cada límite se aplica a su propio espacio y sus descendientes. La capacidad es compartida, no reservada.',
    none: 'No hay límites heredados.',
    review: 'Revisar límites', save: 'Guardar límites', edit: 'Editar cambios',
    warning: 'Si un límite es inferior al uso actual, se conservan los recursos existentes. No se permiten aumentos hasta que haya capacidad.',
    invalid: 'Introduce un número entero no negativo o deja el campo vacío.',
    checkFields: 'Revisa los campos marcados e inténtalo de nuevo.',
    authority: 'No se pudieron guardar los límites. Es posible que tu autoridad haya cambiado; consulta al gestor y vuelve a intentarlo.',
    saved: 'Límites guardados.',
    stale: 'Los ajustes revisados o tu autoridad cambiaron. Vuelve a revisar esta actualización antes de enviarla.',
    failed: 'No se pudieron guardar los límites. Inténtalo de nuevo.',
    saving: 'Guardando…',
  })

const draftFrom = (limits: ManagedLimits): Record<LimitName, string> => ({
  descendants: limits.descendants === null ? '' : String(limits.descendants),
  memberships: limits.memberships === null ? '' : String(limits.memberships),
  clients: limits.clients === null ? '' : String(limits.clients),
  retainedBytes: limits.retainedBytes === null ? '' : String(limits.retainedBytes),
})



export const settings = defineSettingsPage({ id: 'managedLimits', scope: 'managed', path: '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/limits', label: { en: 'Limits', es: 'Límites' }, order: 1105, hidden: true, gate: { anyPermissions: ['invitations:read'], roles: ['owner', 'admin'] } })
export const Route = createFileRoute(
  '/workspaces/$workspaceId/settings/managed-workspaces/$targetId/limits',
)({
  pendingComponent: RoutePending,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const targetId = parseRouteId(params.targetId)
    if (workspaceId === null || targetId === null) {
      return { status: 'invalid-target' as const }
    }
    return context.queryClient.query(managedLimitsOptions({ workspaceId, targetId }))
  },
  component: ManagedLimitsPage,
})

function ManagedLimitsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceId = Number(params.workspaceId)
  const targetId = Number(params.targetId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided invalid-target view here instead of querying. Valid
  // ids render via ManagedLimitsContent below, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
    return loaderData.status === 'invalid-target' ? (
      <DeniedScreen title={labels.invalidTarget} body={labels.invalidTargetBody} alert={false}>
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </DeniedScreen>
    ) : null
  }
  return <ManagedLimitsContent workspaceId={workspaceId} targetId={targetId} />
}

function ManagedLimitsContent({ workspaceId, targetId }: { workspaceId: number; targetId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). The suspense read resolves
  // synchronously on SSR (dehydrated entry) and on client navigation
  // (loader awaits the same key before commit); any cold suspend is
  // covered by the route pendingComponent inside the shell.
  // signed-out/denied/invalid-target arrive as resolved values, not
  // throws, so the branches below render them unchanged.
  const { data } = useSuspenseQuery(managedLimitsOptions({ workspaceId, targetId }))
  const labels = useLabels(LABELS)

  const [context, setContext] = useState<ManagedLimitsContext | null>(data.status === 'ok' ? data.context : null)
  const [review, setReview] = useState(false)
  const [preview, setPreview] = useState<ManagedLimitsPreviewResult | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const { error, notice, setError, setNotice, errorRef } = useErrorNotice()
  const [staleCurrent, setStaleCurrent] = useState<ManagedLimits | null>(null)
  const [signedOut, setSignedOut] = useState(false)
  const reviewRef = useRef<HTMLElement>(null)

  const limitNames = (ctx: ManagedLimitsContext): LimitName[] => {
    const names: LimitName[] = ['descendants', 'memberships']
    if (ctx.filesEnabled) names.push('retainedBytes')
    if (ctx.clientsEnabled) names.push('clients')
    return names
  }
  const draftLimits = (ctx: ManagedLimitsContext): ManagedLimitsDraft => {
    const limits: ManagedLimitsDraft = {}
    for (const name of limitNames(ctx)) limits[name] = reviewForm.state.values[name]
    return limits
  }
  const backToEditOnStale = async () => {
    const fresh = await loadManagedLimits({ data: { workspaceId, targetId } })
    if (fresh.status === 'ok') {
      setContext(fresh.context)
      setStaleCurrent(fresh.context.direct)
    }
    setPreview(null)
    setReview(false)
    setError(labels.stale)
  }
  const [reviewBusy, setReviewBusy] = useState<string | null>(null)
  const reviewForm = useAppForm(busyFormOptions({
    busyKey: 'review', setBusy: setReviewBusy,
    defaultValues:
      data.status === 'ok' ? draftFrom(data.context.direct) : draftFrom({ descendants: null, memberships: null, clients: null, retainedBytes: null }),
    onSubmit: async () => {
      if (!context) return
      setError(null)
      setNotice(null)
      setFields({})
      const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
      const outcome = await previewManagedLimits({
        data: { workspaceId, targetId, revision: context.revision, limits: draftLimits(context), csrf },
      })
      if (outcome.status === 401) {
        setSignedOut(true)
        return
      }
      if (outcome.review) {
        setPreview(outcome.review)
        setReview(true)
        return
      }
      if (outcome.status === 422) {
        setFields(outcome.problem?.fields ?? {})
        setError(outcome.problem?.fields?.limits ?? labels.checkFields)
        return
      }
      if (outcome.status === 409) {
        await backToEditOnStale()
        return
      }
      if (outcome.status === 403) {
        setError(labels.authority)
        return
      }
      setError(labels.failed)
    },
  }))
  const [saveBusy, setSaveBusy] = useState<string | null>(null)
  const applyForm = useAppForm(busyFormOptions({
    busyKey: 'apply', setBusy: setSaveBusy,
    defaultValues: { reviewToken: '' },
    onSubmit: async (value) => {
      if (!context || !preview || !value.reviewToken) return
      setError(null)
      setNotice(null)
      setFields({})
      const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
      const outcome = await applyManagedLimits({
        data: { workspaceId, targetId, revision: context.revision, limits: draftLimits(context), reviewToken: value.reviewToken, csrf },
      })
      if (outcome.status === 401) {
        setSignedOut(true)
        return
      }
      if (outcome.result) {
        setContext(outcome.result)
        reviewForm.reset(draftFrom(outcome.result.direct))
        setStaleCurrent(null)
        setPreview(null)
        setReview(false)
        setNotice(labels.saved)
        return
      }
      if (outcome.status === 422) {
        setFields(outcome.problem?.fields ?? {})
        setError(outcome.problem?.fields?.limits ?? labels.checkFields)
        setPreview(null)
        setReview(false)
        return
      }
      if (outcome.status === 409) {
        await backToEditOnStale()
        return
      }
      if (outcome.status === 403) {
        setError(labels.authority)
        setPreview(null)
        setReview(false)
        return
      }
      setError(labels.failed)
      setPreview(null)
      setReview(false)
    },
  }))
  const busy = reviewBusy !== null || saveBusy !== null
  useEffect(() => {
    if (preview) applyForm.setFieldValue('reviewToken', preview.reviewToken)
  }, [preview])
  const draft = useSelector(reviewForm.store, (state) => state.values)

  useEffect(() => {
    if (review) reviewRef.current?.focus()
  }, [review])

  if (signedOut || data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <DeniedScreen title={labels.denied} body={labels.deniedBody} alert={false}>
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </DeniedScreen>
    )
  }
  if (data.status === 'invalid-target' || !context) {
    return (
      <DeniedScreen title={labels.invalidTarget} body={labels.invalidTargetBody} alert={false}>
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </DeniedScreen>
    )
  }

  const names: LimitName[] = ['descendants', 'memberships']
  if (context.filesEnabled) names.push('retainedBytes')
  if (context.clientsEnabled) names.push('clients')
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  const limitList = (limits: ManagedLimits) => (
    <ul className="flex flex-col gap-1">
      {names.map((name) => (
        <li key={name}>{labels[name]}: {limits[name] === null ? labels.unlimited : String(limits[name])}</li>
      ))}
    </ul>
  )

  return (
    <main className={pageStackClass}>
      <h1 className={headingPageClass} tabIndex={error ? -1 : undefined}>{labels.title}</h1>
      <p className="mt-2">{labels.workspace}: {context.targetName}</p>

      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="mt-4">
          <span>{error}</span>
        </Alert>
      ) : null}
      {notice ? (
        <p role="status" className="mt-4">{notice}</p>
      ) : null}

      {staleCurrent ? (
        <section aria-labelledby="limits-current" className="mt-6">
          <h2 id="limits-current" className={headingSectionClass}>{labels.direct}</h2>
          <div className="mt-2">{limitList(staleCurrent)}</div>
        </section>
      ) : null}

      <h2 className="mt-6 text-lg font-semibold">{labels.direct}</h2>
      {context.editable ? (
        review ? (
          <section ref={reviewRef} tabIndex={-1} aria-labelledby="limits-review-title" className="mt-4 flex flex-col gap-4">
            <h3 id="limits-review-title" className="font-semibold">{labels.review}</h3>
            <ul className="flex flex-col gap-1">
              {names.map((name) => (
                <li key={name}>{labels[name]}: {preview ? (preview.limits[name] === null || preview.limits[name] === undefined ? labels.unlimited : String(preview.limits[name])) : (draft[name].trim() === '' ? labels.unlimited : draft[name].trim())}</li>
              ))}
            </ul>
            <p role="alert">{labels.warning}</p>
            <form method="post" onSubmit={(event) => { event.preventDefault(); void applyForm.handleSubmit() }} aria-busy={busy} className="flex flex-col gap-4"><applyForm.AppForm>
              <input type="hidden" name="revision" value={context.revision} />
              {names.map((name) => (
                <input key={name} type="hidden" name={name} value={draft[name]} />
              ))}
              <applyForm.AppField name="reviewToken">
                {(field) => <input type="hidden" name="reviewToken" value={field.state.value} onChange={(event) => field.handleChange(event.target.value)} />}
              </applyForm.AppField>
              <div className="flex flex-wrap gap-3">
                <Button type="button" variant="outline" disabled={busy} onClick={() => { setReview(false); setPreview(null); setError(null) }}>{labels.edit}</Button>
                <applyForm.SubmitButton name="action" value="apply" disabled={busy} pendingChildren={labels.saving}>{labels.save}</applyForm.SubmitButton>
              </div>
            </applyForm.AppForm></form>
          </section>
        ) : (
          <form onSubmit={(event) => { event.preventDefault(); void reviewForm.handleSubmit() }} noValidate className="mt-4 flex flex-col gap-4"><reviewForm.AppForm>
            <input type="hidden" name="revision" value={context.revision} />
            <p>{labels.help}</p>
            {names.map((name) => (
              <div key={name} className="flex flex-col gap-1">
                <reviewForm.AppField name={name}>
                  {(field) => (
                    <field.TextField
                      id={`limits-${name}`}
                      label={labels[name]}
                      labelClassName=""
                      type="text" inputMode="numeric" pattern="[0-9]*" autoComplete="off"
                      className="w-full max-w-xl"
                      error={fields[name] ?? null}
                      help={name === 'retainedBytes' ? labels.retainedHelp : undefined}
                      helpId={name === 'retainedBytes' ? 'limits-retained-help' : undefined}
                    />
                  )}
                </reviewForm.AppField>
              </div>
            ))}
            <div>
              <reviewForm.SubmitButton disabled={busy}>{labels.review}</reviewForm.SubmitButton>
            </div>
          </reviewForm.AppForm></form>
        )
      ) : (
        <div className="mt-2">
          {limitList(context.direct)}
          {context.filesEnabled ? <p className="mt-2 text-sm text-muted-foreground">{labels.retainedHelp}</p> : null}
        </div>
      )}

      <section aria-labelledby="limits-inherited-title" className="mt-8">
        <h2 id="limits-inherited-title" className={headingSectionClass}>{labels.inherited}</h2>
        <p className="mt-2">{labels.shared}</p>
        {context.inherited.length === 0 ? (
          <p className="mt-2">{labels.none}</p>
        ) : (
          context.inherited.map((source) => (
            <section key={source.workspaceName} className="mt-4">
              <h3 className="font-semibold">{source.workspaceName}</h3>
              <div className="mt-1">{limitList(source)}</div>
            </section>
          ))
        )}
      </section>
    </main>
  )
}
