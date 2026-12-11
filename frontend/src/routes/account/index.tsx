import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { loadAccount, updateAccountProfile, updateNotificationPreference } from '../../server/account'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem } from '../../server/private-ui'
import { clearSessionCookies } from '../../server/session'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'

type Locale = 'en' | 'es'
type NotificationType = 'security' | 'workspace' | 'system'
type Theme = 'system' | 'light' | 'dark'
type AccountLocale = '' | 'en' | 'es'

const NOTIFICATION_TYPES: NotificationType[] = ['security', 'workspace', 'system']

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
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
  },
  es: {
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
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/account/')({
  server: { handlers: { POST: async ({ request }) => {
    const cookies = getCookies()
    if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Request not permitted', { status: 403 })
    const form = await request.formData()
    const csrf = String(form.get('csrf') ?? '')
    if (!csrf || csrf !== cookies['__Host-csrf']) return new Response('Invalid CSRF token', { status: 403 })
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/account', method: 'PATCH', session: cookies['__Host-session'], csrf,
      origin: request.headers.get('origin') ?? undefined,
      body: JSON.stringify({ displayName: String(form.get('displayName') ?? ''), timezone: String(form.get('timezone') ?? ''), locale: String(form.get('locale') ?? ''), theme: String(form.get('theme') ?? '') }),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return new Response(null, { status: 303, headers: { Location: '/login?return_to=%2Faccount', 'Cache-Control': 'private, no-store' } })
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      return new Response(problem?.detail ?? 'Unable to save account settings.', { status: response.status, headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'private, no-store' } })
    }
    return new Response(null, { status: 303, headers: { Location: '/account', 'Cache-Control': 'private, no-store' } })
  } } },
  head: () => ({ meta: [{ title: 'Account' }] }),
  loader: async () => {
    const result = await loadAccount()
    if (result.status === 'signed-out') throw redirect({ href: '/login?return_to=%2Faccount' })
    return result
  },
  component: AccountPage,
})

function AccountPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const user = data.account.user

  const [displayName, setDisplayName] = useState(user.displayName)
  const [timezone, setTimezone] = useState(user.timezone)
  const [theme, setTheme] = useState<Theme>(user.theme === 'light' || user.theme === 'dark' ? user.theme : 'system')
  const [accountLocale, setAccountLocale] = useState<AccountLocale>(user.locale === 'es' || user.locale === 'en' ? user.locale : '')

  const initialPrefs = (): Record<NotificationType, boolean> => {
    const prefs: Record<NotificationType, boolean> = { security: true, workspace: true, system: true }
    for (const pref of data.account.notificationPreferences) {
      if ((NOTIFICATION_TYPES as string[]).includes(pref.notificationType)) prefs[pref.notificationType as NotificationType] = pref.enabled
    }
    return prefs
  }
  const [prefs, setPrefs] = useState<Record<NotificationType, boolean>>(initialPrefs)
  const [savedPrefs, setSavedPrefs] = useState<Record<NotificationType, boolean>>(initialPrefs)

  const [profileError, setProfileError] = useState<string | null>(null)
  const [timezoneError, setTimezoneError] = useState<string | null>(null)
  const [localeError, setLocaleError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const [savingProfile, setSavingProfile] = useState(false)
  const [notifError, setNotifError] = useState<string | null>(null)
  const [notifSaved, setNotifSaved] = useState(false)
  const [savingNotifs, setSavingNotifs] = useState(false)
  const timezoneRef = useRef<HTMLInputElement>(null)
  const localeRef = useRef<HTMLSelectElement>(null)
  const profileErrorRef = useRef<HTMLDivElement>(null)
  const notifErrorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (profileError && !timezoneError && !localeError) profileErrorRef.current?.focus() }, [profileError, timezoneError, localeError])
  useEffect(() => { if (notifError) notifErrorRef.current?.focus() }, [notifError])

  const csrf = data.csrf ?? ''

  async function onProfileSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (savingProfile) return
    setProfileError(null); setTimezoneError(null); setLocaleError(null); setSaved(false)
    setSavingProfile(true)
    try {
      const result = await updateAccountProfile({ data: { displayName, locale: accountLocale, timezone, theme, csrf } })
      if (result.status === 401) { window.location.href = '/login?return_to=%2Faccount'; return }
      if (result.user) {
        setDisplayName(result.user.displayName); setTimezone(result.user.timezone)
        setTheme(result.user.theme === 'light' || result.user.theme === 'dark' ? result.user.theme : 'system')
        setAccountLocale(result.user.locale === 'es' || result.user.locale === 'en' ? result.user.locale : '')
        setSaved(true)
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
    } finally {
      setSavingProfile(false)
    }
  }

  async function onNotificationsSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (savingNotifs) return
    setNotifError(null); setNotifSaved(false)
    const changed = NOTIFICATION_TYPES.filter((type) => prefs[type] !== savedPrefs[type])
    if (changed.length === 0) { setNotifSaved(true); return }
    setSavingNotifs(true)
    try {
      for (const type of changed) {
        const result = await updateNotificationPreference({ data: { notificationType: type, enabled: prefs[type], csrf } })
        if (result.status === 401) { window.location.href = '/login?return_to=%2Faccount'; return }
        if (!result.problem && result.status < 400) continue
        setNotifError(result.problem?.code === 'notification-preference-invalid' ? labels.notificationInvalid : labels.unableNotifications)
        await router.invalidate()
        return
      }
      setSavedPrefs({ ...prefs })
      setNotifSaved(true)
      await router.invalidate()
    } catch {
      setNotifError(labels.unableNotifications)
    } finally {
      setSavingNotifs(false)
    }
  }

  const timezoneDescribedBy = [labels.timezoneHint ? 'timezone-hint' : undefined, timezoneError ? 'timezone-error' : undefined].filter(Boolean).join(' ') || undefined
  const localeDescribedBy = localeError ? 'locale-error' : undefined

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.account}</h1>
        <p className="mt-1">{labels.pageDescription}</p>
      </header>

      <section aria-labelledby="account-profile-heading" className="rounded-md border border-input bg-background">
        <div className="p-6 sm:p-8">
          <h2 id="account-profile-heading" className="text-lg font-semibold">{labels.profile}</h2>
          <p className="mt-1">{labels.profileDescription}</p>

          {saved ? (
            <div role="status" className="mt-4 rounded-md border border-input p-3"><span>{labels.saved}</span></div>
          ) : null}
          {profileError ? (
            <div ref={profileErrorRef} tabIndex={-1} role="alert" className="mt-4 rounded-md border border-destructive p-3 text-destructive outline-none"><span>{profileError}</span></div>
          ) : null}

          <form method="post" onSubmit={onProfileSubmit} aria-busy={savingProfile}>
            <input type="hidden" name="csrf" value={csrf} />
            <div className="mt-4">
              <label htmlFor="display-name" className="mb-1 block font-medium">{labels.displayName} <span className="font-normal">{labels.optional}</span></label>
              <Input id="display-name" name="displayName" type="text" autoComplete="name" value={displayName} onChange={(e) => setDisplayName(e.target.value)} className="min-h-11 w-full" />
            </div>
            <div className="mt-4">
              <label htmlFor="account-email" className="mb-1 block font-medium">{labels.email}</label>
              <Input id="account-email" type="email" readOnly value={user.email} className="min-h-11 w-full" aria-describedby={undefined} />
            </div>
            <div className="mt-4">
              <label htmlFor="account-timezone" className="mb-1 block font-medium">{labels.timezone}</label>
              <Input id="account-timezone" name="timezone" type="text" required maxLength={128} autoComplete="off" value={timezone} onChange={(e) => setTimezone(e.target.value)} ref={timezoneRef} aria-invalid={timezoneError ? true : undefined} aria-describedby={timezoneDescribedBy} className="min-h-11 w-full" />
              <p id="timezone-hint" className="mt-1 text-sm">{labels.timezoneHint}</p>
              {timezoneError ? <p id="timezone-error" className="mt-1 text-sm">{timezoneError}</p> : null}
            </div>
            <div className="mt-4">
              <label htmlFor="account-theme" className="mb-1 block font-medium">{labels.theme}</label>
              <select id="account-theme" name="theme" value={theme} onChange={(e) => setTheme(e.target.value as Theme)} className="min-h-11 w-full rounded-md border border-input bg-background px-3">
                <option value="system">{labels.themeSystem}</option>
                <option value="light">{labels.themeLight}</option>
                <option value="dark">{labels.themeDark}</option>
              </select>
            </div>
            <div className="mt-4">
              <label htmlFor="account-locale" className="mb-1 block font-medium">{labels.language}</label>
              <select id="account-locale" name="locale" value={accountLocale} onChange={(e) => setAccountLocale(e.target.value as AccountLocale)} ref={localeRef} aria-invalid={localeError ? true : undefined} aria-describedby={localeDescribedBy} className="min-h-11 w-full rounded-md border border-input bg-background px-3">
                <option value="">{labels.automatic}</option>
                <option value="en">{labels.english}</option>
                <option value="es">{labels.spanish}</option>
              </select>
              {localeError ? <p id="locale-error" className="mt-1 text-sm">{localeError}</p> : null}
            </div>
            <Button type="submit" disabled={savingProfile} className="mt-6 min-h-11 w-full sm:w-auto">{savingProfile ? labels.saving : labels.save}</Button>
          </form>
        </div>
      </section>

      <section aria-labelledby="account-notifications-heading" className="rounded-md border border-input bg-background">
        <div className="p-6 sm:p-8">
          <h2 id="account-notifications-heading" className="text-lg font-semibold">{labels.notifications}</h2>
          <p className="mt-1">{labels.notificationsDescription}</p>

          {notifSaved ? (
            <div role="status" className="mt-4 rounded-md border border-input p-3"><span>{labels.saved}</span></div>
          ) : null}
          {notifError ? (
            <div ref={notifErrorRef} tabIndex={-1} role="alert" className="mt-4 rounded-md border border-destructive p-3 text-destructive outline-none"><span>{notifError}</span></div>
          ) : null}

          <form method="post" onSubmit={onNotificationsSubmit} aria-busy={savingNotifs}>
            <ul className="mt-4 flex list-none flex-col gap-3 p-0">
              {NOTIFICATION_TYPES.map((type) => {
                const labelKey = type === 'security' ? 'notificationSecurity' : type === 'workspace' ? 'notificationWorkspace' : 'notificationSystem'
                const enabled = prefs[type]
                return (
                  <li key={type} className="rounded-md bg-muted">
                    <div className="flex flex-wrap items-center justify-between gap-4 px-4 py-3">
                      <label htmlFor={`notification-${type}`} className="font-medium">{labels[labelKey]}</label>
                      <span className="flex items-center gap-3">
                        <span aria-hidden="true">{enabled ? labels.enabled : labels.disabled}</span>
                        <input id={`notification-${type}`} name={type} type="checkbox" role="switch" aria-checked={enabled} checked={enabled} onChange={(e) => setPrefs((prev) => ({ ...prev, [type]: e.target.checked }))} className="size-5 accent-primary" />
                      </span>
                    </div>
                  </li>
                )
              })}
            </ul>
            <Button type="submit" disabled={savingNotifs} className="mt-6 min-h-11 w-full sm:w-auto">{savingNotifs ? labels.saving : labels.save}</Button>
          </form>
        </div>
      </section>
    </div>
  )
}
