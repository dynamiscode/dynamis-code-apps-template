import { defineSettingsPage } from '../../../../../settings/types'
import { cardClass } from '../../../../../components/ui/card'
import { SettingsTabs } from '../../../../../settings/SettingsTabs'
import { factsFromWorkspace } from '../../../../../settings/facts'
import { alertVariants } from '../../../../../components/ui/alert'
import { Input as ShadcnInput } from '../../../../../components/ui/input'
import { buttonVariants } from '../../../../../components/ui/button'
import { Collapsible } from '../../../../../components/ui/collapsible'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  archiveExpenseCategory,
  createExpenseCategory,
  loadExpenseCategories,
  renameExpenseCategory,
} from '../../../../../server/expense-categories'
import type { ExpenseCategoryItem } from '../../../../../server/private-ui-types'

type Locale = 'en' | 'es'

// Legacy transaction category strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Manage expense categories', setup: 'Workspace setup', back: 'Back to transactions',
    help: 'Archived categories remain on past entries but cannot be used for new entries.',
    signedOut: 'Sign in to manage expense categories.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    name: 'Category name', create: 'Create category', creating: 'Creating category…',
    rename: 'Rename category', renaming: 'Renaming…',
    archive: 'Archive category', archiveConfirm: 'Archive this category? It will remain visible in history.',
    confirm: 'Confirm', cancel: 'Cancel', archived: 'Archived',
    saved: 'Expense category saved.',
    invalid: 'Enter a valid category name or choose an active category.',
    duplicate: 'An active expense category with this name already exists.',
    failure: 'The expense category could not be saved. Review the current list and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    none: 'No expense categories yet.',
  },
  es: {
    title: 'Administrar categorías de gastos', setup: 'Configuración del espacio de trabajo', back: 'Volver a transacciones',
    help: 'Las categorías archivadas se conservan en movimientos anteriores, pero no pueden usarse en movimientos nuevos.',
    signedOut: 'Inicia sesión para administrar las categorías de gastos.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    name: 'Nombre de categoría', create: 'Crear categoría', creating: 'Creando categoría…',
    rename: 'Renombrar categoría', renaming: 'Renombrando…',
    archive: 'Archivar categoría', archiveConfirm: '¿Archivar esta categoría? Seguirá visible en el historial.',
    confirm: 'Confirmar', cancel: 'Cancelar', archived: 'Archivada',
    saved: 'Categoría de gasto guardada.',
    invalid: 'Introduce un nombre válido o elige una categoría activa.',
    duplicate: 'Ya existe una categoría de gasto activa con este nombre.',
    failure: 'La categoría de gasto no se pudo guardar. Revisa la lista actual e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    none: 'Aún no hay categorías de gastos.',
  },
}

const rootApi = getRouteApi('__root__')

