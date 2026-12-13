import { useRef, useState } from 'react'
import { createFileRoute, useRouter } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useRouteQuery } from '../../lib/use-route-query'
import { accountOptions, updateAccountProfile, updateNotificationPreference } from '../../server/account'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from '../../server/private-ui'
import { clearSessionCookies } from '../../server/session'
import { Input } from '../../components/ui/input'
import { AppearanceSettings } from '../../components/AppearanceSettings'
import { busyFormOptions, useAppForm } from '../../lib/app-form'
import { RoutePending } from '../../lib/route-boundaries'
import { createLabels, useLabels } from '../../lib/locale'
import { loginReturnTo, throwSignedOut } from '../../lib/auth-redirects'
import { headingSectionClass } from '../../lib/table-classes'
import { User } from 'lucide-react'
import { BrandMarkIcon } from '../../components/BrandMark'
import { useFocusOnSignal } from '../../lib/focus-alert'

type NotificationType = 'security' | 'workspace' | 'system'
type Theme = 'system' | 'light' | 'dark'
type AccountLocale = '' | 'en' | 'es'

const NOTIFICATION_TYPES: NotificationType[] = ['security', 'workspace', 'system']

const LABELS = createLabels({
    account: 'Account', pageDescription: 'Manage your profile, preferences, and sign-in security.',
    profile: 'Profile and preferences', profileDescription: 'Set the name, language, time zone, and appearance used for your account.',
    displayName: 'Display name', optional: '(optional)', email: 'Email', timezone: 'Timezone',
    timezoneHint: 'Enter a valid time zone, such as America/New_York or UTC.',
    theme: 'Theme', themeSystem: 'System', themeLight: 'Light', themeDark: 'Dark',
    language: 'Language', automatic: 'Automatic', english: 'English', spanish: 'Español',
    save: 'Save', saved: 'Account settings saved.', saving: 'Saving…',
    profileInvalid: 'The account settings are invalid.', unableSave: 'Unable to save account settings. Please try again.',
    notifications: 'Notification preferences', notificationsDescription: 'Choose which account notifications you receive.',
    notificationSecurity: 'Security', notificationWorkspace: 'Workspace', notificationSystem: 'System',
    enabled: 'enabled', disabled: 'disabled', unableNotifications: 'Unable to save notification preferences. Please try again.',
    notificationInvalid: 'The notification preference is invalid.',
}, {
    account: 'Cuenta', pageDescription: 'Administra tu perfil, tus preferencias y la seguridad de inicio de sesión.',
    profile: 'Perfil y preferencias', profileDescription: 'Define el nombre, el idioma, la zona horaria y la apariencia de tu cuenta.',
    displayName: 'Nombre para mostrar', optional: '(opcional)', email: 'Correo electrónico', timezone: 'Zona horaria',
    timezoneHint: 'Ingresa una zona horaria válida, como America/New_York o UTC.',
    theme: 'Tema', themeSystem: 'Sistema', themeLight: 'Claro', themeDark: 'Oscuro',
    language: 'Idioma', automatic: 'Automático', english: 'English', spanish: 'Español',
    save: 'Guardar', saved: 'Configuración de cuenta guardada.', saving: 'Guardando…',
    profileInvalid: 'La configuración de la cuenta no es válida.', unableSave: 'No se pudo guardar la configuración de la cuenta. Inténtalo de nuevo.',
    notifications: 'Preferencias de notificaciones', notificationsDescription: 'Elige qué notificaciones de la cuenta recibes.',
    notificationSecurity: 'Seguridad', notificationWorkspace: 'Espacio de trabajo', notificationSystem: 'Sistema',
    enabled: 'activadas', disabled: 'desactivadas', unableNotifications: 'No se pudieron guardar las preferencias de notificaciones. Inténtalo de nuevo.',
    notificationInvalid: 'La preferencia de notificación no es válida.',
  })


// AppearanceSettings radios submit the saved theme directly
// (system|light|dark); the topbar language form submits it as `theme`.
function appearanceTheme(form: FormData): string {
  const appearance = String(form.get('appearance') ?? '')
  if (appearance === 'light' || appearance === 'dark' || appearance === 'system') return appearance
  return String(form.get('theme') ?? '')
}

