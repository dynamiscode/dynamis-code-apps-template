import { cardClass } from '../../../../components/ui/card'
import { alertVariants } from '../../../../components/ui/alert'
import { Select as ShadcnSelect } from '../../../../components/ui/select'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, useRouter } from '@tanstack/react-router'
import { loadWorkspaceGeneralSettings, updateWorkspaceGeneralNotificationPreference, updateWorkspaceGeneralSettings, updateWorkspaceGeneralTerminology } from '../../../../server/workspace-general'
import { submitWorkspaceGeneralForm } from '../../../../server/workspace-general-form'
import { workspaceTerms } from '../../../../lib/workspace-terms'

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
    terminology: 'Terminology', terminologyHelp: 'Choose the singular and plural labels used for engagement records across this workspace.',
    terminologySingular: 'Singular label', terminologyPlural: 'Plural label',
    terminologySingularPlaceholder: 'Engagement (default)', terminologyPluralPlaceholder: 'Engagements (default)',
    terminologyExample: 'Example: New {singular} · No {plural} yet · {singular} stages',
    terminologyReset: 'Reset to default', terminologySave: 'Save terminology',
    terminologyInvalid: 'Enter both singular and plural labels, or leave both empty to reset.',
    unableTerminology: 'Unable to save workspace terminology. Please try again.',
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
    terminology: 'Terminología', terminologyHelp: 'Elige las etiquetas singular y plural usadas para las gestiones en este espacio de trabajo.',
    terminologySingular: 'Etiqueta singular', terminologyPlural: 'Etiqueta plural',
    terminologySingularPlaceholder: 'Gestión (predeterminado)', terminologyPluralPlaceholder: 'Gestiones (predeterminado)',
    terminologyExample: 'Ejemplo: {singular} · {plural} · Etapas de {singular}',
    terminologyReset: 'Restablecer valores predeterminados', terminologySave: 'Guardar terminología',
    terminologyInvalid: 'Introduce las formas singular y plural, o deja ambas vacías para restablecer.',
    unableTerminology: 'No se pudo guardar la terminología del espacio de trabajo. Inténtalo de nuevo.',
    owner: 'Propietario', admin: 'Administrador', member: 'Miembro', viewer: 'Visualizador',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/general')({
  server: { handlers: { POST: ({ request, params }) => submitWorkspaceGeneralForm(request, params.workspaceId) } },
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceGeneralSettings({ data: { workspaceId } })
  },
  component: WorkspaceGeneralSettingsPage,
})

function WorkspaceGeneralSettingsPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()

  const general = data.status === 'ok' ? data.general : null
  const initialChoice: WorkspaceLocale = general?.locale === 'es' || general?.locale === 'en' ? general.locale : ''
  const [choice, setChoice] = useState<WorkspaceLocale>(initialChoice)
  const [localeError, setLocaleError] = useState<string | null>(null)
  const [notificationError, setNotificationError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const [savingLocale, setSavingLocale] = useState(false)
  const [savingNotification, setSavingNotification] = useState(false)
  const [notificationKind, setNotificationKind] = useState<NotificationKind>('security')
  const [notificationEnabled, setNotificationEnabled] = useState(true)
  const [singularLabel, setSingularLabel] = useState(general?.workItemLabelSingular ?? '')
  const [pluralLabel, setPluralLabel] = useState(general?.workItemLabelPlural ?? '')
  const [terminologyError, setTerminologyError] = useState<string | null>(null)
  const [savingTerminology, setSavingTerminology] = useState(false)
  const localeErrorRef = useRef<HTMLDivElement>(null)
  const notificationErrorRef = useRef<HTMLDivElement>(null)
  const terminologyErrorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (localeError) localeErrorRef.current?.focus() }, [localeError])
  useEffect(() => { if (notificationError) notificationErrorRef.current?.focus() }, [notificationError])
  useEffect(() => { if (terminologyError) terminologyErrorRef.current?.focus() }, [terminologyError])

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
  if (data.status === 'denied' || !general) {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const workspaceId = general.workspaceId
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const base = `/workspaces/${workspaceId}`
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/general`)
  const roleLabel = labels[general.role]

  const localeOptionLabel = (value: WorkspaceLocale) => (value === '' ? labels.chooseLanguage : value === 'en' ? labels.english : labels.spanish)
  const notificationLabel = (kind: string) =>
    kind === 'security' ? labels.notificationSecurity : kind === 'workspace' ? labels.notificationWorkspace : kind === 'system' ? labels.notificationSystem : kind

  async function onLocaleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (savingLocale) return
    setLocaleError(null)
    setSaved(false)
    setSavingLocale(true)
    try {
      const result = await updateWorkspaceGeneralSettings({ data: { workspaceId, locale: choice, csrf: csrfToken } })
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
        setChoice(result.general.locale)
      }
      await router.invalidate()
    } catch {
      setLocaleError(labels.unableLocale)
    } finally {
      setSavingLocale(false)
    }
  }

  async function saveTerminology(nextSingular: string, nextPlural: string) {
    if (savingTerminology) return
    const singular = nextSingular.trim()
    const plural = nextPlural.trim()
    setTerminologyError(null)
    setSaved(false)
    if ((singular === '') !== (plural === '')) {
      setTerminologyError(labels.terminologyInvalid)
      return
    }
    setSavingTerminology(true)
    try {
      const result = await updateWorkspaceGeneralTerminology({ data: { workspaceId, singularLabel: singular, pluralLabel: plural, csrf: csrfToken } })
      if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
      if (result.problem) {
        setTerminologyError(
          result.problem.code === 'work-item-label-invalid' ? labels.terminologyInvalid
            : result.problem.code === 'workspace-forbidden' ? labels.deniedBody
              : (result.problem.detail ?? labels.unableTerminology),
        )
        return
      }
      setSaved(true)
      if (result.general?.canRead) {
        setSingularLabel(result.general.workItemLabelSingular ?? '')
        setPluralLabel(result.general.workItemLabelPlural ?? '')
      }
      await router.invalidate()
    } catch {
      setTerminologyError(labels.unableTerminology)
    } finally {
      setSavingTerminology(false)
    }
  }

  async function onTerminologySubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    await saveTerminology(singularLabel, pluralLabel)
  }

  async function onNotificationSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (savingNotification) return
    setNotificationError(null)
    setSaved(false)
    setSavingNotification(true)
    try {
      const result = await updateWorkspaceGeneralNotificationPreference({ data: { workspaceId, notificationType: notificationKind, enabled: notificationEnabled, csrf: csrfToken } })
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
      await router.invalidate()
    } catch {
      setNotificationError(labels.unableNotification)
    } finally {
      setSavingNotification(false)
    }
  }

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
        <div role="status" className={alertVariants({ variant: 'success' })}><span>{labels.saved}</span></div>
      ) : null}

      <div className="flex flex-wrap gap-2">
        {general.canManage ? (
          <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${base}/settings/authorities/reminders`}>{labels.reminderDelivery}</a>
        ) : null}
        {general.role === 'owner' ? (
          <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${base}/settings/deletion`}>{labels.deleteWorkspace}</a>
        ) : null}
      </div>

      {general.catalogEnabled ? (
        <section aria-labelledby="currency-settings-title" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="currency-settings-title" className="text-lg font-semibold">{labels.currencies}</h2>
            <p className="mt-1">{labels.currenciesIntro}</p>
            <div className="mt-4">
              <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${base}/settings/currencies`}>{labels.manageCurrencies}</a>
            </div>
          </div>
        </section>
      ) : null}

      <section aria-labelledby="workspace-locale-title" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="workspace-locale-title" className="text-lg font-semibold">{labels.languageFallback}</h2>
          <p id="workspace-locale-help" className="mt-1">{labels.languageFallbackDescription}</p>

          {localeError ? (
            <div ref={localeErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}><span>{localeError}</span></div>
          ) : null}

          <form method="post" onSubmit={onLocaleSubmit} aria-busy={savingLocale}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="operation" value="locale" />
            <label htmlFor="workspace-locale" className="mt-4 block font-medium">{labels.language}</label>
            <ShadcnSelect id="workspace-locale" name="locale" value={choice} disabled={!general.canManage} onValueChange={(next) => setChoice((typeof next === 'string' ? next : '') as WorkspaceLocale)} aria-describedby={localeError ? 'workspace-locale-help workspace-locale-error' : 'workspace-locale-help'} aria-invalid={localeError ? true : undefined} className="mt-1 min-h-11 w-full max-w-md" items={[...LOCALES.map((value) => (
                ({ value: String(value), label: localeOptionLabel(value) })
              ))]} />
            {localeError ? <p id="workspace-locale-error" className="mt-1 text-sm">{localeError}</p> : null}
            {general.canManage ? (
              <button type="submit" disabled={savingLocale} className={buttonVariants({ variant: 'default', className: 'mt-6 min-h-11 w-full sm:w-auto' })}>{savingLocale ? labels.saving : labels.save}</button>
            ) : null}
          </form>
        </div>
      </section>

      {general.workItemLabelsAvailable && general.canManage ? (
        <section id="terminology" aria-labelledby="workspace-terminology-title" className={`${cardClass} scroll-mt-24`}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="workspace-terminology-title" className="text-lg font-semibold">{labels.terminology}</h2>
            <p id="workspace-terminology-help" className="mt-1">{labels.terminologyHelp}</p>
            {terminologyError ? (
              <div ref={terminologyErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}><span>{terminologyError}</span></div>
            ) : null}
            <form method="post" onSubmit={onTerminologySubmit} aria-busy={savingTerminology}>
              <input type="hidden" name="csrf" value={csrfToken} />
              <input type="hidden" name="operation" value="terminology" />
              <div className="mt-4 flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-start">
                <div className="w-full sm:w-56">
                  <label htmlFor="workspace-terminology-singular" className="block font-medium">{labels.terminologySingular}</label>
                  <input id="workspace-terminology-singular" name="singular_label" maxLength={100} autoComplete="off" value={singularLabel} onChange={(event) => setSingularLabel(event.target.value)} placeholder={labels.terminologySingularPlaceholder} aria-describedby="workspace-terminology-help" className="mt-1 min-h-11 w-full rounded-sm border border-input bg-background px-3 py-2 text-base text-foreground" />
                </div>
                <div className="w-full sm:w-56">
                  <label htmlFor="workspace-terminology-plural" className="block font-medium">{labels.terminologyPlural}</label>
                  <input id="workspace-terminology-plural" name="plural_label" maxLength={100} autoComplete="off" value={pluralLabel} onChange={(event) => setPluralLabel(event.target.value)} placeholder={labels.terminologyPluralPlaceholder} aria-describedby="workspace-terminology-help" className="mt-1 min-h-11 w-full rounded-sm border border-input bg-background px-3 py-2 text-base text-foreground" />
                </div>
              </div>
              <p className="mt-3 text-sm opacity-80">
                {labels.terminologyExample.replaceAll('{singular}', workspaceTerms(locale, singularLabel, pluralLabel).singular).replaceAll('{plural}', workspaceTerms(locale, singularLabel, pluralLabel).plural)}
              </p>
              <div className="mt-6 flex flex-wrap gap-2">
                <button type="submit" disabled={savingTerminology} className={buttonVariants({ variant: 'default', className: 'min-h-11 w-full sm:w-auto' })}>{savingTerminology ? labels.saving : labels.terminologySave}</button>
                <button type="button" disabled={savingTerminology} onClick={() => { setSingularLabel(''); setPluralLabel(''); void saveTerminology('', '') }} className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>{labels.terminologyReset}</button>
              </div>
            </form>
          </div>
        </section>
      ) : null}

      {general.canRead ? (
        <section aria-labelledby="workspace-notifications-title" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="workspace-notifications-title" className="text-lg font-semibold">{labels.notifications}</h2>

            {notificationError ? (
              <div ref={notificationErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}><span>{notificationError}</span></div>
            ) : null}

            {general.notificationPreferences.length > 0 ? (
              <ul className="mt-4 grid list-none gap-4 p-0">
                {general.notificationPreferences.map((preference) => (
                  <li key={`${preference.scope}-${preference.notificationType}`} className="flex flex-wrap items-center justify-between gap-2 rounded-sm bg-muted px-4 py-3">
                    <span>{notificationLabel(preference.notificationType)}</span>
                    <span>{preference.enabled ? labels.enabled : labels.disabled}</span>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="mt-4 text-sm opacity-80">{labels.notificationsEmpty}</p>
            )}

            <form method="post" onSubmit={onNotificationSubmit} aria-busy={savingNotification}>
              <input type="hidden" name="csrf" value={csrfToken} />
              <input type="hidden" name="operation" value="notification" />
              <div className="mt-4 flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
                <div>
                  <label htmlFor="workspace-notification-type" className="block font-medium">{labels.notificationType}</label>
                  <ShadcnSelect id="workspace-notification-type" name="notification_type" value={notificationKind} onValueChange={(next) => setNotificationKind((typeof next === 'string' ? next : '') as NotificationKind)} className="mt-1 min-h-11 w-full sm:w-auto" items={[...NOTIFICATION_KINDS.map((kind) => (
                      ({ value: String(kind), label: notificationLabel(kind) })
                    ))]} />
                </div>
                <div>
                  <label htmlFor="workspace-notification-enabled" className="block font-medium">{labels.notificationDelivery}</label>
                  <ShadcnSelect id="workspace-notification-enabled" name="enabled" value={notificationEnabled ? 'true' : 'false'} onValueChange={(next) => setNotificationEnabled((typeof next === 'string' ? next : '') === 'true')} className="mt-1 min-h-11 w-full sm:w-auto" items={[{ value: 'true', label: labels.enabled }, { value: 'false', label: labels.disabled }]} />
                </div>
              </div>
              {notificationError ? <p id="workspace-notification-error" className="mt-1 text-sm">{notificationError}</p> : null}
              <button type="submit" disabled={savingNotification} className={buttonVariants({ variant: 'default', className: 'mt-6 min-h-11 w-full sm:w-auto' })}>{savingNotification ? labels.saving : labels.save}</button>
            </form>
          </div>
        </section>
      ) : null}
    </div>
  )
}
