import { defineSettingsPage } from '../../../../../settings/types'
import { Alert } from '../../../../../components/ui/alert'
import { applyProblem, busyFormOptions, useAppForm, FIELD_CLASS } from '../../../../../lib/app-form'
import { parseRouteId } from '../../../../../lib/route-id'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../../lib/route-boundaries'
import { goToLogin, throwSignedOut } from '../../../../../lib/auth-redirects'
import { withCommonLabels, type Locale, useLabels } from '../../../../../lib/locale'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import {
  checkWorkspacePaymentMethod,
  saveWorkspacePaymentMethod,
  workspacePaymentMethodsOptions,
  type WorkspacePaymentMethodsView,
} from '../../../../../server/payment-methods'
import {headingSectionClass, pageStackClass} from '../../../../../lib/table-classes'
import { PageHeader } from '../../../../../components/PageHeader'
import { panelVariants } from '../../../../../components/ui/panel'
import type { WorkspacePaymentMethod } from '../../../../../server/private-ui-types'
import { SettingsTabs } from '../../../../../settings/SettingsTabs'
import { factsFromWorkspace } from '../../../../../settings/facts'


// Legacy payment-method strings, kept word for word in both locales.
const LABELS = withCommonLabels({
    title: 'Manage payment methods',
    moneyNav: 'Money', settingsTab: 'Transaction settings', categoriesTab: 'Expense categories', paymentMethodsTab: 'Payment methods',
    help: 'The method tells you how you paid. The account tells you where the money came from. Disabled methods remain on past entries but cannot be used for new entries.',
    name: 'Payment method name',
    add: 'Add payment method',
    enabled: 'Enabled for new entries',
    statusEnabled: 'Enabled',
    statusDisabled: 'Disabled',
    save: 'Save payment method',
    saved: 'Payment method saved.',
    invalid: 'Enter a unique payment method name of at most 64 characters.',
    last: 'Enable another payment method before disabling this one.',
    failure: 'Unable to save the payment method. Try again.',
    unknown: 'Result unknown. Reload and check the list before making another change.', reload: 'Reload list',
    seed_check: 'Check',
    seed_transfer: 'Transfer',
    seed_cash: 'Cash',
    seed_card: 'Card',
}, {
    title: 'Administrar métodos de pago',
    moneyNav: 'Dinero', settingsTab: 'Configuración de transacciones', categoriesTab: 'Categorías de gastos', paymentMethodsTab: 'Métodos de pago',
    help: 'El método indica cómo pagaste. La cuenta indica de dónde salió el dinero. Los métodos deshabilitados se conservan en movimientos anteriores, pero no pueden usarse en movimientos nuevos.',
    name: 'Nombre del método de pago',
    add: 'Añadir método de pago',
    enabled: 'Habilitado para nuevos movimientos',
    statusEnabled: 'Habilitado',
    statusDisabled: 'Deshabilitado',
    save: 'Guardar método de pago',
    saved: 'Método de pago guardado.',
    invalid: 'Introduce un nombre único de hasta 64 caracteres para el método de pago.',
    last: 'Habilita otro método de pago antes de deshabilitar este.',
    failure: 'No se pudo guardar el método de pago. Inténtalo de nuevo.',
    unknown: 'Resultado desconocido. Recarga y verifica la lista antes de hacer otro cambio.', reload: 'Recargar lista',
    seed_check: 'Cheque',
    seed_transfer: 'Transferencia',
    seed_cash: 'Efectivo',
    seed_card: 'Tarjeta',
  })



const rootApi = getRouteApi('__root__')

