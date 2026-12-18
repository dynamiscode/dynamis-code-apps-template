import { Alert } from '../../../../../../../components/ui/alert'
import { Collapsible } from '../../../../../../../components/ui/collapsible'
import { Checkbox } from '../../../../../../../components/ui/checkbox'
import { Button } from '../../../../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { useSelector } from '@tanstack/react-form'
import { SelectField, busyFormOptions, CsrfHidden, NumberField, useAppForm } from '../../../../../../../lib/app-form'
import { parseRouteId } from '../../../../../../../lib/route-id'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending } from '../../../../../../../lib/route-boundaries'
import { DeniedScreen } from '../../../../../../../lib/status-screen'
import { createLabels, withCommonLabels, useLocale, useLabels } from '../../../../../../../lib/locale'
import { useErrorNotice } from '../../../../../../../lib/use-error-notice'
import type { ManagementPresetControls, PresetPreviewResult } from '../../../../../../../server/private-ui-types'
import { useSuspenseQuery } from '@tanstack/react-query'
import { applyPreset, presetApplyOptions, previewPresetApply, type PresetApplyView } from '../../../../../../../server/workspace-preset-apply'
import { handleNativePresetApply } from '../../../../../../../server/preset-apply-native'
import {headingPageClass, headingSectionClass, textLinkClass, MUTED_TEXT, pageStackClass} from '../../../../../../../lib/table-classes'

type Action = '' | 'set' | 'reset'
type LimitName = 'descendants' | 'memberships' | 'clients' | 'retainedBytes'
type GrantCategory = 'limits' | 'features' | 'connections'

interface LimitDraft {
  action: Action
  value: string
}

interface Draft {
  presetId: string
  grantsAction: '' | 'set'
  grants: Record<GrantCategory, { exercise: boolean; delegate: boolean }>
  limits: Record<LimitName, LimitDraft>
  features: Record<string, Action>
  connection: Action
}

const LIMIT_NAMES: LimitName[] = ['descendants', 'memberships', 'clients', 'retainedBytes']
const GRANT_CATEGORIES: GrantCategory[] = ['limits', 'features', 'connections']

const blankDraft = (): Draft => ({
  presetId: '',
  grantsAction: '',
  grants: {
    limits: { exercise: false, delegate: false },
    features: { exercise: false, delegate: false },
    connections: { exercise: false, delegate: false },
  },
  limits: {
    descendants: { action: '', value: '' },
    memberships: { action: '', value: '' },
    clients: { action: '', value: '' },
    retainedBytes: { action: '', value: '' },
  },
  features: {},
  connection: '',
})

const draftFromControls = (controls: ManagementPresetControls, presetId: string): Draft => {
  const draft = blankDraft()
  draft.presetId = presetId
  if (controls.grants) {
    draft.grantsAction = 'set'
    draft.grants = {
      limits: controls.grants.limits,
      features: controls.grants.features,
      connections: controls.grants.connections,
    }
  }
  for (const name of LIMIT_NAMES) {
    const limit = controls[name]
    if (limit) draft.limits[name] = { action: limit.action, value: limit.value === undefined ? '' : String(limit.value) }
  }
  for (const [feature, action] of Object.entries(controls.features ?? {})) draft.features[feature] = action
  draft.connection = controls.connection ?? ''
  return draft
}

// Returns null when a "set" limit has no valid non-negative integer value.
const controlsFromDraft = (draft: Draft): ManagementPresetControls | null => {
  const controls: ManagementPresetControls = {}
  if (draft.presetId) controls.preset_id = draft.presetId
  if (draft.grantsAction === 'set') controls.grants = draft.grants
  for (const name of LIMIT_NAMES) {
    const limit = draft.limits[name]
    if (limit.action === 'set') {
      if (!/^\d+$/.test(limit.value.trim())) return null
      controls[name] = { action: 'set', value: Number(limit.value) }
    } else if (limit.action === 'reset') {
      controls[name] = { action: 'reset' }
    }
  }
  const features: NonNullable<ManagementPresetControls['features']> = {}
  for (const [feature, action] of Object.entries(draft.features)) {
    if (action) features[feature] = action
  }
  if (Object.keys(features).length > 0) controls.features = features
  if (draft.connection) controls.connection = draft.connection === 'set' ? 'set' : 'reset'
  return controls
}

