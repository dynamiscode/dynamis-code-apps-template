import { CatalogStock } from '../../../components/CatalogStock'
import { comparisonSearch, ComparisonReturn } from '../../../components/finance-comparison-return'
import { loadStock } from '../../../server/stock'
import { FilterPanel } from '../../../components/FilterPanel'
import { FilterActions, FilterCondition } from '../../../components/FilterCondition'
import { Collapsible } from '../../../components/ui/collapsible'
import { Dialog } from '../../../components/ui/dialog'
import { Select } from '../../../components/ui/select'
import { badgeVariants } from '../../../components/ui/badge'
import { alertVariants } from '../../../components/ui/alert'
import { Button, buttonVariants } from '../../../components/ui/button'
import { Checkbox } from '../../../components/ui/checkbox'
import { Input } from '../../../components/ui/input'
import { RecordActionsMenu, RecordSelectionBar } from '../../../components/RecordTableActions'
import { entityAction } from '../../../lib/record-actions'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { createFileRoute, useRouter } from '@tanstack/react-router'
import { useMutation, useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useSelector, type AppFieldExtendedReactFormApi, type FormValidateOrFn, type FormAsyncValidateOrFn } from '@tanstack/react-form'
import { useAppForm, TextField, SelectField, ComboboxField, TextareaField, CheckboxField, SubmitButton, NumberField, TimeField, FIELD_CLASS } from '../../../lib/app-form'
import { parseRouteId } from '../../../lib/route-id'
import { useServerFn } from '@tanstack/react-start'
import { z } from 'zod'
import {
  addWorkspaceCatalogPrice,
  archiveWorkspaceCatalogEntry,
  createWorkspaceCatalogEntry,
  deleteWorkspaceCatalogEntry,
  deleteWorkspaceCatalogPrice,
  updateWorkspaceCatalogEntry,
  updateWorkspaceCatalogPrice,
  workspaceCatalogOptions,
} from '../../../server/catalog'
import {headingSectionClass, MUTED_TEXT, formHintClass, formLabelClass, pageStackClass, stickyTableHeadClass} from '../../../lib/table-classes'
import { PageHeader } from '../../../components/PageHeader'
import { FinanceReportReturn } from '../../../components/finance-report-return'
import { StatCard } from '../../../components/charts'
import { Coins, Plus, Tag } from 'lucide-react'
import { EmptyState } from '../../../lib/empty-state'
import { handleCatalogMutation } from '../../../server/catalog-native'
import {
  columnFilteringFeature,
  createFilteredRowModel,
  createSortedRowModel,
  rowSortingFeature,
  tableFeatures,
  useTable,
  type ColumnDef,
  type ColumnFilter,
  type SortingState,
} from '@tanstack/react-table'
import { resolveUpdater } from '../../../lib/server-table'
import { withCommonLabels, useLocale, type Locale, useLabels } from '../../../lib/locale'
import { formatMoney, formatNumber } from '../../../lib/format'
import { RoutePending, TableRouteError, InvalidIdScreen } from '../../../lib/route-boundaries'
import { goToLogin, throwSignedOut } from '../../../lib/auth-redirects'
import { buildHref } from '../../../lib/search-params'
import { SortHeaderCell } from '../../../lib/sort-header'

// Catalog is the only client-processed list (TABLE-02): the loader returns
// every entry, so filtering (status) and sorting (name/duration) run in the
// client row models — no manual* flags. There is no pagination here today,
// so rowPaginationFeature is deliberately not registered (it would slice
// the list). Prices stay rendered inside the cell (TABLE-19 choice): an
// expanding sub-row model needs a unified entry/price row type and its
// collapsed state is client-only, which would hide prices from SSR/no-JS.
const catalogTableFeatures = tableFeatures({
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  columnFilteringFeature,
  filteredRowModel: createFilteredRowModel(),
})
type CatalogTableFeatures = typeof catalogTableFeatures
import type {
  CatalogArchiveSelection,
  CatalogCurrency,
  CatalogEntry,
  CatalogPrice,
  CatalogPriceInput,
  CreateCatalogEntryRequest,
  DeleteCatalogEntryRequest,
  DeleteCatalogPriceRequest,
  Problem,
  UpdateCatalogEntryRequest,
  UpdateCatalogPriceRequest,
  WorkspaceCatalogContext,
} from '../../../server/private-ui-types'

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator)
const catalogTextParam = z
  .union([z.string(), z.custom<number>((value) => typeof value === 'number'), z.boolean()])
  .transform((value) => {
    const text = String(value)
    return text !== '' ? text : undefined
  })
  .optional()
  .catch(undefined)
  .prefault(undefined)

const catalogSearchSchema = z.object({
  ...comparisonSearch,
  includeArchived: catalogTextParam,
  entry: catalogTextParam,
  create: catalogTextParam,
  sort: catalogTextParam,
  direction: catalogTextParam,
  created: catalogTextParam,
  stockSaved: catalogTextParam,
  reportReturn: catalogTextParam,
})

type CatalogSearch = z.infer<typeof catalogSearchSchema>

