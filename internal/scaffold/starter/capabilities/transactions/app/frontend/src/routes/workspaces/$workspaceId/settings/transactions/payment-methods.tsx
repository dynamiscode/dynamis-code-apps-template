import { defineSettingsPage } from '../../../../../settings/types'
import { cardClass } from '../../../../../components/ui/card'
import { SettingsTabs } from '../../../../../settings/SettingsTabs'
import { factsFromWorkspace } from '../../../../../settings/facts'
import { alertVariants } from '../../../../../components/ui/alert'
import { Input as ShadcnInput } from '../../../../../components/ui/input'
import { Checkbox } from '../../../../../components/ui/checkbox'
import { buttonVariants } from '../../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  loadWorkspacePaymentMethods,
  saveWorkspacePaymentMethod,
} from '../../../../../server/payment-methods'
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

export const settings = defineSettingsPage({ id: 'paymentMethods', scope: 'transactions', path: '/workspaces/$workspaceId/settings/transactions/payment-methods', label: { en: 'Manage payment methods', es: 'Administrar métodos de pago' }, order: 303, gate: { feature: 'transactions', anyPermissions: ['payment_methods:read', 'payment_methods:create'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/transactions/payment-methods')({
  head: () => ({ meta: [{ title: 'Payment methods' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/payment-methods`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspacePaymentMethods({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: WorkspacePaymentMethodsPage,
})

interface MethodDraft {
  name: string
  enabled: boolean
}

function WorkspacePaymentMethodsPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)

  const [newName, setNewName] = useState('')
  const [drafts, setDrafts] = useState<Record<string, MethodDraft>>({})
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [failedId, setFailedId] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  const context = data.status === 'ok' ? data.context : null
  const current = rootData?.shell?.currentWorkspace
  const facts = factsFromWorkspace(current)
  useEffect(() => {
    if (!context) return
    const next: Record<string, MethodDraft> = {}
    for (const method of context.methods) {
      next[method.id] = { name: method.name, enabled: method.enabled }
    }
    setDrafts(next)
  }, [context])

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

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

  async function onCreate(event: FormEvent) {
    event.preventDefault()
    setBusy('create'); setError(null); setFailedId(null); setSaved(false)
    try {
      const outcome = await saveWorkspacePaymentMethod({
        data: { workspaceId, csrf, body: { name: newName, enabled: true } },
      })
      if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
        setNewName('')
        setSaved(true)
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, '')
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onSave(method: WorkspacePaymentMethod) {
    const draft = drafts[method.id]
    if (!draft) return
    setBusy(method.id); setError(null); setFailedId(null); setSaved(false)
    try {
      const outcome = await saveWorkspacePaymentMethod({
        data: { workspaceId, csrf, body: { id: method.id, name: draft.name, enabled: draft.enabled } },
      })
      if (outcome.status === 200 && outcome.result) {
        setSaved(true)
        await router.invalidate()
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
      {current && String(current.id) === params.workspaceId ? (
        <SettingsTabs workspaceId={params.workspaceId} scope="transactions" facts={facts} navLabel={labels.title} variant="pill" />
      ) : null}
      <h1 className="text-2xl font-bold">{labels.title}</h1>
      <p className="text-sm opacity-80">{labels.help}</p>

      {saved ? (
        <p role="status" className={alertVariants({ variant: 'success' })}>
          <span>{labels.saved}</span>
        </p>
      ) : null}

      {error ? (
        <div ref={errorRef} id={errorId} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {context?.canCreate ? (
        <section aria-labelledby="payment-method-create-title" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="payment-method-create-title" className="text-lg font-semibold">{labels.add}</h2>
            <form className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => void onCreate(event)}>
              <div>
                <label htmlFor="payment-method-new-name" className="mt-1 block font-medium">{labels.name}</label>
                <ShadcnInput
                  id="payment-method-new-name" name="name" type="text" maxLength={64} autoComplete="off"
                  value={newName} onChange={(event) => setNewName(event.target.value)}
                  aria-invalid={failedId === '' ? true : undefined}
                  aria-describedby={failedId === '' ? errorId : undefined}
                  className="mt-1 min-h-11 w-full max-w-md"
                />
              </div>
              <div>
                <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
                  {labels.add}
                </button>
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
              const draft = drafts[method.id] ?? { name: method.name, enabled: method.enabled }
              const failed = failedId === method.id
              const nameId = `payment-method-name-${index}`
              const enabledId = `payment-method-enabled-${index}`
              return (
                <li key={method.id} className={cardClass}>
                  <div className="flex flex-col gap-2 p-6">
                    <h3 className="font-semibold">
                      {label} · {method.enabled ? labels.statusEnabled : labels.statusDisabled}
                    </h3>
                    {context.canUpdate ? (
                      <form
                        className="mt-4 flex flex-col gap-4"
                        noValidate
                        onSubmit={(event) => { event.preventDefault(); void onSave(method) }}
                      >
                        <input type="hidden" name="id" value={method.id} />
                        <div>
                          <label htmlFor={nameId} className="mt-1 block font-medium">{labels.name}</label>
                          <ShadcnInput
                            id={nameId} name="name" type="text" maxLength={64} autoComplete="off"
                            value={draft.name}
                            aria-label={`${labels.name} — ${label}`}
                            aria-invalid={failed ? true : undefined}
                            aria-describedby={failed ? errorId : undefined}
                            onChange={(event) =>
                              setDrafts((current) => ({
                                ...current,
                                [method.id]: { name: event.target.value, enabled: draft.enabled },
                              }))}
                            className="mt-1 min-h-11 w-full max-w-md"
                          />
                        </div>
                        <label htmlFor={enabledId} className="flex min-h-11 items-center gap-2">
                          <Checkbox
                            id={enabledId} name="enabled"
                            checked={draft.enabled}
                            aria-label={`${labels.enabled} — ${label}`}
                            onChange={(event) =>
                              setDrafts((current) => ({
                                ...current,
                                [method.id]: { name: draft.name, enabled: event.target.checked },
                              }))}
                          />
                          <span>{labels.enabled}</span>
                        </label>
                        <div>
                          <button
                            type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy !== null}
                            aria-label={`${labels.save} — ${label}`}
                          >
                            {labels.save}
                          </button>
                        </div>
                      </form>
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
