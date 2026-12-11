import { NativeSelect } from '../../../components/ui/native-select'
import { badgeVariants } from '../../../components/ui/badge'
import { alertVariants } from '../../../components/ui/alert'
import { useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  createWorkspaceTransaction,
  loadWorkspaceTransactions,
  updateWorkspaceTransactionField,
  voidWorkspaceTransaction,
} from '../../../server/workspace-transactions'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../server/list-views'
import type {
  CreateTransactionRequest,
  ListViewsContext,
  TransactionEntry,
  TransactionMethod,
} from '../../../server/private-ui-types'
import { ListViewSwitcher } from '../../../components/ListViewSwitcher'
import { buttonVariants } from '../../../components/ui/button'
import { Input } from '../../../components/ui/input'
import { handleTransactionForm } from '../../../server/transaction-form'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Transactions',
    signedOut: 'You are signed out.',
    home: 'Go home',
    denied: 'Transactions are not available.',
    deniedBody: 'You do not have permission to record or view transactions in this workspace.',
    search: 'Search entries',
    filters: 'Filters',
    applyFilters: 'Apply filters',
    clearFilters: 'Clear filters',
    direction: 'Transaction type',
    all: 'All',
    moneyIn: 'Money in',
    moneyOut: 'Money out',
    method: 'Payment method',
    chooseMethod: 'Choose a payment method',
    category: 'Expense category',
    noCategory: 'No category',
    client: 'Client',
    noClient: 'No client',
    searchClients: 'Search clients (optional)',
    entryId: 'Entry ID',
    date: 'Date',
    fromDate: 'From date',
    toDate: 'To date',
    description: 'Description',
    amount: 'Amount',
    amountDecimal: 'Currency amount',
    amountMinor: 'Whole minor units (for unsupported currency codes)',
    amountFormat: 'Amount format',
    amountHelp:
      "Enter an amount in the currency's usual units. For unsupported currency codes, choose whole minor units instead.",
    currency: 'Currency',
    note: 'Note',
    create: 'Record entry',
    entries: 'Entries',
    statusVoided: 'Voided',
    empty: 'No entries yet. Record an entry to get started.',
    filterEmpty: 'No entries match these filters on this page.',
    previous: 'Previous',
    next: 'Next',
    detailsActions: 'Details and actions',
    closeDetails: 'Close details',
    author: 'Recorded by',
    created: 'Recorded at',
    voidedAt: 'Voided at',
    voidedBy: 'Voided by',
    voidReason: 'Reason for void',
    voidEntry: 'Void entry',
    voidConfirm: 'Void this entry? Its details will remain visible.',
    refundAction: 'Refund this receipt',
    replaceAction: 'Replace this entry',
    originalReplacement: 'Replaces',
    originalRefund: 'Refund of',
    sourceEntry: 'Original entry',
    linkedRefunds: 'Linked refunds',
    saved: 'Entry recorded.',
    voidedSuccess: 'Entry voided. Its original details remain visible.',
    updated: 'The change was saved.',
    invalid: 'Check the entry details and try again.',
    amountInvalid:
      'Enter a positive amount with no more decimal places than this currency allows.',
    amountInvalidMinor: 'Enter a positive whole number of minor units.',
    confirmRequired: 'Confirm that you want to void this entry.',
    activeRefunds:
      "Void this receipt's active refunds first, then try again. Your reason is preserved below.",
    editConflict: 'This entry changed. Review the current value and retry your change.',
    editInvalid: 'The change could not be saved. Check the value and any linked entries.',
    categoryDirection: 'Remove the category or choose money out.',
    descriptionInvalid: 'Enter a description of at most 200 characters.',
    invalidCurrency: 'Choose an enabled currency for this workspace.',
    refundAccess:
      'You need unrestricted transaction read access to create or correct a refund. Ask a workspace administrator for access.',
    updateField: 'Update',
    currentValue: 'Current value',
    methodCash: 'Cash',
    methodCard: 'Card',
    methodCheck: 'Check',
    methodTransfer: 'Transfer',
    createOnlyNote: 'You can record entries, but you cannot view the entry list.',
    correctionRefundOf: 'Refund of',
    correctionReplaces: 'Replaces',
    clearCorrection: 'Clear correction',
    details: 'Details',
    sortBy: 'sort',
  },
  es: {
    title: 'Transacciones',
    signedOut: 'Has cerrado sesión.',
    home: 'Ir al inicio',
    denied: 'Las transacciones no están disponibles.',
    deniedBody: 'No tienes permiso para registrar o ver transacciones en este espacio de trabajo.',
    search: 'Buscar movimientos',
    filters: 'Filtros',
    applyFilters: 'Aplicar filtros',
    clearFilters: 'Borrar filtros',
    direction: 'Tipo de movimiento',
    all: 'Todos',
    moneyIn: 'Entrada de dinero',
    moneyOut: 'Salida de dinero',
    method: 'Método de pago',
    chooseMethod: 'Elige un método de pago',
    category: 'Categoría de gasto',
    noCategory: 'Sin categoría',
    client: 'Cliente',
    noClient: 'Sin cliente',
    searchClients: 'Buscar clientes (opcional)',
    entryId: 'ID de movimiento',
    date: 'Fecha',
    fromDate: 'Desde la fecha',
    toDate: 'Hasta la fecha',
    description: 'Descripción',
    amount: 'Importe',
    amountDecimal: 'Importe en la moneda',
    amountMinor: 'Unidades menores enteras (para códigos de moneda no admitidos)',
    amountFormat: 'Formato del importe',
    amountHelp:
      'Introduce el importe en las unidades habituales de la moneda. Para códigos no admitidos, elige unidades menores enteras.',
    currency: 'Moneda',
    note: 'Nota',
    create: 'Registrar movimiento',
    entries: 'Movimientos',
    statusVoided: 'Anulado',
    empty: 'Aún no hay movimientos. Registra uno para comenzar.',
    filterEmpty: 'No hay movimientos que coincidan con estos filtros en esta página.',
    previous: 'Anterior',
    next: 'Siguiente',
    detailsActions: 'Detalles y acciones',
    closeDetails: 'Cerrar detalles',
    author: 'Registrado por',
    created: 'Fecha de registro',
    voidedAt: 'Fecha de anulación',
    voidedBy: 'Anulado por',
    voidReason: 'Motivo de anulación',
    voidEntry: 'Anular movimiento',
    voidConfirm: '¿Anular este movimiento? Sus detalles seguirán visibles.',
    refundAction: 'Reembolsar este ingreso',
    replaceAction: 'Sustituir este movimiento',
    originalReplacement: 'Sustituye a',
    originalRefund: 'Reembolso de',
    sourceEntry: 'Movimiento original',
    linkedRefunds: 'Reembolsos vinculados',
    saved: 'Movimiento registrado.',
    voidedSuccess: 'Movimiento anulado. Sus detalles originales siguen visibles.',
    updated: 'El cambio se guardó.',
    invalid: 'Revisa los datos del movimiento e inténtalo de nuevo.',
    amountInvalid:
      'Introduce un importe positivo sin superar los decimales permitidos para esta moneda.',
    amountInvalidMinor: 'Introduce un número entero positivo de unidades menores.',
    confirmRequired: 'Confirma que deseas anular este movimiento.',
    activeRefunds:
      'Anula primero los reembolsos activos de este ingreso e inténtalo de nuevo. El motivo se conserva abajo.',
    editConflict: 'Este movimiento cambió. Revisa el valor actual y vuelve a intentar el cambio.',
    editInvalid: 'No se pudo guardar el cambio. Revisa el valor y los movimientos relacionados.',
    categoryDirection: 'Quita la categoría o elige salida de dinero.',
    descriptionInvalid: 'Introduce una descripción de hasta 200 caracteres.',
    invalidCurrency: 'Elige una moneda habilitada para este espacio de trabajo.',
    refundAccess:
      'Necesitas acceso de lectura sin restricciones a los movimientos para crear o corregir un reembolso. Solicita acceso a una persona administradora del espacio de trabajo.',
    updateField: 'Actualizar',
    currentValue: 'Valor actual',
    methodCash: 'Efectivo',
    methodCard: 'Tarjeta',
    methodCheck: 'Cheque',
    methodTransfer: 'Transferencia',
    createOnlyNote: 'Puedes registrar movimientos, pero no puedes ver la lista de movimientos.',
    correctionRefundOf: 'Reembolso de',
    correctionReplaces: 'Sustituye a',
    clearCorrection: 'Quitar corrección',
    details: 'Detalles',
    sortBy: 'ordenar',
  },
}

