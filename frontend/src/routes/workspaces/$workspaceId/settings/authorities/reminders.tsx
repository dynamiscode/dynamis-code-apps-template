import { Alert } from '../../../../../components/ui/alert'
import { busyFormOptions, CsrfHidden, showProblem, submitMutation, useAppForm, FIELD_CLASS } from '../../../../../lib/app-form'
import { parseRouteId } from '../../../../../lib/route-id'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../../lib/route-boundaries'
import { createLabels, withCommonLabels, useLabels } from '../../../../../lib/locale'
import { useSuspenseQuery } from '@tanstack/react-query'
import type { ReminderAuthorityContext } from '../../../../../server/private-ui-types'
import { updateWorkspaceReminderAuthority, workspaceReminderAuthorityOptions, type WorkspaceReminderAuthorityView } from '../../../../../server/reminder-authority'
import { PageHeader } from '../../../../../components/PageHeader'
import { panelVariants } from '../../../../../components/ui/panel'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../../../lib/table-classes'
import { HubTabs, communicationsTabs } from '../../../../../components/HubTabs'


const LABELS = withCommonLabels({
    title: 'Reminder delivery', settings: 'Settings',
    intro: 'Choose an API token for booking reminders.',
    statusDisabled: 'Disabled. Choose a token to enable reminders.',
    statusInvalid: 'Disabled. The configured token is missing, revoked, expired, or no longer has the required permissions. Choose a valid token.',
    statusEnabled: 'Enabled. A token is configured for reminders.',
    statusFailed: 'Some reminder deliveries failed. Check the email delivery settings and token permissions.',
    token: 'API token', choose: 'Select a token',
    scopes: 'The token needs bookings:read, engagements:read, and clients:read.',
    save: 'Save', saving: 'Saving…', clear: 'Disable reminder delivery',
    saved: 'Reminder delivery settings saved.',
    invalid: 'The token cannot be used for reminder delivery.',
    unable: 'Unable to save reminder delivery settings.',
    unavailable: 'Reminder delivery is not available in this workspace.',
    signedOut: 'Sign in to view reminder delivery settings.',
    communicationsNav: 'Communications', tabEmail: 'Email', tabIntakeEmail: 'Intake email', tabReminders: 'Reminders',
}, {
    title: 'Entrega de recordatorios', settings: 'Configuración',
    intro: 'Elige un token de API para los recordatorios de reservas.',
    statusDisabled: 'Desactivado. Elige un token para activar los recordatorios.',
    statusInvalid: 'Desactivado. El token configurado no existe, fue revocado, caducó o ya no tiene los permisos necesarios. Elige un token válido.',
    statusEnabled: 'Activado. Hay un token configurado para los recordatorios.',
    statusFailed: 'Fallaron algunas entregas de recordatorios. Revisa la configuración de correo y los permisos del token.',
    token: 'Token de API', choose: 'Selecciona un token',
    scopes: 'El token necesita bookings:read, engagements:read y clients:read.',
    save: 'Guardar', saving: 'Guardando…', clear: 'Desactivar la entrega de recordatorios',
    saved: 'Configuración de recordatorios guardada.',
    invalid: 'El token no se puede usar para enviar recordatorios.',
    unable: 'No se pudo guardar la configuración de recordatorios.',
    unavailable: 'La entrega de recordatorios no está disponible en este espacio de trabajo.',
    signedOut: 'Inicia sesión para ver la configuración de recordatorios.',
    communicationsNav: 'Comunicaciones', tabEmail: 'Correo electrónico', tabIntakeEmail: 'Correo de admisión', tabReminders: 'Recordatorios',
  })



