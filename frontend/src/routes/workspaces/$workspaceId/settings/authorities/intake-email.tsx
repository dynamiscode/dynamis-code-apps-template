import { Alert } from '../../../../../components/ui/alert'
import { busyFormOptions, CsrfHidden, showProblem, submitMutation, useAppForm, FIELD_CLASS } from '../../../../../lib/app-form'
import { parseRouteId } from '../../../../../lib/route-id'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../../lib/route-boundaries'
import { createLabels, withCommonLabels, useLabels } from '../../../../../lib/locale'
import { useSuspenseQuery } from '@tanstack/react-query'
import {
  clearIntakeEmailAuthority,
  intakeEmailAuthorityOptions,
  retryIntakeEmailDeliveries,
  saveIntakeEmailAuthority,
  type IntakeEmailAuthorityView,
} from '../../../../../server/intake-email-authority'
import {headingPageClass, headingSectionClass, textLinkClass, MUTED_TEXT, pageStackClass} from '../../../../../lib/table-classes'
import { PageHeader } from '../../../../../components/PageHeader'
import { panelVariants } from '../../../../../components/ui/panel'
import { HubTabs, communicationsTabs } from '../../../../../components/HubTabs'
import type { IntakeEmailAuthorityContext } from '../../../../../server/private-ui-types'


const LABELS = withCommonLabels({
    title: 'Intake email delivery', subtitle: 'Workspace setup',
    signedOut: 'Sign in to view intake email delivery settings.',
    unavailable: 'Intake email delivery is not available.',
intro: 'Choose an API token for intake email delivery.',
    scopes: 'The token needs clients:read.',
    token: 'API token', choose: 'Select a token',
    current: 'Current token', none: 'None',
    empty: 'No active API tokens are available.',
    save: 'Save', saving: 'Saving…',
    clear: 'Disable intake email delivery',
    saved: 'Intake email delivery settings saved.',
    invalid: 'The token cannot be used for intake email delivery.',
    unable: 'Unable to save intake email delivery settings. Please try again.',
    failed: 'Some intake email deliveries failed.',
    retry: 'Retry failed deliveries', retrying: 'Retrying…',
    retried: 'Failed deliveries queued for retry.',
    retryFailed: 'Some deliveries could not be retried. Check the delivery token and access, then try again.',
    communicationsNav: 'Communications', tabEmail: 'Email', tabIntakeEmail: 'Intake email', tabReminders: 'Reminders',
}, {
    title: 'Envío de correos de admisión', subtitle: 'Configuración del espacio de trabajo',
    signedOut: 'Inicia sesión para ver la configuración de correos de admisión.',
    unavailable: 'El envío de correos de admisión no está disponible.',
intro: 'Elige un token de API para enviar correos de admisión.',
    scopes: 'El token necesita clients:read.',
    token: 'Token de API', choose: 'Selecciona un token',
    current: 'Token actual', none: 'Ninguno',
    empty: 'No hay tokens de API activos disponibles.',
    save: 'Guardar', saving: 'Guardando…',
    clear: 'Desactivar el envío de correos de admisión',
    saved: 'Configuración de correos de admisión guardada.',
    invalid: 'El token no se puede usar para enviar correos de admisión.',
    unable: 'No se pudo guardar la configuración de correos de admisión. Inténtalo de nuevo.',
    failed: 'Fallaron algunos envíos de correo de admisión.',
    retry: 'Reintentar envíos fallidos', retrying: 'Reintentando…',
    retried: 'Envíos fallidos en cola para reintento.',
    retryFailed: 'No se pudieron reintentar algunos envíos. Comprueba el token y el acceso de entrega, y vuelve a intentarlo.',
    communicationsNav: 'Comunicaciones', tabEmail: 'Correo electrónico', tabIntakeEmail: 'Correo de admisión', tabReminders: 'Recordatorios',
  })