type TransactionsSearch = {
  q?: string
  direction?: string
  payment_method?: string
  category_id?: string
  client_id?: string
  entry_id?: string
  refund_of_entry_id?: string
  from?: string
  to?: string
  sort?: string
  order?: string
  page?: number
  limit?: number
  details?: string
  client_q?: string
  client_page?: number
  saved?: string
  voided?: string
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/transactions')({
  server: { handlers: { POST: ({ request, params }) => handleTransactionForm(request, params.workspaceId) } },
  validateSearch: (search: Record<string, unknown>): TransactionsSearch => {
    const text = (value: unknown) => (typeof value === 'string' && value !== '' ? value : undefined)
    const num = (value: unknown, max: number) => {
      const n = Number(value)
      return Number.isInteger(n) && n > 0 && n <= max ? n : undefined
    }
    return {
      q: text(search.q),
      direction: text(search.direction),
      payment_method: text(search.payment_method),
      category_id: text(search.category_id),
      client_id: text(search.client_id),
      entry_id: text(search.entry_id),
      refund_of_entry_id: text(search.refund_of_entry_id),
      from: text(search.from),
      to: text(search.to),
      sort: text(search.sort),
      order: text(search.order),
      page: num(search.page, 1000000),
      limit: num(search.limit, 100),
      details: text(search.details),
      client_q: text(search.client_q),
      client_page: num(search.client_page, 1000000),
      saved: text(search.saved),
      voided: text(search.voided),
    }
  },
  loaderDeps: ({ search }: { search: TransactionsSearch }) => search,
  loader: async ({ params, deps, location }: { params: { workspaceId: string }; deps: TransactionsSearch; location: { searchStr: string } }) => {
    const workspaceId = Number(params.workspaceId)
    const page = await loadWorkspaceTransactions({
      data: {
        workspaceId,
        q: deps.q,
        direction: deps.direction,
        payment_method: deps.payment_method,
        category_id: deps.category_id,
        client_id: deps.client_id,
        entry_id: deps.entry_id,
        refund_of_entry_id: deps.refund_of_entry_id,
        from: deps.from,
        to: deps.to,
        sort: deps.sort,
        order: deps.order,
        page: deps.page,
        limit: deps.limit ?? 25,
        details: deps.details,
        client_q: deps.client_q,
        client_page: deps.client_page,
      },
    })
    const saved = page.status === 'ok' && page.transactions.mode !== 'create-only'
      ? await loadWorkspaceListViews({ data: { workspaceId, list: 'transactions' } })
      : null
    const resolved = resolveDefaultListView(saved, location.searchStr)
    if (resolved.redirectQuery) throw redirect({ href: `/workspaces/${workspaceId}/transactions?${resolved.redirectQuery}` })
    return { page, saved: resolved.result }
  },
  component: WorkspaceTransactionsPage,
})