type Labels = Record<string, string>

const LABELS = withCommonLabels({
    title: 'Apply a preset', managedTitle: 'Managed workspaces',    signedOut: 'Sign in to apply a preset.',    deniedBody: 'Only a managing owner or admin can apply a preset to a managed workspace.',
    invalidTarget: 'Target workspace not available',
    invalidTargetBody: 'This workspace is not managed here. It may have been removed or transferred, so nothing was applied.',
    target: 'Target workspace: {{workspace}}',
    customizeHelp: 'Customize this copy for one workspace. The saved preset and other workspaces do not change.',
    choose: 'Saved preset', choosePrompt: 'Choose a preset', load: 'Load preset',
    replaceConfirm: 'I understand loading a preset replaces unsaved control edits.',
    detach: 'Remove preset attribution',
    detachHelp: 'Remove the preset attribution from this draft and keep the selected controls. Review again before submitting.',
    resetHelp: "Reset removes only your workspace's control. An ancestor's control can still apply.",
    grants: 'Management grants', grantsExplanation: 'Exercise lets the manager change a category. Delegation lets it pass authority to managed descendants.',
    grantsLimits: 'Limits', grantsFeatures: 'Features', grantsConnections: 'Connections',
    exercise: 'Allow management', delegate: 'Allow delegation',
    exerciseYes: 'management allowed', exerciseNo: 'management not allowed',
    delegateYes: 'delegation allowed', delegateNo: 'delegation not allowed',
    limits: 'Limits', descendants: 'Managed workspaces', memberships: 'Memberships', clients: 'Clients',
    fileBytes: 'Retained file storage (bytes)', limitValue: 'Limit value for {{limit}}',
    limitValueIncrease: 'Increase limit value', limitValueDecrease: 'Decrease limit value',
    set: 'Set', reset: 'Reset my control', unchanged: 'Leave unchanged',
    featuresTitle: 'Feature restrictions',
    featureClients: 'Clients', featureCatalog: 'Catalog', featureTransactions: 'Transactions', featureFiles: 'Files',
    restrict: 'Restrict', otherUnchanged: 'Other features remain unchanged.',
    connectionTitle: 'Connections',
    connectionHelp: 'Set uses your workspace connection without exposing credentials.',
    provider: 'Provider', senderAddress: 'Sender address', senderName: 'Sender name',
    review: 'Review changes', edit: 'Edit changes', apply: 'Apply reviewed changes',
    pendingHelp: 'The entire update awaits owner approval for up to seven days. Current settings remain unchanged until approval. A changed proposal requires a new request.',
    confirmApply: 'I reviewed this snapshot and understand applying it changes the target workspace.',
    applied: 'The reviewed update was applied.', pending: 'The entire update was sent for owner approval.',
    stale: 'The reviewed settings or your authority changed. Review this update again before submitting.',
    unavailable: 'A control in this request is unavailable. Remove it from this snapshot or install the required feature, then review again.',
    failed: 'The update could not be reviewed or applied. Check the controls and your authority, confirm before loading a preset, then review again.',
}, {
    title: 'Aplicar un preajuste', managedTitle: 'Espacios de trabajo gestionados',    signedOut: 'Inicia sesión para aplicar un preajuste.',    deniedBody: 'Solo un propietario o administrador gestor puede aplicar un preajuste a un espacio gestionado.',
    invalidTarget: 'Espacio de destino no disponible',
    invalidTargetBody: 'Este espacio no se gestiona aquí. Puede haberse eliminado o transferido, así que no se aplicó nada.',
    target: 'Espacio de destino: {{workspace}}',
    customizeHelp: 'Personaliza esta copia para un espacio. El preajuste guardado y los demás espacios no cambian.',
    choose: 'Preajuste guardado', choosePrompt: 'Elige un preajuste', load: 'Cargar preajuste',
    replaceConfirm: 'Entiendo que cargar un preajuste reemplaza los cambios de controles sin guardar.',
    detach: 'Quitar la atribución del preajuste',
    detachHelp: 'Quita la atribución del preajuste de este borrador y conserva los controles seleccionados. Vuelve a revisar antes de enviar.',
    resetHelp: 'Restablecer solo elimina el control de tu espacio. Puede seguir aplicándose el control de un espacio superior.',
    grants: 'Derechos de gestión', grantsExplanation: 'Ejercer permite gestionar una categoría. Delegar permite pasar autoridad a espacios gestionados descendientes.',
    grantsLimits: 'Límites', grantsFeatures: 'Funciones', grantsConnections: 'Conexiones',
    exercise: 'Permitir gestión', delegate: 'Permitir delegación',
    exerciseYes: 'gestión permitida', exerciseNo: 'gestión no permitida',
    delegateYes: 'delegación permitida', delegateNo: 'delegación no permitida',
    limits: 'Límites', descendants: 'Espacios administrados', memberships: 'Membresías', clients: 'Clientes',
    fileBytes: 'Almacenamiento de archivos retenidos (bytes)', limitValue: 'Valor del límite para {{limit}}',
    limitValueIncrease: 'Aumentar el valor del límite', limitValueDecrease: 'Reducir el valor del límite',
    set: 'Establecer', reset: 'Restablecer mi control', unchanged: 'Dejar sin cambios',
    featuresTitle: 'Restricciones de funciones',
    featureClients: 'Clientes', featureCatalog: 'Catálogo', featureTransactions: 'Transacciones', featureFiles: 'Archivos',
    restrict: 'Restringir', otherUnchanged: 'Las demás funciones permanecen sin cambios.',
    connectionTitle: 'Conexiones',
    connectionHelp: 'Establecer usa la conexión de tu espacio sin mostrar credenciales.',
    provider: 'Proveedor', senderAddress: 'Dirección del remitente', senderName: 'Nombre del remitente',
    review: 'Revisar cambios', edit: 'Editar cambios', apply: 'Aplicar los cambios revisados',
    pendingHelp: 'Toda la actualización espera la aprobación del propietario durante un máximo de siete días. Los ajustes actuales no cambian hasta la aprobación. Una propuesta modificada requiere una nueva solicitud.',
    confirmApply: 'Revisé esta copia y entiendo que aplicarla cambia el espacio de destino.',
    applied: 'Se aplicó la actualización revisada.', pending: 'Toda la actualización se envió para aprobación del propietario.',
    stale: 'Los ajustes revisados o tu autoridad cambiaron. Vuelve a revisar esta actualización antes de enviarla.',
    unavailable: 'Un control de esta solicitud no está disponible. Elimínalo de esta copia o instala la función necesaria antes de enviar una nueva solicitud.',
    failed: 'No se pudo revisar o aplicar la actualización. Revisa los controles y tu autoridad, confirma antes de cargar un preajuste y vuelve a revisar.',
  })



