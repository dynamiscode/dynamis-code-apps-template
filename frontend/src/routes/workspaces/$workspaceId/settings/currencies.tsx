import { defineSettingsPage } from '../../../../settings/types'
import { Alert } from '../../../../components/ui/alert'
import { Input } from '../../../../components/ui/input'
import { ComboboxField, applyProblem, busyFormOptions, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { useSelector } from '@tanstack/react-form'
import { useRef, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { goToLogin } from '../../../../lib/auth-redirects'
import { withCommonLabels, useLabels } from '../../../../lib/locale'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { saveWorkspaceCurrencies, workspaceCurrenciesOptions } from '../../../../server/workspace-currencies'
import { PageHeader } from '../../../../components/PageHeader'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../../lib/table-classes'
import { Radio, RadioGroup } from '../../../../components/ui/radio'


// Legacy currency.settings strings, kept word for word in both locales.
const LABELS = withCommonLabels({
    title: 'Currencies', subtitle: 'Workspace setup', back: 'Back to general settings',
    intro: 'Choose the currencies available across your workspace.',
    signedOut: 'Sign in to view currency settings.',
saved: 'Workspace settings saved.',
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
    impact: 'Default for new entries only. Existing amounts keep their currency and precision.',
    unknown: 'Result unknown. Reload and verify the saved currencies before making another change.',
}, {
    title: 'Monedas', subtitle: 'Configuración del espacio de trabajo', back: 'Volver a configuración general',
    intro: 'Elige las monedas disponibles en tu espacio de trabajo.',
    signedOut: 'Inicia sesión para ver la configuración de monedas.',
saved: 'Configuración del espacio de trabajo guardada.',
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
    impact: 'Solo se usará por defecto en registros nuevos. Los importes anteriores conservan su moneda y precisión.',
    unknown: 'Resultado desconocido. Recarga y verifica las monedas guardadas antes de hacer otro cambio.',
  })




export const settings = defineSettingsPage({ id: 'currencies', scope: 'workspace', path: '/workspaces/$workspaceId/settings/currencies', label: { en: 'Currencies', es: 'Monedas' }, order: 20, icon: 'currencies', gate: { anyPermissions: ['currencies:read', 'currencies:update'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/currencies')({
  head: () => ({ meta: [{ title: 'Currencies' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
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
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via CurrencySettingsContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <CurrencySettingsContent key={routeWorkspaceId} routeWorkspaceId={routeWorkspaceId} />
}

function CurrencySettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary as the
  // loader await.
  const { data } = useSuspenseQuery(workspaceCurrenciesOptions({ workspaceId: routeWorkspaceId }))
  const labels = useLabels(LABELS)
  const queryClient = useQueryClient()

  const context = data.status === 'ok' ? data.currencies : null
  const initialDefault = context?.currencies.find((c) => c.default)?.code ?? ''
  const workspaceId = context?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const [query, setQuery] = useState('')
  const [errorKind, setErrorKind] = useState<'invalid' | 'in-use' | 'stale' | 'denied' | 'failure' | 'unknown' | null>(null)
  const [saved, setSaved] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const [submitBusy, setSubmitBusy] = useState<string | null>(null)
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setSubmitBusy,
    defaultValues: { rows: context?.currencies ?? [], baselineRevision: context?.revision ?? 0, defaultCode: initialDefault, newCode: '', makeNewDefault: false, removeCodes: [] as string[] },
    onSubmit: async (value) => {
      setErrorKind(null); setSaved(false)
      const contextCanRead = context?.canRead ?? false
      try {
        const result = await saveWorkspaceCurrencies({ data: { workspaceId, csrf: csrfToken, revision: value.baselineRevision, current: contextCanRead ? value.rows.map((r) => ({ code: r.code, decimals: r.decimals, default: r.default })) : [], defaultCode: value.makeNewDefault ? '__new' : contextCanRead ? value.defaultCode : '', removeCodes: contextCanRead ? value.removeCodes : [], newCode: value.newCode } })
        if (result.status === 401) { goToLogin(`/workspaces/${workspaceId}/settings/currencies`); return }
        if (result.status === 403) { setErrorKind('denied'); return }
        if (result.status >= 500 || (!result.problem && !result.currencies)) { setErrorKind('unknown'); return }
        if (result.problem) {
          if (result.problem.code === 'currency-conflict') {
            await queryClient.invalidateQueries({ queryKey: ['workspace-currencies', { workspaceId: routeWorkspaceId }] })
            setErrorKind('stale')
            return
          }
          applyProblem({
            problem: result.problem, status: result.status,
            codeMap: {
              'currency-conflict': 'stale',
              'currency-invalid': 'invalid',
              'currency-in-use': 'in-use',
              'currencies-denied': 'denied',
            },
            fallback: 'failure',
            setError: (kind) => setErrorKind(kind as 'invalid' | 'in-use' | 'stale' | 'denied' | 'failure'),
          })
          return
        }
        if (result.currencies) {
          form.setFieldValue('rows', result.currencies.currencies); form.setFieldValue('baselineRevision', result.currencies.revision)
          form.setFieldValue('defaultCode', result.currencies.currencies.find((c) => c.default)?.code ?? '')
          form.setFieldValue('removeCodes', []); form.setFieldValue('newCode', ''); form.setFieldValue('makeNewDefault', false)
        }
        setSaved(true); await queryClient.invalidateQueries({ queryKey: ['workspace-currencies', { workspaceId: routeWorkspaceId }] })
      } catch { setErrorKind('unknown') }
    },
  }))
  const saving = submitBusy !== null
  const rows = useSelector(form.store, (state) => state.values.rows)
  const baselineRevision = useSelector(form.store, (state) => state.values.baselineRevision)
  const newCode = useSelector(form.store, (state) => state.values.newCode)
  const defaultCode = useSelector(form.store, (state) => state.values.defaultCode)
  const makeNewDefault = useSelector(form.store, (state) => state.values.makeNewDefault)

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
  if (data.status === 'denied' || !context) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const canWrite = context.canWrite && errorKind !== 'denied' && errorKind !== 'unknown'
  const enabledCodes = new Set(context.currencies.map((c) => c.code))
  const needle = query.trim().toLowerCase()
  const choices = context.available.filter(
    (c) => !enabledCodes.has(c.code) && (c.code === newCode || c.code.toLowerCase().includes(needle)),
  )
  const errorText = errorKind === 'invalid' ? labels.invalid
    : errorKind === 'in-use' ? labels.inUse
      : errorKind === 'stale' ? labels.stale
        : errorKind === 'denied' ? labels.deniedBody
          : errorKind === 'unknown' ? labels.unknown : labels.failure
  const nextDefault = makeNewDefault ? newCode : defaultCode


  return (
    <div className={pageStackClass}>
      {context.canReadWorkspace ? (
        <p>
          <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/general" params={{ workspaceId: String(workspaceId) }}>{labels.back}</Link>
        </p>
      ) : null}

      <PageHeader title={labels.title} description={labels.intro} />


      {saved ? (
        <Alert variant="success" role="status" ><span>{labels.saved}</span></Alert>
      ) : null}

      {errorKind ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{errorText}</span>
          {errorKind === 'unknown' && <a href={`/workspaces/${workspaceId}/settings/currencies`} className={textLinkClass}>{labels.reload}</a>}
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
            <Link className={textLinkClass} to="/workspaces/$workspaceId/settings/currencies" params={{ workspaceId: String(workspaceId) }}>{labels.reload}</Link>
          </p>
        </div>
      ) : null}

      {canWrite ? (
        <div>
          <div className="flex flex-col gap-2">
            <label htmlFor="currency-search" className="block font-medium">{labels.search}</label>
            <Input
              id="currency-search"
              type="search"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              className={FIELD_CLASS}
            />
          </div>
        </div>
      ) : null}

      <form onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={saving}><form.AppForm>
        <input type="hidden" name="revision" value={baselineRevision} />
        <input type="hidden" name="current" value={JSON.stringify(context.canRead ? rows.map(({ code, decimals, default: isDefault }) => ({ code, decimals, default: isDefault })) : [])} />
        <div>
          <RadioGroup
            name="default"
            value={makeNewDefault ? '__new' : defaultCode || null}
            onValueChange={(next) => {
              if (next === '__new') form.setFieldValue('makeNewDefault', true)
              else if (next) { form.setFieldValue('defaultCode', next); form.setFieldValue('makeNewDefault', false) }
            }}
            className="flex flex-col gap-4"
          >
            <p>{labels.defaultHelp}</p>
            {rows.map((row) => (
              <fieldset key={row.code} className="border-t border-border py-2">
                <legend className="font-semibold">{row.code}</legend>
                <p className="mt-1">{labels.decimals}: {row.decimals}</p>
                {row.legacy ? <p className="mt-1">{labels.legacy}</p> : null}
                <label className="mt-3 flex min-h-11 items-center gap-2">
                  <Radio
                    value={row.code}
                    disabled={!canWrite || (row.legacy && !row.legacyDefault)}
                    className="size-6"
                  />
                  {labels.default}
                </label>
                {canWrite ? (
                  <form.AppField name="removeCodes">
                    {(field) => <field.CheckboxField id={`remove-${row.code}`} name="remove" value={row.code} label={labels.remove} />}
                  </form.AppField>
                ) : null}
              </fieldset>
            ))}
            {canWrite ? (
              <>
                <fieldset className="border-t border-border py-2">
                  <legend className="font-semibold">{labels.add}</legend>
                  <form.AppField name="newCode">
                    {(field) => (
                      <ComboboxField id="currency-choice" name="new_code" label={labels.select} labelClassName="mt-2 block font-medium" className={FIELD_CLASS} items={[{ value: '', label: labels.none }, ...choices.map((choice) => ({ value: String(choice.code), label: `${choice.code} · ${labels.decimals}: ${choice.decimals}` }))]} />
                    )}
                  </form.AppField>
                  <label className="mt-3 flex min-h-11 items-center gap-2">
                    <Radio value="__new" className="size-6" />
                    {labels.makeNewDefault}
                  </label>
                </fieldset>
                {nextDefault && nextDefault !== initialDefault && <p role="status"><strong>{initialDefault && `${initialDefault} → `}{nextDefault}</strong> · {labels.impact}</p>}
                <form.SubmitButton className="min-h-11 w-full sm:w-auto sm:self-start" pendingChildren={labels.saving}>{labels.save}</form.SubmitButton>
              </>
            ) : null}
          </RadioGroup>
        </div>
      </form.AppForm></form>
    </div>
  )
}
