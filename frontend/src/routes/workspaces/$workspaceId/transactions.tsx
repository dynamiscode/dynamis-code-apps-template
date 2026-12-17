import { Select } from '../../../components/ui/select'
import { badgeVariants } from '../../../components/ui/badge'
import { alertVariants } from '../../../components/ui/alert'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import {
  createWorkspaceTransaction,
  updateWorkspaceTransactionField,
  voidWorkspaceTransaction,
  workspaceTransactionsOptions,
  type WorkspaceTransactionsQuery,
} from '../../../server/workspace-transactions'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../server/list-views'
import type {
  CreateTransactionRequest,
  ListViewsContext,
  TransactionEntry,
  TransactionMethod,
} from '../../../server/private-ui-types'
import { ListViewSwitcher } from '../../../components/ListViewSwitcher'
import { FilterPanel } from '../../../components/FilterPanel'
import { FilterActions, FilterAddCondition, FilterConditionEditor } from '../../../components/FilterCondition'
import { withCommonLabels, useLocale } from '../../../lib/locale'
import { formatDate, formatDateTime, formatMoney, formatNumber } from '../../../lib/format'
import { RoutePending, TableRouteError, InvalidIdScreen } from '../../../lib/route-boundaries'
import { sortingFromSearch, pageCount as pageCountFor, pageRecoveryHref, usePageRecovery } from '../../../lib/table-helpers'
import { goToLogin } from '../../../lib/auth-redirects'
import {headingPageClass, headingSectionClass, MUTED_TEXT, stickyTableHeadClass, formHintClass, formLabelClass, pageStackClass, toolbarRowClass, tableDensityClass, useTableDensity} from '../../../lib/table-classes'
import { PageHeader } from '../../../components/PageHeader'
import { AskAIButton } from '../../../components/AskAIButton'
import { RecordActionsMenu, RecordSelectionBar } from '../../../components/RecordTableActions'
import { Checkbox } from '../../../components/ui/checkbox'
import { listReferenceQuery } from '../../../lib/assistant-references'
import { entityAction } from '../../../lib/record-actions'
import { ArrowDown, ArrowUp, ChevronsUpDown, Plus, Wallet } from 'lucide-react'
import { StatCard } from '../../../components/charts'
import { cn } from '../../../lib/utils'
import { HiddenInputs } from '../../../lib/search-hidden-inputs'
import { EmptyState } from '../../../lib/empty-state'
import {
  columnFilteringFeature,
  columnPinningFeature,
  columnResizingFeature,
  columnSizingFeature,
  globalFilteringFeature,
  rowPaginationFeature,
  rowSortingFeature,
  tableFeatures,
  type ColumnDef,
  type ColumnFilter,
  type ColumnPinningState,
  type ColumnSizingState,
  type PaginationState,
} from '@tanstack/react-table'
import { useServerTable } from '../../../lib/server-table'
import { buttonVariants } from '../../../components/ui/button'
import { Collapsible } from '../../../components/ui/collapsible'
import { Dialog } from '../../../components/ui/dialog'
import { Input, InputClear, InputGroup } from '../../../components/ui/input'
import { handleTransactionForm } from '../../../server/transaction-form'
import { useSelector } from '@tanstack/react-form'
import { SelectField, ComboboxField, DateField, useAppForm, FIELD_CLASS } from '../../../lib/app-form'


const LABELS = withCommonLabels({
  title: 'Transactions',
  home: 'Go home',
  denied: 'Transactions are not available.',
  deniedBody: 'You do not have permission to record or view transactions in this workspace.',
  search: 'Search entries',
  clearSearch: 'Clear search',
  filters: 'Filters',
  applyFilters: 'Apply filters',
  clearFilters: 'Clear filters',
  removeFilter: 'Remove',
  addCondition: 'Add condition',
  filterField: 'Field',
  filterOperator: 'Operator',
  filterValue: 'Value',
  equals: 'is',
  onOrAfter: 'on or after',
  onOrBefore: 'on or before',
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
  unavailable: 'Not available',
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
  noNote: 'No note',
  advancedOptions: 'Advanced options',
  cancel: 'Cancel',
  close: 'Close',
  create: 'Record entry',
  entries: 'Entries',
  tableScroll: 'Scroll horizontally, or focus the table and use the arrow keys.',
  summaryTotals: 'Totals by currency',
  summaryNote: 'Totals exclude voided entries and are shown separately for each currency.',
  statusVoided: 'Voided',
  statusNotVoided: 'Not voided',
  empty: 'No entries yet. Record an entry to get started.',
  filterEmpty: 'No entries match these filters on this page.',
  previous: 'Previous',
  next: 'Next',
  pageOf: 'Page {page} of {pages}',
  detailsActions: 'Details and actions',
  selectRow: 'Select {name}',
  selectPage: 'Select all transactions on this page',
  resizeColumn: 'Resize column',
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
  createOnlyNote: 'You can record entries, but you cannot view existing entries.',
  readOnly: 'You can view transactions you have access to.',
  correctionRefundOf: 'Refund of',
  correctionReplaces: 'Replaces',
  clearCorrection: 'Clear correction',
  details: 'Details',
  sortBy: 'sort',
}, {
  title: 'Transacciones',
  tableScroll: 'Desplázate horizontalmente o enfoca la tabla y usa las teclas de flecha.',
  home: 'Ir al inicio',
  denied: 'Las transacciones no están disponibles.',
  deniedBody: 'No tienes permiso para registrar o ver transacciones en este espacio de trabajo.',
  search: 'Buscar movimientos',
  clearSearch: 'Borrar búsqueda',
  filters: 'Filtros',
  applyFilters: 'Aplicar filtros',
  clearFilters: 'Borrar filtros',
  removeFilter: 'Quitar',
  addCondition: 'Añadir condición',
  filterField: 'Campo',
  filterOperator: 'Operador',
  filterValue: 'Valor',
  equals: 'es',
  onOrAfter: 'desde',
  onOrBefore: 'hasta',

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
  unavailable: 'No disponible',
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
  noNote: 'Sin nota',
  advancedOptions: 'Opciones avanzadas',
  cancel: 'Cancelar',
  close: 'Cerrar',
  create: 'Registrar movimiento',
  entries: 'Movimientos',
  summaryTotals: 'Totales por moneda',
  summaryNote: 'Los totales excluyen los movimientos anulados y se muestran por separado para cada moneda.',
  statusVoided: 'Anulado',
  statusNotVoided: 'No anulado',
  empty: 'Aún no hay movimientos. Registra uno para comenzar.',
  filterEmpty: 'No hay movimientos que coincidan con estos filtros en esta página.',
  previous: 'Anterior',
  next: 'Siguiente',
  pageOf: 'Página {page} de {pages}',
  detailsActions: 'Detalles y acciones',
  selectRow: 'Seleccionar {name}',
  selectPage: 'Seleccionar todas las transacciones de esta página',
  resizeColumn: 'Redimensionar columna',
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
  createOnlyNote: 'Puedes registrar movimientos, pero no puedes ver los movimientos existentes.',
  readOnly: 'Puedes ver las transacciones a las que tienes acceso.',
  correctionRefundOf: 'Reembolso de',
  correctionReplaces: 'Sustituye a',
  clearCorrection: 'Quitar corrección',
  details: 'Detalles',
  sortBy: 'ordenar',
})

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator)
const textParam = z.string().min(1).optional().catch(undefined).prefault(undefined)
const numParam = (max: number) =>
  z.coerce.number().int().positive().max(max).optional().catch(undefined).prefault(undefined)

const transactionsSearchSchema = z.object({
  q: textParam,
  direction: textParam,
  payment_method: textParam,
  category_id: textParam,
  client_id: textParam,
  entry_id: textParam,
  refund_of_entry_id: textParam,
  from: textParam,
  to: textParam,
  sort: textParam,
  order: textParam,
  page: numParam(1000000),
  limit: numParam(100),
  details: textParam,
  client_q: textParam,
  client_page: numParam(1000000),
  saved: textParam,
  voided: textParam,
})

type TransactionsSearch = z.infer<typeof transactionsSearchSchema>

