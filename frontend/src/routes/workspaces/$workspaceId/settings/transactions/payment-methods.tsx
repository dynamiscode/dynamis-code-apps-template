import { Alert } from '../../../../../components/ui/alert'
import { busyFormOptions, useAppForm } from '../../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import {
  checkWorkspacePaymentMethod,
  saveWorkspacePaymentMethod,
  workspacePaymentMethodsOptions,
  type WorkspacePaymentMethodsView,
} from '../../../../../server/payment-methods'
import { handlePaymentMethodForm } from '../../../../../server/payment-methods-form'
import type { WorkspacePaymentMethod } from '../../../../../server/private-ui-types'

type Locale = 'en' | 'es'

// Legacy payment-method strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Manage payment methods',
    help: 'Disabled methods remain on past entries but cannot be used for new entries.',
    name: 'Payment method name',
    add: 'Add payment method',
    enabled: 'Enabled for new entries',
    statusEnabled: 'Enabled',
    statusDisabled: 'Disabled',
    save: 'Save payment method',
    saved: 'Payment method saved.',
    invalid: 'Enter a unique payment method name of at most 64 characters.',
    last: 'Enable another payment method before disabling this one.',
    denied: 'Workspace not available',
    deniedBody: 'This workspace is not available with your current permissions.',
    failure: 'Unable to save the payment method. Try again.',
    seed_check: 'Check',
    seed_transfer: 'Transfer',
    seed_cash: 'Cash',
    seed_card: 'Card',
  },
  es: {
    title: 'Administrar métodos de pago',
    help: 'Los métodos deshabilitados se conservan en movimientos anteriores, pero no pueden usarse en movimientos nuevos.',
    name: 'Nombre del método de pago',
    add: 'Añadir método de pago',
    enabled: 'Habilitado para nuevos movimientos',
    statusEnabled: 'Habilitado',
    statusDisabled: 'Deshabilitado',
    save: 'Guardar método de pago',
    saved: 'Método de pago guardado.',
    invalid: 'Introduce un nombre único de hasta 64 caracteres para el método de pago.',
    last: 'Habilita otro método de pago antes de deshabilitar este.',
    denied: 'Espacio de trabajo no disponible',
    deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    failure: 'No se pudo guardar el método de pago. Inténtalo de nuevo.',
    seed_check: 'Cheque',
    seed_transfer: 'Transferencia',
    seed_cash: 'Efectivo',
    seed_card: 'Tarjeta',
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/transactions/payment-methods')({
  head: () => ({ meta: [{ title: 'Payment methods' }] }),
  server: { handlers: { POST: ({ request, params }) => handlePaymentMethodForm(request, params.workspaceId) } },
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/payment-methods`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: payment methods are critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Signed-out redirect preserved exactly, now on the
    // prefetched result.
    const result = await context.queryClient.query(workspacePaymentMethodsOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: WorkspacePaymentMethodsPage,
})

function WorkspacePaymentMethodsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspacePaymentMethodsContent, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspacePaymentMethodsStatusView data={loaderData} />
  }
  return <WorkspacePaymentMethodsContent workspaceIdNum={routeWorkspaceId} loaderData={loaderData} />
}

function WorkspacePaymentMethodsStatusView({ data }: { data: WorkspacePaymentMethodsView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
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

function WorkspacePaymentMethodsContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: WorkspacePaymentMethodsView }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so SSR dehydrated entry /
  // client-nav loader await resolve synchronously at commit; any cold
  // suspend is covered by pendingComponent inside the shell. 'signed-out'
  // cannot arrive from the loader (it redirects), so a refetch returning
  // it keeps the loader-provided view, as before.
  const { data: queryData } = useSuspenseQuery(workspacePaymentMethodsOptions({ workspaceId: workspaceIdNum }))
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)

  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [failedId, setFailedId] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  const context = data.status === 'ok' ? data : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  const createForm = useAppForm(busyFormOptions({
    busyKey: 'create', setBusy,
    defaultValues: { name: '' },
    onSubmit: async (value) => {
      setError(null); setFailedId(null); setSaved(false)
      try {
        const outcome = await saveWorkspacePaymentMethod({
          data: { workspaceId, csrf, body: { name: value.name, enabled: true } },
        })
        if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
          createForm.setFieldValue('name', '')
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['workspace-payment-methods', { workspaceId }] })
        } else if (outcome.problem) {
          showProblem(outcome.problem.code, outcome.status, '')
        } else {
          setError(labels.failure)
        }
      } catch {
        setError(labels.failure)
      }
    },
  }))
  const savingCreate = useSelector(createForm.store, (state) => state.isSubmitting)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  // Legacy label rule: an untouched seeded method shows its localized seed
  // name; any renamed method shows the stored display name.
  const methodLabel = (method: WorkspacePaymentMethod): string => {
    if (method.name === method.id) {
      const seed = labels[`seed_${method.id}`]
      if (seed) return seed
    }
    return method.name || method.id
  }

  function showProblem(code: string | undefined, status: number, id: string) {
    setFailedId(id)
    if (code === 'payment-method-invalid') { setError(labels.invalid); return }
    if (code === 'payment-method-last-enabled') { setError(labels.last); return }
    if (status === 401) { void router.invalidate(); return }
    setError(labels.failure)
  }

  async function onSave(method: WorkspacePaymentMethod, value: { name: string; enabled: boolean }) {
    setBusy(method.id); setError(null); setFailedId(null); setSaved(false)
    try {
      const outcome = await saveWorkspacePaymentMethod({
        data: { workspaceId, csrf, body: { id: method.id, name: value.name, enabled: value.enabled } },
      })
      if (outcome.status === 200 && outcome.result) {
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['workspace-payment-methods', { workspaceId }] })
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, method.id)
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  const errorId = 'payment-method-error'

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-2xl font-bold">{labels.title}</h1>
      <p className="text-sm opacity-80">{labels.help}</p>

      {saved ? (
        <Alert role="status" variant="success">
          <span>{labels.saved}</span>
        </Alert>
      ) : null}

      {error ? (
        <Alert ref={errorRef} id={errorId} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}

      {context?.canCreate ? (
        <section aria-labelledby="payment-method-create-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="payment-method-create-title" className="text-lg font-semibold">{labels.add}</h2>
            <form method="post" className="mt-4 flex flex-col gap-4" noValidate aria-busy={savingCreate} onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}>
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="action" value="create" />
              <div>
                <createForm.AppField
                  name="name"
                  validators={{
                    // FORM-08: debounced availability peek (native form-core
                    // async debounce, verified in @tanstack/form 1.33.6). Any
                    // peek failure resolves undefined — submit-time validation
                    // remains authoritative.
                    onChangeAsyncDebounceMs: 400,
                    onChangeAsync: async ({ value, signal }) => {
                      const name = value.trim()
                      if (!name || !csrf || signal.aborted) return undefined
                      try {
                        const result = await checkWorkspacePaymentMethod({ data: { workspaceId, name, csrf } })
                        if (signal.aborted) return undefined
                        return result.available === false ? labels.invalid : undefined
                      } catch {
                        return undefined
                      }
                    },
                    onBlurAsync: async ({ value, signal }) => {
                      const name = value.trim()
                      if (!name || !csrf || signal.aborted) return undefined
                      try {
                        const result = await checkWorkspacePaymentMethod({ data: { workspaceId, name, csrf } })
                        if (signal.aborted) return undefined
                        return result.available === false ? labels.invalid : undefined
                      } catch {
                        return undefined
                      }
                    },
                  }}
                >
                  {(field) => (
                    <field.TextField
                      id="payment-method-new-name" name="name" type="text" maxLength={64} autoComplete="off"
                      label={labels.name} labelClassName="mt-1 block font-medium"
                      aria-invalid={failedId === '' ? true : undefined}
                      aria-describedby={failedId === '' ? errorId : undefined}
                      className="mt-1 min-h-11 w-full max-w-md"
                    />
                  )}
                </createForm.AppField>
              </div>
              <div>
                <createForm.SubmitButton className="min-h-11" disabled={busy !== null}>
                  {labels.add}
                </createForm.SubmitButton>
              </div>
            </form>
          </div>
        </section>
      ) : null}

      {context?.canRead ? (
        <section aria-labelledby="payment-methods-title">
          <h2 id="payment-methods-title" className="text-lg font-semibold">{labels.title}</h2>
          <ul className="mt-4 flex list-none flex-col gap-4 p-0">
            {context.methods.map((method, index) => {
              const label = methodLabel(method)
              const failed = failedId === method.id
              return (
                <li key={method.id} className="flex flex-col rounded-2xl bg-background shadow-xl">
                  <div className="flex flex-col gap-2 p-6">
                    <h3 className="font-semibold">
                      {label} · {method.enabled ? labels.statusEnabled : labels.statusDisabled}
                    </h3>
                    {context.canUpdate ? (
                      <PaymentMethodEditForm
                        method={method}
                        label={label}
                        labels={labels}
                        workspaceId={workspaceId}
                        csrf={csrf}
                        nameId={`payment-method-name-${index}`}
                        enabledId={`payment-method-enabled-${index}`}
                        failed={failed}
                        busy={busy}
                        errorId={errorId}
                        onSave={(value) => onSave(method, value)}
                      />
                    ) : null}
                  </div>
                </li>
              )
            })}
          </ul>
        </section>
      ) : null}
    </div>
  )
}

function PaymentMethodEditForm({
  method, label, labels, workspaceId, csrf, nameId, enabledId, failed, busy, errorId, onSave,
}: {
  method: WorkspacePaymentMethod
  label: string
  labels: (typeof LABELS)[Locale]
  workspaceId: number
  csrf: string
  nameId: string
  enabledId: string
  failed: boolean
  busy: string | null
  errorId: string
  onSave: (value: { name: string; enabled: boolean }) => Promise<void>
}) {
  const form = useAppForm({
    defaultValues: { name: method.name, enabled: method.enabled },
    onSubmit: async ({ value }) => { await onSave(value) },
  })
  const saving = useSelector(form.store, (state) => state.isSubmitting)
  return (
    <form
      method="post"
      className="mt-4 flex flex-col gap-4"
      noValidate
      aria-busy={saving}
      onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
    >
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="action" value="save" />
      <input type="hidden" name="id" value={method.id} />
      <div>
        <form.AppField
          name="name"
          validators={{
            // FORM-08: debounced availability peek with self excluded, so
            // keeping the current name never flags as a duplicate. Any
            // peek failure resolves undefined — submit-time validation
            // remains authoritative.
            onChangeAsyncDebounceMs: 400,
            onChangeAsync: async ({ value, signal }) => {
              const name = value.trim()
              if (!name || !csrf || signal.aborted) return undefined
              try {
                const result = await checkWorkspacePaymentMethod({ data: { workspaceId, name, id: method.id, csrf } })
                if (signal.aborted) return undefined
                return result.available === false ? labels.invalid : undefined
              } catch {
                return undefined
              }
            },
            onBlurAsync: async ({ value, signal }) => {
              const name = value.trim()
              if (!name || !csrf || signal.aborted) return undefined
              try {
                const result = await checkWorkspacePaymentMethod({ data: { workspaceId, name, id: method.id, csrf } })
                if (signal.aborted) return undefined
                return result.available === false ? labels.invalid : undefined
              } catch {
                return undefined
              }
            },
          }}
        >
          {(field) => (
            <field.TextField
              id={nameId} name="name" type="text" maxLength={64} autoComplete="off"
              label={labels.name} labelClassName="mt-1 block font-medium"
              aria-label={`${labels.name} — ${label}`}
              aria-invalid={failed ? true : undefined}
              aria-describedby={failed ? errorId : undefined}
              className="mt-1 min-h-11 w-full max-w-md"
            />
          )}
        </form.AppField>
      </div>
      <form.AppField name="enabled">
        {(field) => (
          <field.CheckboxField
            id={enabledId} name="enabled"
            label={labels.enabled}
            aria-label={`${labels.enabled} — ${label}`}
          />
        )}
      </form.AppField>
      <div>
        <form.SubmitButton
          variant="outline" className="min-h-11" disabled={busy !== null}
          aria-label={`${labels.save} — ${label}`}
        >
          {labels.save}
        </form.SubmitButton>
      </div>
    </form>
  )
}
