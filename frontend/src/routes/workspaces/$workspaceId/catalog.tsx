import { NativeSelect } from '../../../components/ui/native-select'
import { badgeVariants } from '../../../components/ui/badge'
import { alertVariants } from '../../../components/ui/alert'
import { Button, buttonVariants } from '../../../components/ui/button'
import { Input } from '../../../components/ui/input'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { createFileRoute, useRouter } from '@tanstack/react-router'
import { useMutation, useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useSelector, type AppFieldExtendedReactFormApi, type FormValidateOrFn, type FormAsyncValidateOrFn } from '@tanstack/react-form'
import { useAppForm, TextField, NativeSelectField, TextareaField, CheckboxField, SubmitButton, FIELD_CLASS } from '../../../lib/app-form'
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
import { StatCard } from '../../../components/charts'
import { Coins, Plus, Tag } from 'lucide-react'
import { EmptyState } from '../../../lib/empty-state'
import { handleCatalogMutation } from '../../../server/catalog-native'
import {
  columnFilteringFeature,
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
import { RoutePending, RouteError, InvalidIdScreen } from '../../../lib/route-boundaries'
import { goToLogin, throwSignedOut } from '../../../lib/auth-redirects'
import { useWindowVirtualizer, type VirtualItem } from '@tanstack/react-virtual'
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
  columnFilteringFeature,
})
type CatalogTableFeatures = typeof catalogTableFeatures
import type {
  ArchiveCatalogEntryRequest,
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
  includeArchived: catalogTextParam,
  entry: catalogTextParam,
  create: catalogTextParam,
  sort: catalogTextParam,
  direction: catalogTextParam,
  created: catalogTextParam,
})

type CatalogSearch = z.infer<typeof catalogSearchSchema>

