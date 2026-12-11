import { Alert } from '../../../../../components/ui/alert'
import { useAppForm } from '../../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import {
  clearIntakeEmailAuthority,
  intakeEmailAuthorityOptions,
  retryIntakeEmailDeliveries,
  saveIntakeEmailAuthority,
  type IntakeEmailAuthorityView,
} from '../../../../../server/intake-email-authority'
import type { IntakeEmailAuthorityContext } from '../../../../../server/private-ui-types'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Intake email delivery', subtitle: 'Workspace setup',
    signedOut: 'Sign in to view intake email delivery settings.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    unavailable: 'Intake email delivery is not available.',
    home: 'Home', intro: 'Choose an API token for intake email delivery.',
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
  },
  es: {
    title: 'Envío de correos de admisión', subtitle: 'Configuración del espacio de trabajo',
    signedOut: 'Inicia sesión para ver la configuración de correos de admisión.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    unavailable: 'El envío de correos de admisión no está disponible.',
    home: 'Inicio', intro: 'Elige un token de API para enviar correos de admisión.',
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
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit/currencies): outlet-local skeleton; the root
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/authorities/intake-email')({
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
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
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via IntakeEmailAuthorityContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike. signed-out/denied/unavailable arrive as
  // resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <IntakeEmailAuthorityStatusView data={loaderData} />
  }
  return <IntakeEmailAuthorityContent routeWorkspaceId={routeWorkspaceId} />
}

function IntakeEmailAuthorityStatusView({ data }: { data: IntakeEmailAuthorityView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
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
  return null
}

function IntakeEmailAuthorityContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const { data } = useSuspenseQuery(intakeEmailAuthorityOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const initial: IntakeEmailAuthorityContext | null = data.status === 'ok' ? data.context : null
  const workspaceId = initial?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/authorities/intake-email`)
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

  const saveForm = useAppForm({
    defaultValues: { tokenId: initial?.currentTokenId ?? '' },
    onSubmit: async ({ value }) => {
      if (!value.tokenId) return
      setSaveError(null)
      setSaved(false)
      setRetried(false)
      try {
        const result = await saveIntakeEmailAuthority({ data: { workspaceId, body: { tokenId: value.tokenId }, csrf: csrfToken } })
        if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
        if (result.problem || !result.context) {
          setSaveError(saveErrorText(result.problem?.code, result.problem?.detail))
          return
        }
        setContext(result.context)
        saveForm.setFieldValue('tokenId', result.context.currentTokenId)
        setSaved(true)
      } catch {
        setSaveError(labels.unable)
      }
    },
  })
  const clearForm = useAppForm({
    defaultValues: {},
    onSubmit: async () => {
      setSaveError(null)
      setSaved(false)
      setRetried(false)
      try {
        const result = await clearIntakeEmailAuthority({ data: { workspaceId, csrf: csrfToken } })
        if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
        if (result.problem || !result.context) {
          setSaveError(saveErrorText(result.problem?.code, result.problem?.detail))
          return
        }
        setContext(result.context)
        saveForm.setFieldValue('tokenId', result.context.currentTokenId)
        setSaved(true)
      } catch {
        setSaveError(labels.unable)
      }
    },
  })
  const retryForm = useAppForm({
    defaultValues: {},
    onSubmit: async () => {
      setRetryError(null)
      setSaved(false)
      setRetried(false)
      try {
        const result = await retryIntakeEmailDeliveries({ data: { workspaceId, csrf: csrfToken } })
        if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
        if (result.problem || !result.context) {
          setRetryError(
            result.problem?.code === 'intake-email-retry-failed' ? labels.retryFailed
              : result.problem?.code === 'workspace-forbidden' ? labels.deniedBody
                : (result.problem?.detail ?? labels.unable),
          )
          return
        }
        setContext(result.context)
        saveForm.setFieldValue('tokenId', result.context.currentTokenId)
        setRetried(true)
      } catch {
        setRetryError(labels.retryFailed)
      }
    },
  })
  const saving = useSelector(saveForm.store, (state) => state.isSubmitting)
  const clearing = useSelector(clearForm.store, (state) => state.isSubmitting)
  const retrying = useSelector(retryForm.store, (state) => state.isSubmitting)
  const choice = useSelector(saveForm.store, (state) => state.values.tokenId)

  useEffect(() => { if (saveError) saveErrorRef.current?.focus() }, [saveError])
  useEffect(() => { if (retryError) retryErrorRef.current?.focus() }, [retryError])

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
  if (data.status === 'unavailable' || !context) {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-2">{labels.unavailable}</p>
      </main>
    )
  }

  const currentToken = context.tokens.find((token) => token.id === context.currentTokenId)
  const busy = saving || clearing || retrying

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
      </header>

      <p>{labels.intro}</p>
      <p id="intake-email-scopes-help">{labels.scopes}</p>
      <p className="text-sm opacity-80">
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
        <section aria-labelledby="intake-email-failed-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <Alert variant="destructive" role="alert" ><span>{labels.failed}</span></Alert>
            {retryError ? (
              <Alert variant="destructive" ref={retryErrorRef} tabIndex={-1} role="alert" className="mt-4 outline-none"><span>{retryError}</span></Alert>
            ) : null}
            <form method="post" onSubmit={(event) => { event.preventDefault(); void retryForm.handleSubmit() }} aria-busy={retrying} className="mt-4">
              <input type="hidden" name="csrf" value={csrfToken} />
              <retryForm.SubmitButton disabled={busy} className="min-h-11 w-full sm:w-auto" pendingChildren={labels.retrying}>{labels.retry}</retryForm.SubmitButton>
            </form>
          </div>
        </section>
      ) : null}
      {retryError && !context.failedDeliveries ? (
        <Alert variant="destructive" ref={retryErrorRef} tabIndex={-1} role="alert" className="outline-none"><span>{retryError}</span></Alert>
      ) : null}

      <section aria-labelledby="intake-email-authority-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="intake-email-authority-title" className="text-lg font-semibold">{labels.token}</h2>

          {saveError ? (
            <Alert variant="destructive" ref={saveErrorRef} tabIndex={-1} role="alert" className="mt-4 outline-none"><span>{saveError}</span></Alert>
          ) : null}

          {context.tokens.length === 0 ? (
            <p className="mt-4 text-sm opacity-80">{labels.empty}</p>
          ) : (
            <form method="post" onSubmit={(event) => { event.preventDefault(); void saveForm.handleSubmit() }} aria-busy={saving}>
              <input type="hidden" name="csrf" value={csrfToken} />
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
                    className="mt-1 min-h-11 w-full max-w-md"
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
            </form>
          )}

          <form method="post" onSubmit={(event) => { event.preventDefault(); void clearForm.handleSubmit() }} aria-busy={clearing} className="mt-6">
            <input type="hidden" name="csrf" value={csrfToken} />
            <clearForm.SubmitButton disabled={busy || !context.currentTokenId} variant="outline" className="min-h-11 w-full sm:w-auto">{labels.clear}</clearForm.SubmitButton>
          </form>
        </div>
      </section>
    </div>
  )
}
