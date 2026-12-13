import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Check, Languages, Monitor, Moon, Sun, SunMoon, type LucideIcon } from 'lucide-react'
import { updateAccountLocale, updateAccountProfile } from '../server/account'
import { createLabels, type Locale } from '../lib/locale'
import { loginReturnTo } from '../lib/auth-redirects'
import { navMenuLinkClass } from '../lib/table-classes'
import { cn } from '../lib/utils'
import { buttonVariants } from './ui/button'

// Topbar theme + language menus. Same mechanisms as the account pages
// (no new saved values):
//   theme  -> updateAccountProfile (PATCH /_internal/ui/v1/account) with
//             saved theme system|light|dark (modes within the brand theme).
//   locale -> updateAccountLocale (PATCH /_internal/ui/v1/account/locale).
// JS intercepts the row forms, saves, then full-reloads the current URL
// (legacy theme param stripped) so __root re-resolves server-side. No-JS:
// the same forms POST to the /account route handler (the
// AppearanceSettings no-JS path), which persists and redirects to
// /account; the language form carries the saved theme through untouched.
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

/** Native <details> dropdown (HelpMenu/FilterPanel pattern): toggles without JS; JS adds Esc/outside close. */
function TopbarMenu({ label, icon: Icon, children }: { label: string; icon: LucideIcon; children: ReactNode }) {
  const detailsRef = useRef<HTMLDetailsElement>(null)
  const summaryRef = useRef<HTMLElement>(null)

  useEffect(() => {
    if (typeof document === 'undefined') return
    const onKeyDown = (event: KeyboardEvent) => {
      const details = detailsRef.current
      if (event.key === 'Escape' && details?.open) {
        details.open = false
        summaryRef.current?.focus()
      }
    }
    const onPointerDown = (event: PointerEvent) => {
      const details = detailsRef.current
      if (details?.open && event.target instanceof Node && !details.contains(event.target)) {
        details.open = false
      }
    }
    document.addEventListener('keydown', onKeyDown)
    document.addEventListener('pointerdown', onPointerDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.removeEventListener('pointerdown', onPointerDown)
    }
  }, [])

  return (
    <details ref={detailsRef} className="sm:relative">
      <summary
        ref={summaryRef}
        className={buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11 cursor-pointer list-none [&::-webkit-details-marker]:hidden' })}
      >
        <Icon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
        <span className="sr-only sm:not-sr-only">{label}</span>
      </summary>
      <div
        aria-label={label}
        className="filter-panel-enter absolute right-3 top-full z-40 mt-2 w-56 max-w-[calc(100vw-1.5rem)] rounded-lg border border-border bg-surface-raised p-2 shadow-pop sm:right-0"
      >
        <ul className="list-none p-0">{children}</ul>
      </div>
    </details>
  )
}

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
    <TopbarMenu label={labels.theme} icon={SunMoon}>
      {THEME_OPTIONS.map(({ value, labelKey, icon: Icon }) => (
        <li key={value}>
          <form method="post" action="/account" onSubmit={(event) => { event.preventDefault(); void choose(value) }}>
            <input type="hidden" name="csrf" value={csrf ?? ''} />
            <input type="hidden" name="displayName" value={displayName} />
            <input type="hidden" name="timezone" value={timezone} />
            <input type="hidden" name="locale" value={savedLocale} />
            <input type="hidden" name="appearance" value={value} />
            <button
              type="submit"
              disabled={busy}
              aria-current={active === value ? 'true' : undefined}
              className={cn(navMenuLinkClass, 'w-full gap-2 text-left disabled:opacity-50')}
            >
              <Icon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
              <span className="flex-1">
                {labels[labelKey]}
                {active === value ? <span className="sr-only"> ({labels.current})</span> : null}
              </span>
              {active === value ? <Check size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" /> : null}
            </button>
          </form>
        </li>
      ))}
      <MenuError error={error} />
    </TopbarMenu>
  )
}

export function TopbarLanguageMenu({ csrf, displayName, timezone, savedTheme, locale }: ProfileFields & { locale: Locale }) {
  const labels = LABELS[locale]
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const savedThemeValue: SavedTheme = savedTheme === 'light' || savedTheme === 'dark' ? savedTheme : 'system'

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
    <TopbarMenu label={labels.language} icon={Languages}>
      {LANGUAGE_OPTIONS.map(({ value, labelKey }) => (
        <li key={value}>
          <form method="post" action="/account" onSubmit={(event) => { event.preventDefault(); void choose(value) }}>
            <input type="hidden" name="csrf" value={csrf ?? ''} />
            <input type="hidden" name="displayName" value={displayName} />
            <input type="hidden" name="timezone" value={timezone} />
            <input type="hidden" name="theme" value={savedThemeValue} />
            <input type="hidden" name="locale" value={value} />
            <button
              type="submit"
              disabled={busy}
              aria-current={locale === value ? 'true' : undefined}
              className={cn(navMenuLinkClass, 'w-full gap-2 text-left disabled:opacity-50')}
            >
              <Languages size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
              <span className="flex-1">
                {labels[labelKey]}
                {locale === value ? <span className="sr-only"> ({labels.current})</span> : null}
              </span>
              {locale === value ? <Check size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" /> : null}
            </button>
          </form>
        </li>
      ))}
      <MenuError error={error} />
    </TopbarMenu>
  )
}
