import { Button } from '../../../../../../../components/ui/button'
import { Input } from '../../../../../../../components/ui/input'
import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import type { ManagementPresetControls, PresetPreviewResult } from '../../../../../../../server/private-ui-types'
import { applyPreset, loadPresetApply, previewPresetApply } from '../../../../../../../server/workspace-preset-apply'
import { handleNativePresetApply } from '../../../../../../../server/preset-apply-native'

type Locale = 'en' | 'es'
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

const LABELS: Record<Locale, Labels> = {
  en: {
    title: 'Apply a preset', managedTitle: 'Managed workspaces', home: 'Home',
    signedOut: 'Sign in to apply a preset.', denied: 'Workspace not available',
    deniedBody: 'Only a managing owner or admin can apply a preset to a managed workspace.',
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
  },
  es: {
    title: 'Aplicar un preajuste', managedTitle: 'Espacios de trabajo gestionados', home: 'Inicio',
    signedOut: 'Inicia sesión para aplicar un preajuste.', denied: 'Espacio de trabajo no disponible',
    deniedBody: 'Solo un propietario o administrador gestor puede aplicar un preajuste a un espacio gestionado.',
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
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/presets/apply/$targetId')({
  server: { handlers: { POST: ({ request, params }) => handleNativePresetApply(request, params.workspaceId, params.targetId) } },
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const targetId = Number(params.targetId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0 || !Number.isInteger(targetId) || targetId <= 0) {
      return Promise.resolve({ status: 'invalid-target' as const })
    }
    return loadPresetApply({ data: { workspaceId, targetId } })
  },
  component: PresetApplyPage,
})

function limitSummary(labels: Labels, label: string, limit: ManagementPresetControls[LimitName]): string {
  if (!limit) return `${label}: ${labels.unchanged}`
  if (limit.action === 'reset') return `${label}: ${labels.reset}`
  return `${label}: ${labels.set} ${limit.value ?? 0}`
}

function PresetApplyPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const params = Route.useParams()
  const workspaceId = Number(params.workspaceId)
  const targetId = Number(params.targetId)

  const [draft, setDraft] = useState<Draft>(blankDraft)
  const [selectedKey, setSelectedKey] = useState('')
  const [confirmReplace, setConfirmReplace] = useState(false)
  const [review, setReview] = useState<PresetPreviewResult | null>(null)
  const [confirmApply, setConfirmApply] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const reviewRef = useRef<HTMLElement>(null)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])
  useEffect(() => {
    if (review) reviewRef.current?.focus()
  }, [review])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="link" href="/">{labels.home}</a>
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
          <a className="link" href={`/workspaces/${workspaceId}/settings/managed-workspaces`}>{labels.managedTitle}</a>
        </p>
      </main>
    )
  }

  const context = data.context
  const csrf = data.csrf
  const featureLabel = (feature: string): string =>
    labels[`feature${feature[0].toUpperCase()}${feature.slice(1)}`] ?? feature

  const loadPreset = () => {
    const preset = context.presets.find((item) => item.key === selectedKey)
    if (!preset || !confirmReplace) {
      setNotice(null)
      setError(labels.failed)
      return
    }
    setError(null)
    setNotice(null)
    setDraft(draftFromControls(preset.controls, preset.key))
  }

  const submitReview = async (event: FormEvent) => {
    event.preventDefault()
    const controls = controlsFromDraft(draft)
    if (!controls || !csrf) {
      setError(labels.failed)
      return
    }
    setBusy(true)
    setError(null)
    setNotice(null)
    try {
      const outcome = await previewPresetApply({ data: { workspaceId, targetId, controls, csrf } })
      if (outcome.review) {
        setReview(outcome.review)
        setConfirmApply(false)
      } else {
        setError(outcome.problem?.code === 'preset-unavailable' ? labels.unavailable : labels.failed)
      }
    } finally {
      setBusy(false)
    }
  }

  const submitApply = async (event: FormEvent) => {
    event.preventDefault()
    if (!review || !confirmApply || !csrf) return
    setBusy(true)
    setError(null)
    try {
      const outcome = await applyPreset({
        data: { workspaceId, targetId, controls: review.controls, reviewToken: review.reviewToken, csrf },
      })
      setReview(null)
      if (outcome.result) {
        setDraft(blankDraft())
        setSelectedKey('')
        setConfirmReplace(false)
        setNotice(outcome.result.status === 'pending-approval' ? labels.pending : labels.applied)
      } else if (outcome.problem?.code === 'preset-stale') {
        setError(labels.stale)
      } else if (outcome.problem?.code === 'preset-unavailable') {
        setError(labels.unavailable)
      } else {
        setError(labels.failed)
      }
    } finally {
      setBusy(false)
    }
  }

  const actionSelect = (id: string, label: string, value: Action, onChange: (action: Action) => void, setLabel: string) => (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="font-semibold">{label}</label>
      <select
        id={id}
        className="select select-bordered w-full max-w-xs"
        value={value}
        disabled={busy}
        onChange={(event) => onChange(event.target.value as Action)}
      >
        <option value="">{labels.unchanged}</option>
        <option value="set">{setLabel}</option>
        <option value="reset">{labels.reset}</option>
      </select>
    </div>
  )

  const limitLabel = (name: LimitName): string =>
    name === 'descendants'
      ? labels.descendants
      : name === 'memberships'
        ? labels.memberships
        : name === 'clients'
          ? labels.clients
          : labels.fileBytes

  return (
    <div className="flex flex-col gap-6">
      <noscript>
        <form method="post">
          <input type="hidden" name="csrf" value={csrf ?? ''} />
          <input type="hidden" name="locale" value={locale} />
          <button className="btn" type="submit" name="intent" value="edit">{labels.title}</button>
        </form>
      </noscript>
      <header>
        <h1 tabIndex={-1} className="text-2xl font-bold outline-none">{labels.title}</h1>
        <p className="mt-2">
          <a className="link" href={`/workspaces/${workspaceId}/settings/managed-workspaces`}>{labels.managedTitle}</a>
        </p>
        <p className="mt-2">
          {labels.target.replace('{{workspace}}', context.targetName)}
        </p>
        <p className="mt-1 text-sm opacity-80">{labels.customizeHelp}</p>
      </header>

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className="alert alert-error outline-none">
          <span>{error}</span>
        </div>
      ) : null}
      {notice ? (
        <p role="status" className="alert alert-success">
          <span>{notice}</span>
        </p>
      ) : null}

      {review ? (
        <section ref={reviewRef} tabIndex={-1} aria-labelledby="preset-review-title" className="outline-none">
          <h2 id="preset-review-title" className="text-lg font-semibold">{labels.review}</h2>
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
            <p className="text-sm opacity-80">{labels.resetHelp}</p>
            {review.connection ? (
              <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-4">
                <dt className="font-semibold">{labels.provider}</dt>
                <dd className="min-w-0 break-all">{review.connection.provider}</dd>
                <dt className="font-semibold">{labels.senderAddress}</dt>
                <dd className="min-w-0 break-all">{review.connection.senderAddress}</dd>
                <dt className="font-semibold">{labels.senderName}</dt>
                <dd className="min-w-0 break-all">{review.connection.senderName}</dd>
              </dl>
            ) : null}
          </div>

          <form onSubmit={(event) => void submitApply(event)} className="mt-6">
            <label className="flex min-h-11 items-center gap-2" htmlFor="preset-apply-confirm">
              <input
                id="preset-apply-confirm"
                type="checkbox"
                className="checkbox"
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
              <Button type="submit" className="min-h-11" disabled={busy || !confirmApply}>
                {labels.apply}
              </Button>
            </div>
          </form>
        </section>
      ) : (
        <div className="flex flex-col gap-6">
          <section aria-labelledby="preset-load-title">
            <h2 id="preset-load-title" className="text-lg font-semibold">{labels.choose}</h2>
            <div className="mt-2 flex flex-col gap-3">
              <label htmlFor="preset-selected" className="font-semibold">{labels.choose}</label>
              <select
                id="preset-selected"
                className="select select-bordered w-full max-w-xs"
                value={selectedKey}
                disabled={busy}
                onChange={(event) => setSelectedKey(event.target.value)}
              >
                <option value="">{labels.choosePrompt}</option>
                {context.presets.map((preset) => (
                  <option key={preset.key} value={preset.key}>{preset.name}</option>
                ))}
              </select>
              <label className="flex min-h-11 items-center gap-2" htmlFor="preset-replace-confirm">
                <input
                  id="preset-replace-confirm"
                  type="checkbox"
                  className="checkbox"
                  checked={confirmReplace}
                  disabled={busy}
                  onChange={(event) => setConfirmReplace(event.target.checked)}
                />
                <span>{labels.replaceConfirm}</span>
              </label>
              <div>
                <Button type="button" variant="outline" className="min-h-11" disabled={busy} onClick={loadPreset}>
                  {labels.load}
                </Button>
              </div>
              {draft.presetId ? (
                <div>
                  <p className="text-sm opacity-80">{labels.detachHelp}</p>
                  <Button
                    type="button"
                    variant="outline" className="mt-2 min-h-11"
                    disabled={busy}
                    onClick={() => setDraft((current) => ({ ...current, presetId: '' }))}
                  >
                    {labels.detach}
                  </Button>
                </div>
              ) : null}
            </div>
          </section>

          <form onSubmit={(event) => void submitReview(event)} className="flex flex-col gap-4" aria-busy={busy}>
            <p className="text-sm opacity-80">{labels.resetHelp}</p>

            <details>
              <summary className="min-h-11 cursor-pointer font-semibold">{labels.grants}</summary>
              <div className="mt-2 flex flex-col gap-3">
                <p className="text-sm opacity-80">{labels.grantsExplanation}</p>
                <label htmlFor="preset-grants-action" className="font-semibold">{labels.grants}</label>
                <select
                  id="preset-grants-action"
                  className="select select-bordered w-full max-w-xs"
                  value={draft.grantsAction}
                  disabled={busy}
                  onChange={(event) =>
                    setDraft((current) => ({ ...current, grantsAction: event.target.value as Draft['grantsAction'] }))
                  }
                >
                  <option value="">{labels.unchanged}</option>
                  <option value="set">{labels.set}</option>
                </select>
                {GRANT_CATEGORIES.map((category) => (
                  <fieldset key={category} className="fieldset">
                    <legend className="fieldset-legend font-semibold">
                      {labels[`grants${category[0].toUpperCase()}${category.slice(1)}`]}
                    </legend>
                    <label className="flex min-h-11 items-center gap-2" htmlFor={`preset-grants-${category}-exercise`}>
                      <input
                        id={`preset-grants-${category}-exercise`}
                        type="checkbox"
                        className="checkbox"
                        checked={draft.grants[category].exercise}
                        disabled={busy}
                        onChange={(event) =>
                          setDraft((current) => ({
                            ...current,
                            grants: {
                              ...current.grants,
                              [category]: { ...current.grants[category], exercise: event.target.checked },
                            },
                          }))
                        }
                      />
                      <span>{labels.exercise}</span>
                    </label>
                    <label className="flex min-h-11 items-center gap-2" htmlFor={`preset-grants-${category}-delegate`}>
                      <input
                        id={`preset-grants-${category}-delegate`}
                        type="checkbox"
                        className="checkbox"
                        checked={draft.grants[category].delegate}
                        disabled={busy}
                        onChange={(event) =>
                          setDraft((current) => ({
                            ...current,
                            grants: {
                              ...current.grants,
                              [category]: { ...current.grants[category], delegate: event.target.checked },
                            },
                          }))
                        }
                      />
                      <span>{labels.delegate}</span>
                    </label>
                  </fieldset>
                ))}
              </div>
            </details>

            <details>
              <summary className="min-h-11 cursor-pointer font-semibold">{labels.limits}</summary>
              <div className="mt-2 flex flex-col gap-4">
                {LIMIT_NAMES.map((name) => (
                  <div key={name} className="flex flex-col gap-2">
                    {actionSelect(`preset-limit-${name}-action`, limitLabel(name), draft.limits[name].action, (action) =>
                      setDraft((current) => ({
                        ...current,
                        limits: { ...current.limits, [name]: { ...current.limits[name], action } },
                      })),
                    labels.set)}
                    <label htmlFor={`preset-limit-${name}-value`}>
                      {labels.limitValue.replace('{{limit}}', limitLabel(name))}
                    </label>
                    <Input
                      id={`preset-limit-${name}-value`}
                      type="number"
                      min="0"
                      step="1"
                      inputMode="numeric"
                      className="w-full max-w-xs"
                      value={draft.limits[name].value}
                      disabled={busy}
                      onChange={(event) =>
                        setDraft((current) => ({
                          ...current,
                          limits: { ...current.limits, [name]: { ...current.limits[name], value: event.target.value } },
                        }))
                      }
                    />
                  </div>
                ))}
              </div>
            </details>

            <details>
              <summary className="min-h-11 cursor-pointer font-semibold">{labels.featuresTitle}</summary>
              <div className="mt-2 flex flex-col gap-4">
                {context.features.map((feature) => (
                  <div key={feature}>
                    {actionSelect(`preset-feature-${feature}`, featureLabel(feature), draft.features[feature] ?? '', (action) =>
                      setDraft((current) => ({ ...current, features: { ...current.features, [feature]: action } })),
                    labels.restrict)}
                  </div>
                ))}
              </div>
            </details>

            <details>
              <summary className="min-h-11 cursor-pointer font-semibold">{labels.connectionTitle}</summary>
              <div className="mt-2 flex flex-col gap-3">
                <p className="text-sm opacity-80">{labels.connectionHelp}</p>
                {actionSelect('preset-connection-action', labels.connectionTitle, draft.connection, (action) =>
                  setDraft((current) => ({ ...current, connection: action })),
                labels.set)}
              </div>
            </details>

            <div>
              <Button type="submit" className="min-h-11" disabled={busy}>
                {labels.review}
              </Button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}
