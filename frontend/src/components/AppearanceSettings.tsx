import { useState } from 'react'
import { Monitor, Moon, Sun, type LucideIcon } from 'lucide-react'
import { updateAccountProfile } from '../server/account'
import { createLabels, useLabels } from '../lib/locale'
import { loginReturnTo } from '../lib/auth-redirects'
import { createLocalStorage, createPreference } from '@ui-sdk/core'
import { Preferences, usePreference } from '@ui-sdk/react/preferences'
import { DENSITY_STORAGE_KEY, headingSectionClass, storeTableDensity, type TableDensity } from '../lib/table-classes'
import { buttonVariants } from './ui/button'
import { Radio, RadioGroup } from './ui/radio'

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

// SDK-029: density is the one AppearanceSettings value stored on this
// device, so it moves to an SDK preference (usePreference below). Same
// 'dyco-density' key useTableDensity reads — stored choices carry over,
// and its server snapshot ('comfortable') is this preference's
// defaultValue, so SSR/first paint never flash the wrong radio. Theme
// deliberately NOT migrated: it is server-saved account state
// (savedTheme prop, data-theme rendered in __root), so a localStorage
// preference would diverge across devices and flash before hydration.
const densityPreference = createPreference({
  values: ['comfortable', 'compact'],
  defaultValue: 'comfortable',
  attribute: 'data-density',
  storage: createLocalStorage(DENSITY_STORAGE_KEY),
})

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
  // Density (X1): client-only pref, deliberately outside the profile
  // form above so it never posts. No-JS: radios are inert and tables
  // keep the comfortable SSR default.
  const { value: density } = usePreference(densityPreference)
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
            <RadioGroup
              name="appearance"
              value={choice}
              onValueChange={(next) => {
                if (!next) return
                setChoice(next as AppearanceChoice)
              }}
              className="flex flex-wrap gap-2"
            >
              {OPTIONS.map(({ value, labelKey, icon: Icon }) => (
                <span key={value} className="flex-1 sm:flex-none">
                  <label
                    className={`flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-md px-4 font-medium ${choice === value ? 'border border-primary bg-primary text-primary-foreground' : 'border border-input bg-background'}`}
                  >
                    <Radio value={value} />
                    <Icon aria-hidden="true" className="size-4" />
                    {labels[labelKey]}
                  </label>
                </span>
              ))}
            </RadioGroup>
          </fieldset>
          <button type="submit" disabled={busy} className={`${buttonVariants()} mt-6 min-h-11 w-full sm:w-auto`}>
            {busy ? labels.saving : labels.save}
          </button>
        </form>
        <Preferences preferences={[densityPreference]}>
        <fieldset className="mt-6">
          <legend className={headingSectionClass}>{labels.density}</legend>
          <p className="mt-1">{labels.densityDescription}</p>
          <RadioGroup
            value={density}
            onValueChange={(next) => {
              if (!next) return
              // SDK set updates this component + storage; storeTableDensity
              // then rewrites the same key and dispatches the change event
              // useTableDensity consumers (tables) subscribe to — SDK set
              // alone emits no such event, so tables would lag till reload.
              densityPreference.set(next as TableDensity)
              storeTableDensity(next as TableDensity)
            }}
            className="mt-4 flex flex-wrap gap-2"
          >
            {([
              { value: 'comfortable', labelKey: 'densityComfortable' },
              { value: 'compact', labelKey: 'densityCompact' },
            ] as { value: TableDensity; labelKey: 'densityComfortable' | 'densityCompact' }[]).map(({ value, labelKey }) => (
              <span key={value} className="flex-1 sm:flex-none">
                <label
                  className={`flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-md px-4 font-medium ${density === value ? 'border border-primary bg-primary text-primary-foreground' : 'border border-input bg-background'}`}
                >
                  <Radio value={value} />
                  {labels[labelKey]}
                </label>
              </span>
            ))}
          </RadioGroup>
        </fieldset>
        </Preferences>
      </div>
    </section>
  )
}
