import { Checkbox } from '../../../../../../../components/ui/checkbox'
import { Collapsible } from '../../../../../../../components/ui/collapsible'
import { alertVariants } from '../../../../../../../components/ui/alert'
import { Select as ShadcnSelect } from '../../../../../../../components/ui/select'
import { Input as ShadcnInput } from '../../../../../../../components/ui/input'
import { buttonVariants } from '../../../../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import type { PresetAction, PresetControls, PresetInvitationPreset } from '../../../../../../../server/private-ui-types'
import { loadPresetInvitation, reviewPresetInvitation, sendPresetInvitation, type PresetProblem } from '../../../../../../../server/preset-invitations'

type Locale = 'en' | 'es'
type ActionChoice = '' | PresetAction
type LimitKey = 'descendants' | 'memberships' | 'clients' | 'retainedBytes'

const LIMIT_KEYS: LimitKey[] = ['descendants', 'memberships', 'clients', 'retainedBytes']
const GRANT_CATEGORIES = ['limits', 'features', 'connections'] as const

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Send a preset invitation', subtitle: 'Customize the preset for this invitation, review it, then send it.',
    signedOut: 'Sign in to send a preset invitation.', denied: 'Workspace not available',
    deniedBody: 'Only a managing owner or administrator can send preset invitations.',
    home: 'Home', email: 'Email', choosePreset: 'Saved preset', choosePrompt: 'Choose a preset',
    load: 'Load preset', replaceConfirm: 'Replace the current customization with this preset',
    choosePresetFirst: 'Choose a preset to load.', confirmReplaceFirst: 'Confirm replacing the current customization first.',
    detach: 'Detach preset', detachHelp: 'This invitation is based on the loaded preset. Detach to customize without naming it.',
    grants: 'Management grants', grantsAction: 'Grants', unchanged: 'Unchanged', set: 'Set', reset: 'Reset',
    limitsExercise: 'Exercise limits', limitsDelegate: 'Delegate limits',
    featuresExercise: 'Exercise features', featuresDelegate: 'Delegate features',
    connectionsExercise: 'Exercise connections', connectionsDelegate: 'Delegate connections',
    limits: 'Limits', features: 'Features', connection: 'Connection',
    descendants: 'Descendant workspaces', memberships: 'Memberships', clients: 'Clients', retainedBytes: 'Retained bytes',
    value: 'Value', connectionHelp: 'Copy the managing workspace email connection to the invited workspace.',
    restrict: 'Restrict', review: 'Review', edit: 'Edit', send: 'Send invitation', sending: 'Sending…',
    reviewTitle: 'Review invitation', invitationCapture: 'The reviewed preset is captured for this recipient. Changing it requires a new review.',
    grantsNone: 'No management grants are set.', youSet: 'set', youReset: 'reset', noChange: 'unchanged',
    singleMode: 'Workspace creation is disabled in single-workspace mode, so invitations cannot be sent.',
    linkReady: 'Invitation link ready', copyLink: 'Invitation link', another: 'Create another invitation',
    stale: 'This review is no longer valid. Review the invitation again.',
    provider: 'Provider', sender: 'Sender',
    checkFields: 'Check the highlighted fields, then try again.',
  },
  es: {
    title: 'Enviar una invitación con preajuste', subtitle: 'Personaliza el preajuste para esta invitación, revísalo y envíalo.',
    signedOut: 'Inicia sesión para enviar una invitación con preajuste.', denied: 'Espacio de trabajo no disponible',
    deniedBody: 'Solo un propietario o administrador gestor puede enviar invitaciones con preajuste.',
    home: 'Inicio', email: 'Correo electrónico', choosePreset: 'Preajuste guardado', choosePrompt: 'Elige un preajuste',
    load: 'Cargar preajuste', replaceConfirm: 'Reemplazar la personalización actual con este preajuste',
    choosePresetFirst: 'Elige un preajuste para cargarlo.', confirmReplaceFirst: 'Primero confirma que reemplazarás la personalización actual.',
    detach: 'Desvincular preajuste', detachHelp: 'Esta invitación se basa en el preajuste cargado. Desvincula para personalizar sin nombrarlo.',
    grants: 'Permisos de gestión', grantsAction: 'Permisos', unchanged: 'Sin cambios', set: 'Establecer', reset: 'Restablecer',
    limitsExercise: 'Ejercer límites', limitsDelegate: 'Delegar límites',
    featuresExercise: 'Ejercer funciones', featuresDelegate: 'Delegar funciones',
    connectionsExercise: 'Ejercer conexiones', connectionsDelegate: 'Delegar conexiones',
    limits: 'Límites', features: 'Funciones', connection: 'Conexión',
    descendants: 'Espacios de trabajo descendientes', memberships: 'Membresías', clients: 'Clientes', retainedBytes: 'Bytes retenidos',
    value: 'Valor', connectionHelp: 'Copia la conexión de correo del espacio gestor al espacio invitado.',
    restrict: 'Restringir', review: 'Revisar', edit: 'Editar', send: 'Enviar invitación', sending: 'Enviando…',
    reviewTitle: 'Revisar invitación', invitationCapture: 'El preajuste revisado queda capturado para este destinatario. Cambiarlo requiere una nueva revisión.',
    grantsNone: 'No se establecieron permisos de gestión.', youSet: 'establecido', youReset: 'restablecido', noChange: 'sin cambios',
    singleMode: 'La creación de espacios está deshabilitada en el modo de un solo espacio, por lo que no se pueden enviar invitaciones.',
    linkReady: 'Enlace de invitación listo', copyLink: 'Enlace de invitación', another: 'Crear otra invitación',
    stale: 'Esta revisión ya no es válida. Revisa la invitación de nuevo.',
    provider: 'Proveedor', sender: 'Remitente',
    checkFields: 'Revisa los campos marcados y vuelve a intentarlo.',
  },
}