// List identity for the query key: validated search fields only. Notice
// flags (saved/voided) are not data identity and never reach the server fn.
function transactionsQueryFor(workspaceId: number, search: TransactionsSearch): WorkspaceTransactionsQuery {
  return {
    workspaceId,
    q: search.q,
    direction: search.direction,
    payment_method: search.payment_method,
    category_id: search.category_id,
    client_id: search.client_id,
    entry_id: search.entry_id,
    refund_of_entry_id: search.refund_of_entry_id,
    from: search.from,
    to: search.to,
    sort: search.sort,
    order: search.order,
    page: search.page,
    limit: search.limit ?? 25,
    details: search.details,
    client_q: search.client_q,
    client_page: search.client_page,
  }
}




export const Route = createFileRoute('/workspaces/$workspaceId/transactions')({
  server: { handlers: { POST: ({ request, params }) => handleTransactionForm(request, params.workspaceId) } },
  validateSearch: transactionsSearchSchema,
  loaderDeps: ({ search }: { search: TransactionsSearch }) => search,
  // Financial records: staleTime 0 + blocking reload — no stale list painted on revisit.
  staleTime: 0,
  loader: {
    staleReloadMode: 'blocking',
    handler: async ({ params, deps, location, context }: { params: { workspaceId: string }; deps: TransactionsSearch; location: { searchStr: string }; context: { queryClient: QueryClient } }) => {
      const workspaceId = Number(params.workspaceId)
      // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
      // transactions is critical page data and a failed load propagates to
      // the error boundary as before. The suspense read in the component
      // resolves synchronously from this entry on SSR and client nav alike.
      // ROUTER-43: start independent ListViews alongside page query; gate
      // below (ok/mode) discards it.
      const savedPromise = loadWorkspaceListViews({ data: { workspaceId, list: 'transactions' } })
      savedPromise.catch(() => {})
      const page = await context.queryClient.query(workspaceTransactionsOptions(transactionsQueryFor(workspaceId, deps)))
      const saved = page.status === 'ok' && page.context.mode !== 'create-only' ? await savedPromise : null
      const resolved = resolveDefaultListView(saved, location.searchStr)
      if (resolved.redirectQuery) throw redirect({ href: `/workspaces/${workspaceId}/transactions?${resolved.redirectQuery}` })
      if (page.status === 'ok' && page.context.mode !== 'create-only') {
        const href = pageRecoveryHref(`/workspaces/${params.workspaceId}/transactions`, location.searchStr, deps.page, page.total, page.limit)
        if (href) throw redirect({ href })
      }
      return { page, saved: resolved.result }
    },
  },
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  component: WorkspaceTransactionsPage,
})

// Typed-Link search for same-route links: merged overrides, notice flags
// (saved/voided) dropped as the old URL builder omitted them.
function searchFor(search: TransactionsSearch, overrides: Partial<TransactionsSearch>): TransactionsSearch {
  const merged: TransactionsSearch = { ...search, ...overrides }
  delete merged.saved
  delete merged.voided
  return merged
}

