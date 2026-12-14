import { cardClass } from '../../../../../components/ui/card'
import { alertVariants } from '../../../../../components/ui/alert'
import { Combobox } from '../../../../../components/ui/combobox'
import { buttonVariants } from '../../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import {
  clearIntakeEmailAuthority,
  loadIntakeEmailAuthority,
  retryIntakeEmailDeliveries,
  saveIntakeEmailAuthority,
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/authorities/intake-email')({
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadIntakeEmailAuthority({ data: { workspaceId } })
  },
  component: IntakeEmailAuthorityPage,
})

function IntakeEmailAuthorityPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const initial: IntakeEmailAuthorityContext | null = data.status === 'ok' ? data.context : null
  const [context, setContext] = useState<IntakeEmailAuthorityContext | null>(initial)
  const [choice, setChoice] = useState(initial?.currentTokenId ?? '')
  const [saved, setSaved] = useState(false)
  const [retried, setRetried] = useState(false)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [retryError, setRetryError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [clearing, setClearing] = useState(false)
  const [retrying, setRetrying] = useState(false)
  const saveErrorRef = useRef<HTMLDivElement>(null)
  const retryErrorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (saveError) saveErrorRef.current?.focus() }, [saveError])
  useEffect(() => { if (retryError) retryErrorRef.current?.focus() }, [retryError])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="underline underline-offset-4" href="/">{labels.home}</a>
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

  const workspaceId = context.workspaceId
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/authorities/intake-email`)
  const currentToken = context.tokens.find((token) => token.id === context.currentTokenId)
  const busy = saving || clearing || retrying

  const applyContext = (next: IntakeEmailAuthorityContext) => {
    setContext(next)
    setChoice(next.currentTokenId)
  }

  const saveErrorText = (code: string | undefined, detail: string | null | undefined) =>
    code === 'intake-email-token-invalid' ? labels.invalid
      : code === 'workspace-forbidden' ? labels.deniedBody
        : (detail ?? labels.unable)

  async function onSave(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !choice) return
    setSaveError(null)
    setSaved(false)
    setRetried(false)
    setSaving(true)
    try {
      const result = await saveIntakeEmailAuthority({ data: { workspaceId, body: { tokenId: choice }, csrf: csrfToken } })
      if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
      if (result.problem || !result.context) {
        setSaveError(saveErrorText(result.problem?.code, result.problem?.detail))
        return
      }
      applyContext(result.context)
      setSaved(true)
    } catch {
      setSaveError(labels.unable)
    } finally {
      setSaving(false)
    }
  }

  async function onClear() {
    if (busy || !context?.currentTokenId) return
    setSaveError(null)
    setSaved(false)
    setRetried(false)
    setClearing(true)
    try {
      const result = await clearIntakeEmailAuthority({ data: { workspaceId, csrf: csrfToken } })
      if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
      if (result.problem || !result.context) {
        setSaveError(saveErrorText(result.problem?.code, result.problem?.detail))
        return
      }
      applyContext(result.context)
      setSaved(true)
    } catch {
      setSaveError(labels.unable)
    } finally {
      setClearing(false)
    }
  }

  async function onRetry(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    setRetryError(null)
    setSaved(false)
    setRetried(false)
    setRetrying(true)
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
      applyContext(result.context)
      setRetried(true)
    } catch {
      setRetryError(labels.retryFailed)
    } finally {
      setRetrying(false)
    }
  }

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
        <div role="status" className={alertVariants({ variant: 'success' })}><span>{labels.saved}</span></div>
      ) : null}
      {retried ? (
        <div role="status" className={alertVariants({ variant: 'success' })}><span>{labels.retried}</span></div>
      ) : null}

      {context.failedDeliveries ? (
        <section aria-labelledby="intake-email-failed-title" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <div role="alert" className={alertVariants({ variant: 'destructive' })}><span>{labels.failed}</span></div>
            {retryError ? (
              <div ref={retryErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}><span>{retryError}</span></div>
            ) : null}
            <form method="post" onSubmit={onRetry} aria-busy={retrying} className="mt-4">
              <button type="submit" disabled={busy} className={buttonVariants({ variant: 'default', className: 'min-h-11 w-full sm:w-auto' })}>
                {retrying ? labels.retrying : labels.retry}
              </button>
            </form>
          </div>
        </section>
      ) : null}
      {retryError && !context.failedDeliveries ? (
        <div ref={retryErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}><span>{retryError}</span></div>
      ) : null}

      <section aria-labelledby="intake-email-authority-title" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="intake-email-authority-title" className="text-lg font-semibold">{labels.token}</h2>

          {saveError ? (
            <div ref={saveErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}><span>{saveError}</span></div>
          ) : null}

          {context.tokens.length === 0 ? (
            <p className="mt-4 text-sm opacity-80">{labels.empty}</p>
          ) : (
            <form method="post" onSubmit={onSave} aria-busy={saving}>
              <label htmlFor="authority-token" className="mt-4 block font-medium">{labels.token}</label>
              <Combobox id="authority-token" name="token_id" required value={choice} disabled={busy} onValueChange={(next) => setChoice((typeof next === 'string' ? next : ''))} aria-describedby={saveError ? 'intake-email-scopes-help intake-email-token-error' : 'intake-email-scopes-help'} aria-invalid={saveError ? true : undefined} className="mt-1 min-h-11 w-full max-w-md" items={[{ value: '', label: labels.choose }, ...context.tokens.map((token) => (
                  ({ value: String(token.id), label: `${token.name} (${token.id})` })
                ))]} />
              {saveError ? <p id="intake-email-token-error" className="mt-1 text-sm">{saveError}</p> : null}
              <div className="mt-6">
                <button type="submit" disabled={busy || !choice} className={buttonVariants({ variant: 'default', className: 'min-h-11 w-full sm:w-auto' })}>
                  {saving ? labels.saving : labels.save}
                </button>
              </div>
            </form>
          )}

          <div className="mt-6">
            <button
              type="button"
              onClick={onClear}
              disabled={busy || !context.currentTokenId}
              aria-busy={clearing}
              className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}
            >
              {labels.clear}
            </button>
          </div>
        </div>
      </section>
    </div>
  )
}