function buildHref(
  path: string,
  search: TransactionsSearch,
  overrides: Partial<TransactionsSearch>,
): string {
  const merged: TransactionsSearch = { ...search, ...overrides }
  const params = new URLSearchParams()
  for (const key of [
    'q',
    'direction',
    'payment_method',
    'category_id',
    'client_id',
    'entry_id',
    'refund_of_entry_id',
    'from',
    'to',
    'sort',
    'order',
    'details',
    'client_q',
  ] as const) {
    const value = merged[key]
    if (value) params.set(key, value)
  }
  if (merged.page) params.set('page', String(merged.page))
  if (merged.limit) params.set('limit', String(merged.limit))
  if (merged.client_page) params.set('client_page', String(merged.client_page))
  const qs = params.toString()
  return qs ? `${path}?${qs}` : path
}

function methodLabel(labels: Record<string, string>, method: TransactionMethod): string {
  if (method.name !== method.id) return method.name
  switch (method.id) {
    case 'cash':
      return labels.methodCash
    case 'card':
      return labels.methodCard
    case 'check':
      return labels.methodCheck
    case 'transfer':
      return labels.methodTransfer
    default:
      return method.name
  }
}

type CreateDraft = {
  description: string
  direction: string
  amount: string
  amountMode: string
  currency: string
  paymentMethod: string
  occurredOn: string
  clientId: string
  categoryId: string
  note: string
  replacesEntryId: string
  refundOfEntryId: string
}

function correctionKind(entry: TransactionEntry): 'refund' | 'non_refund' {
  return entry.refundOfEntryId ? 'refund' : 'non_refund'
}