export const Route = createFileRoute('/account/')({
  server: { handlers: { POST: async ({ request }) => {
    const cookies = getCookies()
    if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Request not permitted', { status: 403 })
    const form = await request.formData()
    const csrf = String(form.get('csrf') ?? '')
    if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403 })
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/account', method: 'PATCH', session: cookies[sessionCookieName], csrf,
      origin: request.headers.get('origin') ?? undefined,
      body: JSON.stringify({ displayName: String(form.get('displayName') ?? ''), timezone: String(form.get('timezone') ?? ''), locale: String(form.get('locale') ?? ''), theme: appearanceTheme(form) }),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return new Response(null, { status: 303, headers: { Location: loginReturnTo('/account'), 'Cache-Control': 'private, no-store' } })
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      return new Response(problem?.detail ?? 'Unable to save account settings.', { status: response.status, headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'private, no-store' } })
    }
    const location = '/account'
    return new Response(null, { status: 303, headers: { Location: location, 'Cache-Control': 'private, no-store' } })
  } } },
  head: () => ({ meta: [{ title: 'Account' }] }),
  pendingComponent: RoutePending,
  loader: async ({ context }) => {
    // QUERY-17: account is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before. Same
    // shared key as /account/language (accountOptions, key ['account']).
    const result = await context.queryClient.query(accountOptions())
    if (result.status === 'signed-out') throwSignedOut({ returnTo: '/account' })
    return result
  },
  component: AccountPage,
})

