import { NativeSelect } from '../../../components/ui/native-select'
import { badgeVariants } from '../../../components/ui/badge'
import { alertVariants } from '../../../components/ui/alert'
import { Button, buttonVariants } from '../../../components/ui/button'
import { Input } from '../../../components/ui/input'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  addWorkspaceCatalogPrice,
  archiveWorkspaceCatalogEntry,
  createWorkspaceCatalogEntry,
  deleteWorkspaceCatalogEntry,
  deleteWorkspaceCatalogPrice,
  loadWorkspaceCatalog,
  updateWorkspaceCatalogEntry,
  updateWorkspaceCatalogPrice,
} from '../../../server/catalog'
import { handleCatalogMutation } from '../../../server/catalog-native'
import type {
  CatalogCurrency,
  CatalogEntry,
  CatalogPrice,
  WorkspaceCatalogContext,
} from '../../../server/private-ui-types'

type Locale = 'en' | 'es'

type CatalogSearch = {
  includeArchived?: string
  entry?: string
  create?: string
  sort?: string
  direction?: string
  created?: string
}

// Legacy catalog strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Catalog', description: 'Manage entries and their price options.',
    signedOut: 'Sign in to manage the catalog.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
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
  },
  es: {
    title: 'Catálogo', description: 'Administra las entradas y sus opciones de precio.',
    signedOut: 'Inicia sesión para gestionar el catálogo.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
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
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/catalog')({
  server: { handlers: { POST: ({ request, params }) => handleCatalogMutation(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Catalog' }] }),
  validateSearch: (search: Record<string, unknown>): CatalogSearch => {
    const text = (value: unknown) =>
      typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean'
        ? String(value) !== ''
          ? String(value)
          : undefined
        : undefined
    return {
      includeArchived: text(search.includeArchived),
      entry: text(search.entry),
      create: text(search.create),
      sort: text(search.sort),
      direction: text(search.direction),
      created: text(search.created),
    }
  },
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/catalog`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceCatalog({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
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

function CatalogPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)

  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(search.created === '1' ? labels.saved : null)
  const [createName, setCreateName] = useState('')
  const [createDuration, setCreateDuration] = useState('')
  const [createAmount, setCreateAmount] = useState('')
  const [createCurrency, setCreateCurrency] = useState('')
  const [editingEntry, setEditingEntry] = useState(false)
  const [editName, setEditName] = useState('')
  const [editDuration, setEditDuration] = useState('')
  const [addingPrice, setAddingPrice] = useState(false)
  const [priceDrafts, setPriceDrafts] = useState<Record<string, PriceDraft>>({})
  const [newPrice, setNewPrice] = useState<PriceDraft | null>(null)
  const [confirmDeleteEntry, setConfirmDeleteEntry] = useState(false)
  const [confirmDeletePriceId, setConfirmDeletePriceId] = useState('')

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const context: WorkspaceCatalogContext | null = data.status === 'ok' ? data.context : null
  const basePath = `/workspaces/${encodeURIComponent(params.workspaceId)}/catalog`
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const includeArchived = search.includeArchived === 'true'

  useEffect(() => {
    if (!createCurrency && context) setCreateCurrency(defaultCurrency(context.currencies))
  }, [context, createCurrency])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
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
  const allEntries = context?.entries ?? []
  const hasArchived = allEntries.some((e) => e.archived)

  let visible = allEntries.filter((e) => search.entry ? e.id === search.entry : e.archived === includeArchived)
  if (!search.entry && (search.sort === 'name' || search.sort === 'duration')) {
    const descending = search.direction === 'desc'
    visible = [...visible].sort((a, b) => {
      let cmp = 0
      if (search.sort === 'name') cmp = a.name.toLowerCase().localeCompare(b.name.toLowerCase())
      else {
        const da = a.durationMinutes ?? null
        const db = b.durationMinutes ?? null
        cmp = da === null && db === null ? 0 : da === null ? -1 : db === null ? 1 : da - db
      }
      return descending ? -cmp : cmp
    })
  }
  const detailEntry: CatalogEntry | undefined = search.entry
    ? allEntries.find((e) => e.id === search.entry)
    : undefined

  function showProblem(code: string | undefined, status: number) {
    if (code === 'catalog-invalid') { setError(labels.invalid); return }
    if (code === 'catalog-last-price') { setError(labels.lastPrice); return }
    if (code === 'catalog-in-use') { setError(labels.inUse); return }
    if (code === 'catalog-price-conflict') { setError(labels.priceConflict); void router.invalidate(); return }
    if (code === 'catalog-changed') { setError(labels.changed); void router.invalidate(); return }
    if (code === 'catalog-not-found') { setError(labels.notFound); void router.invalidate(); return }
    if (code === 'forbidden' || code === 'workspace-forbidden' || status === 403) { setError(labels.forbidden); return }
    if (status === 401) { void router.invalidate(); return }
    setError(labels.failure)
  }

  function sortHref(key: string): string {
    const query = new URLSearchParams()
    if (includeArchived) query.set('includeArchived', 'true')
    const active = search.sort === key
    query.set('sort', key)
    query.set('direction', active && search.direction !== 'desc' ? 'desc' : 'asc')
    return `${basePath}?${query.toString()}`
  }

  async function onCreate(event: FormEvent) {
    event.preventDefault()
    const duration = parseDuration(createDuration)
    if (duration === undefined) { setError(labels.invalid); return }
    setBusy('create'); setError(null); setNotice(null)
    try {
      const outcome = await createWorkspaceCatalogEntry({
        data: {
          workspaceId, csrf,
          body: {
            name: createName,
            durationMinutes: duration,
            price: {
              amount: createAmount.trim() === '' ? null : createAmount.trim(),
              currency: createCurrency || defaultCurrency(currencies),
              variant: 'Standard',
              eligibility: '',
            },
          },
        },
      })
      if ((outcome.status === 201 || outcome.status === 200) && outcome.result) {
        window.location.href = `${basePath}?created=1`
        return
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status)
      } else setError(labels.failure)
    } catch {
      setError(labels.failure)
    } finally { setBusy(null) }
  }

  async function onEditEntry(entry: CatalogEntry, event: FormEvent) {
    event.preventDefault()
    const duration = parseDuration(editDuration)
    if (duration === undefined) { setError(labels.invalid); return }
    setBusy(entry.id); setError(null)
    try {
      const outcome = await updateWorkspaceCatalogEntry({
        data: { workspaceId, entryId: entry.id, csrf, body: { name: editName, durationMinutes: duration, revision: entry.revision } },
      })
      if (outcome.status === 200 && outcome.result) {
        setEditingEntry(false)
        await router.invalidate()
      } else if (outcome.problem) showProblem(outcome.problem.code, outcome.status)
      else setError(labels.failure)
    } catch { setError(labels.failure) } finally { setBusy(null) }
  }

  async function onArchive(entry: CatalogEntry, archived: boolean) {
    setBusy(entry.id); setError(null)
    try {
      const outcome = await archiveWorkspaceCatalogEntry({
        data: { workspaceId, entryId: entry.id, csrf, body: { archived } },
      })
      if (outcome.status === 200 && outcome.result) await router.invalidate()
      else if (outcome.problem) showProblem(outcome.problem.code, outcome.status)
      else setError(labels.failure)
    } catch { setError(labels.failure) } finally { setBusy(null) }
  }

  async function onDeleteEntry(entry: CatalogEntry) {
    setBusy(entry.id); setError(null); setConfirmDeleteEntry(false)
    try {
      const outcome = await deleteWorkspaceCatalogEntry({
        data: { workspaceId, entryId: entry.id, csrf, body: { confirm: true } },
      })
      if (outcome.status === 200 && outcome.result) window.location.assign(basePath)
      else if (outcome.problem) {
        if (outcome.problem.code === 'catalog-delete-confirmation-required') setError(labels.deleteConfirmationRequired)
        else showProblem(outcome.problem.code, outcome.status)
      } else setError(labels.failure)
    } catch { setError(labels.failure) } finally { setBusy(null) }
  }

  async function onAddPrice(entry: CatalogEntry, event: FormEvent) {
    event.preventDefault()
    if (!newPrice) return
    setBusy(`add-${entry.id}`); setError(null)
    try {
      const outcome = await addWorkspaceCatalogPrice({
        data: { workspaceId, entryId: entry.id, csrf, body: draftToInput(newPrice) },
      })
      if (outcome.status === 201 && outcome.result) {
        setAddingPrice(false); setNewPrice(null)
        await router.invalidate()
      } else if (outcome.problem) showProblem(outcome.problem.code, outcome.status)
      else setError(labels.failure)
    } catch { setError(labels.failure) } finally { setBusy(null) }
  }

  async function onEditPrice(entry: CatalogEntry, price: CatalogPrice, event: FormEvent) {
    event.preventDefault()
    const draft = priceDrafts[price.id]
    if (!draft) return
    setBusy(price.id); setError(null)
    try {
      const outcome = await updateWorkspaceCatalogPrice({
        data: {
          workspaceId, entryId: entry.id, priceId: price.id, csrf,
          body: { ...draftToInput(draft), revision: price.revision },
        },
      })
      if (outcome.status === 200 && outcome.result) {
        setPriceDrafts((current) => {
          const next = { ...current }
          delete next[price.id]
          return next
        })
        await router.invalidate()
      } else if (outcome.problem) showProblem(outcome.problem.code, outcome.status)
      else setError(labels.failure)
    } catch { setError(labels.failure) } finally { setBusy(null) }
  }

  async function onDeletePrice(entry: CatalogEntry, price: CatalogPrice) {
    setBusy(price.id); setError(null); setConfirmDeletePriceId('')
    try {
      const outcome = await deleteWorkspaceCatalogPrice({
        data: { workspaceId, entryId: entry.id, priceId: price.id, csrf, body: {} },
      })
      if (outcome.status === 200 && outcome.result) await router.invalidate()
      else if (outcome.problem) showProblem(outcome.problem.code, outcome.status)
      else setError(labels.failure)
    } catch { setError(labels.failure) } finally { setBusy(null) }
  }

  function openEditEntry(entry: CatalogEntry) {
    setEditName(entry.name)
    setEditDuration(entry.durationMinutes === null || entry.durationMinutes === undefined ? '' : String(entry.durationMinutes))
    setEditingEntry(true)
    setError(null)
  }

  function openAddPrice() {
    setNewPrice({ mode: 'manual', amount: '', currency: defaultCurrency(currencies), variant: '', eligibility: '' })
    setAddingPrice(true)
    setError(null)
  }

  function openEditPrice(price: CatalogPrice) {
    setPriceDrafts((current) => ({ ...current, [price.id]: priceToDraft(price, currencies) }))
    setError(null)
  }

  const detailHref = (entry: CatalogEntry) => {
    const query = new URLSearchParams()
    query.set('entry', entry.id)
    if (search.sort) query.set('sort', search.sort)
    if (search.direction) query.set('direction', search.direction)
    return `${basePath}?${query.toString()}`
  }

  const priceSummary = (price: CatalogPrice) => (
    <span>
      <strong>{price.variant}</strong>{' — '}
      {price.amount !== null && price.amount !== undefined ? `${price.amount} ` : `${labels.manual} `}
      <span>{price.currency}</span>
      {price.amount !== null && price.amount !== undefined ? <span> · {labels.fixed}</span> : null}
      {price.eligibility ? <span> — {price.eligibility}</span> : null}
    </span>
  )

  const durationText = (entry: CatalogEntry) =>
    entry.durationMinutes === null || entry.durationMinutes === undefined
      ? labels.notSet
      : `${entry.durationMinutes} min`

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

  const currencySelect = (props: {
    id: string
    label: string
    value: string
    autoFocus?: boolean
    onChange: (value: string) => void
  }) => (
    <div>
      <label htmlFor={props.id} className="mt-1 block font-medium">{props.label}</label>
      <NativeSelect
        id={props.id} name="currency" required value={props.value}
        onChange={(event) => props.onChange(event.target.value)}
        className="mt-1 min-h-11 w-full max-w-md"
      >
        {currencies.map((c) => (
          <option key={c.code} value={c.code}>{c.code} — {c.decimals} {labels.decimals}</option>
        ))}
        {props.value && !currencies.some((c) => c.code === props.value) ? (
          <option value={props.value}>{props.value} — {labels.currencyUnavailable}</option>
        ) : null}
      </NativeSelect>
    </div>
  )

  const priceFields = (props: {
    idPrefix: string
    draft: PriceDraft
    amountLabel: string
    onChange: (draft: PriceDraft) => void
  }) => (
    <>
      <div>
        <label htmlFor={`${props.idPrefix}-mode`} className="mt-1 block font-medium">{labels.mode}</label>
        <NativeSelect
          id={`${props.idPrefix}-mode`} name="mode" value={props.draft.mode}
          onChange={(event) => props.onChange({ ...props.draft, mode: event.target.value })}
          className="mt-1 min-h-11 w-full max-w-md"
        >
          <option value="fixed">{labels.fixed}</option>
          <option value="manual">{labels.manual}</option>
        </NativeSelect>
      </div>
      <div>
        <label htmlFor={`${props.idPrefix}-amount`} className="mt-1 block font-medium">{props.amountLabel}</label>
        <Input
          id={`${props.idPrefix}-amount`} name="amount" type="text" inputMode="decimal" autoComplete="off"
          value={props.draft.amount} disabled={props.draft.mode === 'manual'}
          onChange={(event) => props.onChange({ ...props.draft, amount: event.target.value })}
          className="mt-1 min-h-11 w-full max-w-md"
        />
      </div>
      <p className="text-sm opacity-80">{labels.priceHelp}</p>
      {currencySelect({
        id: `${props.idPrefix}-currency`,
        label: labels.currency,
        value: props.draft.currency,
        onChange: (value) => props.onChange({ ...props.draft, currency: value }),
      })}
      <div>
        <label htmlFor={`${props.idPrefix}-variant`} className="mt-1 block font-medium">{labels.variant}</label>
        <Input
          id={`${props.idPrefix}-variant`} name="variant" type="text" required autoComplete="off"
          value={props.draft.variant}
          onChange={(event) => props.onChange({ ...props.draft, variant: event.target.value })}
          className="mt-1 min-h-11 w-full max-w-md"
        />
      </div>
      <div>
        <label htmlFor={`${props.idPrefix}-eligibility`} className="mt-1 block font-medium">{labels.eligibility}</label>
        <Input
          id={`${props.idPrefix}-eligibility`} name="eligibility" type="text" autoComplete="off"
          value={props.draft.eligibility}
          onChange={(event) => props.onChange({ ...props.draft, eligibility: event.target.value })}
          className="mt-1 min-h-11 w-full max-w-md"
        />
      </div>
    </>
  )

  return (
    <div className="catalog-page flex flex-col gap-6">
      <noscript><style>{'.catalog-page button[type="button"] { display: none; }'}</style></noscript>
      {search.entry ? (
        <p><a href={basePath} className="text-primary underline underline-offset-4 hover:text-primary/80">{labels.back}</a></p>
      ) : null}

      <div className="feature-list-heading flex flex-wrap items-start justify-between gap-3">
        <h1 className="text-2xl font-bold">{search.entry && detailEntry ? detailEntry.name : labels.title}</h1>
        {!search.entry && canCreate && context?.canRead ? (
          <a className={buttonVariants({ className: "min-h-11" })} href={`${basePath}?create=true`}>{labels.create}</a>
        ) : null}
      </div>
      <p className="text-sm opacity-80">{labels.description}</p>

      {context && !context.catalogEnabled ? (
        <div role="alert" className={alertVariants({ variant: 'warning', className: 'outline-none' })}>
          <span><strong>{labels.disabledTitle}.</strong> {labels.disabledBody}</span>
        </div>
      ) : null}

      {notice ? (
        <p role="status" className={alertVariants({ variant: 'success', className: 'outline-none' })}><span>{notice}</span></p>
      ) : null}

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {canCreate && (search.create === 'true' || !context?.canRead) && !search.entry ? (
        <section aria-labelledby="catalog-create-title" className="rounded-lg border bg-card text-card-foreground shadow-xl">
          <div className="p-6 sm:p-8">
            <h2 id="catalog-create-title" className="text-lg font-semibold">{labels.create}</h2>
            <form className="mt-4 flex flex-col gap-4" method="post" action={basePath} noValidate onSubmit={(event) => void onCreate(event)}>
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <h3 className="font-semibold">{labels.entryDetails}</h3>
              <div>
                <label htmlFor="catalog-create-name" className="mt-1 block font-medium">{labels.name}</label>
                <Input
                  id="catalog-create-name" name="name" type="text" required autoComplete="off"
                  value={createName} onChange={(event) => setCreateName(event.target.value)}
                  className="mt-1 min-h-11 w-full max-w-md"
                />
              </div>
              <div>
                <label htmlFor="catalog-create-duration" className="mt-1 block font-medium">{labels.duration}</label>
                <Input
                  id="catalog-create-duration" name="duration_minutes" type="number" min="1" step="1"
                  value={createDuration} onChange={(event) => setCreateDuration(event.target.value)}
                  className="mt-1 min-h-11 w-full max-w-md"
                />
              </div>
              <h3 className="font-semibold">{labels.firstPrice}</h3>
              <p className="text-sm opacity-80">{labels.priceHelp}</p>
              <div>
                <label htmlFor="catalog-create-amount" className="mt-1 block font-medium">{labels.createAmount}</label>
                <Input
                  id="catalog-create-amount" name="amount" type="text" inputMode="decimal" autoComplete="off"
                  value={createAmount} onChange={(event) => setCreateAmount(event.target.value)}
                  aria-describedby="catalog-create-amount-help"
                  className="mt-1 min-h-11 w-full max-w-md"
                />
                <p id="catalog-create-amount-help" className="mt-1 text-sm opacity-80">{labels.priceHelp}</p>
              </div>
              <details>
                <summary className="cursor-pointer font-medium">{labels.advancedPricing}</summary>
                <div className="mt-3 flex flex-col gap-4">
                  {currencySelect({
                    id: 'catalog-create-currency',
                    label: labels.currency,
                    value: createCurrency || defaultCurrency(currencies),
                    onChange: setCreateCurrency,
                  })}
                  <p className="text-sm opacity-80">{labels.variant}: Standard</p>
                </div>
              </details>
              <div className="flex flex-wrap gap-2">
                <Button type="submit" className="min-h-11" disabled={busy !== null}>
                  {labels.createAction}
                </Button>
                {context?.canRead ? (
                  <a className={buttonVariants({ variant: "outline", className: "min-h-11" })} href={basePath}>{labels.cancel}</a>
                ) : null}
              </div>
            </form>
          </div>
        </section>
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
            <label htmlFor="catalog-status" className="mt-1 block font-medium">{labels.status}</label>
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
        <section className="flex min-h-64 flex-col items-center justify-center gap-4 px-4 text-center">
          <h2 className="text-xl font-semibold">{labels.emptyTitle}</h2>
          <p>{labels.emptyDescription}</p>
          {canCreate ? (
            <a className={buttonVariants({ className: "min-h-11" })} href={`${basePath}?create=true`}>{labels.create}</a>
          ) : null}
        </section>
      ) : context?.canRead && !search.entry && visible.length === 0 ? (
        <p role="status" className="text-sm opacity-80">{includeArchived ? labels.emptyArchived : labels.empty}</p>
      ) : null}

      {context?.canRead && !search.entry && visible.length > 0 ? (
        <>
          <p className="text-sm opacity-80 md:hidden">{labels.tableScroll}</p>
          <div className="hidden overflow-x-auto md:block">
            <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border" aria-label={labels.title}>
              <thead>
                <tr>
                  <th aria-sort={search.sort === 'name' ? (search.direction === 'desc' ? 'descending' : 'ascending') : undefined}>
                    <a href={sortHref('name')} className="text-primary underline underline-offset-4 hover:text-primary/80">{labels.name}</a>
                  </th>
                  <th aria-sort={search.sort === 'duration' ? (search.direction === 'desc' ? 'descending' : 'ascending') : undefined}>
                    <a href={sortHref('duration')} className="text-primary underline underline-offset-4 hover:text-primary/80">{labels.durationLabel}</a>
                  </th>
                  <th>{labels.prices}</th>
                  <th>{labels.actions}</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((entry) => (
                  <tr key={entry.id}>
                    <td><a href={detailHref(entry)} className="text-primary underline underline-offset-4 hover:text-primary/80">{entry.name}</a></td>
                    <td>{durationText(entry)}</td>
                    <td>
                      {entry.prices.map((price) => (
                        <span key={price.id} className="mr-2">
                          {price.variant}: {price.amount ?? labels.manual} {price.currency}
                        </span>
                      ))}
                    </td>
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
                ))}
              </tbody>
            </table>
          </div>
          <ul className="flex flex-col gap-4 md:hidden">
            {visible.map((entry) => (
              <li key={entry.id} className="rounded-lg border bg-card text-card-foreground p-4 shadow-xl">
                <dl className="flex flex-col gap-1">
                  <dt className="text-sm opacity-70">{labels.name}</dt>
                  <dd><a href={detailHref(entry)} className="text-primary underline underline-offset-4 hover:text-primary/80">{entry.name}</a></dd>
                  <dt className="text-sm opacity-70">{labels.durationLabel}</dt>
                  <dd>{durationText(entry)}</dd>
                  <dt className="text-sm opacity-70">{labels.prices}</dt>
                  <dd>
                    {entry.prices.map((price) => (
                      <span key={price.id} className="mr-2">
                        {price.variant}: {price.amount ?? labels.manual} {price.currency}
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
          <h2 className="text-lg font-semibold">{labels.entryDetails}</h2>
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
                onClick={() => openEditEntry(detailEntry)}
              >
                {labels.editEntry}
              </Button>
            </div>
          ) : null}

          {canUpdate && editingEntry ? (
            <form className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => void onEditEntry(detailEntry, event)}>
              <div>
                <label htmlFor="catalog-entry-name" className="mt-1 block font-medium">{labels.name}</label>
                <Input
                  id="catalog-entry-name" name="name" type="text" required autoComplete="off"
                  value={editName} onChange={(event) => setEditName(event.target.value)}
                  className="mt-1 min-h-11 w-full max-w-md"
                />
              </div>
              <div>
                <label htmlFor="catalog-entry-duration" className="mt-1 block font-medium">{labels.duration}</label>
                <Input
                  id="catalog-entry-duration" name="duration_minutes" type="number" min="1" step="1"
                  value={editDuration} onChange={(event) => setEditDuration(event.target.value)}
                  className="mt-1 min-h-11 w-full max-w-md"
                />
              </div>
              <div className="flex flex-wrap gap-2">
                <Button type="submit" className="min-h-11" disabled={busy !== null}>{labels.save}</Button>
                <Button type="button" variant="outline" className="min-h-11" disabled={busy !== null} onClick={() => setEditingEntry(false)}>
                  {labels.cancel}
                </Button>
              </div>
            </form>
          ) : null}

          <h3 className="mt-6 text-lg font-semibold">{labels.prices}</h3>
          {canPriceCreate && !detailEntry.archived && !addingPrice ? (
            <div className="mt-2">
              <Button type="button" variant="secondary" size="sm" className="min-h-11" disabled={busy !== null} onClick={openAddPrice}>
                {labels.addPrice}
              </Button>
            </div>
          ) : null}

          {canPriceCreate && !detailEntry.archived && addingPrice && newPrice ? (
            <form className="mt-4 flex flex-col gap-4" noValidate onSubmit={(event) => void onAddPrice(detailEntry, event)}>
              {priceFields({
                idPrefix: `catalog-add-${detailEntry.id}`,
                draft: newPrice,
                amountLabel: labels.amount,
                onChange: setNewPrice,
              })}
              <div className="flex flex-wrap gap-2">
                <Button type="submit" className="min-h-11" disabled={busy !== null}>{labels.addPrice}</Button>
                <Button
                  type="button" variant="outline" className="min-h-11" disabled={busy !== null}
                  onClick={() => { setAddingPrice(false); setNewPrice(null) }}
                >
                  {labels.cancel}
                </Button>
              </div>
            </form>
          ) : null}

          <ul className="mt-4 flex flex-col gap-3">
            {detailEntry.prices.map((price) => {
              const draft = priceDrafts[price.id]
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
                  {!draft ? <p>{priceSummary(price)}</p> : null}
                  {!draft && canPriceUpdate ? (
                    <Button
                      type="button" variant="secondary" size="sm" className="min-h-11 mt-2" disabled={busy !== null}
                      onClick={() => openEditPrice(price)}
                    >
                      {labels.editPrice}
                    </Button>
                  ) : null}
                  {!draft && canPriceDelete ? (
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
                  {draft ? (
                    <form className="flex flex-col gap-4" noValidate onSubmit={(event) => void onEditPrice(detailEntry, price, event)}>
                      <p>{priceSummary(price)}</p>
                      {priceFields({
                        idPrefix: `catalog-edit-${price.id}`,
                        draft,
                        amountLabel: labels.amount,
                        onChange: (next) => setPriceDrafts((current) => ({ ...current, [price.id]: next })),
                      })}
                      <div className="flex flex-wrap gap-2">
                        <Button type="submit" className="min-h-11" disabled={busy !== null}>{labels.save}</Button>
                        <Button
                          type="button" variant="outline" className="min-h-11" disabled={busy !== null}
                          onClick={() => setPriceDrafts((current) => {
                            const next = { ...current }
                            delete next[price.id]
                            return next
                          })}
                        >
                          {labels.cancel}
                        </Button>
                      </div>
                    </form>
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
