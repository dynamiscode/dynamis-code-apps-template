import { Alert } from '../../../../../components/ui/alert'
import { useAppForm } from '../../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import type { ReminderAuthorityContext } from '../../../../../server/private-ui-types'
import { updateWorkspaceReminderAuthority, workspaceReminderAuthorityOptions, type WorkspaceReminderAuthorityView } from '../../../../../server/reminder-authority'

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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/authorities/reminders')({
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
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
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via ReminderAuthorityContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike. signed-out/denied/unavailable arrive as
  // resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <ReminderAuthorityStatusView data={loaderData} />
  }
  return <ReminderAuthorityContent routeWorkspaceId={routeWorkspaceId} />
}

function ReminderAuthorityStatusView({ data }: { data: WorkspaceReminderAuthorityView }) {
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

function ReminderAuthorityContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const { data } = useSuspenseQuery(workspaceReminderAuthorityOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const initial: ReminderAuthorityContext | null = data.status === 'ok' ? data.context : null
  const workspaceId = initial?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/authorities/reminders`)
  const [authority, setAuthority] = useState<ReminderAuthorityContext | null>(initial)
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  async function submitAuthority(action: 'save' | 'clear', tokenId: string) {
    setError(null)
    setSaved(false)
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
      saveForm.setFieldValue('tokenId', '')
      setSaved(true)
    } catch {
      setError(labels.unable)
    }
  }

  const saveForm = useAppForm({
    defaultValues: { tokenId: '' },
    onSubmit: async ({ value }) => {
      if (!value.tokenId) return
      await submitAuthority('save', value.tokenId)
    },
  })
  const clearForm = useAppForm({
    defaultValues: {},
    onSubmit: async () => { await submitAuthority('clear', '') },
  })
  const saving = useSelector(saveForm.store, (state) => state.isSubmitting)
  const clearing = useSelector(clearForm.store, (state) => state.isSubmitting)
  const tokenId = useSelector(saveForm.store, (state) => state.values.tokenId)
  const busy = saving || clearing

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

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
  if (data.status === 'unavailable' || !authority) {
    return (
      <div className="flex flex-col gap-8">
        <header>
          <h1 className="text-2xl font-bold">{labels.title}</h1>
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
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.settings}</p>
      </header>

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

      <section aria-label={labels.title} className="flex flex-col rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <form method="post" onSubmit={(event) => { event.preventDefault(); void saveForm.handleSubmit() }} aria-busy={saving}>
            <input type="hidden" name="csrf" value={csrfToken} />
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
                  className="mt-1 min-h-11 w-full max-w-md"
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
          </form>

          <form method="post" onSubmit={(event) => { event.preventDefault(); void clearForm.handleSubmit() }} aria-busy={clearing}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <clearForm.SubmitButton disabled={busy} variant="outline" className="mt-6 min-h-11 w-full sm:w-auto">{labels.clear}</clearForm.SubmitButton>
          </form>
        </div>
      </section>
    </div>
  )
}
