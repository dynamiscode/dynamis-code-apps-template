import { cardClass } from '../../../../../components/ui/card'
import { alertVariants } from '../../../../../components/ui/alert'
import { Combobox } from '../../../../../components/ui/combobox'
import { buttonVariants } from '../../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import type { ReminderAuthorityContext } from '../../../../../server/private-ui-types'
import { loadWorkspaceReminderAuthority, updateWorkspaceReminderAuthority } from '../../../../../server/reminder-authority'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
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
    signedOut: 'Sign in to view reminder delivery settings.', home: 'Home',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
  },
  es: {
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
    signedOut: 'Inicia sesión para ver la configuración de recordatorios.', home: 'Inicio',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/authorities/reminders')({
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceReminderAuthority({ data: { workspaceId } })
  },
  component: ReminderAuthorityPage,
})

function ReminderAuthorityPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const initial: ReminderAuthorityContext | null = data.status === 'ok' ? data.context : null
  const [authority, setAuthority] = useState<ReminderAuthorityContext | null>(initial)
  const [tokenId, setTokenId] = useState('')
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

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
  if (data.status === 'unavailable' || !authority) {
    return (
      <div className="flex flex-col gap-8">
        <header>
          <h1 className="text-2xl font-bold">{labels.title}</h1>
          <p className="mt-1 text-sm opacity-80">{labels.settings}</p>
        </header>
        <div role="alert" className={alertVariants({ variant: 'warning' })}><span>{labels.unavailable}</span></div>
      </div>
    )
  }

  const workspaceId = authority.workspaceId
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/authorities/reminders`)
  const statusText = authority.status === 'enabled'
    ? labels.statusEnabled
    : authority.status === 'invalid' ? labels.statusInvalid : labels.statusDisabled

  async function submit(action: 'save' | 'clear', event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    setError(null)
    setSaved(false)
    setBusy(true)
    try {
      const result = await updateWorkspaceReminderAuthority({
        data: action === 'save'
          ? { workspaceId, action, tokenId, csrf: csrfToken }
          : { workspaceId, action, csrf: csrfToken },
      })
      if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
      if (result.problem) {
        setError(
          result.problem.code === 'reminder-token-invalid' ? labels.invalid
            : result.problem.code === 'workspace-forbidden' ? labels.deniedBody
              : (result.problem.detail ?? labels.unable),
        )
        return
      }
      if (result.context) setAuthority(result.context)
      setTokenId('')
      setSaved(true)
    } catch {
      setError(labels.unable)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.settings}</p>
      </header>

      <p>{labels.intro}</p>
      <p>{statusText}</p>

      {authority.failedDeliveries ? (
        <div role="alert" className={alertVariants({ variant: 'destructive' })}><span>{labels.statusFailed}</span></div>
      ) : null}
      {saved ? (
        <div role="status" className={alertVariants({ variant: 'success' })}><span>{labels.saved}</span></div>
      ) : null}
      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}><span>{error}</span></div>
      ) : null}

      <p>{labels.scopes}</p>

      <section aria-label={labels.title} className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <form method="post" onSubmit={(event) => submit('save', event)} aria-busy={busy}>
            <label htmlFor="authority-token" className="block font-medium">{labels.token}</label>
            <Combobox id="authority-token" name="token_id" required value={tokenId} disabled={busy} onValueChange={(next) => setTokenId((typeof next === 'string' ? next : ''))} aria-invalid={error ? true : undefined} aria-describedby={error ? 'authority-token-error' : undefined} className="mt-1 min-h-11 w-full max-w-md" items={[{ value: '', label: labels.choose }, ...authority.tokens.map((token) => (
                ({ value: String(token.id), label: `${token.name} (${token.id})` })
              ))]} />
            {error ? <p id="authority-token-error" className="mt-1 text-sm">{error}</p> : null}
            <div>
              <button type="submit" disabled={busy || tokenId === ''} className={buttonVariants({ variant: 'default', className: 'mt-6 min-h-11 w-full sm:w-auto' })}>
                {busy ? labels.saving : labels.save}
              </button>
            </div>
          </form>

          <form method="post" onSubmit={(event) => submit('clear', event)} aria-busy={busy}>
            <button type="submit" disabled={busy} className={buttonVariants({ variant: 'outline', className: 'mt-6 min-h-11 w-full sm:w-auto' })}>{labels.clear}</button>
          </form>
        </div>
      </section>
    </div>
  )
}