// Legacy catalog strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  title: 'Catalog', description: 'Manage entries and their price options.',
  signedOut: 'Sign in to manage the catalog.',
  disabledTitle: 'Catalog unavailable',
  disabledBody: 'Catalog is unavailable for this workspace. Ask an administrator if you need access.',
  create: 'Add entry', createAction: 'Create', cancel: 'Cancel', save: 'Save',
  entryDetails: 'Entry details', editEntry: 'Edit entry', prices: 'Price options',
  addPrice: 'Add price', editPrice: 'Edit price', deletePrice: 'Delete price',
  deletePriceConfirm: 'Delete this price permanently? Each entry must keep at least one price.',
  deleteConfirm: 'Delete this entry permanently? This cannot be undone.',
  confirm: 'Confirm', delete: 'Delete', archive: 'Archive', restore: 'Restore',
  back: 'Back to catalog', status: 'Status', active: 'Active', archived: 'Archived',
  name: 'Name', duration: 'Duration in minutes (optional)', durationLabel: 'Duration',
  notSet: 'Not set', firstPrice: 'First price', advancedPricing: 'Advanced pricing options',
  createAmount: 'Price (optional)', amount: 'Amount (fixed prices only)',
  priceHelp: 'For a fixed price, enter an amount. For a manual price, leave the amount empty.',
  mode: 'Pricing mode', fixed: 'Fixed price', manual: 'Manual price',
  currency: 'Currency', currencyUnavailable: 'Not available in this workspace',
  decimals: 'decimal places', variant: 'Variant', eligibility: 'Eligibility (optional)',
  emptyTitle: 'No catalog entries yet', emptyDescription: 'Add an entry to start building your catalog.',
  empty: 'No catalog entries yet.', emptyArchived: 'No archived catalog entries.',
  invalid: 'Check the required fields, use a positive duration if provided, and enter a non-negative fixed amount with no more decimal places than the selected currency allows.',
  lastPrice: 'An entry must have at least one price.',
  inUse: 'This entry is in use. Archive it instead of deleting it.',
  priceConflict: 'This price changed. Review the current value and retry your change.',
  changed: 'Something went wrong. Try again.',
  notFound: 'This catalog entry could not be found. The list has been refreshed.',
  failure: 'The catalog request could not be completed. Review the current list and try again.',
  forbidden: 'You do not have permission to make this change.',
  saved: 'Item saved.', open: 'Open', actions: 'Actions',
  deleteConfirmationRequired: 'Confirm that you want to delete this entry.',
  tableScroll: 'Scroll horizontally, or focus the table and use the arrow keys.',
  summary: 'Catalog summary', summaryEntries: 'Entries', summaryPrices: 'Prices',
  summaryFixed: 'fixed prices', summaryManual: 'manual prices',
  priceStats: 'Fixed prices by currency', minPrice: 'Minimum', maxPrice: 'Maximum', averagePrice: 'Average',
  noFixedPrices: 'No fixed prices yet.',
  summaryNote: 'Totals cover all entries, including archived ones, regardless of the status filter.',
}, {
  title: 'Catálogo', description: 'Administra las entradas y sus opciones de precio.',
  signedOut: 'Inicia sesión para gestionar el catálogo.',
  disabledTitle: 'Catálogo no disponible',
  disabledBody: 'El catálogo no está disponible para este espacio de trabajo. Pide acceso a un administrador si lo necesitas.',
  create: 'Añadir entrada', createAction: 'Crear', cancel: 'Cancelar', save: 'Guardar',
  entryDetails: 'Detalles de la entrada', editEntry: 'Editar entrada', prices: 'Opciones de precio',
  addPrice: 'Añadir precio', editPrice: 'Editar precio', deletePrice: 'Eliminar precio',
  deletePriceConfirm: '¿Eliminar este precio permanentemente? Cada entrada debe conservar al menos un precio.',
  deleteConfirm: '¿Eliminar esta entrada permanentemente? Esta acción no se puede deshacer.',
  confirm: 'Confirmar', delete: 'Eliminar', archive: 'Archivar', restore: 'Restaurar',
  back: 'Volver al catálogo', status: 'Estado', active: 'Activas', archived: 'Archivada',
  name: 'Nombre', duration: 'Duración en minutos (opcional)', durationLabel: 'Duración',
  notSet: 'Sin definir', firstPrice: 'Primer precio', advancedPricing: 'Opciones avanzadas de precio',
  createAmount: 'Precio (opcional)', amount: 'Importe (solo precios fijos)',
  priceHelp: 'Para un precio fijo, introduce un importe. Para un precio manual, deja el importe vacío.',
  mode: 'Tipo de precio', fixed: 'Precio fijo', manual: 'Precio manual',
  currency: 'Moneda', currencyUnavailable: 'No disponible en este espacio de trabajo',
  decimals: 'decimales', variant: 'Variante', eligibility: 'Elegibilidad (opcional)',
  emptyTitle: 'Aún no hay entradas en el catálogo', emptyDescription: 'Añade una entrada para empezar a crear tu catálogo.',
  empty: 'Todavía no hay entradas en el catálogo.', emptyArchived: 'No hay entradas archivadas en el catálogo.',
  invalid: 'Revisa los campos obligatorios, usa una duración positiva si corresponde e introduce un importe fijo no negativo con los decimales permitidos por la moneda seleccionada.',
  lastPrice: 'Una entrada debe tener al menos un precio.',
  inUse: 'Esta entrada está en uso. Archívala en lugar de eliminarla.',
  priceConflict: 'Este precio cambió. Revisa el valor actual y vuelve a intentar el cambio.',
  changed: 'Algo salió mal. Inténtalo de nuevo.',
  notFound: 'No se encontró esta entrada del catálogo. La lista se ha actualizado.',
  failure: 'No se pudo completar la solicitud del catálogo. Revisa la lista actual e inténtalo de nuevo.',
  forbidden: 'No tienes permiso para hacer este cambio.',
  saved: 'Elemento guardado.', open: 'Abrir', actions: 'Acciones',
  deleteConfirmationRequired: 'Confirma que quieres eliminar esta entrada.',
  tableScroll: 'Desplázate horizontalmente o enfoca la tabla y usa las teclas de flecha.',
  summary: 'Resumen del catálogo', summaryEntries: 'Entradas', summaryPrices: 'Precios',
  summaryFixed: 'precios fijos', summaryManual: 'precios manuales',
  priceStats: 'Precios fijos por moneda', minPrice: 'Mínimo', maxPrice: 'Máximo', averagePrice: 'Promedio',
  noFixedPrices: 'Aún no hay precios fijos.',
  summaryNote: 'Los totales cubren todas las entradas, incluidas las archivadas, sin importar el filtro de estado.',
})

