import { Alert } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { useAppForm } from '../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useQueryClient, useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { updateWorkspaceGeneralNotificationPreference, updateWorkspaceGeneralSettings, workspaceGeneralSettingsOptions, type WorkspaceGeneralSettingsView } from '../../../../server/workspace-general'
import { submitWorkspaceGeneralForm } from '../../../../server/workspace-general-form'

type Locale = 'en' | 'es'
type WorkspaceLocale = '' | 'en' | 'es'
type NotificationKind = 'security' | 'workspace' | 'system'

const LOCALES: WorkspaceLocale[] = ['', 'en', 'es']
const NOTIFICATION_KINDS: NotificationKind[] = ['security', 'workspace', 'system']

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'General workspace settings', subtitle: 'Workspace setup',
    signedOut: 'Sign in to view workspace settings.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    home: 'Home', saved: 'Workspace settings saved.',
    languageFallback: 'Workspace language fallback',
    languageFallbackDescription: 'Used for workspace emails and when no personal language is selected.',
    language: 'Language', chooseLanguage: 'Choose a language', english: 'English', spanish: 'Español',
    save: 'Save', saving: 'Saving…',
    invalidLocale: 'The selected language is invalid.',
    unableLocale: 'Unable to save workspace language. Please try again.',
    unableNotification: 'Unable to save notification preferences. Please try again.',
    invalidNotification: 'The notification preference is invalid.',
    notifications: 'Notification preferences', notificationsEmpty: 'No workspace notification preferences are set.',
    notificationType: 'Notification type', notificationSecurity: 'Security', notificationWorkspace: 'Workspace', notificationSystem: 'System',
    notificationDelivery: 'Delivery', enabled: 'enabled', disabled: 'disabled',
    reminderDelivery: 'Reminder delivery', deleteWorkspace: 'Delete workspace',
    currencies: 'Currencies', currenciesIntro: 'Choose the currencies available across your workspace.', manageCurrencies: 'Manage currencies',
    owner: 'Owner', admin: 'Admin', member: 'Member', viewer: 'Viewer',
  },
  es: {
    title: 'Configuración general del espacio de trabajo', subtitle: 'Configuración del espacio de trabajo',
    signedOut: 'Inicia sesión para ver la configuración del espacio de trabajo.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    home: 'Inicio', saved: 'Configuración del espacio de trabajo guardada.',
    languageFallback: 'Idioma alternativo del espacio de trabajo',
    languageFallbackDescription: 'Se usa para los correos del espacio de trabajo y cuando no hay un idioma personal seleccionado.',
    language: 'Idioma', chooseLanguage: 'Elige un idioma', english: 'English', spanish: 'Español',
    save: 'Guardar', saving: 'Guardando…',
    invalidLocale: 'El idioma seleccionado no es válido.',
    unableLocale: 'No se pudo guardar el idioma del espacio de trabajo. Inténtalo de nuevo.',
    unableNotification: 'No se pudieron guardar las preferencias de notificación. Inténtalo de nuevo.',
    invalidNotification: 'La preferencia de notificación no es válida.',
    notifications: 'Preferencias de notificaciones', notificationsEmpty: 'No hay preferencias de notificación del espacio de trabajo.',
    notificationType: 'Tipo de notificación', notificationSecurity: 'Seguridad', notificationWorkspace: 'Espacio de trabajo', notificationSystem: 'Sistema',
    notificationDelivery: 'Entrega', enabled: 'activadas', disabled: 'desactivadas',
    reminderDelivery: 'Entrega de recordatorios', deleteWorkspace: 'Eliminar espacio de trabajo',
    currencies: 'Monedas', currenciesIntro: 'Elige las monedas disponibles en tu espacio de trabajo.', manageCurrencies: 'Administrar monedas',
    owner: 'Propietario', admin: 'Administrador', member: 'Miembro', viewer: 'Visualizador',
  },
}

const rootApi = getRouteApi('__root__')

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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/general')({
  server: { handlers: { POST: ({ request, params }) => submitWorkspaceGeneralForm(request, params.workspaceId) } },
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceGeneralSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceGeneralSettingsPage,
})

function WorkspaceGeneralSettingsPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspaceGeneralSettingsContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspaceGeneralSettingsStatusView data={loaderData} />
  }
  return <WorkspaceGeneralSettingsContent routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceGeneralSettingsStatusView({ data }: { data: WorkspaceGeneralSettingsView }) {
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

function WorkspaceGeneralSettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary as the
  // loader await.
  const { data } = useSuspenseQuery(workspaceGeneralSettingsOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()

  const general = data.status === 'ok' ? data.general : null
  const initialChoice: WorkspaceLocale = general?.locale === 'es' || general?.locale === 'en' ? general.locale : ''
  const workspaceId = general?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/general`)
  const [localeError, setLocaleError] = useState<string | null>(null)
  const [notificationError, setNotificationError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const localeErrorRef = useRef<HTMLDivElement>(null)
  const notificationErrorRef = useRef<HTMLDivElement>(null)

  const localeForm = useAppForm({
    defaultValues: { locale: initialChoice },
    onSubmit: async ({ value }) => {
      setLocaleError(null)
      setSaved(false)
      try {
        const result = await updateWorkspaceGeneralSettings({ data: { workspaceId, locale: value.locale, csrf: csrfToken } })
        if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
        if (result.problem) {
          setLocaleError(
            result.problem.code === 'invalid-locale' ? labels.invalidLocale
              : result.problem.code === 'workspace-forbidden' ? labels.deniedBody
                : (result.problem.detail ?? labels.unableLocale),
          )
          return
        }
        setSaved(true)
        if (result.general?.canRead && (result.general.locale === 'en' || result.general.locale === 'es')) {
          localeForm.setFieldValue('locale', result.general.locale)
        }
        await queryClient.invalidateQueries({ queryKey: ['workspace-general-settings', { workspaceId: routeWorkspaceId }] })
      } catch {
        setLocaleError(labels.unableLocale)
      }
    },
  })
  const savingLocale = useSelector(localeForm.store, (state) => state.isSubmitting)

  const notificationForm = useAppForm({
    defaultValues: { notificationType: 'security' as NotificationKind, enabled: 'true' },
    onSubmit: async ({ value }) => {
      setNotificationError(null)
      setSaved(false)
      try {
        const result = await updateWorkspaceGeneralNotificationPreference({ data: { workspaceId, notificationType: value.notificationType, enabled: value.enabled === 'true', csrf: csrfToken } })
        if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
        if (result.problem) {
          setNotificationError(
            result.problem.code === 'notification-preference-invalid' ? labels.invalidNotification
              : result.problem.code === 'workspace-forbidden' ? labels.deniedBody
                : (result.problem.detail ?? labels.unableNotification),
          )
          return
        }
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['workspace-general-settings', { workspaceId: routeWorkspaceId }] })
      } catch {
        setNotificationError(labels.unableNotification)
      }
    },
  })
  const savingNotification = useSelector(notificationForm.store, (state) => state.isSubmitting)
  useEffect(() => { if (localeError) localeErrorRef.current?.focus() }, [localeError])
  useEffect(() => { if (notificationError) notificationErrorRef.current?.focus() }, [notificationError])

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
  if (data.status === 'denied' || !general) {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const roleLabel = labels[general.role]
  const localeOptionLabel = (value: WorkspaceLocale) => (value === '' ? labels.chooseLanguage : value === 'en' ? labels.english : labels.spanish)
  const notificationLabel = (kind: string) =>
    kind === 'security' ? labels.notificationSecurity : kind === 'workspace' ? labels.notificationWorkspace : kind === 'system' ? labels.notificationSystem : kind

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">
          {labels.subtitle}
          {general.workspaceName ? ` · ${general.workspaceName}` : null}
          {roleLabel ? ` · ${roleLabel}` : null}
        </p>
      </header>

      {saved ? (
        <Alert variant="success" role="status" ><span>{labels.saved}</span></Alert>
      ) : null}

      <div className="flex flex-wrap gap-2">
        {general.canManage ? (
          <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/authorities/reminders" params={{ workspaceId: String(general.workspaceId) }}>{labels.reminderDelivery}</Link>
        ) : null}
        {general.role === 'owner' ? (
          <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/deletion" params={{ workspaceId: String(general.workspaceId) }}>{labels.deleteWorkspace}</Link>
        ) : null}
      </div>

      {general.catalogEnabled ? (
        <section aria-labelledby="currency-settings-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="currency-settings-title" className="text-lg font-semibold">{labels.currencies}</h2>
            <p className="mt-1">{labels.currenciesIntro}</p>
            <div className="mt-4">
              <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/currencies" params={{ workspaceId: String(general.workspaceId) }}>{labels.manageCurrencies}</Link>
            </div>
          </div>
        </section>
      ) : null}

      <section aria-labelledby="workspace-locale-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="workspace-locale-title" className="text-lg font-semibold">{labels.languageFallback}</h2>
          <p id="workspace-locale-help" className="mt-1">{labels.languageFallbackDescription}</p>

          {localeError ? (
            <Alert variant="destructive" ref={localeErrorRef} tabIndex={-1} role="alert" className="mt-4 outline-none"><span>{localeError}</span></Alert>
          ) : null}

          <form method="post" onSubmit={(event) => { event.preventDefault(); void localeForm.handleSubmit() }} aria-busy={savingLocale}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="operation" value="locale" />
            <localeForm.AppField name="locale">
              {(field) => (
                <field.NativeSelectField id="workspace-locale" name="locale" label={labels.language} disabled={!general.canManage} aria-describedby="workspace-locale-help" error={localeError} errorClassName="mt-1 text-sm" className="mt-1 min-h-11 w-full max-w-md">
                  {LOCALES.map((value) => (
                    <option key={value || 'choose'} value={value}>{localeOptionLabel(value)}</option>
                  ))}
                </field.NativeSelectField>
              )}
            </localeForm.AppField>
            {general.canManage ? (
              <localeForm.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</localeForm.SubmitButton>
            ) : null}
          </form>
        </div>
      </section>

      {general.canRead ? (
        <section aria-labelledby="workspace-notifications-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="workspace-notifications-title" className="text-lg font-semibold">{labels.notifications}</h2>

            {notificationError ? (
              <Alert variant="destructive" ref={notificationErrorRef} tabIndex={-1} role="alert" className="mt-4 outline-none"><span>{notificationError}</span></Alert>
            ) : null}

            {general.notificationPreferences.length > 0 ? (
              <ul className="mt-4 grid list-none gap-4 p-0">
                {general.notificationPreferences.map((preference) => (
                  <li key={`${preference.scope}-${preference.notificationType}`} className="flex flex-wrap items-center justify-between gap-2 rounded-2xl bg-muted px-4 py-3">
                    <span>{notificationLabel(preference.notificationType)}</span>
                    <span>{preference.enabled ? labels.enabled : labels.disabled}</span>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="mt-4 text-sm opacity-80">{labels.notificationsEmpty}</p>
            )}

            <form method="post" onSubmit={(event) => { event.preventDefault(); void notificationForm.handleSubmit() }} aria-busy={savingNotification}>
              <input type="hidden" name="csrf" value={csrfToken} />
              <input type="hidden" name="operation" value="notification" />
              <div className="mt-4 flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
                <div>
                  <notificationForm.AppField name="notificationType">
                    {(field) => (
                      <field.NativeSelectField id="workspace-notification-type" name="notification_type" label={labels.notificationType} labelClassName="block font-medium" error={notificationError} errorClassName="mt-1 text-sm" className="mt-1 min-h-11 w-full sm:w-auto">
                        {NOTIFICATION_KINDS.map((kind) => (
                          <option key={kind} value={kind}>{notificationLabel(kind)}</option>
                        ))}
                      </field.NativeSelectField>
                    )}
                  </notificationForm.AppField>
                </div>
                <div>
                  <notificationForm.AppField name="enabled">
                    {(field) => (
                      <field.NativeSelectField id="workspace-notification-enabled" name="enabled" label={labels.notificationDelivery} labelClassName="block font-medium" className="mt-1 min-h-11 w-full sm:w-auto">
                        <option value="true">{labels.enabled}</option>
                        <option value="false">{labels.disabled}</option>
                      </field.NativeSelectField>
                    )}
                  </notificationForm.AppField>
                </div>
              </div>
              <notificationForm.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</notificationForm.SubmitButton>
            </form>
          </div>
        </section>
      ) : null}
    </div>
  )
}