export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/presets/apply/$targetId')({
  server: { handlers: { POST: ({ request, params }) => handleNativePresetApply(request, params.workspaceId, params.targetId) } },
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const targetId = parseRouteId(params.targetId)
    if (workspaceId === null || targetId === null) {
      return { status: 'invalid-target' as const }
    }
    // QUERY-10: this awaited query() is the mandatory prefetch for the
    // component's useSuspenseQuery; failure propagates as before.
    return context.queryClient.query(presetApplyOptions({ workspaceId, targetId }))
  },
  pendingComponent: RoutePending,
  component: PresetApplyPage,
})

function limitSummary(labels: Labels, label: string, limit: ManagementPresetControls[LimitName]): string {
  if (!limit) return `${label}: ${labels.unchanged}`
  if (limit.action === 'reset') return `${label}: ${labels.reset}`
  return `${label}: ${labels.set} ${limit.value ?? 0}`
}

function PresetApplyPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceId = Number(params.workspaceId)
  const targetId = Number(params.targetId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided invalid-target view here instead of querying. Valid
  // ids render via PresetApplyContent (all hooks live there), whose
  // options the loader already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
    return <PresetApplyStatusView data={loaderData} workspaceId={workspaceId} />
  }
  return <PresetApplyContent workspaceId={workspaceId} targetId={targetId} />
}

