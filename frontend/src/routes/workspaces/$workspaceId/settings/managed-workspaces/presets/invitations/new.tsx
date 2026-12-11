import { Alert } from '../../../../../../../components/ui/alert'
import { Button } from '../../../../../../../components/ui/button'
import { Input } from '../../../../../../../components/ui/input'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSelector } from '@tanstack/react-form'
import { useAppForm } from '../../../../../../../lib/app-form'
import type { PresetAction, PresetControls, PresetInvitationPreset } from '../../../../../../../server/private-ui-types'
import { useSuspenseQuery } from '@tanstack/react-query'
import { presetInvitationOptions, reviewPresetInvitation, sendPresetInvitation, type PresetInvitationView, type PresetProblem } from '../../../../../../../server/preset-invitations'
import { z } from 'zod'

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
  // catch+prefault: missing/invalid -> undefined (key always present)
  validateSearch: z.object({
    preset: z.string().min(1).optional().catch(undefined).prefault(undefined),
  }),
  // Keep the server-only handler out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../../../../server/preset-invitation-form')).handlePresetInvitationForm(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Send a preset invitation' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-10: this awaited query() is the mandatory prefetch for the
    // component's useSuspenseQuery; failure propagates as before.
    return context.queryClient.query(presetInvitationOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: PresetInvitationPage,
})

// ROUTER-16 pattern (audit/members): outlet-local skeleton; the root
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

function blankLimits(): Record<LimitKey, LimitDraft> {
  return {
    descendants: { action: '', value: '' }, memberships: { action: '', value: '' },
    clients: { action: '', value: '' }, retainedBytes: { action: '', value: '' },
  }
}