export const Route = createFileRoute('/workspaces/$workspaceId/settings/authorities/reminders')({
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: reminder authority is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Loader input is { workspaceId } only — no validateSearch,
    // filters, or page — so workspaceId is the complete query identity.
    return context.queryClient.query(workspaceReminderAuthorityOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: ReminderAuthorityPage,
})

function ReminderAuthorityPage() {
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via ReminderAuthorityContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike. signed-out/denied/unavailable arrive as
  // resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <ReminderAuthorityContent routeWorkspaceId={routeWorkspaceId} />
}

function ReminderAuthorityContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const { data } = useSuspenseQuery(workspaceReminderAuthorityOptions({ workspaceId: routeWorkspaceId }))
  const labels = useLabels(LABELS)

  const initial: ReminderAuthorityContext | null = data.status === 'ok' ? data.context : null
  const workspaceId = initial?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const [authority, setAuthority] = useState<ReminderAuthorityContext | null>(initial)
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  async function submitAuthority(action: 'save' | 'clear', tokenId: string) {
    setError(null)
    setSaved(false)
    await submitMutation({
      fn: async () => {
        const result = await updateWorkspaceReminderAuthority({
          data: action === 'save'
            ? { workspaceId, action, tokenId, csrf: csrfToken }
            : { workspaceId, action, csrf: csrfToken },
        })
        return { status: result.status, result: result.context, problem: result.problem }
      },
      setError,
      problemText: (problem) => showProblem(problem, {
        'reminder-token-invalid': labels.invalid,
        'workspace-forbidden': labels.deniedBody,
      }, problem?.detail ?? labels.unable),
      failureText: labels.unable,
      onThrow: () => setSaved(false),
      loginReturnTo: `/workspaces/${workspaceId}/settings/authorities/reminders`,
      onSuccess: async (result) => {
        if (result) setAuthority(result)
        saveForm.setFieldValue('tokenId', '')
        setSaved(true)
      },
    })
  }

  const [saveBusy, setSaveBusy] = useState<string | null>(null)
  const saveForm = useAppForm(busyFormOptions({
    busyKey: 'save', setBusy: setSaveBusy,
    defaultValues: { tokenId: '' },
    onSubmit: async (value) => {
      if (!value.tokenId) return
      await submitAuthority('save', value.tokenId)
    },
  }))
  const [clearBusy, setClearBusy] = useState<string | null>(null)
  const clearForm = useAppForm(busyFormOptions({
    busyKey: 'clear', setBusy: setClearBusy,
    defaultValues: {},
    onSubmit: async () => { await submitAuthority('clear', '') },
  }))
  const saving = saveBusy !== null
  const clearing = clearBusy !== null
  const tokenId = useSelector(saveForm.store, (state) => state.values.tokenId)
  const busy = saving || clearing

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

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
  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  if (data.status === 'unavailable' || !authority) {
    return (
      <div className="flex flex-col gap-8">
        <header>
          <h1 className={headingPageClass}>{labels.title}</h1>
          <p className="mt-1 text-sm opacity-80">{labels.settings}</p>
        </header>
        <Alert variant="warning" role="alert" ><span>{labels.unavailable}</span></Alert>
      </div>
    )
  }

  const statusText = authority.status === 'enabled'
    ? labels.statusEnabled
    : authority.status === 'invalid' ? labels.statusInvalid : labels.statusDisabled

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} description={labels.settings} />

      <HubTabs workspaceId={String(routeWorkspaceId)} navLabel={labels.communicationsNav} tabs={communicationsTabs(labels, '/workspaces/$workspaceId/settings/authorities/reminders')} />

      <p>{labels.intro}</p>
      <p>{statusText}</p>

      {authority.failedDeliveries ? (
        <Alert variant="destructive" role="alert" ><span>{labels.statusFailed}</span></Alert>
      ) : null}
      {saved ? (
        <Alert variant="success" role="status" ><span>{labels.saved}</span></Alert>
      ) : null}
      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none"><span>{error}</span></Alert>
      ) : null}

      <p>{labels.scopes}</p>

      <section aria-label={labels.title} className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <form method="post" onSubmit={(event) => { event.preventDefault(); void saveForm.handleSubmit() }} aria-busy={saving}><saveForm.AppForm>
            <CsrfHidden token={csrfToken} />
            <saveForm.AppField name="tokenId">
              {(field) => (
                <field.NativeSelectField
                  id="authority-token"
                  name="token_id"
                  required
                  label={labels.token}
                  labelClassName="block font-medium"
                  error={error}
                  errorClassName="mt-1 text-sm"
                  disabled={busy}
                  className={FIELD_CLASS}
                >
                  <option value="">{labels.choose}</option>
                  {authority.tokens.map((token) => (
                    <option key={token.id} value={token.id}>{token.name} ({token.id})</option>
                  ))}
                </field.NativeSelectField>
              )}
            </saveForm.AppField>
            <div>
              {/* SSR-enabled: required select gates natively; aria-disabled keeps JS UX. */}
              <saveForm.SubmitButton disabled={busy} aria-disabled={busy || tokenId === ''} className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</saveForm.SubmitButton>
            </div>
          </saveForm.AppForm></form>

          <form method="post" onSubmit={(event) => { event.preventDefault(); void clearForm.handleSubmit() }} aria-busy={clearing}><clearForm.AppForm>
            <CsrfHidden token={csrfToken} />
            <clearForm.SubmitButton disabled={busy} variant="outline" className="mt-6 min-h-11 w-full sm:w-auto">{labels.clear}</clearForm.SubmitButton>
          </clearForm.AppForm></form>
        </div>
      </section>
    </div>
  )
}
