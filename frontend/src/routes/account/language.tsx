import { useState } from 'react'
import { createFileRoute, useRouter } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useRouteQuery } from '../../lib/use-route-query'
import { accountOptions, updateAccountLocale } from '../../server/account'
import { busyFormOptions, useAppForm } from '../../lib/app-form'
import { Alert } from '../../components/ui/alert'
import { FocusAlert } from '../../lib/focus-alert'
import { RoutePending } from '../../lib/route-boundaries'
import { createLabels, useLocale } from '../../lib/locale'
import { loginReturnTo, throwSignedOut } from '../../lib/auth-redirects'
import { PageHeader } from '../../components/PageHeader'
import { Radio, RadioGroup } from '../../components/ui/radio'

type AccountLocale = '' | 'en' | 'es'

const OPTIONS: AccountLocale[] = ['', 'en', 'es']

const LABELS = createLabels({
    title: 'Language',
    current: 'Current language',
    automatic: 'Automatic', automaticDescription: 'Use the language detected for your session.',
    english: 'English',
    spanish: 'Español',
    save: 'Save language', saved: 'Language settings saved.', saving: 'Saving…',
    invalid: 'The selected language is invalid.',
    unable: 'Unable to save language settings. Please try again.',
}, {
    title: 'Idioma',
    current: 'Idioma actual',
    automatic: 'Automático', automaticDescription: 'Usa el idioma detectado para tu sesión.',
    english: 'English',
    spanish: 'Español',
    save: 'Guardar idioma', saved: 'Configuración de idioma guardada.', saving: 'Guardando…',
    invalid: 'El idioma seleccionado no es válido.',
    unable: 'No se pudo guardar la configuración de idioma. Inténtalo de nuevo.',
  })


export const Route = createFileRoute('/account/language')({
  head: () => ({ meta: [{ title: 'Language' }] }),
  pendingComponent: RoutePending,
  loader: async ({ context }) => {
    // QUERY-17: account is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before. Same
    // shared key as /account (accountOptions, key ['account']).
    const result = await context.queryClient.query(accountOptions())
    if (result.status === 'signed-out') throwSignedOut({ returnTo: '/account/language' })
    return result
  },
  component: LanguagePage,
})

function LanguagePage() {
  const loaderData = Route.useLoaderData()
  const data = useRouteQuery(accountOptions(), loaderData)
  const effective = useLocale()
  const labels = LABELS[effective]
  const router = useRouter()
  const queryClient = useQueryClient()

  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  const [submitBusy, setSubmitBusy] = useState<string | null>(null)
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setSubmitBusy,
    defaultValues: {
      locale: (data.account.user.locale === 'es' || data.account.user.locale === 'en' ? data.account.user.locale : '') as AccountLocale,
    },
    onSubmit: async (value) => {
      setError(null)
      setSaved(false)
      try {
        const result = await updateAccountLocale({ data: { locale: value.locale, csrf: data.csrf ?? '' } })
        if (result.status === 401) { window.location.href = loginReturnTo('/account/language'); return }
        if (result.problem || result.status >= 400) {
          setError(result.problem?.code === 'invalid-locale' ? labels.invalid : (result.problem?.detail ?? labels.unable))
          return
        }
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['account'] })
        await router.invalidate()
      } catch {
        setError(labels.unable)
      }
    },
  }))
  const saving = submitBusy !== null

  const optionLabel = (value: AccountLocale) => (value === '' ? labels.automatic : value === 'en' ? labels.english : labels.spanish)

  return (
    <div className="flex flex-col gap-2">
      <PageHeader title={labels.title} />
      <div className="flex flex-col">
        <p>{labels.current}: {optionLabel(effective)}</p>

        {saved ? (
          <Alert role="status" variant="success" className="mt-4"><span>{labels.saved}</span></Alert>
        ) : null}
        {error ? (
          <FocusAlert signal={error} role="alert" variant="destructive" className="mt-4"><span>{error}</span></FocusAlert>
        ) : null}

        <form onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={saving}>
          <form.AppForm>
            <form.AppField name="locale">
              {(field) => (
                <fieldset className="mt-4" aria-describedby={error ? 'language-error' : undefined}>
                  <legend className="sr-only">{labels.title}</legend>
                  <RadioGroup
                    name="locale"
                    value={field.state.value}
                    onValueChange={(next) => field.handleChange((next ?? '') as AccountLocale)}
                    onBlur={field.handleBlur}
                    className="flex flex-col gap-2"
                  >
                    {OPTIONS.map((value) => (
                      <label key={value || 'automatic'} className="flex min-h-11 cursor-pointer items-center gap-3">
                        <Radio value={value} className="size-6" />
                        <span>
                          <span className="block font-medium">{optionLabel(value)}</span>
                          {value === '' ? <span className="block text-sm">{labels.automaticDescription}</span> : null}
                        </span>
                      </label>
                    ))}
                  </RadioGroup>
                  {error ? <p id="language-error" className="mt-1 text-sm">{error}</p> : null}
                </fieldset>
              )}
            </form.AppField>
            <form.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</form.SubmitButton>
          </form.AppForm>
        </form>
      </div>
    </div>
  )
}
