import { defineSettingsPage } from '../../../../settings/types'
import { Alert } from '../../../../components/ui/alert'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { SelectField, TextField, busyFormOptions, showProblem, submitMutation, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { withCommonLabels, useLabels, useLocale } from '../../../../lib/locale'
import { workspaceTerms } from '../../../../lib/workspace-terms'
import { useQueryClient, useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { useSelector } from '@tanstack/react-form'
import { updateWorkspaceGeneralNotificationPreference, updateWorkspaceGeneralSettings, updateWorkspaceGeneralTerminology, workspaceGeneralSettingsOptions } from '../../../../server/workspace-general'
import { PageHeader } from '../../../../components/PageHeader'
import { panelVariants } from '../../../../components/ui/panel'
import { headingPageClass, headingSectionClass, pageStackClass, textLinkClass } from '../../../../lib/table-classes'

type WorkspaceLocale = '' | 'en' | 'es'
type NotificationKind = 'security' | 'workspace' | 'system'

const LOCALES: WorkspaceLocale[] = ['', 'en', 'es']
const NOTIFICATION_KINDS: NotificationKind[] = ['security', 'workspace', 'system']

const LABELS = withCommonLabels({
    title: 'General workspace settings', subtitle: 'Workspace setup',
    signedOut: 'Sign in to view workspace settings.',
saved: 'Workspace settings saved.',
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
}, {
    title: 'Configuración general del espacio de trabajo', subtitle: 'Configuración del espacio de trabajo',
    signedOut: 'Inicia sesión para ver la configuración del espacio de trabajo.',
saved: 'Configuración del espacio de trabajo guardada.',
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
  })



export const settings = defineSettingsPage({ id: 'general', scope: 'workspace', path: '/workspaces/$workspaceId/settings/general', label: { en: 'General', es: 'General' }, order: 10, icon: 'general', gate: { anyPermissions: ['workspace:read', 'workspace:update'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/general')({
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceGeneralSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceGeneralSettingsPage,
})

function WorkspaceGeneralSettingsPage() {
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via WorkspaceGeneralSettingsContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspaceGeneralSettingsContent key={routeWorkspaceId} routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceGeneralSettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary as the
  // loader await.
  const { data } = useSuspenseQuery(workspaceGeneralSettingsOptions({ workspaceId: routeWorkspaceId }))
  const labels = useLabels(LABELS)
  const locale = useLocale()
  const queryClient = useQueryClient()

  const general = data.status === 'ok' ? data.general : null
  const initialChoice: WorkspaceLocale = general?.locale === 'es' || general?.locale === 'en' ? general.locale : ''
  const workspaceId = general?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const [localeError, setLocaleError] = useState<string | null>(null)
  const [notificationError, setNotificationError] = useState<string | null>(null)
  const [terminologyError, setTerminologyError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const localeErrorRef = useRef<HTMLDivElement>(null)
  const notificationErrorRef = useRef<HTMLDivElement>(null)
  const terminologyErrorRef = useRef<HTMLDivElement>(null)

  const [localeBusy, setLocaleBusy] = useState<string | null>(null)
  const localeForm = useAppForm(busyFormOptions({
    busyKey: 'locale', setBusy: setLocaleBusy,
    defaultValues: { locale: initialChoice },
    onSubmit: async (value) => {
      setLocaleError(null)
      setSaved(false)
      await submitMutation({
        fn: async () => {
          const result = await updateWorkspaceGeneralSettings({ data: { workspaceId, locale: value.locale, csrf: csrfToken } })
          return { status: result.status, result: result.general, problem: result.problem }
        },
        setError: setLocaleError,
        problemText: (problem) => showProblem(problem, {
          'invalid-locale': labels.invalidLocale,
          'workspace-forbidden': labels.deniedBody,
        }, problem?.detail ?? labels.unableLocale),
        failureText: labels.unableLocale,
        onThrow: () => setSaved(false),
        loginReturnTo: `/workspaces/${workspaceId}/settings/general`,
        onSuccess: async (result) => {
          setSaved(true)
          if (result?.canRead && (result.locale === 'en' || result.locale === 'es')) {
            localeForm.setFieldValue('locale', result.locale)
          }
          await queryClient.invalidateQueries({ queryKey: ['workspace-general-settings', { workspaceId: routeWorkspaceId }] })
        },
      })
    },
  }))
  const savingLocale = localeBusy !== null

  const [notificationBusy, setNotificationBusy] = useState<string | null>(null)
  const savedDelivery = (kind: NotificationKind) =>
    String(general?.notificationPreferences.find((item) => item.notificationType === kind)?.enabled ?? true)
  const notificationForm = useAppForm(busyFormOptions({
    busyKey: 'notification', setBusy: setNotificationBusy,
    defaultValues: { notificationType: 'security' as NotificationKind, enabled: savedDelivery('security') },
    onSubmit: async (value) => {
      setNotificationError(null)
      setSaved(false)
      await submitMutation({
        fn: async () => {
          const result = await updateWorkspaceGeneralNotificationPreference({ data: { workspaceId, notificationType: value.notificationType, enabled: value.enabled === 'true', csrf: csrfToken } })
          return { status: result.status, result: result.general, problem: result.problem }
        },
        setError: setNotificationError,
        problemText: (problem) => showProblem(problem, {
          'notification-preference-invalid': labels.invalidNotification,
          'workspace-forbidden': labels.deniedBody,
        }, problem?.detail ?? labels.unableNotification),
        failureText: labels.unableNotification,
        onThrow: () => setSaved(false),
        loginReturnTo: `/workspaces/${workspaceId}/settings/general`,
        onSuccess: async () => {
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['workspace-general-settings', { workspaceId: routeWorkspaceId }] })
        },
      })
    },
  }))
  const savingNotification = notificationBusy !== null

  const [terminologyBusy, setTerminologyBusy] = useState<string | null>(null)
  const saveTerminology = async (singularLabel: string, pluralLabel: string) => {
    setTerminologyError(null)
    setSaved(false)
    await submitMutation({
      fn: async () => {
        const result = await updateWorkspaceGeneralTerminology({ data: { workspaceId, singularLabel, pluralLabel, csrf: csrfToken } })
        return { status: result.status, result: result.general, problem: result.problem }
      },
      setError: setTerminologyError,
      problemText: (problem) => showProblem(problem, {
        'work-item-label-invalid': labels.terminologyInvalid,
        'workspace-forbidden': labels.deniedBody,
      }, problem?.detail ?? labels.unableTerminology),
      failureText: labels.unableTerminology,
      onThrow: () => setSaved(false),
      loginReturnTo: `/workspaces/${workspaceId}/settings/general`,
      onSuccess: async () => {
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['workspace-general-settings', { workspaceId: routeWorkspaceId }] })
      },
    })
  }
  const terminologyForm = useAppForm(busyFormOptions({
    busyKey: 'terminology', setBusy: setTerminologyBusy,
    defaultValues: { singularLabel: general?.workItemLabelSingular ?? '', pluralLabel: general?.workItemLabelPlural ?? '' },
    onSubmit: async (value) => {
      const singularLabel = value.singularLabel.trim()
      const pluralLabel = value.pluralLabel.trim()
      if ((singularLabel === '') !== (pluralLabel === '')) {
        setSaved(false)
        setTerminologyError(labels.terminologyInvalid)
        return
      }
      await saveTerminology(singularLabel, pluralLabel)
    },
  }))
  const savingTerminology = terminologyBusy !== null
  const terminologyValues = useSelector(terminologyForm.store, (state) => state.values)
  const terminologyPreview = workspaceTerms(locale, terminologyValues.singularLabel, terminologyValues.pluralLabel)
  useEffect(() => { if (localeError) localeErrorRef.current?.focus() }, [localeError])
  useEffect(() => { if (notificationError) notificationErrorRef.current?.focus() }, [notificationError])
  useEffect(() => { if (terminologyError) terminologyErrorRef.current?.focus() }, [terminologyError])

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
  if (data.status === 'denied' || !general) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const roleLabel = labels[general.role]
  const localeOptionLabel = (value: WorkspaceLocale) => (value === '' ? labels.chooseLanguage : value === 'en' ? labels.english : labels.spanish)
  const notificationLabel = (kind: string) =>
    kind === 'security' ? labels.notificationSecurity : kind === 'workspace' ? labels.notificationWorkspace : kind === 'system' ? labels.notificationSystem : kind

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} description={<>{labels.subtitle}{general.workspaceName ? ` · ${general.workspaceName}` : null}{roleLabel ? ` · ${roleLabel}` : null}</>} />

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
        <section aria-labelledby="currency-settings-title" className={panelVariants({ className: 'p-0' })}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="currency-settings-title" className={headingSectionClass}>{labels.currencies}</h2>
            <p className="mt-1">{labels.currenciesIntro}</p>
            <div className="mt-4">
              <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/currencies" params={{ workspaceId: String(general.workspaceId) }}>{labels.manageCurrencies}</Link>
            </div>
          </div>
        </section>
      ) : null}

      <section aria-labelledby="workspace-locale-title" className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="workspace-locale-title" className={headingSectionClass}>{labels.languageFallback}</h2>
          <p id="workspace-locale-help" className="mt-1">{labels.languageFallbackDescription}</p>

          {localeError ? (
            <Alert variant="destructive" ref={localeErrorRef} tabIndex={-1} role="alert" className="mt-4 outline-none"><span>{localeError}</span></Alert>
          ) : null}

          <form onSubmit={(event) => { event.preventDefault(); void localeForm.handleSubmit() }} aria-busy={savingLocale}><localeForm.AppForm>
            <localeForm.AppField name="locale">
              {(field) => (
                <SelectField id="workspace-locale" name="locale" label={labels.language} disabled={!general.canManage} aria-describedby="workspace-locale-help" error={localeError} errorClassName="mt-1 text-sm" className={FIELD_CLASS} items={[...LOCALES.map((value) => (
                    ({ value: String(value), label: localeOptionLabel(value) })
                  ))]} />
              )}
            </localeForm.AppField>
            {general.canManage ? (
              <localeForm.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</localeForm.SubmitButton>
            ) : null}
          </localeForm.AppForm></form>
        </div>
      </section>

      {general.workItemLabelsAvailable && general.canManage ? (
        <section id="terminology" aria-labelledby="workspace-terminology-title" className={panelVariants({ className: 'scroll-mt-24 p-0' })}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="workspace-terminology-title" className={headingSectionClass}>{labels.terminology}</h2>
            <p id="workspace-terminology-help" className="mt-1">{labels.terminologyHelp}</p>

            {terminologyError ? (
              <Alert variant="destructive" ref={terminologyErrorRef} tabIndex={-1} role="alert" className="mt-4 outline-none"><span>{terminologyError}</span></Alert>
            ) : null}

            <form onSubmit={(event) => { event.preventDefault(); void terminologyForm.handleSubmit() }} aria-busy={savingTerminology}><terminologyForm.AppForm>
              <div className="mt-4 flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-start">
                <div className="w-full sm:w-56">
                  <terminologyForm.AppField name="singularLabel">
                    {(field) => (
                      <TextField id="workspace-terminology-singular" name="singular_label" label={labels.terminologySingular} labelClassName="block font-medium" placeholder={labels.terminologySingularPlaceholder} maxLength={100} autoComplete="off" aria-describedby="workspace-terminology-help" className="mt-1 min-h-11 w-full" />
                    )}
                  </terminologyForm.AppField>
                </div>
                <div className="w-full sm:w-56">
                  <terminologyForm.AppField name="pluralLabel">
                    {(field) => (
                      <TextField id="workspace-terminology-plural" name="plural_label" label={labels.terminologyPlural} labelClassName="block font-medium" placeholder={labels.terminologyPluralPlaceholder} maxLength={100} autoComplete="off" aria-describedby="workspace-terminology-help" className="mt-1 min-h-11 w-full" />
                    )}
                  </terminologyForm.AppField>
                </div>
              </div>
              <p id="workspace-terminology-example" className="mt-3 text-sm text-muted-foreground">
                {labels.terminologyExample.replaceAll('{singular}', terminologyPreview.singular).replaceAll('{plural}', terminologyPreview.plural)}
              </p>
              <div className="mt-6 flex flex-wrap gap-2">
                <terminologyForm.SubmitButton className="min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.terminologySave}</terminologyForm.SubmitButton>
                <Button
                  type="button"
                  variant="outline"
                  className="min-h-11 w-full sm:w-auto"
                  disabled={savingTerminology}
                  onClick={() => {
                    terminologyForm.setFieldValue('singularLabel', '')
                    terminologyForm.setFieldValue('pluralLabel', '')
                    void saveTerminology('', '')
                  }}
                >
                  {labels.terminologyReset}
                </Button>
              </div>
            </terminologyForm.AppForm></form>
          </div>
        </section>
      ) : null}

      {general.canRead ? (
        <section aria-labelledby="workspace-notifications-title" className={panelVariants({ className: 'p-0' })}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="workspace-notifications-title" className={headingSectionClass}>{labels.notifications}</h2>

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
              <p className="mt-4 text-sm text-muted-foreground">{labels.notificationsEmpty}</p>
            )}

            <form onSubmit={(event) => { event.preventDefault(); void notificationForm.handleSubmit() }} aria-busy={savingNotification}><notificationForm.AppForm>
              <div className="mt-4 flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
                <div>
                  <notificationForm.AppField name="notificationType" listeners={{
                    onChange: ({ value }) => {
                      notificationForm.setFieldValue('enabled', savedDelivery(value))
                      setNotificationError(null)
                    },
                  }}>
                    {(field) => (
                      <SelectField id="workspace-notification-type" name="notification_type" label={labels.notificationType} labelClassName="block font-medium" error={notificationError} errorClassName="mt-1 text-sm" className="mt-1 min-h-11 w-full sm:w-auto" items={[...NOTIFICATION_KINDS.map((kind) => (
                          ({ value: String(kind), label: notificationLabel(kind) })
                        ))]} />
                    )}
                  </notificationForm.AppField>
                </div>
                <div>
                  <notificationForm.AppField name="enabled">
                    {(field) => (
                      <SelectField id="workspace-notification-enabled" name="enabled" label={labels.notificationDelivery} labelClassName="block font-medium" className="mt-1 min-h-11 w-full sm:w-auto" items={[{ value: 'true', label: labels.enabled }, { value: 'false', label: labels.disabled }]} />
                    )}
                  </notificationForm.AppField>
                </div>
              </div>
              <notificationForm.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</notificationForm.SubmitButton>
            </notificationForm.AppForm></form>
          </div>
        </section>
      ) : null}
    </div>
  )
}