// Legacy catalog strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  title: 'Catalog', description: 'Manage items and their price options.',
  signedOut: 'Sign in to manage the catalog.',
  disabledTitle: 'Catalog unavailable',
  disabledBody: 'Catalog is unavailable for this workspace. Ask an administrator if you need access.',
  create: 'Add item', newItem: 'New item', createAction: 'Create', cancel: 'Cancel', close: 'Close', save: 'Save',
  entryDetails: 'Item details', editEntry: 'Edit item', prices: 'Price options',
  addPrice: 'Add price', editPrice: 'Edit price', deletePrice: 'Delete price',
  selectRow: 'Select {name}', selectPage: 'Select all catalog items on this page',
  deletePriceConfirm: 'Delete this price permanently? Each item must keep at least one price.',
  deleteConfirm: 'Delete this item permanently? This cannot be undone.',
  confirm: 'Confirm', delete: 'Delete', archive: 'Archive', restore: 'Restore',
  back: 'Back to catalog', status: 'Status', active: 'Active', archived: 'Archived',
  filters: 'Filters', filterOperator: 'Operator', equals: 'is', applyFilters: 'Apply filters',
  archiveStatus: 'Archive status', allRecords: 'All records', removeArchiveFilter: 'Remove archive status filter',
  name: 'Name', duration: 'Duration in minutes (optional)', durationLabel: 'Duration',
  durationDecrease: 'Decrease duration', durationIncrease: 'Increase duration',
  notSet: 'Not set', firstPrice: 'First price', advancedPricing: 'Advanced pricing options',
  createAmount: 'Price (optional)', amount: 'Amount (fixed prices only)',
  priceHelp: 'For a fixed price, enter an amount. For a manual price, leave the amount empty.',
  mode: 'Pricing mode', fixed: 'Fixed price', manual: 'Manual price',
  currency: 'Currency', currencyUnavailable: 'Not available in this workspace',
  decimals: 'decimal places', variant: 'Variant', eligibility: 'Eligibility (optional)',
  emptyTitle: 'No items yet', emptyDescription: 'Add an item to start building your catalog.',
  empty: 'No items yet.', emptyArchived: 'No archived items.',
  invalid: 'Check the required fields, use a positive duration if provided, and enter a non-negative fixed amount with no more decimal places than the selected currency allows.',
  lastPrice: 'An item must have at least one price.',
  inUse: 'This item is in use. Archive it instead of deleting it.',
  priceConflict: 'This price changed. Review the current value and retry your change.',
  changed: 'Something went wrong. Try again.',
  notFound: 'This item could not be found. The catalog has been refreshed.',
  failure: 'The catalog request could not be completed. Review the current catalog and try again.',
  forbidden: 'You do not have permission to make this change.',
  saved: 'Item saved.', open: 'Open', actions: 'Actions',
  deleteConfirmationRequired: 'Confirm that you want to delete this item.',
  tableScroll: 'Scroll horizontally, or focus the table and use the arrow keys.',
  summary: 'Catalog summary', summaryEntries: 'Items', summaryPrices: 'Prices',
  summaryFixed: 'fixed prices', summaryManual: 'manual prices',
  priceStats: 'Fixed prices by currency', minPrice: 'Minimum', maxPrice: 'Maximum', averagePrice: 'Average',
  noFixedPrices: 'No fixed prices yet.',
  summaryNote: 'Totals cover all items, including archived ones, regardless of the status filter.',
}, {
  title: 'Catálogo', description: 'Administra los elementos y sus opciones de precio.',
  signedOut: 'Inicia sesión para gestionar el catálogo.',
  disabledTitle: 'Catálogo no disponible',
  disabledBody: 'El catálogo no está disponible para este espacio de trabajo. Pide acceso a un administrador si lo necesitas.',
  create: 'Añadir elemento', newItem: 'Nuevo elemento', createAction: 'Crear', cancel: 'Cancelar', close: 'Cerrar', save: 'Guardar',
  entryDetails: 'Detalles del elemento', editEntry: 'Editar elemento', prices: 'Opciones de precio',
  addPrice: 'Añadir precio', editPrice: 'Editar precio', deletePrice: 'Eliminar precio',
  selectRow: 'Seleccionar {name}', selectPage: 'Seleccionar todos los elementos del catálogo de esta página',
  deletePriceConfirm: '¿Eliminar este precio permanentemente? Cada elemento debe conservar al menos un precio.',
  deleteConfirm: '¿Eliminar este elemento permanentemente? Esta acción no se puede deshacer.',
  confirm: 'Confirmar', delete: 'Eliminar', archive: 'Archivar', restore: 'Restaurar',
  back: 'Volver al catálogo', status: 'Estado', active: 'Activas', archived: 'Archivada',
  filters: 'Filtros', filterOperator: 'Operador', equals: 'es', applyFilters: 'Aplicar filtros',
  archiveStatus: 'Estado de archivo', allRecords: 'Todos los registros', removeArchiveFilter: 'Quitar filtro de estado de archivo',
  name: 'Nombre', duration: 'Duración en minutos (opcional)', durationLabel: 'Duración',
  durationDecrease: 'Reducir duración', durationIncrease: 'Aumentar duración',
  notSet: 'Sin definir', firstPrice: 'Primer precio', advancedPricing: 'Opciones avanzadas de precio',
  createAmount: 'Precio (opcional)', amount: 'Importe (solo precios fijos)',
  priceHelp: 'Para un precio fijo, introduce un importe. Para un precio manual, deja el importe vacío.',
  mode: 'Tipo de precio', fixed: 'Precio fijo', manual: 'Precio manual',
  currency: 'Moneda', currencyUnavailable: 'No disponible en este espacio de trabajo',
  decimals: 'decimales', variant: 'Variante', eligibility: 'Elegibilidad (opcional)',
  emptyTitle: 'Aún no hay elementos', emptyDescription: 'Añade un elemento para empezar a crear tu catálogo.',
  empty: 'Aún no hay elementos.', emptyArchived: 'No hay elementos archivados.',
  invalid: 'Revisa los campos obligatorios, usa una duración positiva si corresponde e introduce un importe fijo no negativo con los decimales permitidos por la moneda seleccionada.',
  lastPrice: 'Un elemento debe tener al menos un precio.',
  inUse: 'Este elemento está en uso. Archívalo en lugar de eliminarlo.',
  priceConflict: 'Este precio cambió. Revisa el valor actual y vuelve a intentar el cambio.',
  changed: 'Algo salió mal. Inténtalo de nuevo.',
  notFound: 'No se encontró este elemento. El catálogo se ha actualizado.',
  failure: 'No se pudo completar la solicitud del catálogo. Revisa el catálogo actual e inténtalo de nuevo.',
  forbidden: 'No tienes permiso para hacer este cambio.',
  saved: 'Elemento guardado.', open: 'Abrir', actions: 'Acciones',
  deleteConfirmationRequired: 'Confirma que quieres eliminar este elemento.',
  tableScroll: 'Desplázate horizontalmente o enfoca la tabla y usa las teclas de flecha.',
  summary: 'Resumen del catálogo', summaryEntries: 'Elementos', summaryPrices: 'Precios',
  summaryFixed: 'precios fijos', summaryManual: 'precios manuales',
  priceStats: 'Precios fijos por moneda', minPrice: 'Mínimo', maxPrice: 'Máximo', averagePrice: 'Promedio',
  noFixedPrices: 'Aún no hay precios fijos.',
  summaryNote: 'Los totales cubren todos los elementos, incluidos los archivados, sin importar el filtro de estado.',
})