interface LimitDraft { action: ActionChoice; value: string }
interface ReviewSnapshot { email: string; controls: PresetControls; reviewToken: string }
interface SentResult { link: string; deliveryWarning: string | null; email: string }

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/presets/invitations/new')({
  // Keep the server-only handler out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../../../../server/preset-invitation-form')).handlePresetInvitationForm(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Send a preset invitation' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadPresetInvitation({ data: { workspaceId } })
  },
  component: PresetInvitationPage,
})

function blankLimits(): Record<LimitKey, LimitDraft> {
  return {
    descendants: { action: '', value: '' }, memberships: { action: '', value: '' },
    clients: { action: '', value: '' }, retainedBytes: { action: '', value: '' },
  }
}

function PresetInvitationPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const context = data.status === 'ok' ? data.context : null
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const [email, setEmail] = useState('')
  const [selectedPresetId, setSelectedPresetId] = useState('')
  const [confirmReplace, setConfirmReplace] = useState(false)
  const [attachedPresetId, setAttachedPresetId] = useState('')
  const [grantsAction, setGrantsAction] = useState<ActionChoice>('')
  const [grants, setGrants] = useState({ limitsExercise: false, limitsDelegate: false, featuresExercise: false, featuresDelegate: false, connectionsExercise: false, connectionsDelegate: false })
  const [limits, setLimits] = useState<Record<LimitKey, LimitDraft>>(blankLimits())
  const [featureActions, setFeatureActions] = useState<Record<string, ActionChoice>>({})
  const [connection, setConnection] = useState<ActionChoice>('')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [stale, setStale] = useState(false)
  const [review, setReview] = useState<ReviewSnapshot | null>(null)
  const [sent, setSent] = useState<SentResult | null>(null)
  const [busy, setBusy] = useState(false)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const reviewRef = useRef<HTMLHeadingElement>(null)
  const sentRef = useRef<HTMLHeadingElement>(null)
  const deniedRef = useRef<HTMLHeadingElement>(null)

  useEffect(() => { headingRef.current?.focus() }, [])
  useEffect(() => { if (error || stale) errorRef.current?.focus() }, [error, stale])
  useEffect(() => { if (review) reviewRef.current?.focus() }, [review])
  useEffect(() => { if (sent) sentRef.current?.focus() }, [sent])
  useEffect(() => { if (data.status === 'denied') deniedRef.current?.focus() }, [data.status])

  function resetDraft() {
    setEmail(''); setSelectedPresetId(''); setConfirmReplace(false); setAttachedPresetId('')
    setGrantsAction(''); setGrants({ limitsExercise: false, limitsDelegate: false, featuresExercise: false, featuresDelegate: false, connectionsExercise: false, connectionsDelegate: false })
    setLimits(blankLimits()); setFeatureActions({}); setConnection('')
    setFields({}); setError(null); setStale(false); setReview(null); setSent(null)
  }

  function showProblem(problem: PresetProblem | null) {
    setFields(problem?.fields ?? {})
    if (problem?.code === 'review-stale') {
      setReview(null); setStale(true); setError(null)
    } else {
      setStale(false); setError(problem?.detail ?? labels.checkFields)
    }
  }

  function applyPreset(preset: PresetInvitationPreset) {
    const controls = preset.controls
    setAttachedPresetId(preset.id)
    setGrantsAction(controls.grants ? 'set' : '')
    setGrants({
      limitsExercise: controls.grants?.limits.exercise ?? false, limitsDelegate: controls.grants?.limits.delegate ?? false,
      featuresExercise: controls.grants?.features.exercise ?? false, featuresDelegate: controls.grants?.features.delegate ?? false,
      connectionsExercise: controls.grants?.connections.exercise ?? false, connectionsDelegate: controls.grants?.connections.delegate ?? false,
    })
    const nextLimits = blankLimits()
    for (const key of LIMIT_KEYS) {
      const limit = controls[key]
      if (limit) nextLimits[key] = { action: limit.action, value: limit.value !== undefined ? String(limit.value) : '0' }
    }
    setLimits(nextLimits)
    const nextFeatures: Record<string, ActionChoice> = {}
    for (const name of context?.features ?? []) nextFeatures[name] = controls.features?.[name] ?? ''
    setFeatureActions(nextFeatures)
    setConnection(controls.connection ?? '')
    setFields({}); setError(null); setStale(false)
  }

  async function submitReview(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!context || busy) return
    const controls: PresetControls = {}
    if (attachedPresetId) controls.preset_id = attachedPresetId
    if (grantsAction === 'set') {
      controls.grants = {
        limits: { exercise: grants.limitsExercise, delegate: grants.limitsDelegate },
        features: { exercise: grants.featuresExercise, delegate: grants.featuresDelegate },
        connections: { exercise: grants.connectionsExercise, delegate: grants.connectionsDelegate },
      }
    }
    for (const key of LIMIT_KEYS) {
      const draft = limits[key]
      if (draft.action === 'reset') controls[key] = { action: 'reset' }
      if (draft.action === 'set') {
        const parsed = Number(draft.value)
        controls[key] = { action: 'set', value: Number.isInteger(parsed) && parsed >= 0 ? parsed : -1 }
      }
    }
    const features: Record<string, PresetAction> = {}
    for (const [name, action] of Object.entries(featureActions)) if (action) features[name] = action
    if (Object.keys(features).length > 0) controls.features = features
    if (connection) controls.connection = connection
    setBusy(true); setError(null); setStale(false); setFields({})
    try {
      const outcome = await reviewPresetInvitation({ data: { workspaceId: context.workspaceId, body: { email, controls }, csrf } })
      if (outcome.result) {
        setReview({ email, controls, reviewToken: outcome.result.reviewToken })
      } else showProblem(outcome.problem)
    } finally { setBusy(false) }
  }

  async function submitSend() {
    if (!context || !review || busy) return
    setBusy(true); setError(null); setStale(false); setFields({})
    try {
      const outcome = await sendPresetInvitation({ data: { workspaceId: context.workspaceId, body: { email: review.email, controls: review.controls, reviewToken: review.reviewToken }, csrf } })
      if (outcome.result) {
        setSent(outcome.result); setReview(null); setEmail('')
        setAttachedPresetId(''); setSelectedPresetId(''); setConfirmReplace(false)
        setGrantsAction(''); setLimits(blankLimits()); setFeatureActions({}); setConnection('')
      } else showProblem(outcome.problem)
    } finally { setBusy(false) }
  }

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2"><a className="underline underline-offset-4" href="/">{labels.home}</a></p>
      </main>
    )
  }
  if (data.status === 'denied' || !context) {
    return (
      <main role="alert">
        <h1 ref={deniedRef} tabIndex={-1} className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const grantKeys = [
    ['limitsExercise', labels.limitsExercise], ['limitsDelegate', labels.limitsDelegate],
    ['featuresExercise', labels.featuresExercise], ['featuresDelegate', labels.featuresDelegate],
    ['connectionsExercise', labels.connectionsExercise], ['connectionsDelegate', labels.connectionsDelegate],
  ] as const

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{context.workspaceName} · {labels.subtitle}</p>
      </header>

      {!context.modeEnabled ? <p role="status" className="text-sm">{labels.singleMode}</p> : null}

      {error || stale ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive' })}>
          <span>{stale ? labels.stale : error}</span>
        </div>
      ) : null}

      {sent ? (
        <div className="flex flex-col gap-3">
          <h2 ref={sentRef} tabIndex={-1} className="text-lg font-semibold">{labels.linkReady}</h2>
          {sent.deliveryWarning ? <div role="alert" className={alertVariants({ variant: 'warning' })}><span>{sent.deliveryWarning}</span></div> : null}
          <label htmlFor="preset-invitation-link">{labels.copyLink}</label>
          <ShadcnInput id="preset-invitation-link" className="w-full max-w-xl" value={sent.link} readOnly />
          <button type="button" className={buttonVariants({ variant: 'outline', className: 'w-fit' })} onClick={resetDraft}>{labels.another}</button>
        </div>
      ) : null}

      {review ? (
        <section aria-labelledby="preset-review-title" className="flex flex-col gap-3">
          <h2 id="preset-review-title" ref={reviewRef} tabIndex={-1} className="text-lg font-semibold">{labels.reviewTitle}</h2>
          <p>{labels.email}: {review.email}</p>
          <p>{labels.invitationCapture}</p>
          {review.controls.grants ? (
            <ul className="list-disc ps-5">
              {grantKeys.map(([key, label]) => (
                <li key={key}>{label}: {review.controls.grants?.[key === 'limitsExercise' || key === 'limitsDelegate' ? 'limits' : key.startsWith('features') ? 'features' : 'connections'][key.endsWith('Exercise') ? 'exercise' : 'delegate'] ? labels.youSet : labels.noChange}</li>
              ))}
            </ul>
          ) : <p>{labels.grantsNone}</p>}
          <ul className="list-disc ps-5">
            {LIMIT_KEYS.map((key) => (
              <li key={key}>{labels[key]}: {review.controls[key] ? (review.controls[key]?.action === 'set' ? `${labels.youSet} (${review.controls[key]?.value ?? 0})` : labels.youReset) : labels.noChange}</li>
            ))}
            {Object.entries(review.controls.features ?? {}).map(([name, action]) => (
              <li key={name}>{name}: {action === 'set' ? labels.restrict : labels.youReset}</li>
            ))}
            <li>{labels.connection}: {review.controls.connection ? (review.controls.connection === 'set' ? labels.youSet : labels.youReset) : labels.noChange}</li>
          </ul>
          <div className="flex flex-wrap gap-3">
            <button type="button" className={buttonVariants({ variant: 'outline' })} onClick={() => setReview(null)}>{labels.edit}</button>
            <button type="button" className={buttonVariants({ variant: 'outline' })} disabled={!context.modeEnabled || busy} onClick={() => void submitSend()}>{busy ? labels.sending : labels.send}</button>
          </div>
        </section>
      ) : (
        <form method="post" onSubmit={(event) => void submitReview(event)} noValidate className="flex flex-col gap-6">
          <input type="hidden" name="csrf" value={csrf} />
          <input type="hidden" name="attachedPresetId" value={attachedPresetId} />
          <div className="flex flex-col gap-1">
            <label htmlFor="preset-email">{labels.email}</label>
            <ShadcnInput id="preset-email" name="email" type="text" inputMode="email" autoComplete="email" className="w-full max-w-xl"
              value={email} aria-invalid={fields.email ? true : undefined} aria-describedby={fields.email ? 'preset-email-error' : undefined}
              onChange={(event) => setEmail(event.target.value)} />
            {fields.email ? <p id="preset-email-error" className="text-destructive text-sm">{fields.email}</p> : null}
          </div>

          <div className="flex flex-col gap-2">
            <label htmlFor="preset-choose">{labels.choosePreset}</label>
            <div className="flex flex-wrap items-end gap-3">
              <ShadcnSelect id="preset-choose" name="selectedPresetId" value={selectedPresetId} onValueChange={(next) => setSelectedPresetId((typeof next === 'string' ? next : ''))} items={[{ value: '', label: labels.choosePrompt }, ...context.presets.map((preset) => ({ value: String(preset.id), label: preset.name }))]} />
              <button type="submit" name="action" value="load" formNoValidate className={buttonVariants({ variant: 'outline' })} onClick={(event) => {
                event.preventDefault()
                const preset = context.presets.find((candidate) => candidate.id === selectedPresetId)
                if (!preset) { setError(labels.choosePresetFirst); return }
                if (!confirmReplace) { setError(labels.confirmReplaceFirst); return }
                applyPreset(preset)
              }}>{labels.load}</button>
            </div>
            <label className="flex cursor-pointer items-center justify-start gap-2">
              <Checkbox name="confirmReplace" value="yes" checked={confirmReplace} onChange={(event) => setConfirmReplace(event.target.checked)} />
              <span>{labels.replaceConfirm}</span>
            </label>
            {attachedPresetId ? (
              <div className="flex flex-col gap-1">
                <p className="text-sm opacity-80">{labels.detachHelp}</p>
                <button type="button" className={buttonVariants({ variant: 'outline', className: 'w-fit' })} onClick={() => { setAttachedPresetId(''); setSelectedPresetId(''); setReview(null) }}>{labels.detach}</button>
              </div>
            ) : null}
          </div>

          <Collapsible
            trigger={labels.grants}
            // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
            triggerClassName="cursor-pointer font-semibold hover:bg-transparent [&>svg:last-child]:hidden"
          >
            <div className="mt-3 flex flex-col gap-3">
              <ActionSelect id="preset-grants-action" label={labels.grants} value={grantsAction} labels={labels} onChange={setGrantsAction} options={['', 'set']} />
              {GRANT_CATEGORIES.map((category) => (
                <fieldset key={category} className="flex flex-col gap-2 rounded-sm border border-border p-3">
                  <legend className="px-1">{labels[category]}</legend>
                  {grantKeys.filter(([key]) => key.startsWith(category)).map(([key, label]) => (
                    <label key={key} className="flex cursor-pointer items-center justify-start gap-2">
                      <Checkbox name={key} value="yes" checked={grants[key]}
                        onChange={(event) => setGrants((current) => ({ ...current, [key]: event.target.checked }))} />
                      <span>{label}</span>
                    </label>
                  ))}
                </fieldset>
              ))}
            </div>
          </Collapsible>

          <Collapsible
            trigger={labels.limits}
            triggerClassName="cursor-pointer font-semibold hover:bg-transparent [&>svg:last-child]:hidden"
          >
            <div className="mt-3 flex flex-col gap-4">
              {LIMIT_KEYS.map((key) => (
                <LimitControl key={key} id={`preset-${key}`} label={labels[key]} fieldError={fields[key]} labels={labels}
                  draft={limits[key]}
                  onAction={(action) => setLimits((current) => ({ ...current, [key]: { ...current[key], action } }))}
                  onValue={(value) => setLimits((current) => ({ ...current, [key]: { ...current[key], value } }))} />
              ))}
            </div>
          </Collapsible>

          <Collapsible
            trigger={labels.features}
            triggerClassName="cursor-pointer font-semibold hover:bg-transparent [&>svg:last-child]:hidden"
          >
            <div className="mt-3 flex flex-col gap-3">
              {context.features.map((name) => (
                <ActionSelect key={name} id={`preset-feature-${name}`} label={name} value={featureActions[name] ?? ''} labels={labels}
                  setLabel={labels.restrict} error={fields.features}
                  onChange={(action) => setFeatureActions((current) => ({ ...current, [name]: action }))} />
              ))}
            </div>
          </Collapsible>

          <Collapsible
            trigger={labels.connection}
            triggerClassName="cursor-pointer font-semibold hover:bg-transparent [&>svg:last-child]:hidden"
          >
            <div className="mt-3 flex flex-col gap-3">
              <p className="text-sm opacity-80">{labels.connectionHelp}</p>
              <ActionSelect id="preset-connection-action" label={labels.connection} value={connection} labels={labels} error={fields.connection} onChange={setConnection} />
            </div>
          </Collapsible>

          <button type="submit" className={buttonVariants({ variant: 'outline', className: 'w-fit' })} disabled={!context.modeEnabled || busy}>{busy ? labels.sending : labels.review}</button>
        </form>
      )}
    </div>
  )
}

