import { defineSettingsPage } from '../../../../../settings/types'
import { Alert } from '../../../../../components/ui/alert'
import { Button } from '../../../../../components/ui/button'
import { Collapsible } from '../../../../../components/ui/collapsible'
import { applyProblem, busyFormOptions, useAppForm } from '../../../../../lib/app-form'
import { parseRouteId } from '../../../../../lib/route-id'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { Link, createFileRoute, getRouteApi } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../../lib/route-boundaries'
import { goToLogin, throwSignedOut } from '../../../../../lib/auth-redirects'
import { withCommonLabels, type Locale, useLabels } from '../../../../../lib/locale'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import {
  archiveExpenseCategory,
  checkExpenseCategory,
  createExpenseCategory,
  expenseCategoriesOptions,
  type ExpenseCategoriesView,
  renameExpenseCategory,
} from '../../../../../server/expense-categories'
import {pageStackClass} from '../../../../../lib/table-classes'
import { PageHeader } from '../../../../../components/PageHeader'
import { panelVariants } from '../../../../../components/ui/panel'
import type { ExpenseCategoryItem } from '../../../../../server/private-ui-types'
import { SettingsTabs } from '../../../../../settings/SettingsTabs'
import { factsFromWorkspace } from '../../../../../settings/facts'


// Legacy transaction category strings, kept word for word in both locales.
const LABELS = withCommonLabels({
    title: 'Manage expense categories', back: 'Back to transactions',
    moneyNav: 'Money', settingsTab: 'Transaction settings', categoriesTab: 'Expense categories', paymentMethodsTab: 'Payment methods',
    help: 'Archived categories remain on past entries but cannot be used for new entries.',
    search: 'Search categories', noMatches: 'No matching categories.',
    signedOut: 'Sign in to manage expense categories.',
    name: 'Category name', create: 'Create category', creating: 'Creating category…',
    rename: 'Rename category', renaming: 'Renaming…',
    archive: 'Archive category', archiveConfirm: 'Archive this category? It will remain visible in history.',
    confirm: 'Confirm', cancel: 'Cancel', archived: 'Archived',
    saved: 'Expense category saved.',
    invalid: 'Enter a valid category name or choose an active category.',
    duplicate: 'An active expense category with this name already exists.',
    failure: 'The expense category could not be saved. Review the current list and try again.',
    unknown: 'Result unknown. Reload and check the list before making another change.', reload: 'Reload list',
    checkFields: 'Check the highlighted fields, then try again.',
    none: 'No expense categories yet.',
}, {
    title: 'Administrar categorías de gastos', back: 'Volver a transacciones',
    moneyNav: 'Dinero', settingsTab: 'Configuración de transacciones', categoriesTab: 'Categorías de gastos', paymentMethodsTab: 'Métodos de pago',
    help: 'Las categorías archivadas se conservan en movimientos anteriores, pero no pueden usarse en movimientos nuevos.',
    search: 'Buscar categorías', noMatches: 'No hay categorías que coincidan.',
    signedOut: 'Inicia sesión para administrar las categorías de gastos.',
    name: 'Nombre de categoría', create: 'Crear categoría', creating: 'Creando categoría…',
    rename: 'Renombrar categoría', renaming: 'Renombrando…',
    archive: 'Archivar categoría', archiveConfirm: '¿Archivar esta categoría? Seguirá visible en el historial.',
    confirm: 'Confirmar', cancel: 'Cancelar', archived: 'Archivada',
    saved: 'Categoría de gasto guardada.',
    invalid: 'Introduce un nombre válido o elige una categoría activa.',
    duplicate: 'Ya existe una categoría de gasto activa con este nombre.',
    failure: 'La categoría de gasto no se pudo guardar. Revisa la lista actual e inténtalo de nuevo.',
    unknown: 'Resultado desconocido. Recarga y verifica la lista antes de hacer otro cambio.', reload: 'Recargar lista',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    none: 'Aún no hay categorías de gastos.',
  })



const rootApi = getRouteApi('__root__')