function methodLabel(labels: Record<string, string>, method: Pick<TransactionMethod, 'id' | 'name'>): string {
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

// Zero-field prefill buttons: JS submit prefills the create form; no-JS
// posts csrf/action/entryId to the route handler (review page).
function CorrectionPrefillForm({
  action,
  entryId,
  csrfToken,
  basePath,
  label,
  onPrefill,
}: {
  action: 'refund' | 'replace'
  entryId: string
  csrfToken: string
  basePath: string
  label: string
  onPrefill: () => void
}) {
  const form = useAppForm({
    defaultValues: {} as Record<string, never>,
    onSubmit: async () => {
      onPrefill()
    },
  })
  return (
    <form
      method="post"
      action={basePath}
      onSubmit={(event) => {
        event.preventDefault()
        void form.handleSubmit()
      }}
    ><form.AppForm>
      <input type="hidden" name="csrf" value={csrfToken} />
      <input type="hidden" name="action" value={action} />
      <input type="hidden" name="entryId" value={entryId} />
      <form.SubmitButton variant="outline" className="min-h-11 w-full sm:w-auto">
        {label}
      </form.SubmitButton>
    </form.AppForm></form>
  )
}

// Per-detail void form (hook lives here, not conditional in the page):
// native names reason/confirm_void=yes preserved for the no-JS POST.
function VoidTransactionForm({
  detail,
  csrfToken,
  labels,
  onVoid,
}: {
  detail: TransactionEntry
  csrfToken: string
  labels: Record<string, string>
  onVoid: (values: { reason: string; confirm_void: boolean }, entry: TransactionEntry) => Promise<void>
}) {
  const form = useAppForm({
    defaultValues: { reason: '', confirm_void: false },
    onSubmit: async ({ value }) => {
      await onVoid(value, detail)
    },
  })
  return (
    <form
      method="post"
      onSubmit={(event) => {
        event.preventDefault()
        void form.handleSubmit()
      }}
    ><form.AppForm>
      <input type="hidden" name="csrf" value={csrfToken} />
      <input type="hidden" name="action" value="void" />
      <input type="hidden" name="entryId" value={detail.id} />
      <input type="hidden" name="kind" value={correctionKind(detail)} />
      <p className={MUTED_TEXT}>{labels.voidConfirm}</p>
      <form.AppField name="reason">
        {(field) => (
          <field.TextField
            id={`void-reason-${detail.id}`}
            name="reason"
            type="text"
            label={labels.voidReason}
            labelClassName="mt-2 block font-medium"
            className={FIELD_CLASS}
          />
        )}
      </form.AppField>
      <form.AppField name="confirm_void">
        {(field) => (
          <field.CheckboxField
            name="confirm_void"
            value="yes"
            required
            label={labels.voidConfirm}
            wrapperClassName="mt-3 flex min-h-11 items-center gap-2"
          />
        )}
      </form.AppField>
      <form.SubmitButton variant="destructive" className="mt-2 min-h-11 w-full sm:w-auto">
        {labels.voidEntry}
      </form.SubmitButton>
    </form.AppForm></form>
  )
}

// Per-field detail edit form (hook lives here, not conditional in the page):
// native names value/csrf/action/entryId/field/version/kind preserved for
// the no-JS POST; `key` at the call site remounts per entry+field so
// defaultValues never carry a previous entry's value.
function EditTransactionFieldForm({
  entry,
  field,
  fieldLabel,
  current,
  csrfToken,
  submitLabel,
  onUpdate,
}: {
  entry: TransactionEntry
  field: string
  fieldLabel: string
  current: string
  csrfToken: string
  submitLabel: string
  onUpdate: (value: string, entry: TransactionEntry, field: string) => Promise<void>
}) {
  const key = `${entry.id}:${field}`
  const form = useAppForm({
    defaultValues: { value: current },
    onSubmit: async ({ value }) => {
      await onUpdate(value.value, entry, field)
    },
  })
  return (
    <form
      method="post"
      className="mt-2 flex flex-wrap items-end gap-2"
      onSubmit={(event) => {
        event.preventDefault()
        void form.handleSubmit()
      }}
    ><form.AppForm>
      <input type="hidden" name="csrf" value={csrfToken} />
      <input type="hidden" name="action" value="edit" />
      <input type="hidden" name="entryId" value={entry.id} />
      <input type="hidden" name="field" value={field} />
      <input type="hidden" name="version" value={entry.revision} />
      <input type="hidden" name="kind" value={correctionKind(entry)} />
      <div>
        <form.AppField name="value">
          {(field) => (
            <field.TextField
              id={`edit-${key}`}
              name="value"
              label={fieldLabel}
              labelClassName="block text-sm font-medium"
              className="mt-1 min-h-11 w-full sm:w-auto"
            />
          )}
        </form.AppField>
      </div>
      <form.SubmitButton variant="outline" className="min-h-11">
        {submitLabel}
      </form.SubmitButton>
    </form.AppForm></form>
  )
}

// Manual/server-mode table (TABLE-02) plus TABLE-12/13/14 pilot: pinning +
// sizing + resizing registered locally and handed to the shared
// useServerTable, which owns the manual-mode wiring. Module-scope features
// are plain descriptors (SSR-safe). columnResizingFeature requires columnSizingFeature
// (installed v9 FeatureSlotPrereqs): it owns the transient drag state and
// commits columnSizing via header.getResizeHandler() (mouse + touch).
// Persistence gap: Go list-view prefs store only visible/order — no width
// or pinning field — so pinning/sizing state below is ephemeral per mount.
const transactionsTableFeatures = tableFeatures({
  rowSortingFeature,
  rowPaginationFeature,
  columnFilteringFeature,
  globalFilteringFeature,
  columnPinningFeature,
  columnSizingFeature,
  columnResizingFeature,
})
// Bounds for the drag handler (via ColumnDef min/maxSize) and for the
// keyboard separator's aria-valuemin/valuemax — same numbers, one place.
const COLUMN_MIN_WIDTH = 40
const COLUMN_MAX_WIDTH = 600
type TransactionsTableFeatures = typeof transactionsTableFeatures

// Go whitelist (internal/uiapi/transactions_list.go): separate `sort` +
// `order` params; `description` is not sortable. Absent sort defaults to
// id DESC in Go (internal/transactions/service.go) — no column id for it.
const SORTABLE_TRANSACTION_KEYS = [
  'date',
  'direction',
  'amount',
  'method',
  'category',
  'client',
  'note',
  'status',
]


function columnFiltersFromSearch(search: TransactionsSearch): ColumnFilter[] {
  const filters: ColumnFilter[] = []
  if (search.direction) filters.push({ id: 'direction', value: search.direction })
  if (search.payment_method) filters.push({ id: 'method', value: search.payment_method })
  if (search.category_id) filters.push({ id: 'category', value: search.category_id })
  if (search.client_id) filters.push({ id: 'client', value: search.client_id })
  // `from`/`to` ride together as the date column's [from, to] value.
  // `q` is the global filter; `entry_id`/`refund_of_entry_id` name no
  // column and are preserved untouched by sync.
  if (search.from !== undefined || search.to !== undefined) {
    filters.push({ id: 'date', value: [search.from, search.to] })
  }
  return filters
}

// Print header (P8) names the workspace from the root shell loader — same
// access pattern as settings/invitations; fall back to the page title.
const rootApi = getRouteApi('__root__')

type FilterKey = 'direction' | 'payment_method' | 'category_id' | 'client_id' | 'entry_id' | 'refund_of_entry_id' | 'from' | 'to'
type FilterDefinition = { key: FilterKey; label: string; operator: string; options?: { value: string; label: string }[]; type?: 'text' | 'date' }

function TransactionFilterForm({ search, definitions, labels, basePath, onCancel }: {
  search: TransactionsSearch
  definitions: FilterDefinition[]
  labels: Record<string, string>
  basePath: string
  onCancel: () => void
}) {
  const [rows, setRows] = useState(() => definitions.filter((field) => search[field.key]).map((field) => ({ key: field.key, value: search[field.key] ?? '' })))
  const update = (index: number, row: { key: FilterKey; value: string }) => setRows((current) => current.map((item, i) => i === index ? row : item))
  return (
    <form method="get" action={basePath} className="flex flex-col gap-3 p-4">
      <HiddenInputs fields={[['q', search.q], ['sort', search.sort], ['order', search.order], ['limit', search.limit], ['details', search.details], ['client_q', search.client_q], ['client_page', search.client_page]]} />
      {rows.map((row, index) => {
        const field = definitions.find((item) => item.key === row.key)!
        const options = field.options
        return (
          <FilterConditionEditor key={row.key}
            field={row.key}
            fields={definitions.filter((item) => item.key === row.key || !rows.some((other) => other.key === item.key)).map((item) => ({ value: item.key, label: item.label }))}
            onFieldChange={(key) => update(index, { key, value: '' })}
            operator={field.operator}
            value={options ? {
              kind: 'select', name: row.key, value: row.value,
              onChange: (value) => update(index, { ...row, value }),
              options: [{ value: '', label: labels.all }, ...(row.value && !options.some((option) => option.value === row.value) ? [{ value: row.value, label: row.value }] : []), ...options],
            } : {
              kind: 'input', name: row.key, type: field.type, value: row.value,
              onChange: (value) => update(index, { ...row, value }),
            }}
            labels={{ field: labels.filterField, operator: labels.filterOperator, value: labels.filterValue, remove: `${labels.removeFilter}: ${field.label}` }}
            onRemove={() => setRows((current) => current.filter((_, i) => i !== index))}
          />
        )
      })}
      {rows.length < definitions.length ? <FilterAddCondition label={labels.addCondition} onClick={() => {
        const next = definitions.find((field) => !rows.some((row) => row.key === field.key))
        if (next) setRows((current) => [...current, { key: next.key, value: '' }])
      }} /> : null}
      <FilterActions applyLabel={labels.applyFilters} cancelLabel={labels.cancel} onCancel={onCancel} />
    </form>
  )
}

function WorkspaceTransactionsPage() {
  const rootData = rootApi.useLoaderData()
  const search: TransactionsSearch = Route.useSearch()
  const { saved } = Route.useLoaderData()
  const { workspaceId: routeWorkspaceId } = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited; loader is blocking-reload),
  // so the read resolves synchronously on SSR and client navigation — no
  // cold suspend, no loader-data fallback (the old useQuery fallback is
  // dropped). An evicted cache entry may suspend to the route
  // pendingComponent, which the root renders inside the AppShell.
  // signed-out/denied arrive as resolved values (an invalid workspaceId
  // arrives as denied), so the branches below render them unchanged; only
  // a failed load throws, to RouteError/the loader await. Search params
  // stay the source of truth.
  const { data } = useSuspenseQuery(
    workspaceTransactionsOptions(transactionsQueryFor(Number(routeWorkspaceId), search)),
  )
  usePageRecovery(search.page, data.status === 'ok' && data.context.mode !== 'create-only' ? data.total : undefined, data.status === 'ok' ? data.limit : undefined)
  const queryClient = useQueryClient()
  const navigate = Route.useNavigate()
  const [filterOpen, setFilterOpen] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const [selectedIds, setSelectedIds] = useState<Record<string, boolean>>({})
  const [notice, setNotice] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const createErrorRef = useRef<HTMLDivElement>(null)
  const [createError, setCreateError] = useState<string | null>(null)
  const locale = useLocale()
  const labels = LABELS[locale]
  const density = useTableDensity()

  // Create-form defaults derive from query txns when available
  // (signed-out/denied renders return below before the form mounts).
  const txnsForForm = data.status === 'ok' ? data.context : null
  const createWorkspaceId = txnsForForm?.workspaceId ?? Number(routeWorkspaceId)
  const createCsrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const createBasePath = `/workspaces/${createWorkspaceId}/transactions`
  const [createOpen, setCreateOpen] = useState(false)
  const defaultCreateDraft: CreateDraft = {
    description: '',
    direction: 'in',
    amount: '',
    amountMode: 'decimal',
    currency: txnsForForm?.defaultCurrency ?? '',
    paymentMethod: txnsForForm?.methods.find((m) => m.enabled)?.id ?? '',
    occurredOn: txnsForForm?.today ?? '',
    clientId: '',
    categoryId: '',
    note: '',
    replacesEntryId: '',
    refundOfEntryId: '',
  }
  const createForm = useAppForm({
    defaultValues: defaultCreateDraft,
    onSubmit: async ({ value }) => {
      const body: CreateTransactionRequest = {
        description: value.description,
        direction: value.direction as 'in' | 'out',
        amount: value.amount,
        amountMode: value.amountMode as 'decimal' | 'minor',
        amountLocale: txnsForForm?.locale ?? locale,
        currency: value.currency,
        paymentMethod: value.paymentMethod,
        occurredOn: value.occurredOn,
        clientId: value.clientId || undefined,
        categoryId: value.categoryId || undefined,
        note: value.note,
        replacesEntryId: value.replacesEntryId || undefined,
        refundOfEntryId: value.refundOfEntryId || undefined,
      }
      try {
        const result = await createWorkspaceTransaction({
          data: { workspaceId: createWorkspaceId, body, csrf: createCsrf },
        })
        if (result.status === 401) {
          goToLogin(createBasePath)
          return
        }
        if (result.problem) {
          setCreateError(problemText(result.problem))
          requestAnimationFrame(() => createErrorRef.current?.focus())
          return
        }
        createForm.reset(defaultCreateDraft)
        setCreateError(null)
        setCreateOpen(false)
        showNotice(labels.saved)
        await queryClient.invalidateQueries({ queryKey: ['workspace-transactions', { workspaceId: createWorkspaceId }] })
      } catch {
        setCreateError(labels.invalid)
        requestAnimationFrame(() => createErrorRef.current?.focus())
      }
    },
  })
  const formDraft = useSelector(createForm.store, (state) => state.values)
  const createBusy = useSelector(createForm.store, (state) => state.isSubmitting)
  const [columnPrefs, setColumnPrefs] = useState<Pick<ListViewsContext, 'visible' | 'order'> | null>(
    saved?.status === 'ok' ? saved.views : null,
  )
  // TABLE-12/13 pilot (ephemeral; see persistence-gap note above): the
  // description column is pinned to the logical start (left in LTR) so it
  // stays visible while the wide table scrolls horizontally. A stale
  // 'description' id (column hidden by saved-view prefs) is skipped by
  // the pinning feature when ordering regions.
  const [columnPinning, setColumnPinning] = useState<ColumnPinningState>({ start: ['description'], end: [] })
  const [columnSizing, setColumnSizing] = useState<ColumnSizingState>({})
  // TABLE-14: resize handles render only after hydration (effect runs
  // client-side only), so SSR markup has no handle and the first client
  // render matches it — no hydration mismatch, no-JS keeps the plain table.
  const [hydrated, setHydrated] = useState(false)
  useEffect(() => {
    setHydrated(true)
  }, [])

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
  // Column visibility/order prefs are applied before the table (Go saved
  // views own them via ListViewSwitcher onColumns), so every column handed
  // to the table is visible — same pre-filter as the hand-built table.
  // Go `q` searches description/note/method/category/client names.
  const decimalsByCurrency = new Map(
    (data.status === 'ok' ? data.context.currencies : []).map((c) => [c.code, c.decimals] as const),
  )
  const tableColumns: ColumnDef<TransactionsTableFeatures, TransactionEntry>[] = columns.map((column) => ({
    id: column.key,
    header: column.label,
    minSize: COLUMN_MIN_WIDTH,
    maxSize: COLUMN_MAX_WIDTH,
    accessorFn: (entry: TransactionEntry) =>
      column.key === 'date'
        ? entry.occurredOn
        : column.key === 'description'
          ? entry.description
          : column.key === 'direction'
            ? entry.direction
            : column.key === 'amount'
              ? entry.amountFormatted
              : column.key === 'method'
                ? entry.paymentMethodName || entry.paymentMethod
                : column.key === 'category'
                  ? entry.categoryName
                  : column.key === 'client'
                    ? entry.clientName
                    : column.key === 'note'
                      ? entry.note
                      : entry.voidedAt,
    enableSorting: column.key !== 'description',
    enableColumnFilter:
      column.key === 'direction' ||
      column.key === 'method' ||
      column.key === 'category' ||
      column.key === 'client' ||
      column.key === 'date',
    enableGlobalFilter:
      column.key === 'description' ||
      column.key === 'note' ||
      column.key === 'method' ||
      column.key === 'category' ||
      column.key === 'client',
    // Accessors stay raw (ISO dates sort/filter correctly); formatting is
    // display-only in the cell renderer.
    cell: ({ getValue, row }) =>
      column.key === 'method'
        ? methodLabel(labels, { id: row.original.paymentMethod, name: row.original.paymentMethodName || row.original.paymentMethod })
        : column.key === 'direction'
        ? getValue() === 'in'
          ? labels.moneyIn
          : labels.moneyOut
        : column.key === 'date'
          ? formatDate(String(getValue() ?? ''), locale)
          : column.key === 'amount'
            ? formatMoney(row.original.amountMinor, row.original.currency, locale, decimalsByCurrency.get(row.original.currency))
            : column.key === 'status'
              ? getValue()
                ? <span className={badgeVariants({ variant: 'outline' })}>{labels.statusVoided}</span>
                : labels.statusNotVoided
              : column.key === 'category'
                ? getValue() || labels.unavailable
                : column.key === 'client'
                  ? getValue() || labels.unavailable
                  : column.key === 'note'
                    ? getValue() || labels.noNote
                    : getValue(),
  }))
  const seededPagination: PaginationState = {
    pageIndex:
      data.status === 'ok'
        ? Math.max(0, data.page - 1)
        : Math.max(0, (search.page ?? 1) - 1),
    // Loader defaults limit to 25 (max 100); keep that effective size.
    pageSize: search.limit ?? (data.status === 'ok' ? data.limit : 25),
  }
  // State is seeded from URL search and synced back to the same params.
  // Sort/pagination Links (SSR-rendered anchors) and the GET filter form
  // stay primary (no-JS); these handlers are the programmatic sync-back path.
  const syncSearch = (patch: Partial<TransactionsSearch>) => {
    void navigate({ replace: true, search: (prev: TransactionsSearch) => ({ ...prev, ...patch }) })
  }
  const table = useServerTable({
    features: transactionsTableFeatures,
    columns: tableColumns,
    getRowId: (row) => row.id,
    data: data.status === 'ok' ? data.entries : [],
    rowCount: data.status === 'ok' ? data.total : 0,
    sorting: sortingFromSearch(search, SORTABLE_TRANSACTION_KEYS, { descUnlessAsc: true }),
    columnFilters: columnFiltersFromSearch(search),
    globalFilter: search.q || undefined,
    pagination: seededPagination,
    columnPinning,
    columnSizing,
    onColumnPinningChange: setColumnPinning,
    onColumnSizingChange: setColumnSizing,
    onSortingChange: (next) => {
      const first = next[0]
      syncSearch({
        // Separate `sort`/`order` params (not a `-key` prefix); clearing
        // the sort drops both and Go re-applies its id-DESC default.
        sort: first?.id,
        order: first ? (first.desc ? 'desc' : 'asc') : undefined,
        page: undefined,
      })
    },
    onColumnFiltersChange: (next) => {
      const valueOf = (id: string) => {
        const value = next.find((filter) => filter.id === id)?.value
        return typeof value === 'string' && value !== '' ? value : undefined
      }
      const dateValue = next.find((filter) => filter.id === 'date')?.value
      const dateBounds = Array.isArray(dateValue) ? dateValue : []
      const bound = (value: unknown) =>
        typeof value === 'string' && value !== '' ? value : undefined
      syncSearch({
        direction: valueOf('direction'),
        payment_method: valueOf('method'),
        category_id: valueOf('category'),
        client_id: valueOf('client'),
        from: bound(dateBounds[0]),
        to: bound(dateBounds[1]),
        page: undefined,
      })
    },
    onGlobalFilterChange: (next) => {
      syncSearch({ q: typeof next === 'string' && next !== '' ? next : undefined, page: undefined })
    },
    onPaginationChange: (next) => {
      syncSearch({
        // Search encoding keeps any set page, incl. 1; keep that encoding.
        page: next.pageIndex + 1,
        limit: Number.isFinite(next.pageSize) ? next.pageSize : undefined,
      })
    },
  })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="text-primary underline underline-offset-4 hover:text-primary/80" to="/">
            {labels.home}
          </Link>
        </p>
      </main>
    )
  }
  if (data.status !== 'ok') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const txns = data.context
  const csrfToken = data.csrf ?? ''
  const workspaceId = txns.workspaceId
  const basePath = `/workspaces/${workspaceId}/transactions`
  const selectedEntries = txns.entries.filter((entry) => selectedIds[entry.id])
  const pageSelected = selectedEntries.length
  const transactionDetailsHref = (entryId: string) => {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries(searchFor(search, { details: entryId }))) {
      if (value !== undefined && value !== null && value !== '') params.set(key, String(value))
    }
    const query = params.toString()
    return `${basePath}${query ? `?${query}` : ''}`
  }
  const page = txns.page
  const limit = txns.limit
  const pageCount = pageCountFor(txns.total, limit)
  const methods = txns.methods
  const filterMethods = txns.filterMethods.length > 0 ? txns.filterMethods : methods
  const activeCategories = txns.categories.filter((c) => !c.archived)
  const usableCurrencies = txns.currencies.filter((c) => c.usable)
  // Facets are values-only: Go degrades context lists to empty (never an
  // error) without the matching read permission, so an empty list means no
  // facet dropdown — a hidden input preserves any active filter value.
  const hasMethodFacet = filterMethods.length > 0
  const hasCategoryFacet = txns.categories.length > 0
  // An omitted dimension has no counts; a present dimension omits zero buckets.
  const facetLabel = (dim: string, value: string, label: string) => {
    const facet = txns.facets?.[dim]
    return facet ? `${label} (${facet.find((entry) => entry.value === value)?.count ?? 0})` : label
  }
  const methodFacetLabel = (m: TransactionMethod) => {
    const label = methodLabel(labels, m)
    const facets = txns.facets?.payment_method
    // Facet values are payment_method names (= method ids in Go); the name
    // fallback covers any display-name/id drift.
    const facet = facets?.find((f) => f.value === m.id) ?? facets?.find((f) => f.value === m.name)
    return facets ? `${label} (${facet?.count ?? 0})` : label
  }
  const summaryRows = txns.summary ?? []
  const formatSummaryAmount = (currency: string, amountMinor: number) => {
    const scale = txns.currencies.find((c) => c.code === currency)?.decimals
    if (scale === undefined) {
      return `${currency} ${amountMinor} ${locale === 'es' ? 'unidades menores' : 'minor units'}`
    }
    return formatMoney(amountMinor, currency, locale, scale)
  }
  const createOnly = txns.mode === 'create-only'
  const detail = txns.detail ?? null
  const hasFilters = Boolean(
    search.q ||
      search.direction ||
      search.payment_method ||
      search.category_id ||
      search.client_id ||
      search.entry_id ||
      search.refund_of_entry_id ||
      search.from ||
      search.to,
  )

  const activeFilterChips: { id: string; text: string; search: TransactionsSearch }[] = [
    ...(search.direction
      ? [{ id: 'direction', text: `${labels.direction}: ${search.direction === 'in' ? labels.moneyIn : search.direction === 'out' ? labels.moneyOut : search.direction}`, search: searchFor(search, { direction: undefined, page: 1 }) }]
      : []),
    ...(search.payment_method
      ? [{ id: 'payment_method', text: `${labels.method}: ${methodLabel(labels, filterMethods.find((m) => m.id === search.payment_method) ?? { id: search.payment_method, name: search.payment_method })}`, search: searchFor(search, { payment_method: undefined, page: 1 }) }]
      : []),
    ...(search.category_id
      ? [{ id: 'category_id', text: `${labels.category}: ${txns.categories.find((c) => c.id === search.category_id)?.name ?? search.category_id}`, search: searchFor(search, { category_id: undefined, page: 1 }) }]
      : []),
    ...(search.client_id
      ? [{ id: 'client_id', text: `${labels.client}: ${txns.clientOptions.find((c) => c.id === search.client_id)?.name ?? search.client_id}`, search: searchFor(search, { client_id: undefined, page: 1 }) }]
      : []),
    ...(search.entry_id
      ? [{ id: 'entry_id', text: `${labels.entryId}: ${search.entry_id}`, search: searchFor(search, { entry_id: undefined, page: 1 }) }]
      : []),
    ...(search.refund_of_entry_id
      ? [{ id: 'refund_of_entry_id', text: `${labels.originalRefund}: ${search.refund_of_entry_id}`, search: searchFor(search, { refund_of_entry_id: undefined, page: 1 }) }]
      : []),
    ...(search.from
      ? [{ id: 'from', text: `${labels.fromDate}: ${search.from}`, search: searchFor(search, { from: undefined, page: 1 }) }]
      : []),
    ...(search.to
      ? [{ id: 'to', text: `${labels.toDate}: ${search.to}`, search: searchFor(search, { to: undefined, page: 1 }) }]
      : []),
  ]

  const filterCount = activeFilterChips.length
  const listQueryValue = listReferenceQuery(search as Record<string, unknown>, ['q', 'direction', 'payment_method', 'category_id', 'client_id', 'entry_id', 'refund_of_entry_id', 'from', 'to', 'sort', 'order', 'page', 'limit'])
  const listReferenceLabel = [
    labels.title,
    search.q ? `${labels.search}: ${search.q}` : null,
    filterCount > 0 ? `${labels.filters}: ${filterCount}` : null,
  ].filter(Boolean).join(' · ')
  const filterDefinitions: FilterDefinition[] = [
    { key: 'direction', label: labels.direction, operator: labels.equals, options: [{ value: 'in', label: facetLabel('direction', 'in', labels.moneyIn) }, { value: 'out', label: facetLabel('direction', 'out', labels.moneyOut) }] },
    ...(hasMethodFacet || search.payment_method ? [{ key: 'payment_method' as const, label: labels.method, operator: labels.equals, options: filterMethods.map((method) => ({ value: method.id, label: methodFacetLabel(method) })) }] : []),
    ...(hasCategoryFacet || search.category_id ? [{ key: 'category_id' as const, label: labels.category, operator: labels.equals, options: txns.categories.map((category) => ({ value: category.id, label: facetLabel('category_id', category.id, category.name) })) }] : []),
    { key: 'client_id', label: labels.client, operator: labels.equals, options: txns.clientOptions.map((client) => ({ value: client.id, label: facetLabel('client_id', client.id, client.name) })) },
    { key: 'entry_id', label: labels.entryId, operator: labels.equals },
    { key: 'refund_of_entry_id', label: labels.originalRefund, operator: labels.equals },
    { key: 'from', label: labels.date, operator: labels.onOrAfter, type: 'date' },
    { key: 'to', label: labels.date, operator: labels.onOrBefore, type: 'date' },
  ]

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

  async function onVoid(values: { reason: string; confirm_void: boolean }, entry: TransactionEntry) {
    try {
      const result = await voidWorkspaceTransaction({
        data: {
          workspaceId,
          entryId: entry.id,
          body: {
            reason: values.reason,
            kind: correctionKind(entry),
            confirm: values.confirm_void,
          },
          csrf: csrfToken,
        },
      })
      if (result.status === 401) {
        goToLogin(basePath)
        return
      }
      if (result.problem) {
        showError(problemText(result.problem))
        return
      }
      showNotice(labels.voidedSuccess)
      await queryClient.invalidateQueries({ queryKey: ['workspace-transactions', { workspaceId }] })
    } catch {
      showError(labels.invalid)
    }
  }

  async function onUpdateField(
    value: string,
    entry: TransactionEntry,
    field: string,
  ) {
    try {
      const result = await updateWorkspaceTransactionField({
        data: {
          workspaceId,
          entryId: entry.id,
          body: {
            version: entry.revision,
            field,
            value,
            locale: txns.locale,
            kind: correctionKind(entry),
          },
          csrf: csrfToken,
        },
      })
      if (result.status === 401) {
        goToLogin(basePath)
        return
      }
      if (result.problem) {
        showError(
          result.problem.code === 'edit-conflict' ? labels.editConflict : labels.editInvalid,
        )
        return
      }
      showNotice(labels.updated)
      await queryClient.invalidateQueries({ queryKey: ['workspace-transactions', { workspaceId }] })
    } catch {
      showError(labels.editInvalid)
    }
  }

  function prefillRefund(entry: TransactionEntry) {
    setCreateOpen(true)
    createForm.reset({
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
    setCreateError(null)
  }

  function prefillReplace(entry: TransactionEntry) {
    setCreateOpen(true)
    createForm.reset({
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
    setCreateError(null)
  }

  const sortLink = (key: string) => {
    if (search.sort === key && search.order !== 'asc') {
      return searchFor(search, { sort: undefined, order: undefined, page: undefined })
    }
    const order = search.sort === key ? 'desc' : 'asc'
    return searchFor(search, { sort: key, order, page: undefined })
  }

  const inputCls = 'mt-1 min-h-11 w-full'
  const selectCls = 'mt-1 min-h-11 w-full'
  const flatHeaders = [...table.getStartFlatHeaders(), ...table.getCenterFlatHeaders(), ...table.getEndFlatHeaders()]
  // Print-only header (P8): workspace name + active date range. A <div>,
  // not <header> — the print stylesheet drops <header> shell chrome.
  const printWorkspaceName = rootData?.shell?.currentWorkspace?.name ?? ''
  const printDateRange = [
    search.from ? `${labels.fromDate}: ${search.from}` : null,
    search.to ? `${labels.toDate}: ${search.to}` : null,
  ]
    .filter((part): part is string => Boolean(part))
    .join(' · ')
  const printSubtitle = [printWorkspaceName ? labels.title : null, printDateRange || null]
    .filter((part): part is string => Boolean(part))
    .join(' · ')

  return (
    <div className={pageStackClass}>
      <div className="hidden print:block">
        <p className="text-lg font-semibold">{printWorkspaceName || labels.title}</p>
        {printSubtitle ? <p className="text-sm">{printSubtitle}</p> : null}
      </div>
      <PageHeader
        title={labels.title}
        stats={!createOnly && summaryRows.length > 0 ? (
          <>
            <h2 id="txn-summary-title" className="sr-only">{labels.summaryTotals}</h2>
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
              {summaryRows.map((row) => (
                <StatCard
                  key={`${row.currency}-${row.direction}`}
                  className="min-w-0"
                  label={`${row.currency} · ${row.direction === 'in' ? labels.moneyIn : row.direction === 'out' ? labels.moneyOut : row.direction}`}
                  value={formatSummaryAmount(row.currency, row.amountMinor)}
                  detail={`${formatNumber(row.count, locale)} ${labels.entries}`}
                  icon={Wallet}
                  tone={row.direction === 'in' ? 'success' : row.direction === 'out' ? 'warning' : 'muted'}
                />
              ))}
            </div>
            <p className="mt-2 text-sm text-muted-foreground">{labels.summaryNote}</p>
          </>
        ) : undefined}
      />
      {createOnly ? <p className={MUTED_TEXT}>{labels.createOnlyNote}</p> : null}
      {!createOnly && !txns.canCreate ? <p className={MUTED_TEXT}>{labels.readOnly}</p> : null}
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
        <section aria-label={labels.filters}>
          <div>
            {activeFilterChips.length > 0 ? (
              <ul className="mb-4 flex flex-wrap gap-2" aria-label={labels.filters}>
                {activeFilterChips.map((chip) => (
                  <li key={chip.id} className="flex items-center gap-2">
                    <span className={badgeVariants({ variant: 'outline', className: 'gap-1 py-3' })}>
                      {chip.text}
                      <Link
                        className="text-primary underline underline-offset-4 hover:text-primary/80"
                        to="/workspaces/$workspaceId/transactions"
                        params={{ workspaceId: String(workspaceId) }}
                        search={chip.search}
                        aria-label={`${labels.removeFilter}: ${chip.text}`}
                      >
                        ×
                      </Link>
                    </span>
                  </li>
                ))}
              </ul>
            ) : null}
            <div className={toolbarRowClass}>
            <form method="get" action={basePath} className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
              <div>
                <label htmlFor="txn-search" className="block font-medium">
                  {labels.search}
                </label>
                <InputGroup className="mt-1 min-h-11 w-full sm:w-auto">
                  <Input
                    id="txn-search"
                    name="q"
                    type="search"
                    defaultValue={search.q ?? ''}
                  />
                  <InputClear aria-label={labels.clearSearch} />
                </InputGroup>
              </div>
              <HiddenInputs fields={[['direction', search.direction], ['payment_method', search.payment_method], ['category_id', search.category_id], ['client_id', search.client_id], ['entry_id', search.entry_id], ['refund_of_entry_id', search.refund_of_entry_id], ['from', search.from], ['to', search.to], ['sort', search.sort], ['order', search.order], ['limit', search.limit], ['details', search.details], ['client_q', search.client_q], ['client_page', search.client_page]]} />
              <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>
                {labels.search}
              </button>
            </form>
            <AskAIButton
              reference={{ kind: 'list', type: 'transactions', query: listQueryValue }}
              label={listReferenceLabel}
            />
            <FilterPanel count={filterCount} labels={{ filters: labels.filters }} open={filterOpen} onOpenChange={setFilterOpen}>
              {filterOpen ? <TransactionFilterForm search={search} definitions={filterDefinitions} labels={labels} basePath={basePath} onCancel={() => setFilterOpen(false)} /> : null}
            </FilterPanel>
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
              onApplied={(query) => { window.location.href = `${basePath}?${query || 'all=1'}` }}
            />
            </div>
          </div>
        </section>
      ) : null}


      {!createOnly ? (
        <section aria-labelledby="txn-entries-title">
          <h2 id="txn-entries-title" className={headingSectionClass}>
            {labels.entries}
          </h2>
          <p role="status" className="mt-1 text-sm text-muted-foreground">
            {formatNumber(txns.total, locale)}
          </p>
          {txns.entries.length === 0 ? (
            <EmptyState as="p" role="status" className="mt-3 text-sm text-muted-foreground" description={hasFilters ? labels.filterEmpty : labels.empty} />
           ) : (
             <>
            <RecordSelectionBar count={selectedEntries.length} onClear={() => setSelectedIds({})} />
            <p id="transactions-table-scroll" className="mt-3 text-sm text-muted-foreground">{labels.tableScroll}</p>
            <div className="mt-3 max-w-full overflow-x-auto rounded-lg border border-border bg-surface shadow-card focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" role="region" aria-label={labels.entries} aria-describedby="transactions-table-scroll" tabIndex={0}>
              <table style={{ minWidth: flatHeaders.reduce((width, header) => width + header.getSize(), 140) }} className={`table-fixed w-full text-left text-sm [&_th]:p-[var(--row-pad,0.75rem)] [&_td]:p-[var(--row-pad,0.75rem)] [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${stickyTableHeadClass} ${tableDensityClass(density)}`}>
                 <caption className="sr-only">{labels.entries}</caption>
                 <colgroup>
                   <col style={{ width: 48 }} />
                   {flatHeaders.map((header) => (
                     <col key={header.id} style={{ width: header.getSize() }} />
                   ))}
                   <col style={{ width: 90 }} />
                 </colgroup>
                 <thead>
                   <tr>
                     <th scope="col">
                       <Checkbox
                         aria-label={labels.selectPage}
                         checked={pageSelected === 0 ? false : pageSelected === txns.entries.length ? true : 'indeterminate'}
                         onChange={(event) => {
                           const checked = event.target.checked
                           setSelectedIds((current) => {
                             const next = { ...current }
                             for (const item of txns.entries) {
                               if (checked) next[item.id] = true
                               else delete next[item.id]
                             }
                             return next
                           })
                         }}
                       />
                     </th>
                     {flatHeaders.map((header) => (
                      <th
                        key={header.id}
                        scope="col"
                        aria-sort={SORTABLE_TRANSACTION_KEYS.includes(header.column.id) && search.sort === header.column.id ? (search.order === 'asc' ? 'ascending' : 'descending') : undefined}
                        className={cn(header.column.getIsPinned() === 'start' ? 'md:sticky md:left-0 md:z-20 bg-background' : 'relative', header.column.id === 'amount' && 'text-right tabular-nums')}
                        style={{ width: header.getSize() }}
                      >
                        {header.column.id === 'description' ? (
                          <table.FlexRender header={header} />
                        ) : (
                          <Link to="/workspaces/$workspaceId/transactions" params={{ workspaceId: String(workspaceId) }} search={sortLink(header.column.id)} aria-label={`${String(header.column.columnDef.header ?? header.column.id)} ${labels.sortBy}`} className="inline-flex min-h-8 items-center gap-1 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
                            <table.FlexRender header={header} />
                            {search.sort === header.column.id ? (
                              search.order === 'asc' ? <ArrowUp size={12} aria-hidden="true" /> : <ArrowDown size={12} aria-hidden="true" />
                            ) : (
                              <ChevronsUpDown size={12} aria-hidden="true" className="text-muted-foreground" />
                            )}
                          </Link>
                        )}
                        {/* TABLE-14 handle: sibling of the sort link, so a
                            drag never navigates. Separator (window-splitter)
                            pattern: focusable, aria-valuenow = current px
                            width bounded by the ColumnDef min/max above;
                            arrows resize (Shift = larger step, flipped in
                            RTL), Home/End jump to the bounds. */}
                        {hydrated && header.column.getCanResize() ? (
                          <span
                            role="separator"
                            aria-orientation="vertical"
                            aria-label={`${labels.resizeColumn}: ${String(header.column.columnDef.header ?? header.column.id)}`}
                            aria-valuemin={COLUMN_MIN_WIDTH}
                            aria-valuemax={COLUMN_MAX_WIDTH}
                            aria-valuenow={header.getSize()}
                            aria-valuetext={`${header.getSize()}px`}
                            tabIndex={0}
                            data-resizing={header.column.getIsResizing() || undefined}
                            className="group absolute inset-y-0 right-0 z-30 flex w-6 cursor-col-resize touch-none justify-center select-none focus-visible:outline-2 focus-visible:outline-primary"
                            onMouseDown={header.getResizeHandler()}
                            onTouchStart={header.getResizeHandler()}
                            onKeyDown={(event) => {
                              const size = header.column.getSize()
                              const step = event.shiftKey ? 50 : 10
                              const rtl = document.dir === 'rtl'
                              let next: number | undefined
                              if (event.key === 'ArrowRight') next = size + (rtl ? -step : step)
                              else if (event.key === 'ArrowLeft') next = size + (rtl ? step : -step)
                              else if (event.key === 'Home') next = COLUMN_MIN_WIDTH
                              else if (event.key === 'End') next = COLUMN_MAX_WIDTH
                              if (next === undefined) return
                              event.preventDefault()
                              const clamped = Math.min(COLUMN_MAX_WIDTH, Math.max(COLUMN_MIN_WIDTH, next))
                              table.setColumnSizing((old) => ({ ...old, [header.column.id]: clamped }))
                            }}
                          >
                            <span aria-hidden="true" className={cn('w-0.5', header.column.getIsResizing() ? 'bg-primary' : 'bg-transparent group-hover:bg-primary/50 group-focus-visible:bg-primary')} />
                          </span>
                        ) : null}
                      </th>
                    ))}
                    <th scope="col">{labels.detailsActions}</th>
                  </tr>
                </thead>
                <tbody>
                  {table.getRowModel().rows.map((row) => {
                    const entry = row.original
                    return (
                       <tr key={entry.id}>
                         <td>
                           <Checkbox
                             aria-label={labels.selectRow.replace('{name}', entry.description)}
                             checked={Boolean(selectedIds[entry.id])}
                             onChange={(event) => {
                               const checked = event.target.checked
                               setSelectedIds((current) => {
                                 const next = { ...current }
                                 if (checked) next[entry.id] = true
                                 else delete next[entry.id]
                                 return next
                               })
                             }}
                           />
                         </td>
                         {[...row.getStartVisibleCells(), ...row.getCenterVisibleCells(), ...row.getEndVisibleCells()].map((cell) => (
                           <td
                             key={cell.id}
                             className={cn(cell.column.getIsPinned() === 'start' && 'md:sticky md:left-0 md:z-10 bg-background', cell.column.id === 'amount' && 'text-right tabular-nums', '[overflow-wrap:anywhere]')}
                             style={{ width: cell.column.getSize() }}
                           >
                             <table.FlexRender cell={cell} />
                           </td>
                         ))}
                         <td>
                           <RecordActionsMenu
                             label={entry.description}
                             items={[entityAction('transaction', 'details', { label: labels.details, href: transactionDetailsHref(entry.id) })]}
                           />
                         </td>
                       </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
            </>
          )}
          {pageCount > 1 ? (
            <nav aria-label={labels.title} className="mt-4 flex flex-wrap items-center gap-4">
              {page > 1 ? (
                <Link
                  className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                  to="/workspaces/$workspaceId/transactions"
                  params={{ workspaceId: String(workspaceId) }}
                  search={searchFor(search, { page: page - 1, details: undefined })}
                >
                  {labels.previous}
                </Link>
              ) : null}
              <span className="text-sm">
                {labels.pageOf.replace('{page}', formatNumber(page, locale)).replace('{pages}', formatNumber(pageCount, locale))}
              </span>
              {page < pageCount ? (
                <Link
                  className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                  to="/workspaces/$workspaceId/transactions"
                  params={{ workspaceId: String(workspaceId) }}
                  search={searchFor(search, { page: page + 1, details: undefined })}
                >
                  {labels.next}
                </Link>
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
              <h2 id="txn-detail-title" className={headingSectionClass}>
                {labels.detailsActions}
              </h2>
              <Link
                className="text-primary underline underline-offset-4 hover:text-primary/80 min-h-11 content-center"
                to="/workspaces/$workspaceId/transactions"
                params={{ workspaceId: String(workspaceId) }}
                search={searchFor(search, { details: undefined })}
              >
                {labels.closeDetails}
              </Link>
            </div>
            <dl className="grid gap-2 sm:grid-cols-2">
              <div>
                <dt className="text-sm font-medium">{labels.description}</dt>
                <dd>{detail.description || '—'}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.date}</dt>
                <dd>{formatDate(detail.occurredOn, locale)}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.direction}</dt>
                <dd>{detail.direction === 'in' ? labels.moneyIn : labels.moneyOut}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.amount}</dt>
                <dd>{formatMoney(detail.amountMinor, detail.currency, locale, txns.currencies.find((c) => c.code === detail.currency)?.decimals)}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.method}</dt>
                <dd>{methodLabel(labels, { id: detail.paymentMethod, name: detail.paymentMethodName || detail.paymentMethod })}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.category}</dt>
                <dd>{detail.categoryName || labels.unavailable}</dd>
              </div>
              <div>
                <dt className="text-sm font-medium">{labels.client}</dt>
                <dd>{detail.clientName || labels.unavailable}</dd>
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
                <dd>{formatDateTime(detail.createdAt, locale)}</dd>
              </div>
              {detail.voidedAt ? (
                <>
                  <div>
                    <dt className="text-sm font-medium">{labels.statusVoided}</dt>
                    <dd>
                      {labels.voidedAt}: {formatDateTime(detail.voidedAt, locale)}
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
                  <dd>{formatNumber(detail.refundCount, locale)}</dd>
                </div>
              ) : null}
            </dl>
            {txns.detailSource ? (
              <p className="mt-3 text-sm">
                {detail.replacesEntryId ? labels.originalReplacement : labels.originalRefund}:{' '}
                <Link
                  className="text-primary underline underline-offset-4 hover:text-primary/80"
                  to="/workspaces/$workspaceId/transactions"
                  params={{ workspaceId: String(workspaceId) }}
                  search={searchFor(search, { details: txns.detailSource.id })}
                >
                  {txns.detailSource.description || txns.detailSource.id}
                </Link>{' '}
                ({formatMoney(txns.detailSource.amountMinor, txns.detailSource.currency, locale, txns.currencies.find((c) => c.code === txns.detailSource?.currency)?.decimals)})
              </p>
            ) : null}

            <div className="mt-4 flex flex-col gap-4">
              {txns.canCreate && detail.direction === 'in' && !detail.voidedAt ? (
                <CorrectionPrefillForm
                  action="refund"
                  entryId={detail.id}
                  csrfToken={csrfToken}
                  basePath={basePath}
                  label={labels.refundAction}
                  onPrefill={() => prefillRefund(detail)}
                />
              ) : null}
              {txns.canCreate && detail.voidedAt ? (
                <CorrectionPrefillForm
                  action="replace"
                  entryId={detail.id}
                  csrfToken={csrfToken}
                  basePath={basePath}
                  label={labels.replaceAction}
                  onPrefill={() => prefillReplace(detail)}
                />
              ) : null}

              {detail.canUpdate && !detail.voidedAt ? (
                <div>
                  <h3 className="font-medium">{labels.currentValue}</h3>
                  <EditTransactionFieldForm key={`${detail.id}:description`} entry={detail} field="description" fieldLabel={labels.description} current={detail.description} csrfToken={csrfToken} submitLabel={labels.updateField} onUpdate={onUpdateField} />
                  <EditTransactionFieldForm key={`${detail.id}:amount`} entry={detail} field="amount" fieldLabel={labels.amount} current="" csrfToken={csrfToken} submitLabel={labels.updateField} onUpdate={onUpdateField} />
                  <EditTransactionFieldForm key={`${detail.id}:note`} entry={detail} field="note" fieldLabel={labels.note} current={detail.note} csrfToken={csrfToken} submitLabel={labels.updateField} onUpdate={onUpdateField} />
                  <EditTransactionFieldForm key={`${detail.id}:occurred_on`} entry={detail} field="occurred_on" fieldLabel={labels.date} current={detail.occurredOn} csrfToken={csrfToken} submitLabel={labels.updateField} onUpdate={onUpdateField} />
                </div>
              ) : null}

              {detail.canVoid && !detail.voidedAt ? (
                <VoidTransactionForm detail={detail} csrfToken={csrfToken} labels={labels} onVoid={onVoid} />
              ) : null}
            </div>
          </div>
        </section>
      ) : null}

      {txns.canCreate ? (
        <>
        <button type="button" className={buttonVariants({ className: 'min-h-11 w-fit' })} onClick={() => { setCreateError(null); setCreateOpen(true) }}>
          <Plus size={16} aria-hidden /> {labels.create}
        </button>
        <Dialog open={createOpen} onClose={() => setCreateOpen(false)} title={labels.create} closeLabel={labels.close} size="form" preventClose={createBusy}>
          <div className="flex flex-col gap-4">
            {createError ? (
              <div ref={createErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>{createError}</div>
            ) : null}
            {formDraft.refundOfEntryId ? (
              <p role="status" className="text-sm">
                {labels.correctionRefundOf}: {formDraft.refundOfEntryId}{' '}
                <button
                  type="button"
                  className="text-primary underline underline-offset-4 hover:text-primary/80"
                  onClick={() => {
                    createForm.setFieldValue('refundOfEntryId', '')
                    createForm.setFieldValue('replacesEntryId', '')
                  }}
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
                  onClick={() => {
                    createForm.setFieldValue('refundOfEntryId', '')
                    createForm.setFieldValue('replacesEntryId', '')
                  }}
                >
                  {labels.clearCorrection}
                </button>
              </p>
            ) : null}
            <form method="post" action={basePath} onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }} className="grid gap-4 sm:grid-cols-2"><createForm.AppForm>
              <input type="hidden" name="csrf" value={csrfToken} />
              <input type="hidden" name="replacesEntryId" value={formDraft.replacesEntryId} />
              <input type="hidden" name="refundOfEntryId" value={formDraft.refundOfEntryId} />
              <div>
                <createForm.AppField name="description">
                  {(field) => (
                    <field.TextField
                      id="create-description"
                      name="description"
                      required
                      label={labels.description}
                      labelClassName={formLabelClass}
                      className={inputCls}
                    />
                  )}
                </createForm.AppField>
              </div>
              <div>
                <createForm.AppField name="direction">
                  {(field) => (
                    <SelectField id="create-direction" name="direction" required label={labels.direction} labelClassName={formLabelClass} className={selectCls} items={[{ value: 'in', label: labels.moneyIn }, { value: 'out', label: labels.moneyOut }]} />
                  )}
                </createForm.AppField>
              </div>
              <div>
                <createForm.AppField name="amount">
                  {(field) => (
                    <field.TextField
                      id="create-amount"
                      name="amount"
                      required
                      inputMode="decimal"
                      label={formDraft.amountMode === 'minor' ? labels.amountMinor : labels.amountDecimal}
                      labelClassName={formLabelClass}
                      help={labels.amountHelp}
                      helpClassName={formHintClass}
                      className={inputCls}
                    />
                  )}
                </createForm.AppField>
              </div>
              <div>
                <createForm.AppField name="amountMode">
                  {(field) => (
                    <SelectField id="create-amount-mode" name="amountMode" label={labels.amountFormat} labelClassName={formLabelClass} className={selectCls} items={[{ value: 'decimal', label: labels.amountDecimal }, { value: 'minor', label: labels.amountMinor }]} />
                  )}
                </createForm.AppField>
              </div>
              {usableCurrencies.length > 0 ? (
              <div>
                <createForm.AppField name="currency">
                  {(field) => (
                    <ComboboxField id="create-currency" name="currency" required label={labels.currency} labelClassName={formLabelClass} className={selectCls} items={[...usableCurrencies.map((c) => (
                        ({ value: String(c.code), label: c.code })
                      ))]} />
                  )}
                </createForm.AppField>
              </div>
              ) : (
                <input type="hidden" name="currency" value={formDraft.currency} />
              )}
              {methods.some((m) => m.enabled) ? (
              <div>
                <createForm.AppField name="paymentMethod">
                  {(field) => (
                    <ComboboxField id="create-method" name="paymentMethod" required label={labels.method} labelClassName={formLabelClass} className={selectCls} items={[{ value: '', label: labels.chooseMethod }, ...methods
                        .filter((m) => m.enabled)
                        .map((m) => (
                          ({ value: String(m.id), label: methodLabel(labels, m) })
                        ))]} />
                  )}
                </createForm.AppField>
              </div>
              ) : (
                <input type="hidden" name="paymentMethod" value={formDraft.paymentMethod} />
              )}
              <div>
                <createForm.AppField name="occurredOn">
                  {() => (
                    <DateField
                      id="create-date"
                      name="occurredOn"
                      required
                      label={labels.date}
                      labelClassName={formLabelClass}
                      className={inputCls}
                    />
                  )}
                </createForm.AppField>
              </div>
              <Collapsible
                key={`${formDraft.refundOfEntryId}:${formDraft.replacesEntryId}`}
                defaultOpen={Boolean(formDraft.clientId || formDraft.categoryId || formDraft.note)}
                className="sm:col-span-2"
                trigger={labels.advancedOptions}
                // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
                triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden"
              >
                <div className="mt-4 grid gap-4 sm:grid-cols-2">
              {activeCategories.length > 0 ? (
              <div>
                <createForm.AppField name="categoryId">
                  {(field) => (
                    <ComboboxField id="create-category" name="categoryId" label={labels.category} labelClassName={formLabelClass} help={formDraft.direction === 'in' ? labels.categoryDirection : undefined} helpClassName={formHintClass} className={selectCls} items={[{ value: '', label: labels.noCategory }, ...activeCategories.map((c) => (
                        ({ value: String(c.id), label: c.name })
                      ))]} />
                  )}
                </createForm.AppField>
              </div>
              ) : formDraft.categoryId ? (
                <input type="hidden" name="categoryId" value={formDraft.categoryId} />
              ) : null}
              <div>
                <createForm.AppField name="clientId">
                  {(field) => (
                    <ComboboxField id="create-client" name="clientId" label={labels.client} labelClassName={formLabelClass} className={selectCls} items={[{ value: '', label: labels.noClient }, ...txns.clientOptions.map((c) => (
                        ({ value: String(c.id), label: c.name })
                      ))]} />
                  )}
                </createForm.AppField>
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
                <createForm.AppField name="note">
                  {(field) => (
                    <field.TextField
                      id="create-note"
                      name="note"
                      label={labels.note}
                      labelClassName={formLabelClass}
                      className={inputCls}
                    />
                  )}
                </createForm.AppField>
              </div>
                </div>
              </Collapsible>
              <div className="flex flex-col-reverse gap-2 sm:col-span-2 sm:flex-row sm:justify-end">
                <button type="button" disabled={createBusy} className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} onClick={() => { createForm.reset(defaultCreateDraft); setCreateError(null); setCreateOpen(false) }}>
                  {labels.cancel}
                </button>
                <createForm.SubmitButton className="min-h-11">
                  {labels.create}
                </createForm.SubmitButton>
              </div>
            </createForm.AppForm></form>
          </div>
        </Dialog>
        </>
      ) : null}
    </div>
  )
}