function ActionSelect(props: { id: string; label: string; value: ActionChoice; labels: Record<string, string>; onChange: (value: ActionChoice) => void; setLabel?: string; options?: ActionChoice[]; error?: string }) {
  const options = props.options ?? ['', 'set', 'reset']
  const optionLabel = (option: ActionChoice) => option === '' ? props.labels.unchanged : option === 'set' ? (props.setLabel ?? props.labels.set) : props.labels.reset
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={props.id}>{props.label}</label>
      <ShadcnSelect id={props.id} name={props.id} className="w-full max-w-xl" value={props.value} aria-invalid={props.error ? true : undefined} aria-describedby={props.error ? `${props.id}-error` : undefined} onValueChange={(next) => props.onChange((typeof next === 'string' ? next : '') as ActionChoice)} items={[...options.map((option) => ({ value: String(option), label: optionLabel(option) }))]} />
      {props.error ? <p id={`${props.id}-error`} className="text-destructive text-sm">{props.error}</p> : null}
    </div>
  )
}

function LimitControl(props: { id: string; label: string; draft: LimitDraft; labels: Record<string, string>; fieldError?: string; onAction: (value: ActionChoice) => void; onValue: (value: string) => void }) {
  const valueId = `${props.id}-value`
  return (
    <div className="flex flex-col gap-2">
      <ActionSelect id={props.id} label={props.label} value={props.draft.action} labels={props.labels} onChange={props.onAction} />
      <label htmlFor={valueId}>{props.labels.value}</label>
      <ShadcnInput id={valueId} name={valueId} type="text" inputMode="numeric" className="w-full max-w-xl" value={props.draft.value}
        aria-invalid={props.fieldError ? true : undefined} aria-describedby={props.fieldError ? `${valueId}-error` : undefined}
        onChange={(event) => props.onValue(event.target.value)} />
      {props.fieldError ? <p id={`${valueId}-error`} className="text-destructive text-sm">{props.fieldError}</p> : null}
    </div>
  )
}
