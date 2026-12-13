import { useState } from 'react'
import { Monitor, Moon, Sun, type LucideIcon } from 'lucide-react'
import { updateAccountProfile } from '../server/account'
import { createLabels, useLabels } from '../lib/locale'
import { loginReturnTo } from '../lib/auth-redirects'
import { headingSectionClass, storeTableDensity, useTableDensity, type TableDensity } from '../lib/table-classes'
import { buttonVariants } from './ui/button'

// P11 appearance picker. The radios are the saved theme directly (no new
// saved values — Go normalizeTheme accepts only system|light|dark): modes
// within the brand theme, where system/absent follows the OS split.
// Persistence reuses updateAccountProfile (PATCH /_internal/ui/v1/account)
// with the current profile fields; the no-JS path posts the same fields to
// the /account route handler, which redirects back to /account.
type AppearanceChoice = 'system' | 'light' | 'dark'

const LABELS = createLabels({
  appearance: 'Appearance',
  appearanceDescription: 'Choose the theme used for your account. System follows your device light or dark setting.',
  themeSystem: 'System', themeLight: 'Light', themeDark: 'Dark',
  density: 'Table density', densityDescription: 'Applies to tables on this device only. It takes effect immediately and is not saved to your account.',
  densityComfortable: 'Comfortable', densityCompact: 'Compact',
  save: 'Save appearance', saving: 'Saving…',
  saved: 'Appearance saved.', unableSave: 'Unable to save appearance. Please try again.',
}, {
  appearance: 'Apariencia',
  appearanceDescription: 'Elige el tema usado para tu cuenta. El sistema sigue la configuración clara u oscura de tu dispositivo.',
  themeSystem: 'Sistema', themeLight: 'Claro', themeDark: 'Oscuro',
  density: 'Densidad de tablas', densityDescription: 'Se aplica solo a las tablas de este dispositivo. Surte efecto de inmediato y no se guarda en tu cuenta.',
  densityComfortable: 'Cómoda', densityCompact: 'Compacta',
  save: 'Guardar apariencia', saving: 'Guardando…',
  saved: 'Apariencia guardada.', unableSave: 'No se pudo guardar la apariencia. Inténtalo de nuevo.',
})

const OPTIONS: { value: AppearanceChoice; labelKey: 'themeSystem' | 'themeLight' | 'themeDark'; icon: LucideIcon }[] = [
  { value: 'light', labelKey: 'themeLight', icon: Sun },
  { value: 'dark', labelKey: 'themeDark', icon: Moon },
  { value: 'system', labelKey: 'themeSystem', icon: Monitor },
]

export function AppearanceSettings({ savedTheme, csrf, displayName, timezone, locale }: {
  savedTheme: string
  csrf: string
  displayName: string
  timezone: string
  locale: string
}) {
  const labels = useLabels(LABELS)
  const initial: AppearanceChoice =
    savedTheme === 'light' ? 'light'
    : savedTheme === 'dark' ? 'dark'
    : 'system'
  const [choice, setChoice] = useState<AppearanceChoice>(initial)
  // Density (X1): client-only localStorage pref, deliberately outside the
  // profile form above so it never posts. No-JS: radios are inert and
  // tables keep the comfortable SSR default.
  const density = useTableDensity()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError(null)
    setBusy(true)
    try {
      const result = await updateAccountProfile({
        data: { displayName, timezone, locale: (locale === 'en' || locale === 'es' ? locale : '') as '' | 'en' | 'es', theme: choice, csrf },
      })
      if (result.status === 401) { window.location.href = loginReturnTo('/account'); return }
      if (result.problem || result.status >= 400) { setError(result.problem?.detail ?? labels.unableSave); return }
      // Full reload so __root re-resolves data-theme server-side.
      window.location.href = '/account'
    } catch {
      setError(labels.unableSave)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="appearance-heading" className="rounded-md border border-input bg-background">
      <div className="p-6 sm:p-8">
        <h2 id="appearance-heading" className={headingSectionClass}>{labels.appearance}</h2>
        <p className="mt-1">{labels.appearanceDescription}</p>
        {error ? (
          <div role="alert" className="mt-4 rounded-md border border-destructive p-3 text-destructive"><span>{error}</span></div>
        ) : null}
        <form method="post" onSubmit={(event) => { void onSubmit(event) }} aria-busy={busy}>
          <input type="hidden" name="csrf" value={csrf} />
          <input type="hidden" name="displayName" value={displayName} />
          <input type="hidden" name="timezone" value={timezone} />
          <input type="hidden" name="locale" value={locale} />
          <fieldset className="mt-4">
            <legend className="sr-only">{labels.appearance}</legend>
            <div className="flex flex-wrap gap-2">
              {OPTIONS.map(({ value, labelKey, icon: Icon }) => {
                const id = `appearance-${value}`
                return (
                  <span key={value} className="flex-1 sm:flex-none">
                    <input
                      id={id}
                      type="radio"
                      name="appearance"
                      value={value}
                      checked={choice === value}
                      onChange={() => setChoice(value)}
                      className="peer sr-only"
                    />
                    <label
                      htmlFor={id}
                      className="flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-md border border-input bg-background px-4 font-medium peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring peer-checked:border-primary peer-checked:bg-primary peer-checked:text-primary-foreground"
                    >
                      <Icon aria-hidden="true" className="size-4" />
                      {labels[labelKey]}
                    </label>
                  </span>
                )
              })}
            </div>
          </fieldset>
          <button type="submit" disabled={busy} className={`${buttonVariants()} mt-6 min-h-11 w-full sm:w-auto`}>
            {busy ? labels.saving : labels.save}
          </button>
        </form>
        <fieldset className="mt-6">
          <legend className={headingSectionClass}>{labels.density}</legend>
          <p className="mt-1">{labels.densityDescription}</p>
          <div className="mt-4 flex flex-wrap gap-2">
            {([
              { value: 'comfortable', labelKey: 'densityComfortable' },
              { value: 'compact', labelKey: 'densityCompact' },
            ] as { value: TableDensity; labelKey: 'densityComfortable' | 'densityCompact' }[]).map(({ value, labelKey }) => {
              const id = `density-${value}`
              return (
                <span key={value} className="flex-1 sm:flex-none">
                  <input
                    id={id}
                    type="radio"
                    name="density"
                    value={value}
                    checked={density === value}
                    onChange={() => storeTableDensity(value)}
                    className="peer sr-only"
                  />
                  <label
                    htmlFor={id}
                    className="flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-md border border-input bg-background px-4 font-medium peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring peer-checked:border-primary peer-checked:bg-primary peer-checked:text-primary-foreground"
                  >
                    {labels[labelKey]}
                  </label>
                </span>
              )
            })}
          </div>
        </fieldset>
      </div>
    </section>
  )
}