export const Route = createFileRoute('/workspaces/$workspaceId/settings/authorities/intake-email')({
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: intake email authority is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Loader input is { workspaceId } only — no validateSearch,
    // filters, or page — so workspaceId is the complete query identity.
    return context.queryClient.query(intakeEmailAuthorityOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: IntakeEmailAuthorityPage,
})

function IntakeEmailAuthorityPage() {
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via IntakeEmailAuthorityContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike. signed-out/denied/unavailable arrive as
  // resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <IntakeEmailAuthorityContent routeWorkspaceId={routeWorkspaceId} />
}

function IntakeEmailAuthorityContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const { data } = useSuspenseQuery(intakeEmailAuthorityOptions({ workspaceId: routeWorkspaceId }))
  const labels = useLabels(LABELS)

  const initial: IntakeEmailAuthorityContext | null = data.status === 'ok' ? data.context : null
  const workspaceId = initial?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const [context, setContext] = useState<IntakeEmailAuthorityContext | null>(initial)
  const [saved, setSaved] = useState(false)
  const [retried, setRetried] = useState(false)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [retryError, setRetryError] = useState<string | null>(null)
  const saveErrorRef = useRef<HTMLDivElement>(null)
  const retryErrorRef = useRef<HTMLDivElement>(null)

  const saveErrorText = (code: string | undefined, detail: string | null | undefined) =>
    code === 'intake-email-token-invalid' ? labels.invalid
      : code === 'workspace-forbidden' ? labels.deniedBody
        : (detail ?? labels.unable)

  const [saveBusy, setSaveBusy] = useState<string | null>(null)
  const saveForm = useAppForm(busyFormOptions({
    busyKey: 'save', setBusy: setSaveBusy,
    defaultValues: { tokenId: initial?.currentTokenId ?? '' },
    onSubmit: async (value) => {
      if (!value.tokenId) return
      setSaveError(null)
      setSaved(false)
      setRetried(false)
      await submitMutation({
        fn: async () => {
          const result = await saveIntakeEmailAuthority({ data: { workspaceId, body: { tokenId: value.tokenId }, csrf: csrfToken } })
          return { status: result.status, result: result.context, problem: result.problem }
        },
        setError: setSaveError,
        problemText: (problem) => saveErrorText(problem?.code, problem?.detail),
        failureText: labels.unable,
        onThrow: () => setSaved(false),
        loginReturnTo: `/workspaces/${workspaceId}/settings/authorities/intake-email`,
        isSuccess: (outcome) => !outcome.problem && outcome.result !== null,
        onSuccess: async (result) => {
          if (!result) return
          setContext(result)
          saveForm.setFieldValue('tokenId', result.currentTokenId)
          setSaved(true)
        },
      })
    },
  }))
  const [clearBusy, setClearBusy] = useState<string | null>(null)
  const clearForm = useAppForm(busyFormOptions({
    busyKey: 'clear', setBusy: setClearBusy,
    defaultValues: {},
    onSubmit: async () => {
      setSaveError(null)
      setSaved(false)
      setRetried(false)
      await submitMutation({
        fn: async () => {
          const result = await clearIntakeEmailAuthority({ data: { workspaceId, csrf: csrfToken } })
          return { status: result.status, result: result.context, problem: result.problem }
        },
        setError: setSaveError,
        problemText: (problem) => saveErrorText(problem?.code, problem?.detail),
        failureText: labels.unable,
        onThrow: () => setSaved(false),
        loginReturnTo: `/workspaces/${workspaceId}/settings/authorities/intake-email`,
        isSuccess: (outcome) => !outcome.problem && outcome.result !== null,
        onSuccess: async (result) => {
          if (!result) return
          setContext(result)
          saveForm.setFieldValue('tokenId', result.currentTokenId)
          setSaved(true)
        },
      })
    },
  }))
  const [retryBusy, setRetryBusy] = useState<string | null>(null)
  const retryForm = useAppForm(busyFormOptions({
    busyKey: 'retry', setBusy: setRetryBusy,
    defaultValues: {},
    onSubmit: async () => {
      setRetryError(null)
      setSaved(false)
      setRetried(false)
      await submitMutation({
        fn: async () => {
          const result = await retryIntakeEmailDeliveries({ data: { workspaceId, csrf: csrfToken } })
          return { status: result.status, result: result.context, problem: result.problem }
        },
        setError: setRetryError,
        problemText: (problem) => showProblem(problem, {
          'intake-email-retry-failed': labels.retryFailed,
          'workspace-forbidden': labels.deniedBody,
        }, problem?.detail ?? labels.unable),
        failureText: labels.retryFailed,
        onThrow: () => setRetried(false),
        loginReturnTo: `/workspaces/${workspaceId}/settings/authorities/intake-email`,
        isSuccess: (outcome) => !outcome.problem && outcome.result !== null,
        onSuccess: async (result) => {
          if (!result) return
          setContext(result)
          saveForm.setFieldValue('tokenId', result.currentTokenId)
          setRetried(true)
        },
      })
    },
  }))
  const saving = saveBusy !== null
  const clearing = clearBusy !== null
  const retrying = retryBusy !== null
  const choice = useSelector(saveForm.store, (state) => state.values.tokenId)

  useEffect(() => { if (saveError) saveErrorRef.current?.focus() }, [saveError])
  useEffect(() => { if (retryError) retryErrorRef.current?.focus() }, [retryError])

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
  if (data.status === 'unavailable' || !context) {
    return (
      <main role="alert">
        <h1 className={headingPageClass}>{labels.title}</h1>
        <p className="mt-2">{labels.unavailable}</p>
      </main>
    )
  }

  const currentToken = context.tokens.find((token) => token.id === context.currentTokenId)
  const busy = saving || clearing || retrying

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} description={labels.subtitle} />

      <HubTabs workspaceId={String(routeWorkspaceId)} navLabel={labels.communicationsNav} tabs={communicationsTabs(labels, '/workspaces/$workspaceId/settings/authorities/intake-email')} />

      <p>{labels.intro}</p>
      <p id="intake-email-scopes-help">{labels.scopes}</p>
      <p className={MUTED_TEXT}>
        {labels.current}:{' '}
        {currentToken ? `${currentToken.name} (${currentToken.id})` : context.currentTokenId ? context.currentTokenId : labels.none}
      </p>

      {saved ? (
        <Alert variant="success" role="status" ><span>{labels.saved}</span></Alert>
      ) : null}
      {retried ? (
        <Alert variant="success" role="status" ><span>{labels.retried}</span></Alert>
      ) : null}

      {context.failedDeliveries ? (
        <section aria-labelledby="intake-email-failed-title" className={panelVariants({ className: 'p-0' })}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <Alert variant="destructive" role="alert" ><span>{labels.failed}</span></Alert>
            {retryError ? (
              <Alert variant="destructive" ref={retryErrorRef} tabIndex={-1} role="alert" className="mt-4 outline-none"><span>{retryError}</span></Alert>
            ) : null}
            <form method="post" onSubmit={(event) => { event.preventDefault(); void retryForm.handleSubmit() }} aria-busy={retrying} className="mt-4"><retryForm.AppForm>
              <CsrfHidden token={csrfToken} />
              <retryForm.SubmitButton disabled={busy} className="min-h-11 w-full sm:w-auto" pendingChildren={labels.retrying}>{labels.retry}</retryForm.SubmitButton>
            </retryForm.AppForm></form>
          </div>
        </section>
      ) : null}
      {retryError && !context.failedDeliveries ? (
        <Alert variant="destructive" ref={retryErrorRef} tabIndex={-1} role="alert" className="outline-none"><span>{retryError}</span></Alert>
      ) : null}

      <section aria-labelledby="intake-email-authority-title" className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="intake-email-authority-title" className={headingSectionClass}>{labels.token}</h2>

          {saveError ? (
            <Alert variant="destructive" ref={saveErrorRef} tabIndex={-1} role="alert" className="mt-4 outline-none"><span>{saveError}</span></Alert>
          ) : null}

          {context.tokens.length === 0 ? (
            <p className="mt-4 text-sm opacity-80">{labels.empty}</p>
          ) : (
            <form method="post" onSubmit={(event) => { event.preventDefault(); void saveForm.handleSubmit() }} aria-busy={saving}><saveForm.AppForm>
              <CsrfHidden token={csrfToken} />
              <saveForm.AppField name="tokenId">
                {(field) => (
                  <field.NativeSelectField
                    id="authority-token"
                    name="token_id"
                    required
                    label={labels.token}
                    error={saveError}
                    errorClassName="mt-1 text-sm"
                    disabled={busy}
                    aria-describedby="intake-email-scopes-help"
                    className={FIELD_CLASS}
                  >
                    <option value="">{labels.choose}</option>
                    {context.tokens.map((token) => (
                      <option key={token.id} value={token.id}>{token.name} ({token.id})</option>
                    ))}
                  </field.NativeSelectField>
                )}
              </saveForm.AppField>
              <div className="mt-6">
                {/* SSR-enabled: required select gates natively; aria-disabled keeps JS UX. */}
                <saveForm.SubmitButton disabled={busy} aria-disabled={busy || !choice} className="min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</saveForm.SubmitButton>
              </div>
            </saveForm.AppForm></form>
          )}

          <form method="post" onSubmit={(event) => { event.preventDefault(); void clearForm.handleSubmit() }} aria-busy={clearing} className="mt-6"><clearForm.AppForm>
            <CsrfHidden token={csrfToken} />
            <clearForm.SubmitButton disabled={busy || !context.currentTokenId} variant="outline" className="min-h-11 w-full sm:w-auto">{labels.clear}</clearForm.SubmitButton>
          </clearForm.AppForm></form>
        </div>
      </section>
    </div>
  )
}