function PresetApplyStatusView({ data, workspaceId }: { data: PresetApplyView; workspaceId: number }) {
  const labels = useLabels(LABELS)
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status === 'invalid-target') {
    const invalid = data.status === 'invalid-target'
    return (
      <DeniedScreen title={invalid ? labels.invalidTarget : labels.denied} body={invalid ? labels.invalidTargetBody : labels.deniedBody}>
        <p className="mt-2">
          <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces" activeOptions={{ exact: true }} params={{ workspaceId: String(workspaceId) }}>{labels.managedTitle}</Link>
        </p>
      </DeniedScreen>
    )
  }
  return null
}

function PresetApplyContent({ workspaceId, targetId }: { workspaceId: number; targetId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied/
  // invalid-target arrive as resolved values, not throws, so their
  // branches below render unchanged.
  const { data } = useSuspenseQuery(presetApplyOptions({ workspaceId, targetId }))
  const locale = useLocale()
  const labels = LABELS[locale]

  const [review, setReview] = useState<PresetPreviewResult | null>(null)
  const [confirmApply, setConfirmApply] = useState(false)
  const [applyBusy, setApplyBusy] = useState(false)
  const { error, notice, setError, setNotice, errorRef } = useErrorNotice()
  const ready = data.status === 'ok' ? data : null
  const [submitBusy, setSubmitBusy] = useState<string | null>(null)
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setSubmitBusy,
    defaultValues: {
      ...blankDraft(),
      selectedKey: '',
      confirmReplace: false,
      features: Object.fromEntries((ready?.context.features ?? []).map((name) => [name, '' as Action])) as Record<string, Action>,
    },
    onSubmit: async (value) => {
      const csrfNow = ready?.csrf ?? null
      const controls = controlsFromDraft(value)
      if (!controls || !csrfNow) {
        setError(labels.failed)
        return
      }
      setError(null)
      setNotice(null)
      const outcome = await previewPresetApply({ data: { workspaceId, targetId, controls, csrf: csrfNow } })
      if (outcome.review) {
        setReview(outcome.review)
        setConfirmApply(false)
      } else {
        setError(outcome.problem?.code === 'preset-unavailable' ? labels.unavailable : labels.failed)
      }
    },
  }))
  const submitting = submitBusy !== null
  const busy = submitting || applyBusy
  const presetAttached = useSelector(form.store, (state) => Boolean(state.values.presetId))
  const reviewRef = useRef<HTMLElement>(null)

  useEffect(() => {
    if (review) reviewRef.current?.focus()
  }, [review])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status === 'invalid-target') {
    const invalid = data.status === 'invalid-target'
    return (
      <DeniedScreen title={invalid ? labels.invalidTarget : labels.denied} body={invalid ? labels.invalidTargetBody : labels.deniedBody}>
        <p className="mt-2">
          <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces" activeOptions={{ exact: true }} params={{ workspaceId: String(workspaceId) }}>{labels.managedTitle}</Link>
        </p>
      </DeniedScreen>
    )
  }

  const context = data.context
  const csrf = data.csrf
  const featureLabel = (feature: string): string =>
    labels[`feature${feature[0].toUpperCase()}${feature.slice(1)}`] ?? feature

  const loadPreset = () => {
    const preset = context.presets.find((item) => item.key === form.getFieldValue('selectedKey'))
    if (!preset || !form.getFieldValue('confirmReplace')) {
      setNotice(null)
      setError(labels.failed)
      return
    }
    setError(null)
    setNotice(null)
    const next = draftFromControls(preset.controls, preset.key)
    form.setFieldValue('presetId', next.presetId)
    form.setFieldValue('grantsAction', next.grantsAction)
    form.setFieldValue('grants', next.grants)
    form.setFieldValue('limits', next.limits)
    const nextFeatures: Record<string, Action> = {}
    for (const feature of context.features) nextFeatures[feature] = next.features[feature] ?? ''
    form.setFieldValue('features', nextFeatures)
    form.setFieldValue('connection', next.connection)
  }

  // Confirm-only apply toggle stays a native form (FORM-30); review above owns the fields.
  const submitApply = async (event: FormEvent) => {
    event.preventDefault()
    if (!review || !confirmApply || !csrf) return
    setApplyBusy(true)
    setError(null)
    try {
      const outcome = await applyPreset({
        data: { workspaceId, targetId, controls: review.controls, reviewToken: review.reviewToken, csrf },
      })
      setReview(null)
      if (outcome.result) {
        form.reset()
        setNotice(outcome.result.status === 'pending-approval' ? labels.pending : labels.applied)
      } else if (outcome.problem?.code === 'preset-stale') {
        setError(labels.stale)
      } else if (outcome.problem?.code === 'preset-unavailable') {
        setError(labels.unavailable)
      } else {
        setError(labels.failed)
      }
    } finally {
      setApplyBusy(false)
    }
  }

  const limitLabel = (name: LimitName): string =>
    name === 'descendants'
      ? labels.descendants
      : name === 'memberships'
        ? labels.memberships
        : name === 'clients'
          ? labels.clients
          : labels.fileBytes

  return (
    <div className={pageStackClass}>
      <header>
        <h1 tabIndex={-1} className={`${headingPageClass} outline-none`}>{labels.title}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/managed-workspaces" activeOptions={{ exact: true }} params={{ workspaceId: String(workspaceId) }}>{labels.managedTitle}</Link>
        </p>
        <p className="mt-2">
          {labels.target.replace('{{workspace}}', context.targetName)}
        </p>
        <p className="mt-1 text-sm text-muted-foreground">{labels.customizeHelp}</p>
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

      {review ? (
        <section ref={reviewRef} tabIndex={-1} aria-labelledby="preset-review-title" className="outline-none">
          <h2 id="preset-review-title" className={headingSectionClass}>{labels.review}</h2>
          {review.requiresApproval ? <p className="mt-2">{labels.pendingHelp}</p> : null}

          {review.controls.grants ? (
            <div className="mt-4">
              <h3 className="font-semibold">{labels.grants}</h3>
              <ul className="mt-1 list-inside list-disc">
                {GRANT_CATEGORIES.map((category) => (
                  <li key={category}>
                    {labels[`grants${category[0].toUpperCase()}${category.slice(1)}`]}:{' '}
                    {review.controls.grants?.[category].exercise ? labels.exerciseYes : labels.exerciseNo}
                    {', '}
                    {review.controls.grants?.[category].delegate ? labels.delegateYes : labels.delegateNo}
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <p className="mt-4">
              {labels.grants}: {labels.unchanged}
            </p>
          )}

          <div className="mt-4">
            <h3 className="font-semibold">{labels.limits}</h3>
            <ul className="mt-1 list-inside list-disc">
              <li>{limitSummary(labels, labels.descendants, review.controls.descendants)}</li>
              <li>{limitSummary(labels, labels.memberships, review.controls.memberships)}</li>
              <li>{limitSummary(labels, labels.clients, review.controls.clients)}</li>
              <li>{limitSummary(labels, labels.fileBytes, review.controls.retainedBytes)}</li>
            </ul>
          </div>

          <div className="mt-4">
            <h3 className="font-semibold">{labels.featuresTitle}</h3>
            <p>{labels.otherUnchanged}</p>
            <ul className="mt-1 list-inside list-disc">
              {Object.entries(review.controls.features ?? {}).map(([feature, action]) => (
                <li key={feature}>
                  {featureLabel(feature)}: {action === 'set' ? labels.restrict : labels.reset}
                </li>
              ))}
            </ul>
          </div>

          <div className="mt-4">
            <h3 className="font-semibold">{labels.connectionTitle}</h3>
            <p>
              {review.controls.connection === 'set'
                ? labels.set
                : review.controls.connection === 'reset'
                  ? labels.reset
                  : labels.unchanged}
            </p>
            <p className={MUTED_TEXT}>{labels.resetHelp}</p>
            {review.connection ? (
              <dl className="mt-2 grid grid-cols-label-value gap-x-4">
                <dt className="font-semibold">{labels.provider}</dt>
                <dd className="min-w-0 break-all">{review.connection.provider}</dd>
                <dt className="font-semibold">{labels.senderAddress}</dt>
                <dd className="min-w-0 break-all">{review.connection.senderAddress}</dd>
                <dt className="font-semibold">{labels.senderName}</dt>
                <dd className="min-w-0 break-all">{review.connection.senderName}</dd>
              </dl>
            ) : null}
          </div>

          <form method="post" onSubmit={(event) => void submitApply(event)} className="mt-6">
            <CsrfHidden token={csrf ?? ''} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="reviewToken" value={review.reviewToken} />
            <label className="flex min-h-11 items-center gap-2" htmlFor="preset-apply-confirm">
              <Checkbox
                id="preset-apply-confirm"
                name="confirm"
                required
                checked={confirmApply}
                disabled={busy}
                onChange={(event) => setConfirmApply(event.target.checked)}
              />
              <span>{labels.confirmApply}</span>
            </label>
            <div className="mt-3 flex flex-wrap gap-3">
              <Button
                type="button"
                variant="outline" className="min-h-11"
                disabled={busy}
                onClick={() => {
                  setReview(null)
                  setError(null)
                }}
              >
                {labels.edit}
              </Button>
              {/* SSR-enabled: native required + server handler gate the confirm; aria-disabled keeps JS UX. */}
              <Button type="submit" name="intent" value="apply" className="min-h-11" disabled={busy} aria-disabled={busy || !confirmApply}>
                {labels.apply}
              </Button>
            </div>
          </form>
        </section>
      ) : (
        <div className="flex flex-col gap-6">
          <section aria-labelledby="preset-load-title">
            <h2 id="preset-load-title" className={headingSectionClass}>{labels.choose}</h2>
            <div className="mt-2 flex flex-col gap-3">
              <form.AppField name="selectedKey">
                {(field) => (
                  <SelectField id="preset-selected" name="selected" label={labels.choose} labelClassName="font-semibold" className="w-full max-w-xs" disabled={busy} items={[{ value: '', label: labels.choosePrompt }, ...context.presets.map((preset) => (
                      ({ value: String(preset.key), label: preset.name })
                    ))]} />
                )}
              </form.AppField>
              <form.AppField name="confirmReplace">
                {(field) => (
                  <field.CheckboxField id="preset-replace-confirm" name="replace" label={labels.replaceConfirm} disabled={busy} />
                )}
              </form.AppField>
              <div>
                <Button type="button" variant="outline" className="min-h-11" disabled={busy} onClick={loadPreset}>
                  {labels.load}
                </Button>
              </div>
              {presetAttached ? (
                <div>
                  <p className={MUTED_TEXT}>{labels.detachHelp}</p>
                  <Button
                    type="button"
                    variant="outline" className="mt-2 min-h-11"
                    disabled={busy}
                    onClick={() => form.setFieldValue('presetId', '')}
                  >
                    {labels.detach}
                  </Button>
                </div>
              ) : null}
            </div>
          </section>

          <form method="post" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} className="flex flex-col gap-4" aria-busy={busy}><form.AppForm>
            <CsrfHidden token={csrf ?? ''} />
            <input type="hidden" name="locale" value={locale} />
            <form.AppField name="presetId">
              {(field) => <input type="hidden" name="presetId" value={field.state.value ?? ''} readOnly />}
            </form.AppField>
            <p className={MUTED_TEXT}>{labels.resetHelp}</p>

            {/* SDK-072: migrated to Collapsible (SDK-051/057 pattern). No-JS path is the noscript intent=edit form below the header, which posts to handleNativePresetApply's server-rendered editor (all sections, native inputs) — untouched; not the SDK-043/053/058 case where the enhanced form itself is the only fallback. */}
            <Collapsible
              trigger={labels.grants}
              // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
              triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-semibold hover:bg-transparent [&>svg:last-child]:hidden"
            >
              <div className="mt-2 flex flex-col gap-3">
                <p className={MUTED_TEXT}>{labels.grantsExplanation}</p>
                <form.AppField name="grantsAction">
                  {(field) => (
                    <SelectField id="preset-grants-action" name="grantsAction" label={labels.grants} labelClassName="font-semibold" className="w-full max-w-xs" disabled={busy} items={[{ value: '', label: labels.unchanged }, { value: 'set', label: labels.set }]} />
                  )}
                </form.AppField>
                {GRANT_CATEGORIES.map((category) => (
                  <fieldset key={category} className="grid gap-1">
                    <legend className="py-2 text-sm font-semibold">
                      {labels[`grants${category[0].toUpperCase()}${category.slice(1)}`]}
                    </legend>
                    <form.AppField name={`grants.${category}.exercise`}>
                      {(field) => (
                        <field.CheckboxField id={`preset-grants-${category}-exercise`} name={`${category}.exercise`} label={labels.exercise} disabled={busy} />
                      )}
                    </form.AppField>
                    <form.AppField name={`grants.${category}.delegate`}>
                      {(field) => (
                        <field.CheckboxField id={`preset-grants-${category}-delegate`} name={`${category}.delegate`} label={labels.delegate} disabled={busy} />
                      )}
                    </form.AppField>
                  </fieldset>
                ))}
              </div>
            </Collapsible>

            <Collapsible
              trigger={labels.limits}
              // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
              triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-semibold hover:bg-transparent [&>svg:last-child]:hidden"
            >
              <div className="mt-2 flex flex-col gap-4">
                {LIMIT_NAMES.map((name) => (
                  <div key={name} className="flex flex-col gap-2">
                    <div className="flex flex-col gap-1">
                      <form.AppField name={`limits.${name}.action`}>
                        {(field) => (
                          <SelectField id={`preset-limit-${name}-action`} name={`${name}.action`} label={limitLabel(name)} labelClassName="font-semibold" className="w-full max-w-xs" disabled={busy} items={[{ value: '', label: labels.unchanged }, { value: 'set', label: labels.set }, { value: 'reset', label: labels.reset }]} />
                        )}
                      </form.AppField>
                    </div>
                    <form.AppField name={`limits.${name}.value`}>
                      {() => (
                        <NumberField
                          id={`preset-limit-${name}-value`}
                          name={`${name}.value`}
                          min={0}
                          step={1}
                          incrementLabel={labels.limitValueIncrease}
                          decrementLabel={labels.limitValueDecrease}
                          className="w-full max-w-xs"
                          label={labels.limitValue.replace('{{limit}}', limitLabel(name))}
                          labelClassName="block"
                          disabled={busy}
                        />
                      )}
                    </form.AppField>
                  </div>
                ))}
              </div>
            </Collapsible>

            <Collapsible
              trigger={labels.featuresTitle}
              // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
              triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-semibold hover:bg-transparent [&>svg:last-child]:hidden"
            >
              <div className="mt-2 flex flex-col gap-4">
                {context.features.map((feature) => (
                  <div key={feature} className="flex flex-col gap-1">
                    <form.AppField name={`features.${feature}`}>
                      {(field) => (
                        <SelectField id={`preset-feature-${feature}`} name={`feature.${feature}`} label={featureLabel(feature)} labelClassName="font-semibold" className="w-full max-w-xs" disabled={busy} items={[{ value: '', label: labels.unchanged }, { value: 'set', label: labels.restrict }, { value: 'reset', label: labels.reset }]} />
                      )}
                    </form.AppField>
                  </div>
                ))}
              </div>
            </Collapsible>

            <Collapsible
              trigger={labels.connectionTitle}
              // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
              triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-semibold hover:bg-transparent [&>svg:last-child]:hidden"
            >
              <div className="mt-2 flex flex-col gap-3">
                <p className={MUTED_TEXT}>{labels.connectionHelp}</p>
                <div className="flex flex-col gap-1">
                  <form.AppField name="connection">
                    {(field) => (
                      <SelectField id="preset-connection-action" name="connection" label={labels.connectionTitle} labelClassName="font-semibold" className="w-full max-w-xs" disabled={busy} items={[{ value: '', label: labels.unchanged }, { value: 'set', label: labels.set }, { value: 'reset', label: labels.reset }]} />
                    )}
                  </form.AppField>
                </div>
              </div>
            </Collapsible>

            <div>
              <form.SubmitButton name="intent" value="review" className="min-h-11" disabled={busy}>
                {labels.review}
              </form.SubmitButton>
            </div>
          </form.AppForm></form>
        </div>
      )}
    </div>
  )
}
