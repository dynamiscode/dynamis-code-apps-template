import { useState } from 'react'
import { Languages, Monitor, Moon, Sun, SunMoon, type LucideIcon } from 'lucide-react'
import { updateAccountLocale, updateAccountProfile } from '../server/account'
import { createLabels, type Locale } from '../lib/locale'
import { loginReturnTo } from '../lib/auth-redirects'
import { Menu } from './ui/menu'

// Topbar theme + language menus, on the shared SDK `Menu` wrapper
// (ui/menu.tsx, SDK-009; HelpMenu/AppShell pattern). Same mechanisms as
// the account pages (no new saved values):
//   theme  -> updateAccountProfile (PATCH /_internal/ui/v1/account) with
//             saved theme system|light|dark (modes within the brand theme).
//   locale -> updateAccountLocale (PATCH /_internal/ui/v1/account/locale).
// JS: each item's `onSelect` runs `choose()`, which saves then full-reloads
// the current URL (legacy theme param stripped) so __root re-resolves
// server-side — exactly the old native-disclosure onSubmit-intercept behavior.
// The promise keeps the item pending and `closeOnSelect:false` keeps the
// menu open so a save error stays visible (old native disclosure stayed open too).

// Items deliberately do NOT carry the wrapper `form` def: probe evidence
// (SDK-041 notes) shows the SDK press does not preventDefault a submit
// button's click and the wrapper discards the selection event, so an item
// with both `form` and `onSelect` double-saves (native POST + choose()).
type SavedTheme = 'system' | 'light' | 'dark'
type ThemeChoice = SavedTheme

const LABELS = createLabels({
  theme: 'Theme', language: 'Language',
  themeLight: 'Light', themeDark: 'Dark', themeSystem: 'System',
  english: 'English', spanish: 'Español',
  current: 'current',
  unableTheme: 'Unable to save theme. Please try again.',
  unableLanguage: 'Unable to save language. Please try again.',
}, {
  theme: 'Tema', language: 'Idioma',
  themeLight: 'Claro', themeDark: 'Oscuro', themeSystem: 'Sistema',
  english: 'English', spanish: 'Español',
  current: 'actual',
  unableTheme: 'No se pudo guardar el tema. Inténtalo de nuevo.',
  unableLanguage: 'No se pudo guardar el idioma. Inténtalo de nuevo.',
})

const THEME_OPTIONS: { value: ThemeChoice; labelKey: 'themeLight' | 'themeDark' | 'themeSystem'; icon: LucideIcon }[] = [
  { value: 'light', labelKey: 'themeLight', icon: Sun },
  { value: 'dark', labelKey: 'themeDark', icon: Moon },
  { value: 'system', labelKey: 'themeSystem', icon: Monitor },
]

const LANGUAGE_OPTIONS: { value: Locale; labelKey: 'english' | 'spanish' }[] = [
  { value: 'en', labelKey: 'english' },
  { value: 'es', labelKey: 'spanish' },
]

type ProfileFields = { csrf: string | null; displayName: string; timezone: string; savedLocale: string; savedTheme: string }

function MenuError({ error }: { error: string | null }) {
  return error ? (
    <p role="alert" className="mt-2 rounded-md border border-destructive p-2 text-sm text-destructive">{error}</p>
  ) : null
}

export function TopbarThemeMenu({ csrf, displayName, timezone, savedLocale, savedTheme, locale }: ProfileFields & { locale: Locale }) {
  const labels = LABELS[locale]
  const active: ThemeChoice = savedTheme === 'light' ? 'light' : savedTheme === 'dark' ? 'dark' : 'system'
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function choose(choice: ThemeChoice) {
    setError(null)
    setBusy(true)
    try {
      const result = await updateAccountProfile({
        data: {
          displayName, timezone,
          locale: savedLocale === 'en' || savedLocale === 'es' ? savedLocale : '',
          theme: choice, csrf: csrf ?? '',
        },
      })
      if (result.status === 401) { window.location.href = loginReturnTo(window.location.pathname); return }
      if (result.problem || result.status >= 400) { setError(result.problem?.detail ?? labels.unableTheme); return }
      const url = new URL(window.location.href)
      url.searchParams.delete('theme')
      window.location.href = url.toString()
    } catch {
      setError(labels.unableTheme)
    } finally {
      setBusy(false)
    }
  }

  return (
    <span data-verify="theme-menu" className="contents">
      <Menu
        trigger={(
          <>
            <SunMoon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
            <span className="sr-only sm:not-sr-only">{labels.theme}</span>
          </>
        )}
        align="end"
        contentClassName="w-56 p-2"
        items={THEME_OPTIONS.map(({ value, labelKey, icon: Icon }) => ({
          value,
          label: (
            <>
              {labels[labelKey]}
              {active === value ? <span className="sr-only"> ({labels.current})</span> : null}
            </>
          ),
          icon: <Icon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />,
          current: active === value,
          disabled: busy,
          closeOnSelect: false,
          onSelect: () => choose(value),
        }))}
      >
        <MenuError error={error} />
      </Menu>
    </span>
  )
}

export function TopbarLanguageMenu({ csrf, locale }: ProfileFields & { locale: Locale }) {
  const labels = LABELS[locale]
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function choose(value: Locale) {
    setError(null)
    setBusy(true)
    try {
      const result = await updateAccountLocale({ data: { locale: value, csrf: csrf ?? '' } })
      if (result.status === 401) { window.location.href = loginReturnTo(window.location.pathname); return }
      if (result.problem || result.status >= 400) { setError(result.problem?.detail ?? labels.unableLanguage); return }
      window.location.reload()
    } catch {
      setError(labels.unableLanguage)
    } finally {
      setBusy(false)
    }
  }

  return (
    <span data-verify="language-menu" className="contents">
      <Menu
        trigger={(
          <>
            <Languages size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
            <span className="sr-only sm:not-sr-only">{labels.language}</span>
          </>
        )}
        align="end"
        contentClassName="w-56 p-2"
        items={LANGUAGE_OPTIONS.map(({ value, labelKey }) => ({
          value,
          label: (
            <>
              {labels[labelKey]}
              {locale === value ? <span className="sr-only"> ({labels.current})</span> : null}
            </>
          ),
          icon: <Languages size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />,
          current: locale === value,
          disabled: busy,
          closeOnSelect: false,
          onSelect: () => choose(value),
        }))}
      >
        <MenuError error={error} />
      </Menu>
    </span>
  )
}