export const settings = defineSettingsPage({ id: 'expenseCategories', scope: 'transactions', path: '/workspaces/$workspaceId/settings/transactions/categories', label: { en: 'Manage expense categories', es: 'Administrar categorías de gastos' }, order: 302, gate: { feature: 'transactions', anyPermissions: ['expense_categories:read', 'expense_categories:create'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/transactions/categories')({
  head: () => ({ meta: [{ title: 'Manage expense categories' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/categories`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadExpenseCategories({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: ExpenseCategoriesPage,
})

function ExpenseCategoriesPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)

  const [newName, setNewName] = useState('')
  const [drafts, setDrafts] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [errorTarget, setErrorTarget] = useState('')
  const [saved, setSaved] = useState(false)
  const [confirmArchiveId, setConfirmArchiveId] = useState('')
  const [openOverrides, setOpenOverrides] = useState<Record<string, boolean>>({})

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const context = data.status === 'ok' ? data.context : null
  const current = rootData?.shell?.currentWorkspace
  const facts = factsFromWorkspace(current)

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
  const transactionsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/transactions`

  function showProblem(code: string | undefined, status: number, target: string) {
    setErrorTarget('')
    if (code === 'category-invalid') {
      setError(labels.invalid); setErrorTarget(target); return
    }
    if (code === 'category-duplicate') {
      setError(labels.duplicate); setErrorTarget(target); return
    }
    if (code === 'category-not-found') {
      setError(labels.invalid); setErrorTarget(target); void router.invalidate(); return
    }
    if (status === 401) { void router.invalidate(); return }
    setError(labels.failure)
  }

  function clearNotice() {
    setError(null); setErrorTarget(''); setSaved(false); setConfirmArchiveId('')
  }

  async function onCreate(event: FormEvent) {
    event.preventDefault()
    clearNotice()
    setBusy('create')
    try {
      const outcome = await createExpenseCategory({ data: { workspaceId, name: newName, csrf } })
      if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
        setNewName('')
        setSaved(true)
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, 'new')
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onRename(item: ExpenseCategoryItem) {
    clearNotice()
    setBusy(item.id)
    try {
      const outcome = await renameExpenseCategory({
        data: { workspaceId, categoryId: item.id, name: drafts[item.id] ?? item.name, csrf },
      })
      if (outcome.status === 200 && outcome.result) {
        setDrafts((current) => {
          const next = { ...current }
          delete next[item.id]
          return next
        })
        setSaved(true)
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, item.id)
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onArchive(item: ExpenseCategoryItem) {
    clearNotice()
    setBusy(item.id)
    try {
      const outcome = await archiveExpenseCategory({ data: { workspaceId, categoryId: item.id, csrf } })
      if (outcome.status === 200 && outcome.result) {
        setSaved(true)
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, item.id)
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  const failedNew = error !== null && errorTarget === 'new'
  const fieldProps = (target: string) => ({
    'aria-invalid': error !== null && errorTarget === target ? true : undefined,
    'aria-describedby': error !== null && errorTarget === target ? 'transactions-category-error' : undefined,
  })

  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-4 w-fit" href={transactionsHref}>{labels.back}</a>
      <header>
        <p className="text-sm opacity-80">{labels.setup}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>
      {current && String(current.id) === params.workspaceId ? (
        <SettingsTabs workspaceId={params.workspaceId} scope="transactions" facts={facts} navLabel={labels.title} variant="pill" />
      ) : null}
      <section className={`${cardClass} settings-panel min-w-0 p-5`} aria-labelledby="transactions-categories-heading">
        <h2 id="transactions-categories-heading" className="text-xl font-bold">{labels.title}</h2>
        <p className="mt-2">{labels.help}</p>

        {saved ? (
          <div role="status" className={alertVariants({ variant: 'success', className: 'mt-4' })}>
            <span>{labels.saved}</span>
          </div>
        ) : null}

        {error ? (
          <div ref={errorRef} id="transactions-category-error" tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}>
            <span>{error}</span>
          </div>
        ) : null}

        {context?.canCreate ? (
          <form className="mt-4 flex max-w-xl flex-col gap-3" noValidate onSubmit={(event) => void onCreate(event)}>
            <div>
              <label htmlFor="transactions-new-category" className="block font-medium">{labels.name}</label>
              <ShadcnInput
                id="transactions-new-category" name="name" type="text" maxLength={64} required autoComplete="off"
                autoFocus={failedNew}
                value={newName}
                onChange={(event) => setNewName(event.target.value)}
                {...fieldProps('new')}
                className="mt-1 min-h-11 w-full"
              />
            </div>
            <div>
              <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
                {busy === 'create' ? labels.creating : labels.create}
              </button>
            </div>
          </form>
        ) : null}

        {context?.canRead ? (
          context.categories.length === 0 ? (
            <p className="mt-4 text-sm opacity-80">{labels.none}</p>
          ) : (
            <ul className="settings-records mt-4 grid list-none gap-4 p-0">
              {context.categories.map((item) => {
                const failed = error !== null && errorTarget === item.id
                const editable = !item.archived && (context.canUpdate || context.canArchive)
                return (
                  <li key={item.id} className={`${cardClass} settings-record bg-muted px-4 py-3`}>
                    {item.archived ? (
                      <span>{item.name} ({labels.archived})</span>
                    ) : editable ? (
                      <Collapsible
                        open={openOverrides[item.id] ?? failed}
                        onOpenChange={(next) => setOpenOverrides((current) => ({ ...current, [item.id]: next }))}
                        trigger={item.name}
                        // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
                        triggerClassName="min-h-11 cursor-pointer font-normal hover:bg-transparent [&>svg:last-child]:hidden"
                      >
                        <form className="mt-3 flex max-w-xl flex-col gap-3"
                          noValidate
                          onSubmit={(event) => { event.preventDefault(); void onRename(item) }}
                        >
                          <input type="hidden" name="id" value={item.id} />
                          <div>
                            <label htmlFor={`transactions-category-${item.id}`} className="block font-medium">
                              {labels.name}: {item.name}
                            </label>
                            <ShadcnInput
                              id={`transactions-category-${item.id}`} name="name" type="text" maxLength={64} required autoComplete="off"
                              autoFocus={failed}
                              value={drafts[item.id] ?? item.name}
                              onChange={(event) => setDrafts((current) => ({ ...current, [item.id]: event.target.value }))}
                              {...fieldProps(item.id)}
                              className="mt-1 min-h-11 w-full"
                            />
                          </div>
                          <div className="flex flex-wrap gap-3">
                            {context.canUpdate ? (
                              <button
                                type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy !== null}
                                aria-label={`${labels.rename}: ${item.name}`}
                              >
                                {busy === item.id ? labels.renaming : labels.rename}
                              </button>
                            ) : null}
                            {context.canArchive ? (
                              <button
                                type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy !== null}
                                aria-label={`${labels.archive}: ${item.name}`}
                                aria-expanded={confirmArchiveId === item.id}
                                onClick={() => setConfirmArchiveId(confirmArchiveId === item.id ? '' : item.id)}
                              >
                                {labels.archive}
                              </button>
                            ) : null}
                          </div>
                          {confirmArchiveId === item.id && context.canArchive ? (
                            <div role="alert" className={alertVariants({ variant: 'warning', className: 'outline-none' })}>
                              <span>{labels.archiveConfirm}</span>
                              <button type="button" className={buttonVariants({ variant: 'destructive', className: 'min-h-11' })} disabled={busy !== null} onClick={() => void onArchive(item)}>
                                {labels.confirm}
                              </button>
                              <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} onClick={() => setConfirmArchiveId('')}>
                                {labels.cancel}
                              </button>
                            </div>
                          ) : null}
                        </form>
                      </Collapsible>

                    ) : (
                      <span>{item.name}</span>
                    )}
                  </li>
                )
              })}
            </ul>
          )
        ) : null}
      </section>
    </div>
  )
}