export const Route = createFileRoute('/workspaces/$workspaceId/catalog')({
  server: { handlers: { POST: ({ request, params }) => handleCatalogMutation(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Catalog' }] }),
  validateSearch: catalogSearchSchema,
  // Reference data (entries/currencies/prices): bounded 30s freshness; mutations invalidate
  // the catalog query, so catalog edits never wait out the window. Once stale, reload blocks.
  staleTime: 30_000,
  loaderDeps: ({ search }) => ({ entry: search.entry }),
  loader: {
    staleReloadMode: 'blocking',
    handler: async ({ params, context, deps }: { params: { workspaceId: string }; context: { queryClient: QueryClient }; deps: { entry?: string } }) => {
      const workspaceId = parseRouteId(params.workspaceId)
      const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/catalog`
      if (workspaceId === null) {
        return { status: 'denied' as const, context: null, csrf: '', stock: null }
      }
      // QUERY-17 + QUERY-10: catalog is critical page data, so the loader
      // prefetch is mandatory and awaited (no .catch noop); a failed load
      // propagates to the error boundary as before. The suspense read in
      // CatalogContent then resolves synchronously from this same entry.
      const result = await context.queryClient.query(workspaceCatalogOptions({ workspaceId }))
      if (result.status === 'signed-out') {
        throwSignedOut({ returnTo })
      }
      const entryCount = result.context?.entries.length ?? 0
      if (result.status === 'ok' && import.meta.env.DEV && entryCount > 500) {
        console.warn(`[R210] /workspaces/$workspaceId/catalog loader returned ${entryCount} rows (>500)`)
      }
      const stock = result.status === 'ok' && deps.entry && result.context?.entries.some((entry) => entry.id === deps.entry)
        ? await loadStock({ data: { workspaceId, entryId: deps.entry } })
        : null
      return { ...result, stock }
    },
  },
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  component: CatalogPage,
})

type PriceDraft = {
  mode: string
  amount: string
  currency: string
  variant: string
  eligibility: string
}

function defaultCurrency(currencies: CatalogCurrency[]): string {
  return currencies.find((c) => c.default)?.code ?? currencies[0]?.code ?? ''
}

function priceToDraft(price: CatalogPrice, currencies: CatalogCurrency[]): PriceDraft {
  return {
    mode: price.mode,
    amount: price.amount ?? '',
    currency: price.currency || defaultCurrency(currencies),
    variant: price.variant,
    eligibility: price.eligibility,
  }
}

function draftToInput(draft: PriceDraft) {
  return {
    mode: draft.mode,
    amount: draft.mode === 'manual' || draft.amount.trim() === '' ? null : draft.amount.trim(),
    currency: draft.currency,
    variant: draft.variant,
    eligibility: draft.eligibility,
  }
}

function parseDuration(raw: string): number | null | undefined {
  if (raw.trim() === '') return null
  const value = Number(raw)
  return Number.isInteger(value) ? value : undefined
}

type CurrencyPriceStats = { code: string; count: number; min: string; max: string; average: string }

// Exact decimal handling: amounts stay as scaled integers, never floats.
function parseDecimalAmount(raw: string): { digits: bigint; scale: number } | null {
  const match = /^(\d+)(?:\.(\d+))?$/.exec(raw.trim())
  if (!match) return null
  const fraction = match[2] ?? ''
  return { digits: BigInt(match[1] + fraction), scale: fraction.length }
}

function formatScaledAmount(value: bigint, scale: number): string {
  const digits = value.toString().padStart(scale + 1, '0')
  if (scale === 0) return digits
  return `${digits.slice(0, -scale)}.${digits.slice(-scale)}`
}

// Aggregates over the complete entries set (never the status/detail-filtered
// view): archived entries stay in every total and are also broken out, and a
// disabled catalog aggregates the entries it returned instead of zeroing.
// Fixed-price stats cover non-empty amounts only; manual prices have none.
function catalogAggregates(entries: CatalogEntry[], currencies: CatalogCurrency[]) {
  const decimalsByCode = new Map(currencies.map((c) => [c.code, c.decimals]))
  const amountsByCurrency = new Map<string, { digits: bigint; scale: number }[]>()
  let activeEntries = 0
  let archivedEntries = 0
  let totalPrices = 0
  let fixedPrices = 0
  let manualPrices = 0
  for (const entry of entries) {
    if (entry.archived) archivedEntries += 1
    else activeEntries += 1
    for (const price of entry.prices ?? []) {
      totalPrices += 1
      const amount = price.amount?.trim() ?? ''
      if (amount === '') { manualPrices += 1; continue }
      fixedPrices += 1
      const parsed = parseDecimalAmount(amount)
      if (!parsed) continue
      const list = amountsByCurrency.get(price.currency) ?? []
      list.push(parsed)
      amountsByCurrency.set(price.currency, list)
    }
  }
  const byCurrency: CurrencyPriceStats[] = [...amountsByCurrency.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([code, amounts]) => {
      const scale = Math.max(decimalsByCode.get(code) ?? 0, ...amounts.map((a) => a.scale))
      const unit = BigInt(10) ** BigInt(scale)
      const scaled = amounts.map((a) => a.digits * (unit / (BigInt(10) ** BigInt(a.scale))))
      const count = BigInt(scaled.length)
      const sum = scaled.reduce((total, value) => total + value, BigInt(0))
      let average = sum / count
      if ((sum % count) * BigInt(2) >= count) average += BigInt(1)
      return {
        code,
        count: scaled.length,
        min: formatScaledAmount(scaled.reduce((lo, v) => (v < lo ? v : lo)), scale),
        max: formatScaledAmount(scaled.reduce((hi, v) => (v > hi ? v : hi)), scale),
        average: formatScaledAmount(average, scale),
      }
    })
  return { totalEntries: entries.length, activeEntries, archivedEntries, totalPrices, fixedPrices, manualPrices, byCurrency }
}

type CatalogLabels = (typeof LABELS)[Locale]
type CreateEntryValues = { name: string; duration_minutes: string; amount: string; currency: string }
type EditEntryValues = { name: string; duration_minutes: string }

// One price-form hook per add/edit instance so both share PriceFields with
// an exact form type; defaults arrive from the caller (blank add draft or
// priceToDraft for an existing price).
function useCatalogPriceForm(initial: PriceDraft, onSubmit: (draft: PriceDraft) => void) {
  return useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value }) => { onSubmit(value) },
  })
}
type PriceForm = AppFieldExtendedReactFormApi<
  PriceDraft,
  FormValidateOrFn<PriceDraft> | undefined,
  FormValidateOrFn<PriceDraft> | undefined,
  FormAsyncValidateOrFn<PriceDraft> | undefined,
  FormValidateOrFn<PriceDraft> | undefined,
  FormAsyncValidateOrFn<PriceDraft> | undefined,
  FormValidateOrFn<PriceDraft> | undefined,
  FormAsyncValidateOrFn<PriceDraft> | undefined,
  FormValidateOrFn<PriceDraft> | undefined,
  FormAsyncValidateOrFn<PriceDraft> | undefined,
  FormAsyncValidateOrFn<PriceDraft> | undefined,
  unknown,
  { TextField: typeof TextField; TextareaField: typeof TextareaField; CheckboxField: typeof CheckboxField; TimeField: typeof TimeField },
  { SubmitButton: typeof SubmitButton }
>

// priceFields semantics preserved: mode fixed-then-manual, amount disabled
// in manual mode, currency fallback option for a code no longer listed,
// variant required, eligibility optional.
function PriceFields({ form, idPrefix, amountLabel, labels, currencies }: {
  form: PriceForm
  idPrefix: string
  amountLabel: string
  labels: CatalogLabels
  currencies: CatalogCurrency[]
}) {
  const mode = useSelector(form.store, (state) => state.values.mode)
  const currency = useSelector(form.store, (state) => state.values.currency)
  return (
    <>
      <form.AppField name="mode">
        {(field) => (
          <SelectField id={`${idPrefix}-mode`} label={labels.mode} labelClassName={formLabelClass} className={FIELD_CLASS} items={[{ value: 'fixed', label: labels.fixed }, { value: 'manual', label: labels.manual }]} />
        )}
      </form.AppField>
      <form.AppField name="amount">
        {(field) => (
          <field.TextField
            id={`${idPrefix}-amount`} label={amountLabel} labelClassName={formLabelClass}
            type="text" inputMode="decimal" autoComplete="off" disabled={mode === 'manual'}
            className={FIELD_CLASS}
          />
        )}
      </form.AppField>
      <p className={MUTED_TEXT}>{labels.priceHelp}</p>
      <form.AppField name="currency">
        {(field) => (
          <ComboboxField id={`${idPrefix}-currency`} label={labels.currency} labelClassName={formLabelClass} required className={FIELD_CLASS} items={[...currencies.map((c) => (
              ({ value: String(c.code), label: `${c.code} — ${c.decimals} ${labels.decimals}` })
            )), ...(currency && !currencies.some((c) => c.code === currency) ? [{ value: String(currency), label: `${currency} — ${labels.currencyUnavailable}` }] : [])]} />
        )}
      </form.AppField>
      <form.AppField name="variant">
        {(field) => (
          <field.TextField
            id={`${idPrefix}-variant`} label={labels.variant} labelClassName={formLabelClass}
            type="text" required autoComplete="off"
            className={FIELD_CLASS}
          />
        )}
      </form.AppField>
      <form.AppField name="eligibility">
        {(field) => (
          <field.TextField
            id={`${idPrefix}-eligibility`} label={labels.eligibility} labelClassName={formLabelClass}
            type="text" autoComplete="off"
            className={FIELD_CLASS}
          />
        )}
      </form.AppField>
    </>
  )
}

function CreateEntryForm({ labels, currencies, csrf, locale, basePath, busy, error, onCancel, onSubmit }: {
  labels: CatalogLabels
  currencies: CatalogCurrency[]
  csrf: string
  locale: string
  basePath: string
  busy: boolean
  error: string | null
  onCancel: () => void
  onSubmit: (value: CreateEntryValues) => void
}) {
  const form = useAppForm({
    defaultValues: { name: '', duration_minutes: '', amount: '', currency: defaultCurrency(currencies) },
    onSubmit: async ({ value }) => { onSubmit(value) },
  })
  const currency = useSelector(form.store, (state) => state.values.currency)
  const [advancedOpen, setAdvancedOpen] = useState(false)
  useEffect(() => { if (error) setAdvancedOpen(true) }, [error])
  return (
    <form className="mt-4 flex flex-col gap-4" method="post" action={basePath} noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}><form.AppForm>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <h3 className="font-semibold">{labels.entryDetails}</h3>
      <div>
        <form.AppField name="name">
          {(field) => (
            <field.TextField
              id="catalog-create-name" label={labels.name} labelClassName={formLabelClass}
              type="text" required autoComplete="off"
              className={FIELD_CLASS}
            />
          )}
        </form.AppField>
      </div>
      <h3 className="font-semibold">{labels.firstPrice}</h3>
      <p className={MUTED_TEXT}>{labels.priceHelp}</p>
      <div>
        <form.AppField name="amount">
          {(field) => (
            <field.TextField
              id="catalog-create-amount" label={labels.createAmount} labelClassName={formLabelClass}
              type="text" inputMode="decimal" autoComplete="off"
              help={labels.priceHelp} helpId="catalog-create-amount-help" helpClassName={formHintClass}
              className={FIELD_CLASS}
            />
          )}
        </form.AppField>
      </div>
      <Collapsible
        open={advancedOpen}
        onOpenChange={setAdvancedOpen}
        trigger={labels.advancedPricing}
        // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
        triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden"
        panelClassName="mt-3"
      >
        <div className="flex flex-col gap-4">
          <div>
            <form.AppField name="duration_minutes">
              {() => (
                <NumberField
                  id="catalog-create-duration" label={labels.duration} labelClassName={formLabelClass}
                  min={1} step={1}
                  decrementLabel={labels.durationDecrease} incrementLabel={labels.durationIncrease}
                  className={FIELD_CLASS}
                />
              )}
            </form.AppField>
          </div>
          <div>
            <form.AppField name="currency">
              {(field) => (
                <ComboboxField id="catalog-create-currency" label={labels.currency} labelClassName={formLabelClass} required className={FIELD_CLASS} items={[...currencies.map((c) => (
                    ({ value: String(c.code), label: `${c.code} — ${c.decimals} ${labels.decimals}` })
                  )), ...(currency && !currencies.some((c) => c.code === currency) ? [{ value: String(currency), label: `${currency} — ${labels.currencyUnavailable}` }] : [])]} />
              )}
            </form.AppField>
          </div>
          <p className={MUTED_TEXT}>{labels.variant}: Standard</p>
        </div>
      </Collapsible>
      <div className="flex flex-wrap gap-2">
        <form.SubmitButton className="min-h-11" disabled={busy}>{labels.createAction}</form.SubmitButton>
        <button type="button" className={buttonVariants({ variant: "outline", className: "min-h-11" })} disabled={busy} onClick={onCancel}>{labels.cancel}</button>
      </div>
    </form.AppForm></form>
  )
}

function EditEntryForm({ labels, entry, csrf, locale, basePath, busy, onCancel, onSave }: {
  labels: CatalogLabels
  entry: CatalogEntry
  csrf: string
  locale: string
  basePath: string
  busy: boolean
  onCancel: () => void
  onSave: (value: EditEntryValues) => void
}) {
  const form = useAppForm({
    defaultValues: {
      name: entry.name,
      duration_minutes: entry.durationMinutes === null || entry.durationMinutes === undefined ? '' : String(entry.durationMinutes),
    },
    onSubmit: async ({ value }) => { onSave(value) },
  })
  return (
    <form className="mt-4 flex flex-col gap-4" method="post" action={basePath} noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}><form.AppForm>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="action" value="edit-entry" />
      <input type="hidden" name="entry" value={entry.id} />
      <input type="hidden" name="revision" value={entry.revision} />
      <div>
        <form.AppField name="name">
          {(field) => (
            <field.TextField
              id="catalog-entry-name" label={labels.name} labelClassName={formLabelClass}
              type="text" required autoComplete="off"
              className={FIELD_CLASS}
            />
          )}
        </form.AppField>
      </div>
      <div>
        <form.AppField name="duration_minutes">
          {() => (
            <NumberField
              id="catalog-entry-duration" label={labels.duration} labelClassName={formLabelClass}
              min={1} step={1}
              decrementLabel={labels.durationDecrease} incrementLabel={labels.durationIncrease}
              className={FIELD_CLASS}
            />
          )}
        </form.AppField>
      </div>
      <div className="flex flex-wrap gap-2">
        <form.SubmitButton className="min-h-11" disabled={busy}>{labels.save}</form.SubmitButton>
        <Button type="button" variant="outline" className="min-h-11" disabled={busy} onClick={onCancel}>{labels.cancel}</Button>
      </div>
    </form.AppForm></form>
  )
}

function AddPriceForm({ labels, currencies, csrf, locale, basePath, entry, busy, onCancel, onAdd }: {
  labels: CatalogLabels
  currencies: CatalogCurrency[]
  csrf: string
  locale: string
  basePath: string
  entry: CatalogEntry
  busy: boolean
  onCancel: () => void
  onAdd: (draft: PriceDraft) => void
}) {
  const form = useCatalogPriceForm(
    { mode: 'manual', amount: '', currency: defaultCurrency(currencies), variant: '', eligibility: '' },
    onAdd,
  )
  return (
    <form className="mt-4 flex flex-col gap-4" method="post" action={basePath} noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}><form.AppForm>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="action" value="add-price" />
      <input type="hidden" name="entry" value={entry.id} />
      <PriceFields form={form} idPrefix={`catalog-add-${entry.id}`} amountLabel={labels.amount} labels={labels} currencies={currencies} />
      <div className="flex flex-wrap gap-2">
        <form.SubmitButton className="min-h-11" disabled={busy}>{labels.addPrice}</form.SubmitButton>
        <Button type="button" variant="outline" className="min-h-11" disabled={busy} onClick={onCancel}>{labels.cancel}</Button>
      </div>
    </form.AppForm></form>
  )
}

function EditPriceForm({ labels, currencies, csrf, locale, basePath, entry, price, summary, busy, onCancel, onSave }: {
  labels: CatalogLabels
  currencies: CatalogCurrency[]
  csrf: string
  locale: string
  basePath: string
  entry: CatalogEntry
  price: CatalogPrice
  summary: ReactNode
  busy: boolean
  onCancel: () => void
  onSave: (draft: PriceDraft) => void
}) {
  const form = useCatalogPriceForm(priceToDraft(price, currencies), onSave)
  return (
    <form className="flex flex-col gap-4" method="post" action={basePath} noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}><form.AppForm>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="action" value="edit-price" />
      <input type="hidden" name="entry" value={entry.id} />
      <input type="hidden" name="price" value={price.id} />
      <input type="hidden" name="revision" value={price.revision} />
      {summary}
      <PriceFields form={form} idPrefix={`catalog-edit-${price.id}`} amountLabel={labels.amount} labels={labels} currencies={currencies} />
      <div className="flex flex-wrap gap-2">
        <form.SubmitButton className="min-h-11" disabled={busy}>{labels.save}</form.SubmitButton>
        <Button type="button" variant="outline" className="min-h-11" disabled={busy} onClick={onCancel}>{labels.cancel}</Button>
      </div>
    </form.AppForm></form>
  )
}

function CatalogPage() {
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) renders the denied
  // view here instead of querying. Valid ids render via CatalogContent,
  // whose options the loader already prefetched (mandatory await above):
  // on SSR the dehydrated cache entry is present before hydration and on
  // client navigation the loader awaits the same entry before this
  // component commits, so the suspense read resolves synchronously in
  // both paths — no hydration suspend, no mismatch. select (QUERY-11,
  // in workspaceCatalogOptions) derives the identical view on server
  // and client. signed-out never reaches here (loader redirects);
  // denied arrives as a resolved value, not a throw; only a failed load
  // throws, to this route's errorComponent (ROUTER-16, verified below).
  // Any residual suspend (cache miss) falls to pendingComponent.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <CatalogContent routeWorkspaceId={routeWorkspaceId} />
}

function CatalogContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const params = Route.useParams()
  const search = Route.useSearch()
  const { stock } = Route.useLoaderData()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). `?entry=`/`includeArchived`
  // stay render/filter state seeded from search below (TABLE client-mode),
  // never query identity — the server payload is the full entry set either
  // way. The select-flattened view gives context/csrf directly.
  const { data } = useSuspenseQuery(workspaceCatalogOptions({ workspaceId: routeWorkspaceId }))
  const locale = useLocale()
  const labels = LABELS[locale]
  const router = useRouter()
  const queryClient = useQueryClient()
  const navigate = Route.useNavigate()
  const errorRef = useRef<HTMLDivElement>(null)

  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(search.created === '1' ? labels.saved : null)
  const [editingEntry, setEditingEntry] = useState(false)
  const [addingPrice, setAddingPrice] = useState(false)
  const [editingPrices, setEditingPrices] = useState<Record<string, boolean>>({})
  const [confirmDeleteEntry, setConfirmDeleteEntry] = useState(false)
  const [selectedIds, setSelectedIds] = useState<Record<string, boolean>>({})
  const [confirmDeletePriceId, setConfirmDeletePriceId] = useState('')
  const [filterOpen, setFilterOpen] = useState(false)
  const [hydrated, setHydrated] = useState(false)
  useEffect(() => { setHydrated(true) }, [])

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  // Message-only problem mapping (QUERY-23): conflict codes (409 family:
  // catalog-price-conflict / catalog-changed / catalog-not-found) and 401
  // used to invalidate here; the mutation onSettled below is now the single
  // refresh point, so messages are preserved and the refresh still happens.
  function showProblem(code: string | undefined, status: number) {
    if (code === 'catalog-invalid') { setError(labels.invalid); return }
    if (code === 'catalog-last-price') { setError(labels.lastPrice); return }
    if (code === 'catalog-in-use') { setError(labels.inUse); return }
    if (code === 'catalog-price-conflict') { setError(labels.priceConflict); return }
    if (code === 'catalog-changed') { setError(labels.changed); return }
    if (code === 'catalog-not-found') { setError(labels.notFound); return }
    if (code === 'forbidden' || code === 'workspace-forbidden' || status === 403) { setError(labels.forbidden); return }
    if (status === 401) { goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/catalog`); return }
    setError(labels.failure)
  }

  // Server fns return problems as values (not throws): success closes the
  // form / navigates, a problem maps to its message, anything else fails.
  function settleCatalogOutcome(
    outcome: { status: number; result: unknown | null; problem: Problem | null },
    succeeded: boolean,
    onSucceeded: () => void,
  ) {
    if (succeeded && outcome.result) { onSucceeded(); return }
    if (outcome.problem) { showProblem(outcome.problem.code, outcome.status); return }
    setError(labels.failure)
  }

  const context: WorkspaceCatalogContext | null = data.context
  // Create form disclosure: initial open preserves ?create=true deep links
  // and the legacy !canRead render.
  const [createOpen, setCreateOpen] = useState(search.create === 'true' || !context?.canRead)
  useEffect(() => { if (search.create === 'true') setCreateOpen(true) }, [search.create])
  const basePath = `/workspaces/${encodeURIComponent(params.workspaceId)}/catalog`
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.csrf
  const includeArchived = search.includeArchived === 'true'
  const archiveStatus = includeArchived ? 'true' : search.includeArchived === 'all' ? 'all' : 'false'
  const allEntries = context?.entries ?? []

  const detailHref = (entry: CatalogEntry) => {
    const query = new URLSearchParams()
    query.set('entry', entry.id)
    if (search.sort) query.set('sort', search.sort)
    if (search.direction) query.set('direction', search.direction)
    return `${basePath}?${query.toString()}`
  }

  const durationText = (entry: CatalogEntry) =>
    entry.durationMinutes === null || entry.durationMinutes === undefined
      ? labels.notSet
      : `${formatNumber(entry.durationMinutes, locale)} min`

  // Status is a filter-only column: never rendered as a header/cell below.
  const catalogColumns: ColumnDef<CatalogTableFeatures, CatalogEntry>[] = [
    {
      id: 'name',
      header: labels.name,
      accessorFn: (entry) => entry.name,
      sortFn: (rowA, rowB) =>
        rowA.original.name.toLowerCase().localeCompare(rowB.original.name.toLowerCase()),
      cell: ({ row }) => (
        <>
          <a href={detailHref(row.original)} className="text-primary underline underline-offset-4 hover:text-primary/80">
            {row.original.name}
          </a>
          {row.original.archived ? <span className={badgeVariants({ className: 'ml-2' })}>{labels.archived}</span> : null}
        </>
      ),
    },
    {
      id: 'duration',
      header: labels.durationLabel,
      accessorFn: (entry) => entry.durationMinutes ?? null,
      sortUndefined: false,
      sortFn: (rowA, rowB) => {
        const da = rowA.original.durationMinutes ?? null
        const db = rowB.original.durationMinutes ?? null
        return da === null && db === null ? 0 : da === null ? -1 : db === null ? 1 : da - db
      },
      cell: ({ row }) => durationText(row.original),
    },
    {
      id: 'status',
      header: labels.status,
      accessorFn: (entry) => (entry.archived ? 'archived' : 'active'),
      enableSorting: false,
      filterFn: (row, columnId, filterValue) => row.getValue(columnId) === filterValue,
    },
    {
      id: 'prices',
      header: labels.prices,
      enableSorting: false,
      enableColumnFilter: false,
      cell: ({ row }) => (
        <>
          {row.original.prices.length === 0 ? labels.notSet : row.original.prices.map((price) => (
            <span key={price.id} className="mr-2">
              {price.variant}: {price.amount ? formatPriceAmount(price.amount, price.currency) : `${labels.manual} ${price.currency}`}
            </span>
          ))}
        </>
      ),
    },
    { id: 'actions', header: labels.actions, enableSorting: false, enableColumnFilter: false },
  ]

  // URL search stays the source of truth (SSR/no-JS): sorting/filter state is
  // seeded from it, and the sync-back handlers write the same params. The
  // native sort anchors and status form remain the primary controls.
  const seededSorting: SortingState =
    !search.entry && (search.sort === 'name' || search.sort === 'duration')
      ? [{ id: search.sort, desc: search.direction === 'desc' }]
      : []
  const seededColumnFilters: ColumnFilter[] = search.entry || archiveStatus === 'all'
    ? []
    : [{ id: 'status', value: includeArchived ? 'archived' : 'active' }]

  const table = useTable({
    features: catalogTableFeatures,
    columns: catalogColumns,
    data: allEntries,
    getRowId: (entry) => entry.id,
    state: { sorting: seededSorting, columnFilters: seededColumnFilters },
    onSortingChange: (updater) => {
      const first = resolveUpdater(updater, seededSorting)[0]
      void navigate({
        replace: true,
        search: (prev: CatalogSearch) => ({
          ...prev,
          sort: first ? first.id : undefined,
          direction: first ? (first.desc ? 'desc' : 'asc') : undefined,
        }),
      })
    },
    onColumnFiltersChange: (updater) => {
      const next = resolveUpdater(updater, seededColumnFilters)
      const status = next.find((filter) => filter.id === 'status')?.value
      void navigate({
        replace: true,
        search: (prev: CatalogSearch) => ({ ...prev, includeArchived: status === 'archived' ? 'true' : status === 'active' ? undefined : 'all' }),
      })
    },
  })
  const visible = table.getRowModel().rows.map((row) => row.original)

  // QUERY-21/23 + START-06: JS mutations over the catalog server fns via
  // useServerFn (same {data} call shape as the direct calls they replace);
  // onError covers thrown failures only; onSettled returns the catalog query
  // invalidation (success, 409 conflict) so the refresh is part of the
  // pending span. 401 hard-navigates to /login via goToLogin (R14 policy).
  const createEntryFn = useServerFn(createWorkspaceCatalogEntry)
  const updateEntryFn = useServerFn(updateWorkspaceCatalogEntry)
  const archiveEntryFn = useServerFn(archiveWorkspaceCatalogEntry)
  const deleteEntryFn = useServerFn(deleteWorkspaceCatalogEntry)
  const addPriceFn = useServerFn(addWorkspaceCatalogPrice)
  const updatePriceFn = useServerFn(updateWorkspaceCatalogPrice)
  const deletePriceFn = useServerFn(deleteWorkspaceCatalogPrice)
  const onCatalogMutationError = () => { setError(labels.failure) }
  const onCatalogSettled = (outcome?: { status: number }) =>
    outcome?.status === 401
      ? goToLogin(basePath)
      : queryClient.invalidateQueries({ queryKey: ['workspace-catalog', { workspaceId: routeWorkspaceId }] })

  const createMutation = useMutation({
    mutationFn: (data: { workspaceId: number; csrf: string; body: CreateCatalogEntryRequest }) =>
      createEntryFn({ data }),
    onSuccess: (outcome) =>
      settleCatalogOutcome(outcome, outcome.status === 201 || outcome.status === 200, () => {
        setCreateOpen(false)
        setNotice(labels.saved)
        void navigate({ replace: true, search: (prev: CatalogSearch) => ({ ...prev, create: undefined }) })
      }),
    onError: onCatalogMutationError,
    onSettled: onCatalogSettled,
  })
  const editEntryMutation = useMutation({
    mutationFn: (data: { workspaceId: number; entryId: string; csrf: string; body: UpdateCatalogEntryRequest }) =>
      updateEntryFn({ data }),
    onSuccess: (outcome) =>
      settleCatalogOutcome(outcome, outcome.status === 200, () => setEditingEntry(false)),
    onError: onCatalogMutationError,
    onSettled: onCatalogSettled,
  })
  const archiveMutation = useMutation({
    mutationFn: (data: { workspaceId: number; entryId: string; csrf: string; body: CatalogArchiveSelection }) =>
      archiveEntryFn({ data }),
    onSuccess: (outcome) => settleCatalogOutcome(outcome, outcome.status === 200, () => {}),
    onError: onCatalogMutationError,
    onSettled: onCatalogSettled,
  })
  const deleteEntryMutation = useMutation({
    mutationFn: (data: { workspaceId: number; entryId: string; csrf: string; body: DeleteCatalogEntryRequest }) =>
      deleteEntryFn({ data }),
    onSuccess: (outcome) => {
      if (outcome.problem?.code === 'catalog-delete-confirmation-required') {
        setError(labels.deleteConfirmationRequired)
        return
      }
      settleCatalogOutcome(outcome, outcome.status === 200, () => {
        setEditingEntry(false)
        setAddingPrice(false)
        setEditingPrices({})
        setConfirmDeleteEntry(false)
        setConfirmDeletePriceId('')
        void navigate({ search: () => ({ includeArchived: undefined, entry: undefined, create: undefined, sort: undefined, direction: undefined, created: undefined }) })
      })
    },
    onError: onCatalogMutationError,
    onSettled: onCatalogSettled,
  })
  const addPriceMutation = useMutation({
    mutationFn: (data: { workspaceId: number; entryId: string; csrf: string; body: CatalogPriceInput }) =>
      addPriceFn({ data }),
    onSuccess: (outcome) =>
      settleCatalogOutcome(outcome, outcome.status === 201, () => {
        setAddingPrice(false)
      }),
    onError: onCatalogMutationError,
    onSettled: onCatalogSettled,
  })
  const editPriceMutation = useMutation({
    mutationFn: (data: { workspaceId: number; entryId: string; priceId: string; csrf: string; body: UpdateCatalogPriceRequest }) =>
      updatePriceFn({ data }),
    onSuccess: (outcome, vars) =>
      settleCatalogOutcome(outcome, outcome.status === 200, () => {
        closeEditPrice(vars.priceId)
      }),
    onError: onCatalogMutationError,
    onSettled: onCatalogSettled,
  })
  const deletePriceMutation = useMutation({
    mutationFn: (data: { workspaceId: number; entryId: string; priceId: string; csrf: string; body: DeleteCatalogPriceRequest }) =>
      deletePriceFn({ data }),
    onSuccess: (outcome) => settleCatalogOutcome(outcome, outcome.status === 200, () => {}),
    onError: onCatalogMutationError,
    onSettled: onCatalogSettled,
  })

  // Busy/disabled semantics preserved: any pending mutation disables the
  // same controls the old per-handler `busy` string state disabled.
  const busy =
    createMutation.isPending || editEntryMutation.isPending || archiveMutation.isPending ||
    deleteEntryMutation.isPending || addPriceMutation.isPending || editPriceMutation.isPending ||
    deletePriceMutation.isPending
      ? 'pending'
      : null

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const enabled = Boolean(context?.catalogEnabled)
  const canCreate = Boolean(context?.canCreate && enabled)
  const canUpdate = Boolean(context?.canUpdate && enabled)
  const canArchive = Boolean(context?.canArchive && enabled)
  const canRestore = Boolean(context?.canRestore && enabled)
  const canPriceCreate = Boolean(context?.canPriceCreate && enabled)
  const canPriceUpdate = Boolean(context?.canPriceUpdate && enabled)
  const canPriceDelete = Boolean(context?.canPriceDelete && enabled)
  const currencies = context?.currencies ?? []
  const aggregates = catalogAggregates(allEntries, currencies)
  const detailEntry: CatalogEntry | undefined = search.entry
    ? allEntries.find((e) => e.id === search.entry)
    : undefined

  // Catalog sort-toggle divergence (kept per-route): includeArchived rides
  // along first (only when set), then sort + direction always both present.
  function sortHref(key: string): string {
    const active = search.sort === key
    return `${buildHref(
      basePath,
      search,
      { sort: key, direction: active && search.direction !== 'desc' ? 'desc' : 'asc' },
      (merged, params) => {
        if (archiveStatus !== 'false') params.set('includeArchived', archiveStatus)
        if (merged.sort) params.set('sort', merged.sort)
        if (merged.direction) params.set('direction', merged.direction)
      },
    )}#catalog-table`
  }

  function onCreate(value: CreateEntryValues) {
    const duration = parseDuration(value.duration_minutes)
    if (duration === undefined) { setError(labels.invalid); return }
    setError(null); setNotice(null)
    createMutation.mutate({
      workspaceId, csrf,
      body: {
        name: value.name,
        durationMinutes: duration,
        price: {
          amount: value.amount.trim() === '' ? null : value.amount.trim(),
          currency: value.currency || defaultCurrency(currencies),
          variant: 'Standard',
          eligibility: '',
        },
      },
    })
  }

  function onEditEntry(entry: CatalogEntry, value: EditEntryValues) {
    const duration = parseDuration(value.duration_minutes)
    if (duration === undefined) { setError(labels.invalid); return }
    setError(null)
    editEntryMutation.mutate({
      workspaceId, entryId: entry.id, csrf,
      body: { name: value.name, durationMinutes: duration, revision: entry.revision },
    })
  }

  function onArchive(entry: CatalogEntry, archived: boolean) {
    setError(null)
    archiveMutation.mutate({ workspaceId, entryId: entry.id, csrf, body: { archived } })
  }

  function onDeleteEntry(entry: CatalogEntry) {
    setError(null); setConfirmDeleteEntry(false)
    deleteEntryMutation.mutate({ workspaceId, entryId: entry.id, csrf, body: { confirm: true } })
  }

  function onAddPrice(entry: CatalogEntry, draft: PriceDraft) {
    setError(null)
    addPriceMutation.mutate({ workspaceId, entryId: entry.id, csrf, body: draftToInput(draft) })
  }

  function onEditPrice(entry: CatalogEntry, price: CatalogPrice, draft: PriceDraft) {
    setError(null)
    editPriceMutation.mutate({
      workspaceId, entryId: entry.id, priceId: price.id, csrf,
      body: { ...draftToInput(draft), revision: price.revision },
    })
  }

  function onDeletePrice(entry: CatalogEntry, price: CatalogPrice) {
    setError(null); setConfirmDeletePriceId('')
    deletePriceMutation.mutate({ workspaceId, entryId: entry.id, priceId: price.id, csrf, body: {} })
  }

  function closeEditPrice(priceId: string) {
    setEditingPrices((current) => {
      const next = { ...current }
      delete next[priceId]
      return next
    })
  }

  // Catalog amounts are decimal strings in major units; convert to minor
  // units (exact BigInt scaling) so formatMoney applies the currency scale.
  const decimalsByCurrency = new Map((context?.currencies ?? []).map((c) => [c.code, c.decimals] as const))
  const formatPriceAmount = (amount: string, currency: string): string => {
    const parsed = parseDecimalAmount(amount)
    if (!parsed) return `${amount} ${currency}`
    const decimals = decimalsByCurrency.get(currency)
    if (decimals === undefined || parsed.scale > decimals) {
      const formatted = formatNumber(Number(amount), locale, {
        minimumFractionDigits: parsed.scale,
        maximumFractionDigits: parsed.scale,
      })
      return `${currency} ${formatted}`
    }
    const minor = parsed.digits * BigInt(10) ** BigInt(decimals - parsed.scale)
    return formatMoney(Number(minor), currency, locale, decimals)
  }

  const priceSummary = (price: CatalogPrice) => (
    <span>
      <strong>{price.variant}</strong>{' — '}
      {price.amount ? formatPriceAmount(price.amount, price.currency) : `${labels.manual} `}
      {!price.amount ? <span>{price.currency}</span> : null}
      {price.amount ? <span> · {labels.fixed}</span> : null}
      {price.eligibility ? <span> — {price.eligibility}</span> : null}
    </span>
  )

  const desktopRows = table.getRowModel().rows
  const selectedEntries = visible.filter((entry) => selectedIds[entry.id])
  const pageSelected = selectedEntries.length
  const renderDesktopRow = (row: (typeof desktopRows)[number]) => {
    const entry = row.original
    return (
      <tr key={entry.id}>
        <td>
          <Checkbox
            aria-label={labels.selectRow.replace('{name}', entry.name)}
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
        {row.getAllCells()
          .filter((cell) => cell.column.id !== 'status' && cell.column.id !== 'actions')
          .map((cell) => (
            <td key={cell.id} className="[overflow-wrap:anywhere]">
              <table.FlexRender cell={cell} />
            </td>
          ))}
        <td>
          {!hydrated ? <a className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })} href={detailHref(entry)} aria-label={`${labels.open}: ${entry.name}`}>{labels.open}</a> : <RecordActionsMenu
            label={entry.name}
            items={[
              entityAction('catalog', 'open', { label: labels.open, href: detailHref(entry) }),
              ...(!entry.archived && canArchive ? [entityAction('catalog', 'archive', { label: labels.archive, disabled: busy !== null, onSelect: () => void onArchive(entry, true) })] : []),
              ...(entry.archived && canRestore ? [entityAction('catalog', 'restore', { label: labels.restore, disabled: busy !== null, onSelect: () => void onArchive(entry, false) })] : []),
            ]}
          />}
        </td>
      </tr>
    )
  }

  return (
    <div className={`catalog-page ${pageStackClass}`}>
      <noscript><style>{'.catalog-page button[type="button"] { display: none; }'}</style></noscript>
      {search.entry ? (
        <p><a href={basePath} className="text-primary underline underline-offset-4 hover:text-primary/80">{labels.back}</a></p>
      ) : null}
      <ComparisonReturn workspaceId={params.workspaceId} search={search} locale={locale} />

      <PageHeader
        title={search.entry && detailEntry ? detailEntry.name : labels.title}
        description={labels.description}
        stats={context?.canRead && !search.entry && allEntries.length > 0 ? (
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <StatCard
              className="min-w-0"
              label={labels.summaryEntries}
              value={aggregates.totalEntries}
              detail={<>{labels.active} {aggregates.activeEntries} · {labels.archived} {aggregates.archivedEntries}</>}
              icon={Tag}
            />
            <StatCard
              className="min-w-0"
              label={labels.summaryPrices}
              value={aggregates.totalPrices}
              detail={<>{labels.summaryFixed} {aggregates.fixedPrices} · {labels.summaryManual} {aggregates.manualPrices}</>}
              icon={Coins}
              tone="success"
            />
          </div>
        ) : undefined}
      />

      {context && !context.catalogEnabled ? (
        <div role="alert" className={alertVariants({ variant: 'warning', className: 'outline-none' })}>
          <span><strong>{labels.disabledTitle}.</strong> {labels.disabledBody}</span>
        </div>
      ) : null}

      {context?.canRead && !search.entry && allEntries.length > 0 ? (
        <section aria-labelledby="catalog-summary-title" className="rounded-lg border bg-card text-card-foreground shadow-card">
          <div className="p-6 sm:p-8">
            <h2 id="catalog-summary-title" className={headingSectionClass}>{labels.summary}</h2>
            {aggregates.byCurrency.length > 0 ? (
              <>
                <h3 className="mt-6 font-semibold">{labels.priceStats}</h3>
                <ul className="mt-2 flex flex-col gap-1 text-sm">
                  {aggregates.byCurrency.map((stats) => (
                    <li key={stats.code}>
                      <strong>{stats.code}</strong> — {formatNumber(stats.count, locale)} {labels.summaryFixed} · {labels.minPrice}: {formatPriceAmount(stats.min, stats.code)} · {labels.maxPrice}: {formatPriceAmount(stats.max, stats.code)} · {labels.averagePrice}: {formatPriceAmount(stats.average, stats.code)}
                    </li>
                  ))}
                </ul>
              </>
            ) : (
              <p className="mt-6 text-sm text-muted-foreground">{labels.noFixedPrices}</p>
            )}
            <p className="mt-4 text-sm text-muted-foreground">{labels.summaryNote}</p>
          </div>
        </section>
      ) : null}

      {notice ? (
        <p role="status" className={alertVariants({ variant: 'success', className: 'outline-none' })}><span>{notice}</span></p>
      ) : null}

      {error && !createOpen ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {canCreate && !search.entry ? (
        <>
          <noscript>
            <details open={search.create === 'true' || !context?.canRead}>
              <summary className={buttonVariants({ className: 'min-h-11 w-fit cursor-pointer' })}>{labels.create}</summary>
              <form method="post" action={basePath} className="mt-4 flex flex-col gap-4">
                <input type="hidden" name="csrf" value={csrf} />
                <input type="hidden" name="locale" value={locale} />
                <label className={formLabelClass}>{labels.name}<input className={FIELD_CLASS} name="name" required /></label>
                <label className={formLabelClass}>{labels.duration}<input className={FIELD_CLASS} name="duration_minutes" type="number" min="1" step="1" /></label>
                <label className={formLabelClass}>{labels.createAmount}<input className={FIELD_CLASS} name="amount" inputMode="decimal" /></label>
                <label className={formLabelClass}>{labels.currency}
                  <select className={FIELD_CLASS} name="currency" defaultValue={defaultCurrency(currencies)} required>
                    {currencies.map((currency) => <option key={currency.code} value={currency.code}>{currency.code} — {currency.decimals}</option>)}
                  </select>
                </label>
                <button className={buttonVariants({ className: 'min-h-11 w-fit' })} type="submit">{labels.createAction}</button>
              </form>
            </details>
          </noscript>
          <button type="button" className={buttonVariants({ className: "min-h-11 w-fit" })} onClick={() => { setError(null); setCreateOpen(true) }}>
            <Plus size={16} aria-hidden /> {labels.create}
          </button>
          <Dialog open={hydrated && createOpen} onClose={() => { setError(null); setCreateOpen(false) }} title={labels.newItem} closeLabel={labels.close} size="sm" preventClose={busy !== null}>
            {error ? (
              <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
                <span>{error}</span>
              </div>
            ) : null}
            {createOpen ? <CreateEntryForm
              labels={labels} currencies={currencies} csrf={csrf} locale={locale} basePath={basePath}
              busy={busy !== null} error={error} onCancel={() => { setError(null); setCreateOpen(false) }} onSubmit={onCreate}
            /> : null}
          </Dialog>
        </>
      ) : null}

      {context?.canRead && !search.entry ? (
        hydrated ? (
          <FilterPanel count={archiveStatus !== 'false' ? 1 : 0} labels={{ filters: labels.filters }} open={filterOpen} onOpenChange={setFilterOpen}>
            {filterOpen ? (
              <form action={`${basePath}#catalog-status`} className="flex flex-col gap-4 p-4" onSubmit={(event) => {
                event.preventDefault()
                const query = new URLSearchParams()
                const status = new FormData(event.currentTarget).get('includeArchived')
                if (status === 'true' || status === 'all') query.set('includeArchived', status)
                if (search.sort) query.set('sort', search.sort)
                if (search.direction) query.set('direction', search.direction)
                window.location.href = `${basePath}?${query.toString()}#catalog-status`
              }}>
                {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
                {search.direction ? <input type="hidden" name="direction" value={search.direction} /> : null}
                <FilterCondition
                  field={labels.archiveStatus}
                  operator={<span aria-label={labels.filterOperator}>{labels.equals}</span>}
                  value={<><label htmlFor="catalog-status" className="sr-only">{labels.archiveStatus}</label><Select id="catalog-status" name="includeArchived" defaultValue={archiveStatus} className="min-h-11" items={[{ value: 'false', label: labels.active }, { value: 'true', label: labels.archived }, { value: 'all', label: labels.allRecords }]} /></>}
                />
                <FilterActions applyLabel={labels.applyFilters} cancelLabel={labels.cancel} onCancel={() => setFilterOpen(false)} />
              </form>
            ) : null}
          </FilterPanel>
        ) : (
          <form action={`${basePath}#catalog-status`} className="flex flex-wrap items-end gap-2">
            {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
            {search.direction ? <input type="hidden" name="direction" value={search.direction} /> : null}
            <div>
              <label htmlFor="catalog-status" className={formLabelClass}>{labels.archiveStatus}</label>
              <Select id="catalog-status" name="includeArchived" defaultValue={archiveStatus} className="mt-1 min-h-11" items={[{ value: 'false', label: labels.active }, { value: 'true', label: labels.archived }, { value: 'all', label: labels.allRecords }]} />
            </div>
            <Button type="submit" className="min-h-11">{labels.applyFilters}</Button>
          </form>
        )
      ) : null}

      {context?.canRead && archiveStatus !== 'false' && !search.entry ? (
        <p className="flex flex-wrap gap-2">
          <a className={badgeVariants({ className: 'gap-1 py-1 pl-3' })} aria-label={labels.removeArchiveFilter} href={buildHref(basePath, search, { includeArchived: undefined }, (merged, query) => {
            if (merged.sort) query.set('sort', merged.sort)
            if (merged.direction) query.set('direction', merged.direction)
          })}>{labels.archiveStatus}: {includeArchived ? labels.archived : labels.allRecords} ×</a>
        </p>
      ) : null}

      {context?.canRead && !search.entry && allEntries.length === 0 && !includeArchived ? (
        <EmptyState as="section" role="status" className="flex min-h-64 flex-col items-center justify-center gap-4 px-4 text-center" title={labels.emptyTitle} description={labels.emptyDescription} />
      ) : context?.canRead && !search.entry && visible.length === 0 ? (
        <EmptyState as="p" role="status" className={MUTED_TEXT} description={includeArchived ? labels.emptyArchived : labels.empty} />
      ) : null}

      {context?.canRead && !search.entry && visible.length > 0 ? (
        <>
          <RecordSelectionBar count={selectedEntries.length} onClear={() => setSelectedIds({})} />
          <p id="catalog-table-scroll" className="hidden text-sm text-muted-foreground md:block">{labels.tableScroll}</p>
          <div id="catalog-table" className="hidden max-w-full overflow-x-auto rounded-lg border border-border bg-surface shadow-card focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring md:block" role="region" aria-label={labels.title} aria-describedby="catalog-table-scroll" tabIndex={0}>
              <table className={`w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${stickyTableHeadClass}`} aria-label={labels.title}>
               <thead>
                 <tr>
                   <th scope="col">
                     <Checkbox
                       aria-label={labels.selectPage}
                       checked={pageSelected === 0 ? false : pageSelected === visible.length ? true : 'indeterminate'}
                       onChange={(event) => {
                         const checked = event.target.checked
                         setSelectedIds((current) => {
                           const next = { ...current }
                           for (const entry of visible) {
                             if (checked) next[entry.id] = true
                             else delete next[entry.id]
                           }
                           return next
                         })
                       }}
                     />
                   </th>
                   {table.getHeaderGroups()[0]?.headers
                    .filter((header) => header.column.id !== 'status' && header.column.id !== 'actions')
                    .map((header) => (
                      <SortHeaderCell
                        key={header.id}
                        active={header.column.id === search.sort}
                        descending={search.direction === 'desc'}
                        sortable={header.column.id === 'name' || header.column.id === 'duration'}
                        href={header.column.id === 'name' || header.column.id === 'duration' ? sortHref(header.column.id) : undefined}
                        linkClassName="text-primary underline underline-offset-4 hover:text-primary/80"
                      >
                        <table.FlexRender header={header} />
                      </SortHeaderCell>
                    ))}
                  <th scope="col">{labels.actions}</th>
                </tr>
              </thead>
              <tbody>
                {desktopRows.map((row) => renderDesktopRow(row))}
              </tbody>
            </table>
          </div>
          <ul className="flex flex-col gap-4 md:hidden">
            {visible.map((entry) => (
              <li key={entry.id} className="rounded-lg border bg-card text-card-foreground p-4 shadow-card [overflow-wrap:anywhere]">
                <div className="mb-3 flex items-start gap-2">
                  <Checkbox
                    aria-label={labels.selectRow.replace('{name}', entry.name)}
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
                  <span className="min-w-0 flex-1 font-semibold">{entry.name}{entry.archived ? <span className={badgeVariants({ className: 'ml-2' })}>{labels.archived}</span> : null}</span>
                  {!hydrated ? <a className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })} href={detailHref(entry)} aria-label={`${labels.open}: ${entry.name}`}>{labels.open}</a> : <RecordActionsMenu
                    label={entry.name}
                    items={[
                      entityAction('catalog', 'open', { label: labels.open, href: detailHref(entry) }),
                      ...(!entry.archived && canArchive ? [entityAction('catalog', 'archive', { label: labels.archive, disabled: busy !== null, onSelect: () => void onArchive(entry, true) })] : []),
                      ...(entry.archived && canRestore ? [entityAction('catalog', 'restore', { label: labels.restore, disabled: busy !== null, onSelect: () => void onArchive(entry, false) })] : []),
                    ]}
                  />}
                </div>
                <dl className="flex flex-col gap-1">
                  <dt className="text-sm text-muted-foreground">{labels.name}</dt>
                  <dd>{entry.name}</dd>
                  <dt className="text-sm text-muted-foreground">{labels.durationLabel}</dt>
                  <dd>{durationText(entry)}</dd>
                  <dt className="text-sm text-muted-foreground">{labels.prices}</dt>
                  <dd>
                    {entry.prices.length === 0 ? labels.notSet : entry.prices.map((price) => (
                      <span key={price.id} className="mr-2">
                        {price.variant}: {price.amount ? formatPriceAmount(price.amount, price.currency) : `${labels.manual} ${price.currency}`}
                      </span>
                    ))}
                  </dd>
                </dl>
              </li>
            ))}
          </ul>
        </>
      ) : null}

      {search.entry && context?.canRead && !detailEntry ? (
        <p role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}><span>{labels.notFound}</span></p>
      ) : null}

      {detailEntry ? (
        <article className="rounded-lg border bg-card text-card-foreground p-4 shadow-card sm:p-6">
          <FinanceReportReturn workspaceId={params.workspaceId} reportReturn={search.reportReturn} locale={locale} />
          <h2 className={headingSectionClass}>{labels.entryDetails}</h2>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {detailEntry.archived ? <span className={badgeVariants({  })}>{labels.archived}</span> : null}
            <p className="text-sm">{labels.durationLabel}: {durationText(detailEntry)}</p>
          </div>
          {canUpdate && !editingEntry ? (
            <div className="mt-3">
              <p><span className="font-medium">{labels.name}:</span> {detailEntry.name}</p>
              <Button
                type="button" variant="secondary" size="sm" className="min-h-11 mt-2" disabled={busy !== null}
                onClick={() => { setEditingEntry(true); setError(null) }}
              >
                {labels.editEntry}
              </Button>
            </div>
          ) : null}

          {canUpdate && editingEntry ? (
            <EditEntryForm
              labels={labels} entry={detailEntry} csrf={csrf} locale={locale} basePath={basePath}
              busy={busy !== null} onCancel={() => setEditingEntry(false)}
              onSave={(value) => onEditEntry(detailEntry, value)}
            />
          ) : null}

          {canUpdate ? <noscript><details>
            <summary className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11 w-fit cursor-pointer' })}>{labels.editEntry}</summary>
            <form method="post" action={basePath} className="mt-4 flex flex-col gap-4">
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <input type="hidden" name="action" value="edit-entry" />
              <input type="hidden" name="entry" value={detailEntry.id} />
              <input type="hidden" name="revision" value={detailEntry.revision} />
              <label className={formLabelClass}>{labels.name}<input className={FIELD_CLASS} name="name" defaultValue={detailEntry.name} required /></label>
              <label className={formLabelClass}>{labels.duration}<input className={FIELD_CLASS} name="duration_minutes" type="number" min="1" step="1" defaultValue={detailEntry.durationMinutes ?? ''} /></label>
              <button className={buttonVariants({ className: 'min-h-11 w-fit' })} type="submit">{labels.save}</button>
            </form>
          </details></noscript> : null}

          <CatalogStock view={stock} entryId={detailEntry.id} archived={detailEntry.archived} csrf={csrf} locale={locale} basePath={buildHref(basePath, search, {}, (merged, query) => { if (merged.includeArchived) query.set('includeArchived', merged.includeArchived); if (merged.sort) query.set('sort', merged.sort); if (merged.direction) query.set('direction', merged.direction) })} saved={search.stockSaved === '1'} />

          <h3 className={`mt-6 ${headingSectionClass}`}>{labels.prices}</h3>
          {canPriceCreate && !detailEntry.archived && !addingPrice ? (
            <div className="mt-2">
              <Button type="button" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null} onClick={() => { setAddingPrice(true); setError(null) }}>
                {labels.addPrice}
              </Button>
            </div>
          ) : null}

          {canPriceCreate && !detailEntry.archived && addingPrice ? (
            <AddPriceForm
              labels={labels} currencies={currencies} csrf={csrf} locale={locale} basePath={basePath}
              entry={detailEntry} busy={busy !== null} onCancel={() => setAddingPrice(false)}
              onAdd={(draft) => onAddPrice(detailEntry, draft)}
            />
          ) : null}

          <ul className="mt-4 flex flex-col gap-3">
            {detailEntry.prices.map((price) => {
              const editingPrice = Boolean(editingPrices[price.id])
              return (
                <li key={price.id} className="rounded-lg border border-border p-3">
                  {!editingPrice ? <p>{priceSummary(price)}</p> : null}
                  {!editingPrice && canPriceUpdate ? (
                    <Button
                      type="button" variant="secondary" size="sm" className="min-h-11 mt-2" disabled={busy !== null}
                      onClick={() => { setEditingPrices((current) => ({ ...current, [price.id]: true })); setError(null) }}
                    >
                      {labels.editPrice}
                    </Button>
                  ) : null}
                  {!editingPrice && canPriceDelete ? (
                    <>
                      <Button
                        type="button" variant="outline" size="sm" className="min-h-11 mt-2 ml-2 border-destructive text-destructive"
                        disabled={busy !== null} aria-expanded={confirmDeletePriceId === price.id}
                        onClick={() => setConfirmDeletePriceId(confirmDeletePriceId === price.id ? '' : price.id)}
                      >
                        {labels.deletePrice}
                      </Button>
                      {confirmDeletePriceId === price.id ? (
                        <div role="alert" className={alertVariants({ variant: 'warning', className: 'mt-3 outline-none' })}>
                          <span>{labels.deletePriceConfirm}</span>
                          <Button type="button" variant="destructive" className="min-h-11" disabled={busy !== null} onClick={() => void onDeletePrice(detailEntry, price)}>
                            {labels.confirm}
                          </Button>
                          <Button type="button" variant="outline" className="min-h-11" onClick={() => setConfirmDeletePriceId('')}>
                            {labels.cancel}
                          </Button>
                        </div>
                      ) : null}
                    </>
                  ) : null}
                  {editingPrice ? (
                    <EditPriceForm
                      labels={labels} currencies={currencies} csrf={csrf} locale={locale} basePath={basePath}
                      entry={detailEntry} price={price} summary={<p>{priceSummary(price)}</p>}
                      busy={busy !== null} onCancel={() => closeEditPrice(price.id)}
                      onSave={(draft) => onEditPrice(detailEntry, price, draft)}
                    />
                  ) : null}
                </li>
              )
            })}
          </ul>

          {(canArchive && !detailEntry.archived) || (canRestore && detailEntry.archived) || context?.canDelete ? (
            <div className="mt-6 flex flex-wrap gap-2">
              <RecordActionsMenu
                label={detailEntry.name}
                items={[
                  ...(detailEntry.archived && canRestore ? [entityAction('catalog', 'restore', { label: labels.restore, disabled: busy !== null, onSelect: () => void onArchive(detailEntry, false) })] : []),
                  ...(!detailEntry.archived && canArchive ? [entityAction('catalog', 'archive', { label: labels.archive, disabled: busy !== null, onSelect: () => void onArchive(detailEntry, true) })] : []),
                  ...(context?.canDelete ? [entityAction('catalog', 'delete', { label: labels.delete, disabled: busy !== null, onSelect: () => setConfirmDeleteEntry((open) => !open) })] : []),
                ]}
              />
            </div>
          ) : null}

          {confirmDeleteEntry && context?.canDelete ? (
            <div role="alert" className={alertVariants({ variant: 'warning', className: 'mt-3 outline-none' })}>
              <span>{labels.deleteConfirm}</span>
              <Button type="button" variant="destructive" className="min-h-11" disabled={busy !== null} onClick={() => void onDeleteEntry(detailEntry)}>
                {labels.confirm}
              </Button>
              <Button type="button" variant="outline" className="min-h-11" onClick={() => setConfirmDeleteEntry(false)}>
                {labels.cancel}
              </Button>
            </div>
          ) : null}
        </article>
      ) : null}
    </div>
  )
}