function AccountPage() {
  const loaderData = Route.useLoaderData()
  const data = useRouteQuery(accountOptions(), loaderData)
  const labels = useLabels(LABELS)
  const router = useRouter()
  const queryClient = useQueryClient()
  const user = data.account.user

  const initialPrefs = (): Record<NotificationType, boolean> => {
    const prefs: Record<NotificationType, boolean> = { security: true, workspace: true, system: true }
    for (const pref of data.account.notificationPreferences) {
      if ((NOTIFICATION_TYPES as string[]).includes(pref.notificationType)) prefs[pref.notificationType as NotificationType] = pref.enabled
    }
    return prefs
  }
  const [savedPrefs, setSavedPrefs] = useState<Record<NotificationType, boolean>>(initialPrefs)

  const [profileError, setProfileError] = useState<string | null>(null)
  const [timezoneError, setTimezoneError] = useState<string | null>(null)
  const [localeError, setLocaleError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const [notifError, setNotifError] = useState<string | null>(null)
  const [notifSaved, setNotifSaved] = useState(false)
  const timezoneRef = useRef<HTMLInputElement>(null)
  const localeRef = useRef<HTMLSelectElement>(null)
  const profileErrorRef = useRef<HTMLDivElement>(null)
  const notifErrorRef = useRef<HTMLDivElement>(null)

  useFocusOnSignal(profileErrorRef, profileError && !timezoneError && !localeError ? profileError : null)
  useFocusOnSignal(notifErrorRef, notifError)

  const csrf = data.csrf ?? ''

  const [profileBusy, setProfileBusy] = useState<string | null>(null)
  const profileForm = useAppForm(busyFormOptions({
    busyKey: 'profile', setBusy: setProfileBusy,
    defaultValues: {
      displayName: user.displayName,
      timezone: user.timezone,
      theme: (user.theme === 'light' || user.theme === 'dark' ? user.theme : 'system') as Theme,
      locale: (user.locale === 'es' || user.locale === 'en' ? user.locale : '') as AccountLocale,
    },
    onSubmit: async (value) => {
      setProfileError(null); setTimezoneError(null); setLocaleError(null); setSaved(false)
      try {
        const result = await updateAccountProfile({ data: { displayName: value.displayName, locale: value.locale, timezone: value.timezone, theme: value.theme, csrf } })
        if (result.status === 401) { window.location.href = loginReturnTo('/account'); return }
        if (result.user) {
          profileForm.setFieldValue('displayName', result.user.displayName)
          profileForm.setFieldValue('timezone', result.user.timezone)
          profileForm.setFieldValue('theme', result.user.theme === 'light' || result.user.theme === 'dark' ? result.user.theme : 'system')
          profileForm.setFieldValue('locale', result.user.locale === 'es' || result.user.locale === 'en' ? result.user.locale : '')
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['account'] })
          await router.invalidate()
          return
        }
        switch (result.problem?.code) {
          case 'timezone-invalid': setTimezoneError(labels.timezoneHint); timezoneRef.current?.focus(); break
          case 'invalid-locale': setLocaleError(labels.profileInvalid); localeRef.current?.focus(); break
          case 'profile-invalid': setProfileError(labels.profileInvalid); break
          default: setProfileError(result.problem?.detail ?? labels.unableSave)
        }
      } catch {
        setProfileError(labels.unableSave)
      }
    },
  }))
  const savingProfile = profileBusy !== null

  const [notifBusy, setNotifBusy] = useState<string | null>(null)
  const notificationForm = useAppForm(busyFormOptions({
    busyKey: 'notifications', setBusy: setNotifBusy,
    defaultValues: initialPrefs(),
    onSubmit: async (value) => {
      setNotifError(null); setNotifSaved(false)
      const changed = NOTIFICATION_TYPES.filter((type) => value[type] !== savedPrefs[type])
      if (changed.length === 0) { setNotifSaved(true); return }
      try {
        for (const type of changed) {
          const result = await updateNotificationPreference({ data: { notificationType: type, enabled: value[type], csrf } })
          if (result.status === 401) { window.location.href = loginReturnTo('/account'); return }
          if (!result.problem && result.status < 400) continue
          setNotifError(result.problem?.code === 'notification-preference-invalid' ? labels.notificationInvalid : labels.unableNotifications)
          await queryClient.invalidateQueries({ queryKey: ['account'] })
          return
        }
        setSavedPrefs({ ...value })
        setNotifSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['account'] })
      } catch {
        setNotifError(labels.unableNotifications)
      }
    },
  }))
  const savingNotifs = notifBusy !== null

  const timezoneDescribedBy = [labels.timezoneHint ? 'timezone-hint' : undefined, timezoneError ? 'timezone-error' : undefined].filter(Boolean).join(' ') || undefined
  const localeDescribedBy = localeError ? 'locale-error' : undefined
  const heroName = user.displayName?.trim() ?? ''
  const heroEmail = user.email?.trim() ?? ''
  const heroSubtitle = heroEmail || heroName

  return (
    <div className="flex flex-col gap-8">
      <section className="relative overflow-hidden rounded-2xl bg-[oklch(16%_0.006_70)] p-6 text-[oklch(94%_0.006_80)] sm:p-8">
        <div
          aria-hidden
          className="absolute -right-20 -top-24 size-80 rounded-full bg-[radial-gradient(closest-side,oklch(76%_0.17_76/0.28),transparent)]"
        />
        <BrandMarkIcon
          className="pointer-events-none absolute -bottom-8 -right-4 size-56 text-primary opacity-10"
        />
        <div className="relative flex flex-col gap-2">
          {heroName && heroEmail ? (
            <p className="flex items-center gap-2 text-sm font-medium text-primary">
              <User size={16} aria-hidden />
              {heroName}
            </p>
          ) : null}
          <h1 className="text-3xl font-semibold tracking-tight sm:text-4xl">
            {labels.account}
          </h1>
          {heroSubtitle ? (
            <p className="max-w-xl text-base opacity-80">{heroSubtitle}</p>
          ) : null}
          <p className="max-w-xl text-sm opacity-70">{labels.pageDescription}</p>
        </div>
      </section>

      <AppearanceSettings savedTheme={user.theme} csrf={csrf} displayName={user.displayName} timezone={user.timezone} locale={user.locale ?? ''} />

      <section aria-labelledby="account-profile-heading" className="rounded-md border border-input bg-background">
        <div className="p-6 sm:p-8">
          <h2 id="account-profile-heading" className={headingSectionClass}>{labels.profile}</h2>
          <p className="mt-1">{labels.profileDescription}</p>

          {saved ? (
            <div role="status" className="mt-4 rounded-md border border-input p-3"><span>{labels.saved}</span></div>
          ) : null}
          {profileError ? (
            <div ref={profileErrorRef} tabIndex={-1} role="alert" className="mt-4 rounded-md border border-destructive p-3 text-destructive outline-none"><span>{profileError}</span></div>
          ) : null}

          <form method="post" onSubmit={(event) => { event.preventDefault(); void profileForm.handleSubmit() }} aria-busy={savingProfile}><profileForm.AppForm>
            <input type="hidden" name="csrf" value={csrf} />
            <div className="mt-4">
              <profileForm.AppField name="displayName">
                {(field) => <field.TextField id="display-name" name="displayName" label={<>{labels.displayName} <span className="font-normal">{labels.optional}</span></>} labelClassName="mb-1 block font-medium" type="text" autoComplete="name" className="min-h-11 w-full" />}
              </profileForm.AppField>
            </div>
            <div className="mt-4">
              <label htmlFor="account-email" className="mb-1 block font-medium">{labels.email}</label>
              <Input id="account-email" type="email" readOnly value={user.email} className="min-h-11 w-full" aria-describedby={undefined} />
            </div>
            <div className="mt-4">
              <label htmlFor="account-timezone" className="mb-1 block font-medium">{labels.timezone}</label>
              <profileForm.AppField name="timezone">
                {(field) => <Input id="account-timezone" name="timezone" type="text" required maxLength={128} autoComplete="off" value={field.state.value} onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur} ref={timezoneRef} aria-invalid={timezoneError ? true : undefined} aria-describedby={timezoneDescribedBy} className="min-h-11 w-full" />}
              </profileForm.AppField>
              <p id="timezone-hint" className="mt-1 text-sm">{labels.timezoneHint}</p>
              {timezoneError ? <p id="timezone-error" className="mt-1 text-sm">{timezoneError}</p> : null}
            </div>
            <div className="mt-4">
              <label htmlFor="account-theme" className="mb-1 block font-medium">{labels.theme}</label>
              <profileForm.AppField name="theme">
                {(field) => (
                  <select id="account-theme" name="theme" value={field.state.value} onChange={(e) => field.handleChange(e.target.value as Theme)} onBlur={field.handleBlur} className="min-h-11 w-full rounded-md border border-input bg-background px-3">
                    <option value="system">{labels.themeSystem}</option>
                    <option value="light">{labels.themeLight}</option>
                    <option value="dark">{labels.themeDark}</option>
                  </select>
                )}
              </profileForm.AppField>
            </div>
            <div className="mt-4">
              <label htmlFor="account-locale" className="mb-1 block font-medium">{labels.language}</label>
              <profileForm.AppField name="locale">
                {(field) => (
                  <select id="account-locale" name="locale" value={field.state.value} onChange={(e) => field.handleChange(e.target.value as AccountLocale)} onBlur={field.handleBlur} ref={localeRef} aria-invalid={localeError ? true : undefined} aria-describedby={localeDescribedBy} className="min-h-11 w-full rounded-md border border-input bg-background px-3">
                    <option value="">{labels.automatic}</option>
                    <option value="en">{labels.english}</option>
                    <option value="es">{labels.spanish}</option>
                  </select>
                )}
              </profileForm.AppField>
              {localeError ? <p id="locale-error" className="mt-1 text-sm">{localeError}</p> : null}
            </div>
            <profileForm.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</profileForm.SubmitButton>
          </profileForm.AppForm></form>
        </div>
      </section>

      <section aria-labelledby="account-notifications-heading" className="rounded-md border border-input bg-background">
        <div className="p-6 sm:p-8">
          <h2 id="account-notifications-heading" className={headingSectionClass}>{labels.notifications}</h2>
          <p className="mt-1">{labels.notificationsDescription}</p>

          {notifSaved ? (
            <div role="status" className="mt-4 rounded-md border border-input p-3"><span>{labels.saved}</span></div>
          ) : null}
          {notifError ? (
            <div ref={notifErrorRef} tabIndex={-1} role="alert" className="mt-4 rounded-md border border-destructive p-3 text-destructive outline-none"><span>{notifError}</span></div>
          ) : null}

          <form method="post" onSubmit={(event) => { event.preventDefault(); void notificationForm.handleSubmit() }} aria-busy={savingNotifs}><notificationForm.AppForm>
            <ul className="mt-4 flex list-none flex-col gap-3 p-0">
              {NOTIFICATION_TYPES.map((type) => {
                const labelKey = type === 'security' ? 'notificationSecurity' : type === 'workspace' ? 'notificationWorkspace' : 'notificationSystem'
                return (
                  <li key={type} className="rounded-md bg-muted">
                    <div className="flex flex-wrap items-center justify-between gap-4 px-4 py-3">
                      <label htmlFor={`notification-${type}`} className="font-medium">{labels[labelKey]}</label>
                      <notificationForm.AppField name={type}>
                        {(field) => {
                          const enabled = field.state.value
                          return (
                            <span className="flex items-center gap-3">
                              <span aria-hidden="true">{enabled ? labels.enabled : labels.disabled}</span>
                              <input id={`notification-${type}`} name={type} type="checkbox" role="switch" aria-checked={enabled} checked={enabled} onChange={(e) => field.handleChange(e.target.checked)} onBlur={field.handleBlur} className="size-5 accent-primary" />
                            </span>
                          )
                        }}
                      </notificationForm.AppField>
                    </div>
                  </li>
                )
              })}
            </ul>
            <notificationForm.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</notificationForm.SubmitButton>
          </notificationForm.AppForm></form>
        </div>
      </section>
    </div>
  )
}
