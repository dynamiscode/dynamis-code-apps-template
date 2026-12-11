import { useEffect, useRef, useState } from 'react'
import { useSelector } from '@tanstack/react-form'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import { accountOptions, updateAccountLocale } from '../../server/account'
import { useAppForm } from '../../lib/app-form'
import { Alert } from '../../components/ui/alert'

type Locale = 'en' | 'es'
type AccountLocale = '' | 'en' | 'es'

const OPTIONS: AccountLocale[] = ['', 'en', 'es']

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Language', heading: 'Language',
    description: 'Choose the language used for your account.',
    current: 'Current language',
    automatic: 'Automatic', automaticDescription: 'Use the language detected for your session.',
    english: 'English', englishDescription: 'Use English for your account.',
    spanish: 'Español', spanishDescription: 'Use Spanish for your account.',
    save: 'Save', saved: 'Language settings saved.', saving: 'Saving…',
    invalid: 'The selected language is invalid.',
    unable: 'Unable to save language settings. Please try again.',
  },
  es: {
    title: 'Idioma', heading: 'Idioma',
    description: 'Elige el idioma usado para tu cuenta.',
    current: 'Idioma actual',
    automatic: 'Automático', automaticDescription: 'Usa el idioma detectado para tu sesión.',
    english: 'English', englishDescription: 'Usa inglés para tu cuenta.',
    spanish: 'Español', spanishDescription: 'Usa español para tu cuenta.',
    save: 'Guardar', saved: 'Configuración de idioma guardada.', saving: 'Guardando…',
    invalid: 'El idioma seleccionado no es válido.',
    unable: 'No se pudo guardar la configuración de idioma. Inténtalo de nuevo.',
  },
}

const rootApi = getRouteApi('__root__')

// QUERY-10/ROUTER-16 pattern (audit): outlet-local skeleton; the root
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

export const Route = createFileRoute('/account/language')({
  head: () => ({ meta: [{ title: 'Language' }] }),
  pendingComponent: RoutePending,
  loader: async ({ context }) => {
    // QUERY-17: account is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before. Same
    // shared key as /account (accountOptions, key ['account']).
    const result = await context.queryClient.query(accountOptions())
    if (result.status === 'signed-out') throw redirect({ href: '/login?return_to=%2Faccount%2Flanguage' })
    return result
  },
  component: LanguagePage,
})

function LanguagePage() {
  const loaderData = Route.useLoaderData()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited; shared key ['account'] with
  // /account). Hydration-safe: SSR dehydrated entry / client-nav loader
  // await resolve synchronously at commit; any cold suspend is covered by
  // pendingComponent inside the shell. Signed-out cannot arrive from the
  // loader (it redirects), so a refetch returning it keeps the
  // loader-provided ok view, as before.
  const { data: queryData } = useSuspenseQuery(accountOptions())
  const data = queryData.status === 'ok' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const effective: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[effective]
  const router = useRouter()
  const queryClient = useQueryClient()

  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const form = useAppForm({
    defaultValues: {
      locale: (data.account.user.locale === 'es' || data.account.user.locale === 'en' ? data.account.user.locale : '') as AccountLocale,
    },
    onSubmit: async ({ value }) => {
      setError(null)
      setSaved(false)
      try {
        const result = await updateAccountLocale({ data: { locale: value.locale, csrf: data.csrf ?? '' } })
        if (result.status === 401) { window.location.href = '/login?return_to=%2Faccount%2Flanguage'; return }
        if (result.problem) {
          setError(result.problem.code === 'invalid-locale' ? labels.invalid : (result.problem.detail ?? labels.unable))
          return
        }
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['account'] })
        await router.invalidate()
      } catch {
        setError(labels.unable)
      }
    },
  })
  const saving = useSelector(form.store, (state) => state.isSubmitting)

  const optionLabel = (value: AccountLocale) => (value === '' ? labels.automatic : value === 'en' ? labels.english : labels.spanish)
  const optionDescription = (value: AccountLocale) =>
    value === '' ? labels.automaticDescription : value === 'en' ? labels.englishDescription : labels.spanishDescription

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.heading}</h1>
        <p className="mt-1">{labels.description}</p>
      </header>

      <section aria-labelledby="language-heading" className="rounded-lg border bg-card text-card-foreground shadow-xl">
        <div className="flex flex-col p-6 sm:p-8">
          <h2 id="language-heading" className="text-lg font-semibold">{labels.heading}</h2>
          <p className="mt-1">{labels.current}: {optionLabel(effective)}</p>

          {saved ? (
            <Alert role="status" variant="success" className="mt-4"><span>{labels.saved}</span></Alert>
          ) : null}
          {error ? (
            <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none"><span>{error}</span></Alert>
          ) : null}

          <form method="post" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={saving}>
            <form.AppForm>
              <form.AppField name="locale">
                {(field) => (
                  <fieldset className="mt-4" aria-describedby={error ? 'language-error' : undefined}>
                    <legend className="mb-1 font-medium">{labels.title}</legend>
                    <div className="flex flex-col gap-2">
                      {OPTIONS.map((value) => (
                        <label key={value || 'automatic'} className="flex min-h-11 cursor-pointer items-center gap-3">
                          <input
                            type="radio"
                            name="locale"
                            value={value}
                            checked={field.state.value === value}
                            onChange={() => field.handleChange(value)}
                            onBlur={field.handleBlur}
                            className="size-6 accent-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                          />
                          <span>
                            <span className="block font-medium">{optionLabel(value)}</span>
                            <span className="block text-sm">{optionDescription(value)}</span>
                          </span>
                        </label>
                      ))}
                    </div>
                    {error ? <p id="language-error" className="mt-1 text-sm">{error}</p> : null}
                  </fieldset>
                )}
              </form.AppField>
              <form.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</form.SubmitButton>
            </form.AppForm>
          </form>
        </div>
      </section>
    </div>
  )
}