export const settings = defineSettingsPage({ id: 'expenseCategories', scope: 'transactions', path: '/workspaces/$workspaceId/settings/transactions/categories', label: { en: 'Manage expense categories', es: 'Administrar categorías de gastos' }, order: 302, gate: { feature: 'transactions', anyPermissions: ['expense_categories:read', 'expense_categories:create'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/transactions/categories')({
  head: () => ({ meta: [{ title: 'Manage expense categories' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/categories`
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: expense categories are critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Signed-out redirect preserved exactly, now on the
    // prefetched result.
    const result = await context.queryClient.query(expenseCategoriesOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: ExpenseCategoriesPage,
})



function ExpenseCategoriesPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids render via
  // ExpenseCategoriesContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <ExpenseCategoriesContent key={routeWorkspaceId} workspaceIdNum={routeWorkspaceId} loaderData={loaderData} />
}

function ExpenseCategoriesContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: ExpenseCategoriesView }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so SSR dehydrated entry /
  // client-nav loader await resolve synchronously at commit; any cold
  // suspend is covered by pendingComponent inside the shell. 'signed-out'
  // cannot arrive from the loader (it redirects), so a refetch returning
  // it keeps the loader-provided view, as before.
  const { data: queryData } = useSuspenseQuery(expenseCategoriesOptions({ workspaceId: workspaceIdNum }))
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const labels = useLabels(LABELS)
  const current = rootApi.useLoaderData()?.shell?.currentWorkspace
  const facts = factsFromWorkspace(current)
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)

  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [errorTarget, setErrorTarget] = useState('')
  const [saved, setSaved] = useState(false)
  const permissions = getRouteApi('__root__').useLoaderData()?.shell?.currentWorkspace?.permissions ?? []
  const blocked = error === labels.unknown || error === labels.deniedBody
  const [confirmArchiveId, setConfirmArchiveId] = useState('')
  const [openOverrides, setOpenOverrides] = useState<Record<string, boolean>>({})
  const [query, setQuery] = useState('')
  const context = data.status === 'ok' ? data : null
  const matches = context?.categories.filter(item => item.name.toLowerCase().includes(query.trim().toLowerCase())) ?? []
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  const createOptions = busyFormOptions({
    busyKey: 'create', setBusy,
    defaultValues: { name: '' },
    onSubmit: async (value) => {
      clearNotice()
      try {
        const outcome = await createExpenseCategory({ data: { workspaceId, name: value.name, csrf } })
        if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
          createForm.setFieldValue('name', '')
          setQuery('')
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['expense-categories', { workspaceId }] })
        } else if (outcome.problem) {
          setErrorTarget('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'category-invalid': labels.invalid,
              'category-duplicate': labels.duplicate,
              'category-not-found': labels.invalid,
            },
            fallback: outcome.status === 403 ? labels.deniedBody : outcome.status >= 500 ? labels.unknown : labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/categories`),
            onMatch: ({ code }) => {
              if (code === 'category-invalid' || code === 'category-duplicate' || code === 'category-not-found') setErrorTarget('new')
              if (code === 'category-not-found') void queryClient.invalidateQueries({ queryKey: ['expense-categories', { workspaceId }] })
            },
          })
        } else {
          setError(outcome.status === 403 ? labels.deniedBody : labels.unknown)
        }
      } catch {
        setError(labels.unknown)
      }
    },
  })
  // Let submit revalidate the name even when the availability check is still pending.
  const createForm = useAppForm({ ...createOptions, canSubmitWhenInvalid: true })
  const savingCreate = useSelector(createForm.store, (state) => state.isSubmitting)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }


  function clearNotice() {
    setError(null); setErrorTarget(''); setSaved(false); setConfirmArchiveId('')
  }

  async function onRename(item: ExpenseCategoryItem, name: string) {
    clearNotice()
    setBusy(item.id)
    try {
      const outcome = await renameExpenseCategory({
        data: { workspaceId, categoryId: item.id, name, csrf },
      })
      if (outcome.status === 200 && outcome.result) {
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['expense-categories', { workspaceId }] })
      } else if (outcome.problem) {
        setErrorTarget('')
        applyProblem({
          problem: outcome.problem, status: outcome.status,
          codeMap: {
            'category-invalid': labels.invalid,
            'category-duplicate': labels.duplicate,
            'category-not-found': labels.invalid,
          },
          fallback: outcome.status === 403 ? labels.deniedBody : outcome.status >= 500 ? labels.unknown : labels.failure, setError,
          on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/categories`),
          onMatch: ({ code }) => {
            if (code === 'category-invalid' || code === 'category-duplicate' || code === 'category-not-found') setErrorTarget(item.id)
            if (code === 'category-not-found') void queryClient.invalidateQueries({ queryKey: ['expense-categories', { workspaceId }] })
          },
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

  async function onArchive(item: ExpenseCategoryItem) {
    clearNotice()
    setBusy(item.id)
    try {
      const outcome = await archiveExpenseCategory({ data: { workspaceId, categoryId: item.id, csrf } })
      if (outcome.status === 200 && outcome.result) {
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['expense-categories', { workspaceId }] })
      } else if (outcome.problem) {
        setErrorTarget('')
        applyProblem({
          problem: outcome.problem, status: outcome.status,
          codeMap: {
            'category-invalid': labels.invalid,
            'category-duplicate': labels.duplicate,
            'category-not-found': labels.invalid,
          },
          fallback: outcome.status === 403 ? labels.deniedBody : outcome.status >= 500 ? labels.unknown : labels.failure, setError,
          on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/transactions/categories`),
          onMatch: ({ code }) => {
            if (code === 'category-invalid' || code === 'category-duplicate' || code === 'category-not-found') setErrorTarget(item.id)
            if (code === 'category-not-found') void queryClient.invalidateQueries({ queryKey: ['expense-categories', { workspaceId }] })
          },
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

  const failedNew = error !== null && errorTarget === 'new'

  return (
    <div className={pageStackClass}>
      <Link className="cursor-pointer underline w-fit" to="/workspaces/$workspaceId/transactions" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link>
      <SettingsTabs workspaceId={params.workspaceId} scope="transactions" facts={facts} navLabel={labels.moneyNav} variant="pill" />
      <PageHeader title={labels.title} />
      <section className={panelVariants({ className: 'min-w-0' })} aria-label={labels.categoriesTab}>
        <p className="mt-2">{labels.help}</p>

        {saved ? (
          <Alert role="status" variant="success" className="mt-4">
            <span>{labels.saved}</span>
          </Alert>
        ) : null}

        {error ? (
          <Alert ref={errorRef} id="transactions-category-error" tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
            <span>{error}</span>
            {blocked && <a className="underline" href={`/workspaces/${workspaceId}/settings/transactions/categories`}>{labels.reload}</a>}
          </Alert>
        ) : null}

        {context?.canCreate && !blocked ? (
          <form className="mt-4 flex max-w-xl flex-col" noValidate aria-busy={savingCreate} onSubmit={(event) => {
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
                      const result = await checkExpenseCategory({ data: { workspaceId, name, csrf } })
                      if (signal.aborted) return undefined
                      return result.available === false ? labels.duplicate : undefined
                    } catch {
                      return undefined
                    }
                  },
                  onBlurAsync: async ({ value, signal }) => {
                    const name = value.trim()
                    if (!name || !csrf || signal.aborted) return undefined
                    try {
                      const result = await checkExpenseCategory({ data: { workspaceId, name, csrf } })
                      if (signal.aborted) return undefined
                      return result.available === false ? labels.duplicate : undefined
                    } catch {
                      return undefined
                    }
                  },
                }}
              >
                {(field) => (
                  <field.TextField
                    id="transactions-new-category" name="name" type="text" maxLength={64} required autoComplete="off"
                    readOnly={savingCreate}
                    errorClassName="order-last mt-1 text-sm text-destructive"
                    autoFocus={failedNew}
                    label={labels.name} labelClassName="block font-medium"
                    aria-invalid={failedNew ? true : undefined}
                    aria-describedby={failedNew ? 'transactions-category-error' : undefined}
                    className="mt-1 min-h-11 w-full"
                  />
                )}
              </createForm.AppField>
            </div>
            <div className="mt-3">
              <createForm.SubmitButton className="min-h-11" disabled={busy !== null} pendingChildren={labels.creating}>
                {labels.create}
              </createForm.SubmitButton>
            </div>
          </createForm.AppForm></form>
        ) : null}

        {context?.canRead && context.categories.length > 0 && <label className="mt-4 block">{labels.search}
          <input className="block min-h-11 w-full max-w-xl rounded-md border px-3" type="search" value={query} onChange={event => setQuery(event.target.value)} />
        </label>}
        {context?.canRead ? (
          matches.length === 0 ? (
            <p role="status" className="mt-4 text-sm text-muted-foreground">{context.categories.length ? labels.noMatches : labels.none}</p>
          ) : (
            <ul className="settings-records mt-4 divide-y divide-border list-none p-0">
              {matches.map((item) => {
                const failed = error !== null && errorTarget === item.id
                const editable = !blocked && !item.archived && (context.canUpdate || context.canArchive)
                return (
                  <li key={item.id} className="settings-record flex flex-col odd:bg-muted px-4 py-3">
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
                        <CategoryEditForm
                          item={item}
                          labels={labels}
                          workspaceId={workspaceId}
                          csrf={csrf}
                          canUpdate={context.canUpdate}
                          canArchive={context.canArchive}
                          failed={failed}
                          busy={busy}
                          confirmOpen={confirmArchiveId === item.id}
                          onRename={(name) => onRename(item, name)}
                          onArchive={() => onArchive(item)}
                          onToggleConfirm={() => setConfirmArchiveId(confirmArchiveId === item.id ? '' : item.id)}
                          onCancelConfirm={() => setConfirmArchiveId('')}
                        />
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

function CategoryEditForm({
  item, labels, workspaceId, csrf, canUpdate, canArchive, failed, busy, confirmOpen, onRename, onArchive, onToggleConfirm, onCancelConfirm,
}: {
  item: ExpenseCategoryItem
  labels: (typeof LABELS)[Locale]
  workspaceId: number
  csrf: string
  canUpdate: boolean
  canArchive: boolean
  failed: boolean
  busy: string | null
  confirmOpen: boolean
  onRename: (name: string) => Promise<void>
  onArchive: () => Promise<void>
  onToggleConfirm: () => void
  onCancelConfirm: () => void
}) {
  const form = useAppForm({
    defaultValues: { name: item.name },
    onSubmit: async ({ value }) => { await onRename(value.name) },
  })
  const saving = useSelector(form.store, (state) => state.isSubmitting)
  return (
    <form className="mt-3 flex max-w-xl flex-col gap-3"
      noValidate
      aria-busy={saving}
      onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
    ><form.AppForm>
      <input type="hidden" name="id" value={item.id} />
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
                const result = await checkExpenseCategory({ data: { workspaceId, name, categoryId: item.id, csrf } })
                if (signal.aborted) return undefined
                return result.available === false ? labels.duplicate : undefined
              } catch {
                return undefined
              }
            },
            onBlurAsync: async ({ value, signal }) => {
              const name = value.trim()
              if (!name || !csrf || signal.aborted) return undefined
              try {
                const result = await checkExpenseCategory({ data: { workspaceId, name, categoryId: item.id, csrf } })
                if (signal.aborted) return undefined
                return result.available === false ? labels.duplicate : undefined
              } catch {
                return undefined
              }
            },
          }}
        >
          {(field) => (
            <field.TextField
              id={`transactions-category-${item.id}`} name="name" type="text" maxLength={64} required autoComplete="off"
              autoFocus={failed}
              label={`${labels.name}: ${item.name}`} labelClassName="block font-medium"
              aria-invalid={failed ? true : undefined}
              aria-describedby={failed ? 'transactions-category-error' : undefined}
              className="mt-1 min-h-11 w-full"
            />
          )}
        </form.AppField>
      </div>
      <div className="flex flex-wrap gap-3">
        {canUpdate ? (
          <form.SubmitButton
            variant="outline" className="min-h-11" disabled={busy !== null}
            aria-label={`${labels.rename}: ${item.name}`}
            pendingChildren={labels.renaming}
          >
            {labels.rename}
          </form.SubmitButton>
        ) : null}
        {canArchive ? (
          <Button
            type="button" variant="outline" className="min-h-11" disabled={busy !== null}
            aria-label={`${labels.archive}: ${item.name}`}
            aria-expanded={confirmOpen}
            onClick={onToggleConfirm}
          >
            {labels.archive}
          </Button>
        ) : null}
      </div>
      {confirmOpen && canArchive ? (
        <Alert role="alert" variant="warning" className="outline-none">
          <span>{labels.archiveConfirm}</span>
          <Button type="button" variant="destructive" className="min-h-11" disabled={busy !== null} onClick={() => void onArchive()}>
            {labels.confirm}
          </Button>
          <Button type="button" variant="outline" className="min-h-11" onClick={onCancelConfirm}>
            {labels.cancel}
          </Button>
        </Alert>
      ) : null}
    </form.AppForm></form>
  )
}