export const settings = defineSettingsPage({ id: 'paymentMethods', scope: 'transactions', path: '/workspaces/$workspaceId/settings/transactions/payment-methods', label: { en: 'Manage payment methods', es: 'Administrar métodos de pago' }, order: 303, gate: { feature: 'transactions', anyPermissions: ['payment_methods:read', 'payment_methods:create'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/transactions/payment-methods')({
  head: () => ({ meta: [{ title: 'Payment methods' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/payment-methods`
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: payment methods are critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Signed-out redirect preserved exactly, now on the
    // prefetched result.
    const result = await context.queryClient.query(workspacePaymentMethodsOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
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
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids render via
  // WorkspacePaymentMethodsContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspacePaymentMethodsContent key={routeWorkspaceId} workspaceIdNum={routeWorkspaceId} loaderData={loaderData} />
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
  const labels = useLabels(LABELS)
  const current = rootApi.useLoaderData()?.shell?.currentWorkspace
  const facts = factsFromWorkspace(current)
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)

  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [failedId, setFailedId] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const permissions = getRouteApi('__root__').useLoaderData()?.shell?.currentWorkspace?.permissions ?? []
  const blocked = error === labels.unknown || error === labels.deniedBody

  const context = data.status === 'ok' ? data : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  const createOptions = busyFormOptions({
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
          setFailedId('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'payment-method-invalid': labels.invalid,
              'payment-method-last-enabled': labels.last,
            },
            fallback: outcome.status === 403 ? labels.deniedBody : outcome.status >= 500 ? labels.unknown : labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/payment-methods`),
          })
        } else {
          setError(outcome.status === 403 ? labels.deniedBody : labels.unknown)
        }
      } catch {
        setError(labels.unknown)
      }
    },
  })
  // Revalidate on submit even when leaving the name field starts another availability check.
  const createForm = useAppForm({ ...createOptions, canSubmitWhenInvalid: true })
  const savingCreate = useSelector(createForm.store, (state) => state.isSubmitting)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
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
        setFailedId(method.id)
        applyProblem({
          problem: outcome.problem, status: outcome.status,
          codeMap: {
            'payment-method-invalid': labels.invalid,
            'payment-method-last-enabled': labels.last,
          },
          fallback: outcome.status === 403 ? labels.deniedBody : outcome.status >= 500 ? labels.unknown : labels.failure, setError,
          on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/payment-methods`),
        })
      } else {
        setError(outcome.status === 403 ? labels.deniedBody : labels.unknown)
      }
    } catch {
      setError(labels.unknown)
    } finally {
      setBusy(null)
    }
  }

  const errorId = 'payment-method-error'

  return (
    <div className={pageStackClass}>
      <SettingsTabs workspaceId={params.workspaceId} scope="transactions" facts={facts} navLabel={labels.moneyNav} variant="pill" />
      <PageHeader title={labels.title} description={labels.help} />

      {saved ? (
        <Alert role="status" variant="success">
          <span>{labels.saved}</span>
        </Alert>
      ) : null}

      {error ? (
        <Alert ref={errorRef} id={errorId} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
            {blocked && <a className="underline" href={`/workspaces/${workspaceId}/settings/transactions/payment-methods`}>{labels.reload}</a>}
        </Alert>
      ) : null}

      {context?.canCreate && !blocked ? (
        <section aria-labelledby="payment-method-create-title" className={panelVariants({ className: 'p-0' })}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="payment-method-create-title" className={headingSectionClass}>{labels.add}</h2>
            <form className="mt-4 flex flex-col" noValidate aria-busy={savingCreate} onSubmit={(event) => {
              event.preventDefault()
              if (busy !== null || createForm.state.isSubmitting) return
              void createForm.handleSubmit()
            }}><createForm.AppForm>
              <div className="contents">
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
                      readOnly={savingCreate}
                      errorClassName="order-last mt-1 text-sm text-destructive"
                      label={labels.name} labelClassName="mt-1 block font-medium"
                      aria-invalid={failedId === '' ? true : undefined}
                      aria-describedby={failedId === '' ? errorId : undefined}
                      className={FIELD_CLASS}
                    />
                  )}
                </createForm.AppField>
              </div>
              <div className="mt-4">
                <createForm.SubmitButton className="min-h-11" disabled={busy !== null}>
                  {labels.add}
                </createForm.SubmitButton>
              </div>
            </createForm.AppForm></form>
          </div>
        </section>
      ) : null}

      {context?.canRead ? (
        <section aria-labelledby="payment-methods-title">
          <h2 id="payment-methods-title" className={headingSectionClass}>{labels.title}</h2>
          <ul className="mt-4 flex list-none flex-col gap-4 p-0">
            {context.methods.map((method, index) => {
              const label = methodLabel(method)
              const failed = failedId === method.id
              return (
                <li key={method.id} className={panelVariants({ className: 'p-0' })}>
                  <div className="flex flex-col gap-2 p-6">
                    <h3 className="font-semibold">
                      {label} · {method.enabled ? labels.statusEnabled : labels.statusDisabled}
                    </h3>
                    {context.canUpdate && !blocked ? (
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
      className="mt-4 flex flex-col gap-4"
      noValidate
      aria-busy={saving}
      onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
    ><form.AppForm>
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
              className={FIELD_CLASS}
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
    </form.AppForm></form>
  )
}