export const Route = createFileRoute('/workspaces/$workspaceId/catalog')({
  server: { handlers: { POST: ({ request, params }) => handleCatalogMutation(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Catalog' }] }),
  validateSearch: catalogSearchSchema,
  // Reference data (entries/currencies/prices): bounded 30s freshness; mutations invalidate
  // the catalog query, so catalog edits never wait out the window. Once stale, reload blocks.
  staleTime: 30_000,
  loader: {
    staleReloadMode: 'blocking',
    handler: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
      const workspaceId = parseRouteId(params.workspaceId)
      const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/catalog`
      if (workspaceId === null) {
        return { status: 'denied' as const, context: null, csrf: '' }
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
      return result
    },
  },
  pendingComponent: RoutePending,
  errorComponent: ({ error, reset }) => <RouteError title="Something went wrong" message={error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'} onReset={reset} />,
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
  { TextField: typeof TextField; NativeSelectField: typeof NativeSelectField; TextareaField: typeof TextareaField; CheckboxField: typeof CheckboxField },
  { SubmitButton: typeof SubmitButton }
>

// priceFields semantics preserved: mode fixed-then-manual, amount disabled
// in manual mode, currency fallback option for a code no longer listed,
// variant required, eligibility optional. Native names match the <noscript>
// twins (nativePriceFields) so a no-JS post carries the same fields.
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
          <field.NativeSelectField
            id={`${idPrefix}-mode`} label={labels.mode} labelClassName={formLabelClass}
            className={FIELD_CLASS}
          >
            <option value="fixed">{labels.fixed}</option>
            <option value="manual">{labels.manual}</option>
          </field.NativeSelectField>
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
          <field.NativeSelectField
            id={`${idPrefix}-currency`} label={labels.currency} labelClassName={formLabelClass} required
            className={FIELD_CLASS}
          >
            {currencies.map((c) => (
              <option key={c.code} value={c.code}>{c.code} — {c.decimals} {labels.decimals}</option>
            ))}
            {currency && !currencies.some((c) => c.code === currency) ? (
              <option value={currency}>{currency} — {labels.currencyUnavailable}</option>
            ) : null}
          </field.NativeSelectField>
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

function CreateEntryForm({ labels, currencies, csrf, locale, basePath, busy, canRead, onSubmit }: {
  labels: CatalogLabels
  currencies: CatalogCurrency[]
  csrf: string
  locale: string
  basePath: string
  busy: boolean
  canRead: boolean
  onSubmit: (value: CreateEntryValues) => void
}) {
  const form = useAppForm({
    defaultValues: { name: '', duration_minutes: '', amount: '', currency: defaultCurrency(currencies) },
    onSubmit: async ({ value }) => { onSubmit(value) },
  })
  const currency = useSelector(form.store, (state) => state.values.currency)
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
      <div>
        <form.AppField name="duration_minutes">
          {(field) => (
            <field.TextField
              id="catalog-create-duration" label={labels.duration} labelClassName={formLabelClass}
              type="number" min="1" step="1"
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
      <details>
        <summary className="cursor-pointer font-medium">{labels.advancedPricing}</summary>
        <div className="mt-3 flex flex-col gap-4">
          <div>
            <form.AppField name="currency">
              {(field) => (
                <field.NativeSelectField
                  id="catalog-create-currency" label={labels.currency} labelClassName={formLabelClass} required
                  className={FIELD_CLASS}
                >
                  {currencies.map((c) => (
                    <option key={c.code} value={c.code}>{c.code} — {c.decimals} {labels.decimals}</option>
                  ))}
                  {currency && !currencies.some((c) => c.code === currency) ? (
                    <option value={currency}>{currency} — {labels.currencyUnavailable}</option>
                  ) : null}
                </field.NativeSelectField>
              )}
            </form.AppField>
          </div>
          <p className={MUTED_TEXT}>{labels.variant}: Standard</p>
        </div>
      </details>
      <div className="flex flex-wrap gap-2">
        <form.SubmitButton className="min-h-11" disabled={busy}>{labels.createAction}</form.SubmitButton>
        {canRead ? (
          <a className={buttonVariants({ variant: "outline", className: "min-h-11" })} href={basePath}>{labels.cancel}</a>
        ) : null}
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
          {(field) => (
            <field.TextField
              id="catalog-entry-duration" label={labels.duration} labelClassName={formLabelClass}
              type="number" min="1" step="1"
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

// VIRTUAL-17: single-slot scroll snapshot for the >500 virtualized table.
// Written only from client effects/onChange (never during SSR render), so
// it is always null on the server and cannot leak across requests.
type CatalogVirtualSnapshot = { key: string; measurements: VirtualItem[]; offset: number }
let catalogVirtualSnapshot: CatalogVirtualSnapshot | null = null

type VirtualBodyArgs = {
  virtualItems: VirtualItem[]
  paddingStart: number
  paddingEnd: number
  measureElement: (node: Element | null) => void
}

// VIRTUAL-17 consumer: keyed by entryKey at the call site, so a key change
// remounts this component and its virtualizer — stale measurements from
// the old ordering can never be read under the new key, and the fresh
// virtualizer applies only the exact-key restored snapshot (or estimates).
// Capture is debounced (~250ms after the last onChange, i.e. idle) instead
// of copying every measurement on each scroll frame, plus an unmount flush
// tagged with this mount's fixed entryKey.
function VirtualizedDesktopBody(props: {
  count: number
  scrollMargin: number
  enabled: boolean
  entryKey: string
  initialMeasurements: VirtualItem[]
  initialOffset: number
  entryId: string | undefined
  entryIndex: number
  children: (args: VirtualBodyArgs) => ReactNode
}) {
  const { count, scrollMargin, enabled, entryKey, entryId, entryIndex, children } = props
  const [initial] = useState(() => ({ measurements: props.initialMeasurements, offset: props.initialOffset }))
  const captureTimerRef = useRef<number | undefined>(undefined)
  const rowVirtualizer = useWindowVirtualizer({
    count,
    estimateSize: () => 68,
    overscan: 10,
    scrollMargin,
    enabled,
    useFlushSync: false,
    initialMeasurementsCache: initial.measurements,
    initialOffset: initial.offset,
    onChange: (instance) => {
      clearTimeout(captureTimerRef.current)
      captureTimerRef.current = window.setTimeout(() => {
        captureTimerRef.current = undefined
        const measurements = instance.takeSnapshot()
        if (measurements.length > 0) {
          catalogVirtualSnapshot = { key: entryKey, measurements, offset: instance.scrollOffset ?? 0 }
        }
      }, 250)
    },
  })
  useEffect(() => {
    return () => {
      clearTimeout(captureTimerRef.current)
      const measurements = rowVirtualizer.takeSnapshot()
      if (measurements.length > 0) {
        catalogVirtualSnapshot = { key: entryKey, measurements, offset: rowVirtualizer.scrollOffset ?? 0 }
      }
    }
  }, [rowVirtualizer, entryKey])
  // UNBLOCK-R207: ?entry= deep link — jump to that entry once, client-only.
  // The rAF lets the parent's scrollMargin measurement apply first.
  const scrolledEntryRef = useRef<string | null>(null)
  useEffect(() => {
    if (!entryId) {
      scrolledEntryRef.current = null
      return
    }
    if (!enabled || entryIndex < 0 || scrolledEntryRef.current === entryId) return
    scrolledEntryRef.current = entryId
    const frame = requestAnimationFrame(() => {
      rowVirtualizer.scrollToIndex(entryIndex, { align: 'start' })
    })
    return () => cancelAnimationFrame(frame)
  }, [enabled, entryId, entryIndex, rowVirtualizer])
  const virtualItems = enabled ? rowVirtualizer.getVirtualItems() : []
  const paddingStart = virtualItems.length > 0 ? Math.max(0, virtualItems[0]!.start - scrollMargin) : 0
  const paddingEnd =
    virtualItems.length > 0
      ? Math.max(0, rowVirtualizer.getTotalSize() - (virtualItems[virtualItems.length - 1]!.start + virtualItems[virtualItems.length - 1]!.size - scrollMargin))
      : 0
  return (
    <>
      {children({ virtualItems, paddingStart, paddingEnd, measureElement: rowVirtualizer.measureElement })}
    </>
  )
}

function CatalogContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const params = Route.useParams()
  const search = Route.useSearch()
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
  const [confirmDeletePriceId, setConfirmDeletePriceId] = useState('')
  // R204/R205 pilot: SSR and first client render always show the full list
  // (no-JS intact, no hydration mismatch); only this post-hydration flag
  // may swap the desktop table to window-virtualized rows below.
  const [hydrated, setHydrated] = useState(false)
  const [scrollMargin, setScrollMargin] = useState(0)
  const desktopListRef = useRef<HTMLDivElement>(null)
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
  // Create form disclosure: native <details> so the no-JS toggle + ordinary
  // form post work without JS (a <dialog> cannot open without JS). Initial
  // open preserves ?create=true deep links and the legacy !canRead render.
  const [createOpen, setCreateOpen] = useState(search.create === 'true' || !context?.canRead)
  useEffect(() => { if (search.create === 'true') setCreateOpen(true) }, [search.create])
  const basePath = `/workspaces/${encodeURIComponent(params.workspaceId)}/catalog`
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.csrf
  const includeArchived = search.includeArchived === 'true'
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
      : `${entry.durationMinutes} min`

  // Status is a filter-only column: never rendered as a header/cell below.
  const catalogColumns: ColumnDef<CatalogTableFeatures, CatalogEntry>[] = [
    {
      id: 'name',
      header: labels.name,
      accessorFn: (entry) => entry.name,
      sortFn: (rowA, rowB) =>
        rowA.original.name.toLowerCase().localeCompare(rowB.original.name.toLowerCase()),
      cell: ({ row }) => (
        <a href={detailHref(row.original)} className="text-primary underline underline-offset-4 hover:text-primary/80">
          {row.original.name}
        </a>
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
          {row.original.prices.map((price) => (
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
  const seededColumnFilters: ColumnFilter[] = search.entry
    ? []
    : [{ id: 'status', value: includeArchived ? 'archived' : 'active' }]

  const table = useTable({
    features: catalogTableFeatures,
    columns: catalogColumns,
    data: allEntries,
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
      const archived = next.find((filter) => filter.id === 'status')?.value === 'archived'
      void navigate({
        replace: true,
        search: (prev: CatalogSearch) => ({ ...prev, includeArchived: archived ? 'true' : undefined }),
      })
    },
  })
  const visible = table.getRowModel().rows.map((row) => row.original)

  // R205/R206 count gate: virtualize the desktop table post-hydration only
  // when the filtered list exceeds 500 rows. Mobile list is deliberately
  // untouched. Risk accepted by the gate: off-screen rows leave the DOM, so
  // browser find-in-page and print see only the rendered slice + spacers.
  const virtualActive = hydrated && visible.length > 500
  // VIRTUAL-17: same-entry-set identity (workspace + ordered ids) gates
  // restore; any filter/sort/workspace change mismatches and the
  // virtualizer falls back to estimates. Index-keyed measurements are
  // only valid under this exact ordering, hence the ordered id list.
  const virtualEntryKey = virtualActive
    ? `${routeWorkspaceId}:${visible.map((entry) => entry.id).join(',')}`
    : null
  const restoredSnapshot =
    virtualEntryKey !== null && catalogVirtualSnapshot?.key === virtualEntryKey
      ? catalogVirtualSnapshot
      : null
  // VIRTUAL-17: the virtualizer itself lives in VirtualizedDesktopBody,
  // remounted per virtualEntryKey below (key on the consumer). No
  // per-onChange snapshot here — that component captures debounced + flush.
  useEffect(() => {
    if (!virtualActive) return
    const measure = () => {
      const el = desktopListRef.current
      if (el) setScrollMargin(Math.round(el.getBoundingClientRect().top + window.scrollY))
    }
    measure()
    window.addEventListener('resize', measure)
    return () => window.removeEventListener('resize', measure)
  }, [virtualActive])

  // UNBLOCK-R207: entry index for the deep-link jump, consumed by
  // VirtualizedDesktopBody (client-effect only there).
  const entryIndex = search.entry ? visible.findIndex((entry) => entry.id === search.entry) : -1

  // QUERY-21/23 + START-06: JS mutations over the catalog server fns via
  // useServerFn (same {data} call shape as the direct calls they replace);
  // native POST forms / <noscript> fallbacks below are untouched. onError
  // covers thrown failures only; onSettled returns the catalog query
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
        void navigate({ search: () => ({ includeArchived: undefined, entry: undefined, create: undefined, sort: undefined, direction: undefined, created: '1' }) })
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
    mutationFn: (data: { workspaceId: number; entryId: string; csrf: string; body: ArchiveCatalogEntryRequest }) =>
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
  const hasArchived = allEntries.some((e) => e.archived)
  const aggregates = catalogAggregates(allEntries, currencies)
  const detailEntry: CatalogEntry | undefined = search.entry
    ? allEntries.find((e) => e.id === search.entry)
    : undefined

  // Catalog sort-toggle divergence (kept per-route): includeArchived rides
  // along first (only when set), then sort + direction always both present.
  function sortHref(key: string): string {
    const active = search.sort === key
    return buildHref(
      basePath,
      search,
      { sort: key, direction: active && search.direction !== 'desc' ? 'desc' : 'asc' },
      (merged, params) => {
        if (includeArchived) params.set('includeArchived', 'true')
        if (merged.sort) params.set('sort', merged.sort)
        if (merged.direction) params.set('direction', merged.direction)
      },
    )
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

  const nativeFields = (action: string, entry: CatalogEntry, price?: CatalogPrice) => (
    <>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="action" value={action} />
      <input type="hidden" name="entry" value={entry.id} />
      {price ? <input type="hidden" name="price" value={price.id} /> : null}
    </>
  )

  const nativeArchive = (entry: CatalogEntry) => (
    (entry.archived ? canRestore : canArchive) ? (
      <noscript><form method="post" action={basePath}>
        {nativeFields(entry.archived ? 'restore' : 'archive', entry)}
        <Button type="submit" variant="outline">{entry.archived ? labels.restore : labels.archive}</Button>
      </form></noscript>
    ) : null
  )

  const desktopRows = table.getRowModel().rows
  const desktopColumnCount =
    (table.getHeaderGroups()[0]?.headers.filter((header) => header.column.id !== 'status' && header.column.id !== 'actions').length ?? 0) + 1
  // Shared by the full (SSR/pre-hydration/≤500) and virtual tbody branches;
  // `virtualIndex` only adds the dynamic-size measure ref (R206), supplied
  // by VirtualizedDesktopBody's virtualizer.
  const renderDesktopRow = (row: (typeof desktopRows)[number], virtualIndex?: number, measureElement?: (node: Element | null) => void) => {
    const entry = row.original
    return (
      <tr key={entry.id} ref={virtualIndex === undefined || !measureElement ? undefined : measureElement} data-index={virtualIndex}>
        {row.getAllCells()
          .filter((cell) => cell.column.id !== 'status' && cell.column.id !== 'actions')
          .map((cell) => (
            <td key={cell.id}>
              <table.FlexRender cell={cell} />
            </td>
          ))}
        <td>
          <span className="flex flex-wrap gap-2">
            <a className={buttonVariants({ variant: "outline", size: "sm", className: "min-h-11" })} href={detailHref(entry)}>{labels.open}</a>
            {nativeArchive(entry)}
            {!entry.archived && canArchive ? (
              <Button type="button" variant="outline" size="sm" className="min-h-11" disabled={busy !== null} onClick={() => void onArchive(entry, true)}>
                {labels.archive}
              </Button>
            ) : null}
            {entry.archived && canRestore ? (
              <Button type="button" variant="outline" size="sm" className="min-h-11" disabled={busy !== null} onClick={() => void onArchive(entry, false)}>
                {labels.restore}
              </Button>
            ) : null}
          </span>
        </td>
      </tr>
    )
  }

  const nativePriceFields = (price?: CatalogPrice) => (
    <>
      <label>{labels.mode} <NativeSelect name="mode" defaultValue={price?.mode ?? 'manual'}>
        <option value="manual">{labels.manual}</option><option value="fixed">{labels.fixed}</option>
      </NativeSelect></label>
      <label>{labels.amount} <Input name="amount" defaultValue={price?.amount ?? ''} inputMode="decimal" /></label>
      <p>{labels.priceHelp}</p>
      <label>{labels.currency} <NativeSelect name="currency" required defaultValue={price?.currency || defaultCurrency(currencies)}>
        {currencies.map((currency) => <option key={currency.code} value={currency.code}>{currency.code} — {currency.decimals}</option>)}
        {price?.currency && !currencies.some((currency) => currency.code === price.currency) ? <option value={price.currency}>{price.currency} — {labels.currencyUnavailable}</option> : null}
      </NativeSelect></label>
      <label>{labels.variant} <Input name="variant" required defaultValue={price?.variant ?? ''} /></label>
      <label>{labels.eligibility} <Input name="eligibility" defaultValue={price?.eligibility ?? ''} /></label>
    </>
  )

  return (
    <div className={`catalog-page ${pageStackClass}`}>
      <noscript><style>{'.catalog-page button[type="button"] { display: none; }'}</style></noscript>
      {search.entry ? (
        <p><a href={basePath} className="text-primary underline underline-offset-4 hover:text-primary/80">{labels.back}</a></p>
      ) : null}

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

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {canCreate && !search.entry ? (
        <details open={createOpen} onToggle={(event) => setCreateOpen(event.currentTarget.open)} className="rounded-lg border bg-card text-card-foreground shadow-xl">
          <summary className={`${buttonVariants({ className: "min-h-11 cursor-pointer" })} m-4`}><Plus size={16} aria-hidden /> {labels.create}</summary>
          <div className="p-6 pt-0 sm:p-8 sm:pt-0">
            <CreateEntryForm
              labels={labels} currencies={currencies} csrf={csrf} locale={locale} basePath={basePath}
              busy={busy !== null} canRead={Boolean(context?.canRead)} onSubmit={onCreate}
            />
          </div>
        </details>
      ) : null}

      {context?.canRead && !search.entry && hasArchived ? (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(event) => {
            event.preventDefault()
            const value = new FormData(event.currentTarget).get('includeArchived')
            const query = new URLSearchParams()
            if (value === 'true') query.set('includeArchived', 'true')
            if (search.sort) query.set('sort', search.sort)
            if (search.direction) query.set('direction', search.direction)
            window.location.href = `${basePath}?${query.toString()}`
          }}
        >
          <div>
            <label htmlFor="catalog-status" className={formLabelClass}>{labels.status}</label>
            <NativeSelect
              id="catalog-status" name="includeArchived" defaultValue={includeArchived ? 'true' : 'false'}
              className="mt-1 min-h-11"
            >
              <option value="false">{labels.active}</option>
              <option value="true">{labels.archived}</option>
            </NativeSelect>
          </div>
          <Button type="submit" className="min-h-11">{labels.open}</Button>
        </form>
      ) : null}

      {includeArchived && !search.entry ? (
        <p className="flex flex-wrap gap-2">
          <span className={badgeVariants({ className: 'gap-1 py-1 pl-3' })}>{labels.status}: {labels.archived}</span>
        </p>
      ) : null}

      {context?.canRead && !search.entry && allEntries.length === 0 && !includeArchived ? (
        <EmptyState as="section" className="flex min-h-64 flex-col items-center justify-center gap-4 px-4 text-center" title={labels.emptyTitle} description={labels.emptyDescription} />
      ) : context?.canRead && !search.entry && visible.length === 0 ? (
        <EmptyState as="p" role="status" className={MUTED_TEXT} description={includeArchived ? labels.emptyArchived : labels.empty} />
      ) : null}

      {context?.canRead && !search.entry && visible.length > 0 ? (
        <>
          <p className="text-sm text-muted-foreground md:hidden">{labels.tableScroll}</p>
          <div ref={desktopListRef} className="hidden overflow-x-auto md:block rounded-lg border border-border bg-surface shadow-card">
              <table className={`w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${stickyTableHeadClass}`} aria-label={labels.title}>
              <thead>
                <tr>
                  {table.getHeaderGroups()[0]?.headers
                    .filter((header) => header.column.id !== 'status' && header.column.id !== 'actions')
                    .map((header) => (
                      <SortHeaderCell
                        key={header.id}
                        active={header.column.id === search.sort}
                        descending={search.direction === 'desc'}
                        showIndicator={false}
                        href={header.column.id === 'name' || header.column.id === 'duration' ? sortHref(header.column.id) : undefined}
                        linkClassName="text-primary underline underline-offset-4 hover:text-primary/80"
                      >
                        <table.FlexRender header={header} />
                      </SortHeaderCell>
                    ))}
                  <th>{labels.actions}</th>
                </tr>
              </thead>
              <tbody>
                {virtualActive ? (
                  <VirtualizedDesktopBody
                    key={virtualEntryKey ?? 'virtual-off'}
                    count={visible.length}
                    scrollMargin={scrollMargin}
                    enabled={virtualActive}
                    entryKey={virtualEntryKey ?? ''}
                    initialMeasurements={restoredSnapshot?.measurements ?? []}
                    initialOffset={restoredSnapshot?.offset ?? 0}
                    entryId={search.entry}
                    entryIndex={entryIndex}
                  >
                    {({ virtualItems, paddingStart, paddingEnd, measureElement }) => (
                      <>
                        <tr aria-hidden="true"><td colSpan={desktopColumnCount} style={{ height: paddingStart, padding: 0 }} /></tr>
                        {virtualItems.map((virtualItem) => {
                          const row = desktopRows[virtualItem.index]
                          return row ? renderDesktopRow(row, virtualItem.index, measureElement) : null
                        })}
                        <tr aria-hidden="true"><td colSpan={desktopColumnCount} style={{ height: paddingEnd, padding: 0 }} /></tr>
                      </>
                    )}
                  </VirtualizedDesktopBody>
                ) : (
                  desktopRows.map((row) => renderDesktopRow(row))
                )}
              </tbody>
            </table>
          </div>
          <ul className="flex flex-col gap-4 md:hidden">
            {visible.map((entry) => (
              <li key={entry.id} className="rounded-lg border bg-card text-card-foreground p-4 shadow-xl">
                <dl className="flex flex-col gap-1">
                  <dt className="text-sm text-muted-foreground">{labels.name}</dt>
                  <dd><a href={detailHref(entry)} className="text-primary underline underline-offset-4 hover:text-primary/80">{entry.name}</a></dd>
                  <dt className="text-sm text-muted-foreground">{labels.durationLabel}</dt>
                  <dd>{durationText(entry)}</dd>
                  <dt className="text-sm text-muted-foreground">{labels.prices}</dt>
                  <dd>
                    {entry.prices.map((price) => (
                      <span key={price.id} className="mr-2">
                        {price.variant}: {price.amount ? formatPriceAmount(price.amount, price.currency) : `${labels.manual} ${price.currency}`}
                      </span>
                    ))}
                  </dd>
                </dl>
                <div className="mt-3 flex flex-wrap gap-2">
                  <a className={buttonVariants({ variant: "outline", size: "sm", className: "min-h-11" })} href={detailHref(entry)}>{labels.open}</a>
                  {nativeArchive(entry)}
                  {!entry.archived && canArchive ? (
                    <Button type="button" variant="outline" size="sm" className="min-h-11" disabled={busy !== null} onClick={() => void onArchive(entry, true)}>
                      {labels.archive}
                    </Button>
                  ) : null}
                  {entry.archived && canRestore ? (
                    <Button type="button" variant="outline" size="sm" className="min-h-11" disabled={busy !== null} onClick={() => void onArchive(entry, false)}>
                      {labels.restore}
                    </Button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        </>
      ) : null}

      {search.entry && context?.canRead && !detailEntry ? (
        <p role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}><span>{labels.notFound}</span></p>
      ) : null}

      {detailEntry ? (
        <article className="rounded-lg border bg-card text-card-foreground p-4 shadow-xl sm:p-6">
          <h2 className={headingSectionClass}>{labels.entryDetails}</h2>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {detailEntry.archived ? <span className={badgeVariants({  })}>{labels.archived}</span> : null}
            <p className="text-sm">{labels.durationLabel}: {durationText(detailEntry)}</p>
          </div>
          {nativeArchive(detailEntry)}
          <noscript>
            {canUpdate ? <details className="mt-3"><summary>{labels.editEntry}</summary>
              <form method="post" action={basePath}>
                {nativeFields('edit-entry', detailEntry)}
                <input type="hidden" name="revision" value={detailEntry.revision} />
                <label>{labels.name} <Input name="name" required defaultValue={detailEntry.name} /></label>
                <label>{labels.duration} <Input name="duration_minutes" type="number" min="1" step="1" defaultValue={detailEntry.durationMinutes ?? ''} /></label>
                <Button type="submit">{labels.save}</Button>
              </form>
            </details> : null}
            {canPriceCreate && !detailEntry.archived ? <details className="mt-3"><summary>{labels.addPrice}</summary>
              <form method="post" action={basePath}>
                {nativeFields('add-price', detailEntry)}
                {nativePriceFields()}
                <Button type="submit">{labels.addPrice}</Button>
              </form>
            </details> : null}
            {context?.canDelete ? <details className="mt-3"><summary>{labels.delete}</summary>
              <form method="post" action={basePath}>
                {nativeFields('delete-entry', detailEntry)}
                <p>{labels.deleteConfirm}</p>
                <Button type="submit" name="confirm" value="true" variant="destructive">{labels.confirm}</Button>
              </form>
            </details> : null}
          </noscript>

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
                  <noscript>
                    {canPriceUpdate ? <details><summary>{labels.editPrice}</summary>
                      <form method="post" action={basePath}>
                        {nativeFields('edit-price', detailEntry, price)}
                        <input type="hidden" name="revision" value={price.revision} />
                        {nativePriceFields(price)}
                        <Button type="submit">{labels.save}</Button>
                      </form>
                    </details> : null}
                    {canPriceDelete ? <details><summary>{labels.deletePrice}</summary>
                      <form method="post" action={basePath}>
                        {nativeFields('delete-price', detailEntry, price)}
                        <p>{labels.deletePriceConfirm}</p>
                        <Button type="submit" name="confirm" value="true" variant="destructive">{labels.confirm}</Button>
                      </form>
                    </details> : null}
                  </noscript>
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
              {detailEntry.archived && canRestore ? (
                <Button type="button" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null} onClick={() => void onArchive(detailEntry, false)}>
                  {labels.restore}
                </Button>
              ) : null}
              {!detailEntry.archived && canArchive ? (
                <Button type="button" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null} onClick={() => void onArchive(detailEntry, true)}>
                  {labels.archive}
                </Button>
              ) : null}
              {context?.canDelete ? (
                <Button
                  type="button" variant="outline" size="sm" className="min-h-11 border-destructive text-destructive" disabled={busy !== null}
                  aria-expanded={confirmDeleteEntry}
                  onClick={() => setConfirmDeleteEntry(!confirmDeleteEntry)}
                >
                  {labels.delete}
                </Button>
              ) : null}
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