function PresetInvitationPage() {
  const loaderData = Route.useLoaderData()
  const routeParams = Route.useParams()
  const routeWorkspaceId = Number(routeParams.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via PresetInvitationContent (all hooks + headingRef live
  // there), whose options the loader already prefetched.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <PresetInvitationStatusView data={loaderData} />
  }
  return <PresetInvitationContent routeWorkspaceId={routeWorkspaceId} />
}

function PresetInvitationStatusView({ data }: { data: PresetInvitationView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const deniedRef = useRef<HTMLHeadingElement>(null)
  useEffect(() => { if (data.status === 'denied') deniedRef.current?.focus() }, [data.status])
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2"><Link className="cursor-pointer underline" to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 ref={deniedRef} tabIndex={-1} className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  return null
}

function PresetInvitationContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their branches below render
  // unchanged; headingRef mount-focus below is preserved.
  const { data } = useSuspenseQuery(presetInvitationOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const context = data.status === 'ok' ? data.context : null
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [stale, setStale] = useState(false)
  const [review, setReview] = useState<ReviewSnapshot | null>(null)
  const [sent, setSent] = useState<SentResult | null>(null)
  const [sending, setSending] = useState(false)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const reviewRef = useRef<HTMLHeadingElement>(null)
  const sentRef = useRef<HTMLHeadingElement>(null)
  const deniedRef = useRef<HTMLHeadingElement>(null)

  const form = useAppForm({
    defaultValues: {
      email: '', selectedPresetId: '', confirmReplace: false, attachedPresetId: '',
      grantsAction: '' as ActionChoice, grants: { limitsExercise: false, limitsDelegate: false, featuresExercise: false, featuresDelegate: false, connectionsExercise: false, connectionsDelegate: false }, limits: blankLimits(),
      features: Object.fromEntries((context?.features ?? []).map((name) => [name, '' as ActionChoice])) as Record<string, ActionChoice>,
      connection: '' as ActionChoice,
    },
    onSubmit: async ({ value }) => {
      if (!context) return
      const controls: PresetControls = {}
      if (value.attachedPresetId) controls.preset_id = value.attachedPresetId
      if (value.grantsAction === 'set') {
        controls.grants = {
          limits: { exercise: value.grants.limitsExercise, delegate: value.grants.limitsDelegate },
          features: { exercise: value.grants.featuresExercise, delegate: value.grants.featuresDelegate },
          connections: { exercise: value.grants.connectionsExercise, delegate: value.grants.connectionsDelegate },
        }
      }
      for (const key of LIMIT_KEYS) {
        const draft = value.limits[key]
        if (draft.action === 'reset') controls[key] = { action: 'reset' }
        if (draft.action === 'set') {
          const parsed = Number(draft.value)
          controls[key] = { action: 'set', value: Number.isInteger(parsed) && parsed >= 0 ? parsed : -1 }
        }
      }
      const features: Record<string, PresetAction> = {}
      for (const [name, action] of Object.entries(value.features)) if (action) features[name] = action
      if (Object.keys(features).length > 0) controls.features = features
      if (value.connection) controls.connection = value.connection
      setError(null); setStale(false); setFields({})
      const outcome = await reviewPresetInvitation({ data: { workspaceId: context.workspaceId, body: { email: value.email, controls }, csrf } })
      if (outcome.result) {
        setReview({ email: value.email, controls, reviewToken: outcome.result.reviewToken })
      } else showProblem(outcome.problem)
    },
  })
  const submitting = useSelector(form.store, (state) => state.isSubmitting)
  const attachedPresetId = useSelector(form.store, (state) => state.values.attachedPresetId)
  const busy = submitting || sending

  useEffect(() => { headingRef.current?.focus() }, [])
  useEffect(() => { if (error || stale) errorRef.current?.focus() }, [error, stale])
  useEffect(() => { if (review) reviewRef.current?.focus() }, [review])
  useEffect(() => { if (sent) sentRef.current?.focus() }, [sent])
  useEffect(() => { if (data.status === 'denied') deniedRef.current?.focus() }, [data.status])

  function resetDraft() {
    form.reset()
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

  function cascadePreset(preset: PresetInvitationPreset) {
    const controls = preset.controls
    form.setFieldValue('grantsAction', controls.grants ? 'set' : '')
    form.setFieldValue('grants', {
      limitsExercise: controls.grants?.limits.exercise ?? false, limitsDelegate: controls.grants?.limits.delegate ?? false,
      featuresExercise: controls.grants?.features.exercise ?? false, featuresDelegate: controls.grants?.features.delegate ?? false,
      connectionsExercise: controls.grants?.connections.exercise ?? false, connectionsDelegate: controls.grants?.connections.delegate ?? false,
    })
    const nextLimits = blankLimits()
    for (const key of LIMIT_KEYS) {
      const limit = controls[key]
      if (limit) nextLimits[key] = { action: limit.action, value: limit.value !== undefined ? String(limit.value) : '0' }
    }
    form.setFieldValue('limits', nextLimits)
    const nextFeatures: Record<string, ActionChoice> = {}
    for (const name of context?.features ?? []) nextFeatures[name] = controls.features?.[name] ?? ''
    form.setFieldValue('features', nextFeatures)
    form.setFieldValue('connection', controls.connection ?? '')
    setFields({}); setError(null); setStale(false)
  }

  function loadPreset() {
    const selectedPresetId = form.getFieldValue('selectedPresetId')
    const preset = context?.presets.find((candidate) => candidate.id === selectedPresetId)
    if (!preset) { setError(labels.choosePresetFirst); return }
    if (!form.getFieldValue('confirmReplace')) { setError(labels.confirmReplaceFirst); return }
    form.setFieldValue('attachedPresetId', preset.id)
  }

  async function submitSend() {
    if (!context || !review || sending) return
    setSending(true); setError(null); setStale(false); setFields({})
    try {
      const outcome = await sendPresetInvitation({ data: { workspaceId: context.workspaceId, body: { email: review.email, controls: review.controls, reviewToken: review.reviewToken }, csrf } })
      if (outcome.result) {
        setSent(outcome.result); setReview(null)
        form.setFieldValue('email', '')
        form.setFieldValue('attachedPresetId', '')
        form.setFieldValue('selectedPresetId', '')
        form.setFieldValue('confirmReplace', false)
        form.setFieldValue('grantsAction', '')
        form.setFieldValue('limits', blankLimits())
        form.setFieldValue('features', {})
        form.setFieldValue('connection', '')
      } else showProblem(outcome.problem)
    } finally { setSending(false) }
  }

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2"><Link className="cursor-pointer underline" to="/">{labels.home}</Link></p>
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

  const actionOptions = (options: ActionChoice[] = ['', 'set', 'reset'], setLabel?: string) => options.map((option) => (
    <option key={option || 'empty'} value={option}>{option === '' ? labels.unchanged : option === 'set' ? (setLabel ?? labels.set) : labels.reset}</option>
  ))

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{context.workspaceName} · {labels.subtitle}</p>
      </header>

      {!context.modeEnabled ? <p role="status" className="text-sm">{labels.singleMode}</p> : null}

      {error || stale ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" >
          <span>{stale ? labels.stale : error}</span>
        </Alert>
      ) : null}

      {sent ? (
        <div className="flex flex-col gap-3">
          <h2 ref={sentRef} tabIndex={-1} className="text-lg font-semibold">{labels.linkReady}</h2>
          {sent.deliveryWarning ? <Alert variant="warning" role="alert" ><span>{sent.deliveryWarning}</span></Alert> : null}
          <label htmlFor="preset-invitation-link">{labels.copyLink}</label>
          <Input id="preset-invitation-link" className="w-full max-w-xl" value={sent.link} readOnly />
          <Button type="button" variant="outline" className="w-fit" onClick={resetDraft}>{labels.another}</Button>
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
            <Button type="button" variant="outline" onClick={() => setReview(null)}>{labels.edit}</Button>
            <Button type="button" disabled={!context.modeEnabled || busy} onClick={() => void submitSend()}>{busy ? labels.sending : labels.send}</Button>
          </div>
        </section>
      ) : (
        <form method="post" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} noValidate aria-busy={busy} className="flex flex-col gap-6">
          <input type="hidden" name="csrf" value={csrf} />
          {/* Load sets attachedPresetId; its listener cascades preset controls into grants/limits/features/connection. */}
          <form.AppField
            name="attachedPresetId"
            listeners={{
              onChange: ({ value }) => {
                if (!value) return
                const preset = context.presets.find((candidate) => candidate.id === value)
                if (preset) cascadePreset(preset)
              },
            }}
          >
            {(field) => <input type="hidden" name="attachedPresetId" value={field.state.value ?? ''} readOnly />}
          </form.AppField>

          <div className="flex flex-col gap-1">
            <form.AppField name="email">
              {(field) => (
                <field.TextField id="preset-email" type="text" inputMode="email" autoComplete="email" className="w-full max-w-xl"
                  label={labels.email} labelClassName="block" error={fields.email ?? null} />
              )}
            </form.AppField>
          </div>

          <div className="flex flex-col gap-2">
            <form.AppField name="selectedPresetId">
              {(field) => (
                <field.NativeSelectField id="preset-choose" label={labels.choosePreset} labelClassName="block">
                  <option value="">{labels.choosePrompt}</option>
                  {context.presets.map((preset) => <option key={preset.id} value={preset.id}>{preset.name}</option>)}
                </field.NativeSelectField>
              )}
            </form.AppField>
            <div className="flex flex-wrap items-end gap-3">
              <Button type="submit" name="action" value="load" formNoValidate variant="outline" onClick={(event) => {
                event.preventDefault()
                loadPreset()
              }}>{labels.load}</Button>
            </div>
            <form.AppField name="confirmReplace">
              {(field) => (
                <field.CheckboxField name="confirmReplace" value="yes" label={labels.replaceConfirm}
                  wrapperClassName="flex min-h-11 cursor-pointer items-center justify-start gap-2" />
              )}
            </form.AppField>
            {attachedPresetId ? (
              <div className="flex flex-col gap-1">
                <p className="text-sm opacity-80">{labels.detachHelp}</p>
                <Button type="button" variant="outline" className="w-fit" onClick={() => { form.setFieldValue('attachedPresetId', ''); form.setFieldValue('selectedPresetId', ''); setReview(null) }}>{labels.detach}</Button>
              </div>
            ) : null}
          </div>

          <details>
            <summary className="cursor-pointer font-semibold">{labels.grants}</summary>
            <div className="mt-3 flex flex-col gap-3">
              <form.AppField name="grantsAction">
                {(field) => (
                  <field.NativeSelectField id="preset-grants-action" name="preset-grants-action" label={labels.grants} labelClassName="block" className="w-full max-w-xl">
                    {actionOptions(['', 'set'])}
                  </field.NativeSelectField>
                )}
              </form.AppField>
              {GRANT_CATEGORIES.map((category) => (
                <fieldset key={category} className="grid gap-1 rounded-2xl border border-border p-3">
                  <legend className="px-1">{labels[category]}</legend>
                  {grantKeys.filter(([key]) => key.startsWith(category)).map(([key, label]) => (
                    <form.AppField key={key} name={`grants.${key}`}>
                      {(field) => (
                        <field.CheckboxField name={key} value="yes" label={label}
                          wrapperClassName="flex min-h-11 cursor-pointer items-center justify-start gap-2" />
                      )}
                    </form.AppField>
                  ))}
                </fieldset>
              ))}
            </div>
          </details>

          <details>
            <summary className="cursor-pointer font-semibold">{labels.limits}</summary>
            <div className="mt-3 flex flex-col gap-4">
              {LIMIT_KEYS.map((key) => (
                <div key={key} className="flex flex-col gap-2">
                  <form.AppField name={`limits.${key}.action`}>
                    {(field) => (
                      <field.NativeSelectField id={`preset-${key}`} name={`preset-${key}`} label={labels[key]} labelClassName="block" className="w-full max-w-xl">
                        {actionOptions()}
                      </field.NativeSelectField>
                    )}
                  </form.AppField>
                  <form.AppField name={`limits.${key}.value`}>
                    {(field) => (
                      <field.TextField id={`preset-${key}-value`} name={`preset-${key}-value`} type="text" inputMode="numeric" className="w-full max-w-xl"
                        label={labels.value} labelClassName="block" error={fields[key] ?? null} />
                    )}
                  </form.AppField>
                </div>
              ))}
            </div>
          </details>

          <details>
            <summary className="cursor-pointer font-semibold">{labels.features}</summary>
            <div className="mt-3 flex flex-col gap-3">
              {context.features.map((name) => (
                <form.AppField key={name} name={`features.${name}`}>
                  {(field) => (
                    <field.NativeSelectField id={`preset-feature-${name}`} name={`preset-feature-${name}`} label={name} labelClassName="block" className="w-full max-w-xl" error={fields.features ?? null}>
                      {actionOptions(undefined, labels.restrict)}
                    </field.NativeSelectField>
                  )}
                </form.AppField>
              ))}
            </div>
          </details>

          <details>
            <summary className="cursor-pointer font-semibold">{labels.connection}</summary>
            <div className="mt-3 flex flex-col gap-3">
              <p className="text-sm opacity-80">{labels.connectionHelp}</p>
              <form.AppField name="connection">
                {(field) => (
                  <field.NativeSelectField id="preset-connection-action" name="preset-connection-action" label={labels.connection} labelClassName="block" className="w-full max-w-xl" error={fields.connection ?? null}>
                    {actionOptions()}
                  </field.NativeSelectField>
                )}
              </form.AppField>
            </div>
          </details>

          <form.SubmitButton className="w-fit" disabled={!context.modeEnabled} pendingChildren={labels.sending}>{labels.review}</form.SubmitButton>
        </form>
      )}
    </div>
  )
}
