import { Alert } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useAppForm } from '../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { saveWorkspaceCurrencies, workspaceCurrenciesOptions, type WorkspaceCurrenciesView } from '../../../../server/workspace-currencies'
import { submitWorkspaceCurrenciesForm } from '../../../../server/workspace-currencies-form'
import type { CurrencySettingRow } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

// Legacy currency.settings strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Currencies', subtitle: 'Workspace setup', back: 'Back to general settings',
    intro: 'Choose the currencies available across your workspace.',
    signedOut: 'Sign in to view currency settings.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    home: 'Home', saved: 'Workspace settings saved.',
    defaultHelp: 'Choose one default currency. Existing amounts keep their currency and precision.',
    currentSaved: 'Current saved currencies', reloadNote: 'Note your changes before reloading, then review the saved settings and reapply your changes.',
    reload: 'Reload currency settings', decimals: 'Decimal places',
    legacy: 'This historical currency or precision is unavailable for new prices and transactions.',
    default: 'Default currency', remove: 'Disable this currency',
    search: 'Search currencies by code', searchButton: 'Search',
    add: 'Add a currency', select: 'Currency to enable (optional)', none: 'No currency selected',
    makeNewDefault: 'Make the selected currency the default',
    save: 'Save', saving: 'Saving…',
    invalid: 'Choose a listed currency and exactly one enabled default.',
    inUse: 'A currency used by existing records cannot be disabled.',
    stale: 'The reviewed settings or your authority changed. Review this update again before submitting.',
    failure: 'Unable to save currency settings. Please try again.',
  },
  es: {
    title: 'Monedas', subtitle: 'Configuración del espacio de trabajo', back: 'Volver a configuración general',
    intro: 'Elige las monedas disponibles en tu espacio de trabajo.',
    signedOut: 'Inicia sesión para ver la configuración de monedas.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    home: 'Inicio', saved: 'Configuración del espacio de trabajo guardada.',
    defaultHelp: 'Elige una moneda predeterminada. Los importes existentes conservan su moneda y precisión.',
    currentSaved: 'Monedas guardadas actualmente', reloadNote: 'Anota tus cambios antes de recargar, luego revisa la configuración guardada y vuelve a aplicar tus cambios.',
    reload: 'Recargar configuración de monedas', decimals: 'Decimales',
    legacy: 'Esta moneda o precisión histórica no está disponible para nuevos precios y transacciones.',
    default: 'Moneda predeterminada', remove: 'Desactivar esta moneda',
    search: 'Buscar monedas por código', searchButton: 'Buscar',
    add: 'Añadir una moneda', select: 'Moneda que habilitar (opcional)', none: 'Ninguna moneda seleccionada',
    makeNewDefault: 'Usar la moneda elegida como predeterminada',
    save: 'Guardar', saving: 'Guardando…',
    invalid: 'Elige una moneda de la lista y una sola moneda predeterminada habilitada.',
    inUse: 'No se puede desactivar una moneda utilizada por registros existentes.',
    stale: 'Los ajustes revisados o tu autoridad cambiaron. Vuelve a revisar esta actualización antes de enviarla.',
    failure: 'No se pudieron guardar los ajustes de monedas. Inténtalo de nuevo.',
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit/members): outlet-local skeleton; the root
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/currencies')({
  server: { handlers: { POST: ({ request, params }) => submitWorkspaceCurrenciesForm(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Currencies' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: currency settings is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Loader input is { workspaceId } only — no validateSearch,
    // filters, or page — so workspaceId is the complete query identity.
    return context.queryClient.query(workspaceCurrenciesOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: CurrencySettingsPage,
})

function CurrencySettingsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via CurrencySettingsContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <CurrencySettingsStatusView data={loaderData} />
  }
  return <CurrencySettingsContent routeWorkspaceId={routeWorkspaceId} />
}