function WorkspaceTransactionsPage() {
  const search: TransactionsSearch = Route.useSearch()
  const { page: data, saved } = Route.useLoaderData()
  const router = useRouter()
  const navigate = Route.useNavigate()
  const [actionError, setActionError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const createRef = useRef<HTMLDivElement>(null)
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user?.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const [draft, setDraft] = useState<CreateDraft | null>(null)
  const [editValues, setEditValues] = useState<Record<string, string>>({})
  const [columnPrefs, setColumnPrefs] = useState<Pick<ListViewsContext, 'visible' | 'order'> | null>(
    saved?.status === 'ok' ? saved.views : null,
  )

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="text-primary underline underline-offset-4 hover:text-primary/80" href="/">
            {labels.home}
          </a>
        </p>
      </main>
    )
  }
  if (data.status !== 'ok') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const txns = data.transactions
  const csrfToken = data.csrf ?? ''
  const workspaceId = txns.workspaceId
  const basePath = `/workspaces/${workspaceId}/transactions`
  const page = txns.page
  const limit = txns.limit
  const pageCount = limit > 0 ? Math.max(1, Math.ceil(txns.total / limit)) : 1
  const columns = [
    { key: 'date', label: labels.date },
    { key: 'description', label: labels.description },
    { key: 'direction', label: labels.direction },
    { key: 'amount', label: labels.amount },
    { key: 'method', label: labels.method },
    { key: 'category', label: labels.category },
    { key: 'client', label: labels.client },
    { key: 'note', label: labels.note },
    { key: 'status', label: labels.statusVoided },
  ].filter((column) => columnPrefs?.visible?.[column.key] ?? true)
    .sort((a, b) => {
      const order = columnPrefs?.order ?? []
      const ai = order.indexOf(a.key)
      const bi = order.indexOf(b.key)
      return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi)
    })
  const methods = txns.methods
  const filterMethods = txns.filterMethods.length > 0 ? txns.filterMethods : methods
  const activeCategories = txns.categories.filter((c) => !c.archived)
  const usableCurrencies = txns.currencies.filter((c) => c.usable)
  const createOnly = txns.mode === 'create-only'
  const detail = txns.detail ?? null
  const hasFilters = Boolean(
    search.q ||
      search.direction ||
      search.payment_method ||
      search.category_id ||
      search.client_id ||
      search.entry_id ||
      search.from ||
      search.to,
  )

  const formDraft: CreateDraft = draft ?? {
    description: '',
    direction: 'in',
    amount: '',
    amountMode: 'decimal',
    currency: txns.defaultCurrency,
    paymentMethod: methods.find((m) => m.enabled)?.id ?? '',
    occurredOn: txns.today,
    clientId: '',
    categoryId: '',
    note: '',
    replacesEntryId: '',
    refundOfEntryId: '',
  }

  const problemText = (problem: { code?: string; detail?: string } | null) => {
    switch (problem?.code) {
      case 'void-confirm-required':
        return labels.confirmRequired
      case 'active-refunds':
        return labels.activeRefunds
      case 'edit-conflict':
        return labels.editConflict
      case 'refund-limit':
        return problem?.detail ?? labels.invalid
      case 'refund-access-required':
        return labels.refundAccess
      case 'transactions-denied':
        return labels.deniedBody
      case 'transaction-invalid':
        return labels.invalid
      default:
        return problem?.detail ?? labels.invalid
    }
  }

  const showError = (message: string) => {
    setActionError(message)
    setNotice(null)
    requestAnimationFrame(() => errorRef.current?.focus())
  }

  const showNotice = (message: string) => {
    setNotice(message)
    setActionError(null)
  }

  async function onCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const body: CreateTransactionRequest = {
      description: formDraft.description,
      direction: formDraft.direction as 'in' | 'out',
      amount: formDraft.amount,
      amountMode: formDraft.amountMode as 'decimal' | 'minor',
      amountLocale: txns.locale,
      currency: formDraft.currency,
      paymentMethod: formDraft.paymentMethod,
      occurredOn: formDraft.occurredOn,
      clientId: formDraft.clientId || undefined,
      categoryId: formDraft.categoryId || undefined,
      note: formDraft.note,
      replacesEntryId: formDraft.replacesEntryId || undefined,
      refundOfEntryId: formDraft.refundOfEntryId || undefined,
    }
    try {
      const result = await createWorkspaceTransaction({
        data: { workspaceId, body, csrf: csrfToken },
      })
      if (result.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(basePath)}`
        return
      }
      if (result.problem) {
        showError(problemText(result.problem))
        return
      }
      setDraft(null)
      showNotice(labels.saved)
      await router.invalidate()
    } catch {
      showError(labels.invalid)
    }
  }

  async function onVoid(event: FormEvent<HTMLFormElement>, entry: TransactionEntry) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    try {
      const result = await voidWorkspaceTransaction({
        data: {
          workspaceId,
          entryId: entry.id,
          body: {
            reason: String(form.get('reason') ?? ''),
            kind: correctionKind(entry),
            confirm: form.get('confirm_void') === 'yes',
          },
          csrf: csrfToken,
        },
      })
      if (result.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(basePath)}`
        return
      }
      if (result.problem) {
        showError(problemText(result.problem))
        return
      }
      showNotice(labels.voidedSuccess)
      await router.invalidate()
    } catch {
      showError(labels.invalid)
    }
  }

  async function onUpdateField(
    event: FormEvent<HTMLFormElement>,
    entry: TransactionEntry,
    field: string,
  ) {
    event.preventDefault()
    try {
      const result = await updateWorkspaceTransactionField({
        data: {
          workspaceId,
          entryId: entry.id,
          body: {
            version: entry.revision,
            field,
            value: editValues[`${entry.id}:${field}`] ?? '',
            locale: txns.locale,
            kind: correctionKind(entry),
          },
          csrf: csrfToken,
        },
      })
      if (result.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(basePath)}`
        return
      }
      if (result.problem) {
        showError(
          result.problem.code === 'edit-conflict' ? labels.editConflict : labels.editInvalid,
        )
        return
      }
      showNotice(labels.updated)
      await router.invalidate()
    } catch {
      showError(labels.editInvalid)
    }
  }

  function prefillRefund(entry: TransactionEntry) {
    setDraft({
      description: '',
      direction: 'out',
      amount: '',
      amountMode: 'decimal',
      currency: entry.currency,
      paymentMethod: entry.paymentMethod,
      occurredOn: txns.today,
      clientId: entry.clientId,
      categoryId: '',
      note: '',
      replacesEntryId: '',
      refundOfEntryId: entry.id,
    })
    requestAnimationFrame(() => createRef.current?.scrollIntoView({ block: 'start' }))
  }

  function prefillReplace(entry: TransactionEntry) {
    setDraft({
      description: entry.description,
      direction: entry.direction,
      amount: String(entry.amountMinor),
      amountMode: 'minor',
      currency: entry.currency,
      paymentMethod: entry.paymentMethod,
      occurredOn: txns.today,
      clientId: entry.clientId,
      categoryId: entry.categoryId,
      note: entry.note,
      replacesEntryId: entry.id,
      refundOfEntryId: entry.refundOfEntryId,
    })
    requestAnimationFrame(() => createRef.current?.scrollIntoView({ block: 'start' }))
  }

  const sortLink = (key: string) => {
    const current = search.sort ?? ''
    const order = current === key && search.order !== 'desc' ? 'desc' : 'asc'
    return buildHref(basePath, search, { sort: key, order, page: undefined })
  }

  const inputCls = 'mt-1 min-h-11 w-full'
  const selectCls = 'mt-1 min-h-11 w-full'

  const editField = (entry: TransactionEntry, field: string, label: string, current: string) => {
    const key = `${entry.id}:${field}`
    return (
      <form
        method="post"
        className="mt-2 flex flex-wrap items-end gap-2"
        onSubmit={(e) => void onUpdateField(e, entry, field)}
      >
        <input type="hidden" name="csrf" value={csrfToken} />
        <input type="hidden" name="action" value="edit" />
        <input type="hidden" name="entryId" value={entry.id} />
        <input type="hidden" name="field" value={field} />
        <input type="hidden" name="version" value={entry.revision} />
        <input type="hidden" name="kind" value={correctionKind(entry)} />
        <div>
          <label htmlFor={`edit-${key}`} className="block text-sm font-medium">
            {label}
          </label>
          <Input
            id={`edit-${key}`}
            name="value"
            className="mt-1 min-h-11 w-full sm:w-auto"
            value={editValues[key] ?? current}
            onChange={(e) => setEditValues((v) => ({ ...v, [key]: e.target.value }))}
          />
        </div>
        <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>
          {labels.updateField}
        </button>
      </form>
    )
  }

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>
      {!createOnly ? (
        <ListViewSwitcher
          workspaceId={workspaceId}
          listKey="transactions"
          csrf={data.csrf}
          initialViews={saved?.status === 'ok' ? saved.views : null}
          columnLabels={{ date: labels.date, description: labels.description, direction: labels.direction, amount: labels.amount, method: labels.method, category: labels.category, client: labels.client, note: labels.note, status: labels.statusVoided }}
          currentQuery={new URLSearchParams(
            Object.entries({
              direction: search.direction, payment_method: search.payment_method,
              category_id: search.category_id, client_id: search.client_id,
              entry_id: search.entry_id, refund_of_entry_id: search.refund_of_entry_id,
              from: search.from, to: search.to, sort: search.sort, order: search.order,
            }).filter((entry): entry is [string, string] => Boolean(entry[1])),
          ).toString()}
          currentQ={search.q}
          locale={locale}
          onColumns={setColumnPrefs}
          onApplied={(query) => {
            window.location.href = `${basePath}?${query || 'all=1'}`
          }}
        />
      ) : null}

      {createOnly ? <p className="text-sm opacity-80">{labels.createOnlyNote}</p> : null}
      {search.saved === '1' ? (
        <p role="status" className={alertVariants({ variant: 'success' })}>
          <span>{labels.saved}</span>
        </p>
      ) : null}
      {search.voided === '1' ? (
        <p role="status" className={alertVariants({ variant: 'success' })}>
          <span>{labels.voidedSuccess}</span>
        </p>
      ) : null}
      {notice ? (
        <p role="status" className={alertVariants({ variant: 'success' })}>
          <span>{notice}</span>
        </p>
      ) : null}
      {actionError ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{actionError}</span>
        </div>
      ) : null}

      {!createOnly ? (
        <section aria-labelledby="txn-filters-title" className="rounded-lg border bg-card text-card-foreground shadow-xl">
          <div className="p-6 sm:p-8">
            <h2 id="txn-filters-title" className="text-lg font-semibold">
              {labels.filters}
            </h2>
            <form method="get" action={basePath} className="flex flex-col gap-4">
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                <div>
                  <label htmlFor="txn-search" className="block font-medium">
                    {labels.search}
                  </label>
                  <Input
                    id="txn-search"
                    name="q"
                    type="search"
                    defaultValue={search.q ?? ''}
                    className="mt-1 min-h-11 w-full"
                  />
                </div>
                <div>
                  <label htmlFor="txn-direction" className="block font-medium">
                    {labels.direction}
                  </label>
                  <NativeSelect
                    id="txn-direction"
                    name="direction"
                    defaultValue={search.direction ?? ''}
                    className={selectCls}
                  >
                    <option value="">{labels.all}</option>
                    <option value="in">{labels.moneyIn}</option>
                    <option value="out">{labels.moneyOut}</option>
                  </NativeSelect>
                </div>
                <div>
                  <label htmlFor="txn-method" className="block font-medium">
                    {labels.method}
                  </label>
                  <NativeSelect
                    id="txn-method"
                    name="payment_method"
                    defaultValue={search.payment_method ?? ''}
                    className={selectCls}
                  >
                    <option value="">{labels.all}</option>
                    {filterMethods.map((m) => (
                      <option key={m.id} value={m.id}>
                        {methodLabel(labels, m)}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
                <div>
                  <label htmlFor="txn-category" className="block font-medium">
                    {labels.category}
                  </label>
                  <NativeSelect
                    id="txn-category"
                    name="category_id"
                    defaultValue={search.category_id ?? ''}
                    className={selectCls}
                  >
                    <option value="">{labels.all}</option>
                    {txns.categories.map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
                <div>
                  <label htmlFor="txn-client-filter" className="block font-medium">
                    {labels.client}
                  </label>
                  <NativeSelect
                    id="txn-client-filter"
                    name="client_id"
                    defaultValue={search.client_id ?? ''}
                    className={selectCls}
                  >
                    <option value="">{labels.all}</option>
                    {txns.clientOptions.map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
                <div>
                  <label htmlFor="txn-entry-id" className="block font-medium">
                    {labels.entryId}
                  </label>
                  <Input
                    id="txn-entry-id"
                    name="entry_id"
                    type="text"
                    defaultValue={search.entry_id ?? ''}
                    className={inputCls}
                  />
                </div>
                <div>
                  <label htmlFor="txn-from" className="block font-medium">
                    {labels.fromDate}
                  </label>
                  <Input
                    id="txn-from"
                    name="from"
                    type="date"
                    defaultValue={search.from ?? ''}
                    className={inputCls}
                  />
                </div>
                <div>
                  <label htmlFor="txn-to" className="block font-medium">
                    {labels.toDate}
                  </label>
                  <Input
                    id="txn-to"
                    name="to"
                    type="date"
                    defaultValue={search.to ?? ''}
                    className={inputCls}
                  />
                </div>
              </div>
              {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
              {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
              {search.limit ? <input type="hidden" name="limit" value={String(search.limit)} /> : null}
              <div className="flex flex-wrap items-center gap-4">
                <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11 w-full sm:w-auto' })}>
                  {labels.applyFilters}
                </button>
                {hasFilters ? (
                  <a
                    className="text-primary underline underline-offset-4 hover:text-primary/80 min-h-11 content-center"
                    href={buildHref(basePath, search, {
                      q: undefined,
                      direction: undefined,
                      payment_method: undefined,
                      category_id: undefined,
                      client_id: undefined,
                      entry_id: undefined,
                      refund_of_entry_id: undefined,
                      from: undefined,
                      to: undefined,
                      page: undefined,
                      details: undefined,
                    })}
                  >
                    {labels.clearFilters}
                  </a>
                ) : null}
              </div>
            </form>
          </div>
        </section>
      ) : null}

      {!createOnly ? (
        <section aria-labelledby="txn-entries-title">
          <h2 id="txn-entries-title" className="text-lg font-semibold">
            {labels.entries}
          </h2>
          <p role="status" className="mt-1 text-sm opacity-80">
            {txns.total}
          </p>
          {txns.entries.length === 0 ? (
            <p className="mt-3 text-sm opacity-80">
              {hasFilters ? labels.filterEmpty : labels.empty}
            </p>
          ) : (
            <div className="mt-3 overflow-x-auto rounded-lg">
              <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border">
                <thead>
                  <tr>
                    {columns.map((column) => (
                      <th key={column.key}>
                        {column.key === 'description' ? column.label : (
                          <a href={sortLink(column.key)} aria-label={`${column.label} ${labels.sortBy}`}>
                            {column.label}
                          </a>
                        )}
                      </th>
                    ))}
                    <th>{labels.detailsActions}</th>
                  </tr>
                </thead>
                <tbody>
                  {txns.entries.map((entry) => (
                    <tr key={entry.id}>
                      {columns.map((column) => (
                        <td key={column.key}>
                          {column.key === 'date' ? entry.occurredOn
                            : column.key === 'description' ? entry.description
                              : column.key === 'direction' ? (entry.direction === 'in' ? labels.moneyIn : labels.moneyOut)
                                : column.key === 'amount' ? entry.amountFormatted
                                  : column.key === 'method' ? (entry.paymentMethodName || entry.paymentMethod)
                                    : column.key === 'category' ? entry.categoryName
                                      : column.key === 'client' ? entry.clientName
                                        : column.key === 'note' ? entry.note
                                          : entry.voidedAt ? <span className={badgeVariants({ variant: 'outline' })}>{labels.statusVoided}</span> : null}
                        </td>
                      ))}
                      <td>
                        <a
                          className="text-primary underline underline-offset-4 hover:text-primary/80"
                          href={buildHref(basePath, search, { details: entry.id })}
                        >
                          {labels.details}
                        </a>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {pageCount > 1 ? (
            <nav aria-label={labels.title} className="mt-4 flex flex-wrap items-center gap-4">
              {page > 1 ? (
                <a
                  className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                  href={buildHref(basePath, search, { page: page - 1, details: undefined })}
                >
                  {labels.previous}
                </a>
              ) : null}
              <span className="text-sm">
                {page} / {pageCount}
              </span>
              {page < pageCount ? (
                <a
                  className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                  href={buildHref(basePath, search, { page: page + 1, details: undefined })}
                >
                  {labels.next}
                </a>
              ) : null}
            </nav>
          ) : null}
        </section>
      ) : null}

      {detail && !createOnly ? (
        <section
          aria-labelledby="txn-detail-title"
          className="rounded-lg border bg-card text-card-foreground shadow-xl"
          id="transactions-entry-details"
        >
          <div className="p-6 sm:p-8">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <h2 id="txn-detail-title" className="text-lg font-semibold">
                {labels.detailsActions}
              </h2>
              <a
                className="text-primary underline underline-offset-4 hover:text-primary/80 min-h-11 content-center"
                href={buildHref(basePath, search, { details: undefined })}
              >
                {labels.closeDetails}
              </a>
            </div>
            <dl className="grid gap-2 sm:grid-cols-2">
              <div>
                <dt className="text-sm font-medium">{labels.description}</dt>
                <dd>{detail.description || '—'}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.date}</dt>
                <dd>{detail.occurredOn}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.direction}</dt>
                <dd>{detail.direction === 'in' ? labels.moneyIn : labels.moneyOut}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.amount}</dt>
                <dd>{detail.amountFormatted}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.method}</dt>
                <dd>{detail.paymentMethodName || detail.paymentMethod}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.category}</dt>
                <dd>{detail.categoryName || labels.noCategory}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.client}</dt>
                <dd>{detail.clientName || labels.noClient}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.note}</dt>
                <dd>{detail.note || '—'}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.author}</dt>
                <dd>{detail.authorName}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.created}</dt>
                <dd>{detail.createdAt}</dd>
              </div>
              {detail.voidedAt ? (
                <>
                  <div>
                    <dt className="text-sm font-medium">{labels.statusVoided}</dt>
                    <dd>
                      {labels.voidedAt}: {detail.voidedAt}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-sm font-medium">{labels.voidedBy}</dt>
                    <dd>{detail.voiderName}</dd>
                  </div>
                  <div>
                    <dt className="text-sm font-medium">{labels.voidReason}</dt>
                    <dd>{detail.voidReason}</dd>
                  </div>
                </>
              ) : null}
              {detail.refundCount > 0 ? (
                <div>
                  <dt className="text-sm font-medium">{labels.linkedRefunds}</dt>
                  <dd>{detail.refundCount}</dd>
                </div>
              ) : null}
            </dl>
            {txns.detailSource ? (
              <p className="mt-3 text-sm">
                {detail.replacesEntryId ? labels.originalReplacement : labels.originalRefund}:{' '}
                <a
                  className="text-primary underline underline-offset-4 hover:text-primary/80"
                  href={buildHref(basePath, search, { details: txns.detailSource.id })}
                >
                  {txns.detailSource.description || txns.detailSource.id}
                </a>{' '}
                ({txns.detailSource.amountFormatted})
              </p>
            ) : null}

            <div className="mt-4 flex flex-col gap-4">
              {txns.canCreate && detail.direction === 'in' && !detail.voidedAt ? (
                <form method="post" action={basePath} onSubmit={(event) => { event.preventDefault(); prefillRefund(detail) }}>
                  <input type="hidden" name="csrf" value={csrfToken} />
                  <input type="hidden" name="action" value="refund" />
                  <input type="hidden" name="entryId" value={detail.id} />
                  <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>{labels.refundAction}</button>
                </form>
              ) : null}
              {txns.canCreate && detail.voidedAt ? (
                <form method="post" action={basePath} onSubmit={(event) => { event.preventDefault(); prefillReplace(detail) }}>
                  <input type="hidden" name="csrf" value={csrfToken} />
                  <input type="hidden" name="action" value="replace" />
                  <input type="hidden" name="entryId" value={detail.id} />
                  <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>{labels.replaceAction}</button>
                </form>
              ) : null}

              {detail.canUpdate && !detail.voidedAt ? (
                <div>
                  <h3 className="font-medium">{labels.currentValue}</h3>
                  {editField(detail, 'description', labels.description, detail.description)}
                  {editField(detail, 'amount', labels.amount, '')}
                  {editField(detail, 'note', labels.note, detail.note)}
                  {editField(detail, 'occurred_on', labels.date, detail.occurredOn)}
                </div>
              ) : null}

              {detail.canVoid && !detail.voidedAt ? (
                <form method="post" onSubmit={(e) => void onVoid(e, detail)}>
                  <input type="hidden" name="csrf" value={csrfToken} />
                  <input type="hidden" name="action" value="void" />
                  <input type="hidden" name="entryId" value={detail.id} />
                  <input type="hidden" name="kind" value={correctionKind(detail)} />
                  <p className="text-sm opacity-80">{labels.voidConfirm}</p>
                  <label htmlFor={`void-reason-${detail.id}`} className="mt-2 block font-medium">
                    {labels.voidReason}
                  </label>
                  <Input
                    id={`void-reason-${detail.id}`}
                    name="reason"
                    type="text"
                    className="mt-1 min-h-11 w-full max-w-md"
                  />
                  <label className="mt-3 flex min-h-11 items-center gap-2">
                    <input type="checkbox" name="confirm_void" value="yes" required className="size-4 accent-primary" />
                    <span>{labels.voidConfirm}</span>
                  </label>
                  <button type="submit" className={buttonVariants({ variant: 'destructive', className: 'mt-2 min-h-11 w-full sm:w-auto' })}>
                    {labels.voidEntry}
                  </button>
                </form>
              ) : null}
            </div>
          </div>
        </section>
      ) : null}

      {txns.canCreate ? (
        <div ref={createRef} className="rounded-lg border bg-card text-card-foreground shadow-xl">
          <div className="p-6 sm:p-8">
            <h2 className="text-lg font-semibold">{labels.create}</h2>
            {formDraft.refundOfEntryId ? (
              <p role="status" className="text-sm">
                {labels.correctionRefundOf}: {formDraft.refundOfEntryId}{' '}
                <button
                  type="button"
                  className="text-primary underline underline-offset-4 hover:text-primary/80"
                  onClick={() =>
                    setDraft({ ...formDraft, refundOfEntryId: '', replacesEntryId: '' })
                  }
                >
                  {labels.clearCorrection}
                </button>
              </p>
            ) : null}
            {formDraft.replacesEntryId ? (
              <p role="status" className="text-sm">
                {labels.correctionReplaces}: {formDraft.replacesEntryId}{' '}
                <button
                  type="button"
                  className="text-primary underline underline-offset-4 hover:text-primary/80"
                  onClick={() =>
                    setDraft({ ...formDraft, refundOfEntryId: '', replacesEntryId: '' })
                  }
                >
                  {labels.clearCorrection}
                </button>
              </p>
            ) : null}
            <form method="post" action={basePath} onSubmit={(e) => void onCreate(e)} className="grid gap-4 sm:grid-cols-2">
              <input type="hidden" name="csrf" value={csrfToken} />
              <input type="hidden" name="replacesEntryId" value={formDraft.replacesEntryId} />
              <input type="hidden" name="refundOfEntryId" value={formDraft.refundOfEntryId} />
              <div>
                <label htmlFor="create-description" className="block font-medium">
                  {labels.description}
                </label>
                <Input
                  id="create-description"
                  name="description"
                  required
                  value={formDraft.description}
                  onChange={(e) => setDraft({ ...formDraft, description: e.target.value })}
                  className={inputCls}
                />
              </div>
              <div>
                <label htmlFor="create-direction" className="block font-medium">
                  {labels.direction}
                </label>
                <NativeSelect
                  id="create-direction"
                  name="direction"
                  required
                  value={formDraft.direction}
                  onChange={(e) => setDraft({ ...formDraft, direction: e.target.value })}
                  className={selectCls}
                >
                  <option value="in">{labels.moneyIn}</option>
                  <option value="out">{labels.moneyOut}</option>
                </NativeSelect>
              </div>
              <div>
                <label htmlFor="create-amount" className="block font-medium">
                  {formDraft.amountMode === 'minor' ? labels.amountMinor : labels.amountDecimal}
                </label>
                <Input
                  id="create-amount"
                  name="amount"
                  required
                  inputMode="decimal"
                  value={formDraft.amount}
                  onChange={(e) => setDraft({ ...formDraft, amount: e.target.value })}
                  className={inputCls}
                />
                <p className="mt-1 text-sm opacity-80">{labels.amountHelp}</p>
              </div>
              <div>
                <label htmlFor="create-amount-mode" className="block font-medium">
                  {labels.amountFormat}
                </label>
                <NativeSelect
                  id="create-amount-mode"
                  name="amountMode"
                  value={formDraft.amountMode}
                  onChange={(e) => setDraft({ ...formDraft, amountMode: e.target.value })}
                  className={selectCls}
                >
                  <option value="decimal">{labels.amountDecimal}</option>
                  <option value="minor">{labels.amountMinor}</option>
                </NativeSelect>
              </div>
              <div>
                <label htmlFor="create-currency" className="block font-medium">
                  {labels.currency}
                </label>
                <NativeSelect
                  id="create-currency"
                  name="currency"
                  required
                  value={formDraft.currency}
                  onChange={(e) => setDraft({ ...formDraft, currency: e.target.value })}
                  className={selectCls}
                >
                  {usableCurrencies.map((c) => (
                    <option key={c.code} value={c.code}>
                      {c.code}
                    </option>
                  ))}
                </NativeSelect>
              </div>
              <div>
                <label htmlFor="create-method" className="block font-medium">
                  {labels.method}
                </label>
                <NativeSelect
                  id="create-method"
                  name="paymentMethod"
                  required
                  value={formDraft.paymentMethod}
                  onChange={(e) => setDraft({ ...formDraft, paymentMethod: e.target.value })}
                  className={selectCls}
                >
                  <option value="">{labels.chooseMethod}</option>
                  {methods
                    .filter((m) => m.enabled)
                    .map((m) => (
                      <option key={m.id} value={m.id}>
                        {methodLabel(labels, m)}
                      </option>
                    ))}
                </NativeSelect>
              </div>
              <div>
                <label htmlFor="create-date" className="block font-medium">
                  {labels.date}
                </label>
                <Input
                  id="create-date"
                  name="occurredOn"
                  type="date"
                  required
                  value={formDraft.occurredOn}
                  onChange={(e) => setDraft({ ...formDraft, occurredOn: e.target.value })}
                  className={inputCls}
                />
              </div>
              <div>
                <label htmlFor="create-category" className="block font-medium">
                  {labels.category}
                </label>
                <NativeSelect
                  id="create-category"
                  name="categoryId"
                  value={formDraft.categoryId}
                  onChange={(e) => setDraft({ ...formDraft, categoryId: e.target.value })}
                  className={selectCls}
                >
                  <option value="">{labels.noCategory}</option>
                  {activeCategories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </NativeSelect>
                {formDraft.direction === 'in' ? (
                  <p className="mt-1 text-sm opacity-80">{labels.categoryDirection}</p>
                ) : null}
              </div>
              <div>
                <label htmlFor="create-client" className="block font-medium">
                  {labels.client}
                </label>
                <NativeSelect
                  id="create-client"
                  name="clientId"
                  value={formDraft.clientId}
                  onChange={(e) => setDraft({ ...formDraft, clientId: e.target.value })}
                  className={selectCls}
                >
                  <option value="">{labels.noClient}</option>
                  {txns.clientOptions.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </NativeSelect>
                <div className="mt-2 flex gap-2">
                  <Input
                    aria-label={labels.searchClients}
                    name="client_q"
                    type="search"
                    placeholder={labels.searchClients}
                    className="min-h-11 w-full"
                    defaultValue={search.client_q ?? ''}
                    id="create-client-search"
                  />
                  <button
                    type="submit" name="action" value="search" formNoValidate
                    className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                    onClick={(event) => {
                      event.preventDefault()
                      const el = document.getElementById(
                        'create-client-search',
                      ) as HTMLInputElement | null
                      void navigate({
                        search: (prev: TransactionsSearch) => ({
                          ...prev,
                          client_q: el?.value || undefined,
                          client_page: 1,
                        }),
                      })
                    }}
                  >
                    {labels.search}
                  </button>
                </div>
              </div>
              <div>
                <label htmlFor="create-note" className="block font-medium">
                  {labels.note}
                </label>
                <Input
                  id="create-note"
                  name="note"
                  value={formDraft.note}
                  onChange={(e) => setDraft({ ...formDraft, note: e.target.value })}
                  className={inputCls}
                />
              </div>
              <div className="sm:col-span-2">
                <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11 w-full sm:w-auto' })}>
                  {labels.create}
                </button>
              </div>
            </form>
          </div>
        </div>
      ) : null}
    </div>
  )
}