function CurrencySettingsStatusView({ data }: { data: WorkspaceCurrenciesView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  return null
}

function CurrencySettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary as the
  // loader await.
  const { data } = useSuspenseQuery(workspaceCurrenciesOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()

  const context = data.status === 'ok' ? data.currencies : null
  const initialDefault = context?.currencies.find((c) => c.default)?.code ?? ''
  const workspaceId = context?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/currencies`)
  const [query, setQuery] = useState('')
  const [errorKind, setErrorKind] = useState<'invalid' | 'in-use' | 'stale' | 'denied' | 'failure' | null>(null)
  const [saved, setSaved] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const form = useAppForm({
    defaultValues: { rows: context?.currencies ?? [], baselineRevision: context?.revision ?? 0, defaultCode: initialDefault, newCode: '', makeNewDefault: false, removeCodes: [] as string[] },
    onSubmit: async ({ value }) => {
      setErrorKind(null); setSaved(false)
      const contextCanRead = context?.canRead ?? false
      try {
        const result = await saveWorkspaceCurrencies({ data: { workspaceId, csrf: csrfToken, revision: value.baselineRevision, current: contextCanRead ? value.rows.map((r) => ({ code: r.code, decimals: r.decimals, default: r.default })) : [], defaultCode: value.makeNewDefault ? '__new' : contextCanRead ? value.defaultCode : '', removeCodes: contextCanRead ? value.removeCodes : [], newCode: value.newCode } })
        if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
        if (result.problem) {
          if (result.problem.code === 'currency-conflict') { setErrorKind('stale'); await queryClient.invalidateQueries({ queryKey: ['workspace-currencies', { workspaceId: routeWorkspaceId }] }) }
          else if (result.problem.code === 'currency-invalid') setErrorKind('invalid')
          else if (result.problem.code === 'currency-in-use') setErrorKind('in-use')
          else if (result.problem.code === 'currencies-denied') setErrorKind('denied')
          else setErrorKind('failure')
          return
        }
        if (result.currencies) {
          form.setFieldValue('rows', result.currencies.currencies); form.setFieldValue('baselineRevision', result.currencies.revision)
          form.setFieldValue('defaultCode', result.currencies.currencies.find((c) => c.default)?.code ?? '')
          form.setFieldValue('removeCodes', []); form.setFieldValue('newCode', ''); form.setFieldValue('makeNewDefault', false)
        }
        setSaved(true); await queryClient.invalidateQueries({ queryKey: ['workspace-currencies', { workspaceId: routeWorkspaceId }] })
      } catch { setErrorKind('failure') }
    },
  })
  const saving = useSelector(form.store, (state) => state.isSubmitting)
  const rows = useSelector(form.store, (state) => state.values.rows)
  const baselineRevision = useSelector(form.store, (state) => state.values.baselineRevision)
  const newCode = useSelector(form.store, (state) => state.values.newCode)

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || !context) {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const canWrite = context.canWrite
  const enabledCodes = new Set(context.currencies.map((c) => c.code))
  const needle = query.trim().toLowerCase()
  const choices = context.available.filter(
    (c) => !enabledCodes.has(c.code) && (c.code === newCode || c.code.toLowerCase().includes(needle)),
  )
  const errorText = errorKind === 'invalid' ? labels.invalid
    : errorKind === 'in-use' ? labels.inUse
      : errorKind === 'stale' ? labels.stale
        : errorKind === 'denied' ? labels.deniedBody
          : labels.failure


  return (
    <div className="flex flex-col gap-8">
      {context.canReadWorkspace ? (
        <p>
          <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/general" params={{ workspaceId: String(workspaceId) }}>{labels.back}</Link>
        </p>
      ) : null}

      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
        <p className="mt-2">{labels.intro}</p>
      </header>

      {saved ? (
        <Alert variant="success" role="status" ><span>{labels.saved}</span></Alert>
      ) : null}

      {errorKind ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{errorText}</span>
        </Alert>
      ) : null}

      {errorKind === 'stale' ? (
        <div className="flex flex-col gap-4">
          {context.canRead && context.currencies.length > 0 ? (
            <section aria-labelledby="currency-saved-heading">
              <h2 id="currency-saved-heading" className="font-semibold">{labels.currentSaved}</h2>
              <ul className="mt-2 list-disc ps-6">
                {context.currencies.map((c) => (
                  <li key={c.code}>
                    {c.code}
                    {c.default ? ` — ${labels.default}` : null}
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
          <p>
            {labels.reloadNote}{' '}
            <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/currencies" params={{ workspaceId: String(workspaceId) }}>{labels.reload}</Link>
          </p>
        </div>
      ) : null}

      {canWrite ? (
        <div className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <label htmlFor="currency-search" className="block font-medium">{labels.search}</label>
            <Input
              id="currency-search"
              type="search"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              className="mt-1 min-h-11 w-full max-w-md"
            />
          </div>
        </div>
      ) : null}

      <form method="post" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={saving}>
        <input type="hidden" name="csrf" value={csrfToken} />
        <input type="hidden" name="revision" value={baselineRevision} />
        <input type="hidden" name="current" value={JSON.stringify(context.canRead ? rows.map(({ code, decimals, default: isDefault }) => ({ code, decimals, default: isDefault })) : [])} />
        <div className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-4 p-6 sm:p-8">
            <p>{labels.defaultHelp}</p>
            {rows.map((row) => (
              <fieldset key={row.code} className="rounded-2xl border border-border p-4">
                <legend className="font-semibold">{row.code}</legend>
                <p className="mt-1">{labels.decimals}: {row.decimals}</p>
                {row.legacy ? <p className="mt-1">{labels.legacy}</p> : null}
                <form.AppField name="makeNewDefault">
                  {(makeField) => (
                    <form.AppField name="defaultCode">
                      {(field) => (
                        <label className="mt-3 flex min-h-11 items-center gap-2">
                          <input className="h-6 w-6 accent-primary" type="radio" name="default" value={row.code} checked={!makeField.state.value && field.state.value === row.code} disabled={!canWrite || (row.legacy && !row.legacyDefault)} onChange={() => { field.handleChange(row.code); form.setFieldValue('makeNewDefault', false) }} />
                          {labels.default}
                        </label>
                      )}
                    </form.AppField>
                  )}
                </form.AppField>
                {canWrite ? (
                  <form.AppField name="removeCodes">
                    {(field) => <field.CheckboxField id={`remove-${row.code}`} name="remove" value={row.code} label={labels.remove} />}
                  </form.AppField>
                ) : null}
              </fieldset>
            ))}
            {canWrite ? (
              <>
                <fieldset className="rounded-2xl border border-border p-4">
                  <legend className="font-semibold">{labels.add}</legend>
                  <form.AppField name="newCode">
                    {(field) => (
                      <field.NativeSelectField id="currency-choice" name="new_code" label={labels.select} labelClassName="mt-2 block font-medium" className="mt-1 min-h-11 w-full max-w-md">
                        <option value="">{labels.none}</option>
                        {choices.map((choice) => (<option key={choice.code} value={choice.code}>{choice.code}</option>))}
                      </field.NativeSelectField>
                    )}
                  </form.AppField>
                  <form.AppField name="makeNewDefault">
                    {(field) => (
                      <label className="mt-3 flex min-h-11 items-center gap-2">
                        <input className="h-6 w-6 accent-primary" type="radio" name="default" value="__new" checked={field.state.value} onChange={() => field.handleChange(true)} />
                        {labels.makeNewDefault}
                      </label>
                    )}
                  </form.AppField>
                </fieldset>
                <form.SubmitButton className="min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</form.SubmitButton>
              </>
            ) : null}
          </div>
        </div>
      </form>
    </div>
  )
}
