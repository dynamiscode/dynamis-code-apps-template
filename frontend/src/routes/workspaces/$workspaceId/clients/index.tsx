import { NativeSelect } from '../../../../components/ui/native-select'
import { badgeVariants } from '../../../../components/ui/badge'
import { buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { loadWorkspaceClients } from '../../../../server/clients'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../../server/list-views'
import type { ClientField, ListViewsContext } from '../../../../server/private-ui-types'
import { ListViewSwitcher } from '../../../../components/ListViewSwitcher'
import { formatClientFilterDate } from '../../../../components/client-date'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Clients',
    signedOut: 'You are signed out',
    home: 'Home',
    denied: 'Clients are not available',
    deniedBody: 'You do not have access to clients in this workspace.',
    search: 'Search',
    searchPlaceholder: 'Search clients by name',
    newClient: 'New client',
    readOnly: 'You can view clients you have access to.',
    viewingArchived: 'Viewing archived clients. Only restore or delete them from here.',
    displayName: 'Display name',
    email: 'Email',
    phone: 'Phone',
    notes: 'Notes',
    createdAt: 'Created',
    updatedAt: 'Updated',
    archived: 'Archived',
    statusActive: 'Active',
    statusArchived: 'Archived',
    statusAll: 'All',
    archivedLegend: 'Archived',
    emptyTitle: 'Add your first client',
    emptyDescription: 'Clients hold your records with custom fields, filters, and saved views. Create one to get the list started.',
    noMatches: 'No clients match these filters.',
    noArchived: 'No archived clients.',
    clearFilters: 'Clear filters',
    clearSearch: 'Clear search',
    addFilter: 'Add filter',
    configureFilter: 'Update field or operator',
    configureHelp: 'After changing the field or operator, update the controls before entering a value.',
    invalidFilter: 'Check the field, operator and value, then try again.',
    removeFilter: 'Remove',
    field: 'Field',
    operator: 'Operator',
    value: 'Value',
    valueTo: 'To',
    matchAll: 'Match all filters',
    matchAny: 'Match any filter',
    opEquals: 'equals',
    opContains: 'contains',
    opBefore: 'before',
    opAfter: 'after',
    opBetween: 'between',
    opIsEmpty: 'is empty',
    yes: 'Yes',
    no: 'No',
    previous: 'Previous',
    next: 'Next',
    pageSize: 'Rows per page',
    pageOf: 'Page {page} of {pages}',
    rowsPastEnd: 'This page is empty. {total} rows match in total.',
    sortBy: 'Sort by {name}',
    firstPage: 'First page',
    emptyValue: '—',
    homeSignedOutBody: 'Sign in to view clients.',
  },
  es: {
    title: 'Clientes',
    signedOut: 'Tu sesión terminó',
    home: 'Inicio',
    denied: 'Los clientes no están disponibles',
    deniedBody: 'No tienes acceso a los clientes en este espacio de trabajo.',
    search: 'Buscar',
    searchPlaceholder: 'Buscar clientes por nombre',
    newClient: 'Nuevo cliente',
    readOnly: 'Puedes ver los clientes a los que tienes acceso.',
    viewingArchived: 'Viendo clientes archivados. Desde aquí solo puedes restaurarlos o eliminarlos.',
    displayName: 'Nombre para mostrar',
    email: 'Correo electrónico',
    phone: 'Teléfono',
    notes: 'Notas',
    createdAt: 'Creado',
    updatedAt: 'Actualizado',
    archived: 'Archivados',
    statusActive: 'Activos',
    statusArchived: 'Archivados',
    statusAll: 'Todas',
    archivedLegend: 'Archivados',
    emptyTitle: 'Agrega tu primer cliente',
    emptyDescription: 'Los clientes guardan tus registros con campos personalizados, filtros y vistas guardadas. Crea uno para empezar la lista.',
    noMatches: 'Ningún cliente coincide con estos filtros.',
    noArchived: 'No hay clientes archivados.',
    clearFilters: 'Borrar filtros',
    clearSearch: 'Borrar búsqueda',
    addFilter: 'Agregar filtro',
    configureFilter: 'Actualizar campo u operador',
    configureHelp: 'Después de cambiar el campo u operador, actualiza los controles antes de introducir un valor.',
    invalidFilter: 'Comprueba el campo, el operador y el valor e inténtalo de nuevo.',
    removeFilter: 'Quitar',
    field: 'Campo',
    operator: 'Operador',
    value: 'Valor',
    valueTo: 'Hasta',
    matchAll: 'Coincidir con todos los filtros',
    matchAny: 'Coincidir con cualquier filtro',
    opEquals: 'es igual a',
    opContains: 'contiene',
    opBefore: 'antes de',
    opAfter: 'después de',
    opBetween: 'entre',
    opIsEmpty: 'está vacío',
    yes: 'Sí',
    no: 'No',
    previous: 'Anterior',
    next: 'Siguiente',
    pageSize: 'Filas por página',
    pageOf: 'Página {page} de {pages}',
    rowsPastEnd: 'Esta página está vacía. Coinciden {total} filas en total.',
    sortBy: 'Ordenar por {name}',
    firstPage: 'Primera página',
    emptyValue: '—',
    homeSignedOutBody: 'Inicia sesión para ver los clientes.',
  },
}

type ClientsSearch = {
  q?: string
  sort?: string
  order?: string
  archived?: string
  match?: string
  filter?: string[]
  page?: number
  limit?: number
  filter_field?: string
  filter_op?: string
  filter_value?: string
  filter_value_to?: string
  filter_action?: string
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/clients/')({
  validateSearch: (search: Record<string, unknown>): ClientsSearch => {
    const text = (value: unknown) => (typeof value === 'string' && value !== '' ? value : undefined)
    const pageRaw = Number(search.page)
    const limitRaw = Number(search.limit)
    const rawFilter = search.filter
    const filters = (Array.isArray(rawFilter) ? rawFilter : rawFilter ? [rawFilter] : []).filter(
      (value): value is string => typeof value === 'string' && value !== '',
    )
    return {
      q: text(search.q),
      sort: text(search.sort),
      order: search.order === 'asc' || search.order === 'desc' ? search.order : undefined,
      archived:
        search.archived === 'active' || search.archived === 'archived' || search.archived === 'all'
          ? search.archived
          : undefined,
      match: search.match === 'all' || search.match === 'any' ? search.match : undefined,
      filter: filters.length > 0 ? filters : undefined,
      page: Number.isInteger(pageRaw) && pageRaw > 0 ? pageRaw : undefined,
      limit: Number.isInteger(limitRaw) && limitRaw > 0 && limitRaw <= 100 ? limitRaw : undefined,
      filter_field: text(search.filter_field),
      filter_op: text(search.filter_op),
      filter_value: typeof search.filter_value === 'string' || typeof search.filter_value === 'number' || typeof search.filter_value === 'boolean' ? String(search.filter_value) : undefined,
      filter_value_to: typeof search.filter_value_to === 'string' || typeof search.filter_value_to === 'number' ? String(search.filter_value_to) : undefined,
      filter_action: text(search.filter_action),
    }
  },
  loaderDeps: ({ search }: { search: ClientsSearch }) => search,
  loader: async ({ params, deps, location }: { params: { workspaceId: string }; deps: ClientsSearch; location: { searchStr: string } }) => {
    const workspaceId = Number(params.workspaceId)
    const page = await loadWorkspaceClients({ data: { workspaceId, ...deps, filters: deps.filter } })
    let builderError = false
    if (page.status === 'ok' && deps.filter_action === 'add') {
      const value = (deps.filter_value ?? '').trim()
      const valueTo = (deps.filter_value_to ?? '').trim()
      const field = deps.filter_field ?? ''
      const op = deps.filter_op ?? ''
      const timestamp = field === 'createdAt' || field === 'updatedAt'
      const from = timestamp && value ? `${value}T00:00:00Z` : value
      const to = timestamp && valueTo ? `${valueTo}T00:00:00Z` : valueTo
      const filterValue = op === 'is_empty' ? '' : op === 'between' ? `${from},${to}` : from
      if (!field || !op || (op !== 'is_empty' && !value) || (op === 'between' && !valueTo) || (deps.filter?.length ?? 0) >= 20) {
        builderError = true
      } else {
        const filters = [...(deps.filter ?? []), `${field}:${op}:${filterValue}`]
        const checked = await loadWorkspaceClients({ data: { workspaceId, ...deps, archived: undefined, page: 1, filters } }).catch((error: unknown) => {
          if (error instanceof Error && error.message === 'The client list selection is invalid.') return null
          throw error
        })
        if (checked?.status === 'ok') {
          throw redirect({ href: hrefFor(`/workspaces/${workspaceId}/clients`, deps, { filter: filters, archived: undefined, page: 1 }) })
        }
        if (checked) return { page: checked, saved: null, builderError: false }
        builderError = true
      }
    }
    const saved = page.status === 'ok' ? await loadWorkspaceListViews({ data: { workspaceId, list: 'clients' } }) : null
    const resolved = resolveDefaultListView(saved, location.searchStr)
    if (resolved.redirectQuery) throw redirect({ href: `/workspaces/${workspaceId}/clients?${resolved.redirectQuery}` })
    return { page, saved: resolved.result, builderError }
  },
  component: WorkspaceClientsPage,
})

type FilterFieldDef = {
  key: string
  label: string
  kind: string
  choices: { value: string; label: string }[]
}

function opsForKind(kind: string): string[] {
  const ops = ['equals']
  if (kind === 'number' || kind === 'date') ops.push('before', 'after', 'between')
  else if (kind === 'text') ops.push('contains')
  ops.push('is_empty')
  return ops
}

function buildParams(search: ClientsSearch, overrides: Partial<ClientsSearch>): URLSearchParams {
  const merged = { ...search, ...overrides }
  const params = new URLSearchParams()
  if (merged.q) params.set('q', merged.q)
  if (merged.sort) params.set('sort', merged.sort)
  if (merged.order) params.set('order', merged.order)
  if (merged.archived && merged.archived !== 'active') params.set('archived', merged.archived)
  if (merged.match && merged.match !== 'all') params.set('match', merged.match)
  for (const filter of merged.filter ?? []) params.append('filter', filter)
  if (merged.page && merged.page > 1) params.set('page', String(merged.page))
  if (merged.limit) params.set('limit', String(merged.limit))
  return params
}

function hrefFor(path: string, search: ClientsSearch, overrides: Partial<ClientsSearch>): string {
  const params = buildParams(search, overrides)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  return `${path}${suffix}`
}

function sortHref(path: string, search: ClientsSearch, key: string): string {
  const descending = search.sort === key && search.order !== 'desc'
  return hrefFor(path, search, {
    sort: key,
    order: descending ? 'desc' : 'asc',
    page: 1,
  })
}

function WorkspaceClientsPage() {
  const search: ClientsSearch = Route.useSearch()
  const { page: data, saved, builderError: nativeBuilderError } = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const { workspaceId: routeWorkspaceId } = Route.useParams()
  const router = useRouter()
  useEffect(() => {
    if (data.status !== 'ok') return
    const events = new EventSource(`/workspaces/${encodeURIComponent(routeWorkspaceId)}/clients/events`)
    const refresh = () => { void router.invalidate() }
    events.addEventListener('client.changed', refresh)
    events.addEventListener('resync', refresh)
    return () => events.close()
  }, [data.status, router, routeWorkspaceId])
  const locale: Locale = rootData?.shell?.user?.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const [builderField, setBuilderField] = useState(search.filter_field ?? 'displayName')
  const [builderOp, setBuilderOp] = useState(search.filter_op ?? 'equals')
  const [builderError, setBuilderError] = useState<string | null>(null)
  const fieldRef = useRef<HTMLSelectElement>(null)
  const opRef = useRef<HTMLSelectElement>(null)
  useEffect(() => {
    if (fieldRef.current) setBuilderField(fieldRef.current.value)
    if (opRef.current) setBuilderOp(opRef.current.value)
  }, [data.status])
  const [columns, setColumns] = useState<Pick<ListViewsContext, 'visible' | 'order'> | null>(
    saved?.status === 'ok' ? saved.views : null,
  )

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          {labels.homeSignedOutBody}{' '}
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

  const context = data.clients
  const workspaceId = context.workspaceId
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/clients`
  const page = context.page
  const limit = context.limit
  const pageCount = limit > 0 ? Math.max(1, Math.ceil(context.total / limit)) : 1
  const isEmptyList = context.totalAll === 0
  const filters = context.filters
  const hasFilters = filters.length > 0
  const archived = context.archived
  const dateFormat = new Intl.DateTimeFormat(locale === 'es' ? 'es' : 'en-US', {
    dateStyle: 'medium',
  })
  const formatDate = (value: string) => {
    if (!value) return labels.emptyValue
    const parsed = new Date(value)
    return Number.isNaN(parsed.getTime()) ? value : dateFormat.format(parsed)
  }
  const blank = (value: string) => (value.trim() === '' ? labels.emptyValue : value)

  const builtinFields: FilterFieldDef[] = [
    { key: 'displayName', label: labels.displayName, kind: 'text', choices: [] },
    { key: 'email', label: labels.email, kind: 'text', choices: [] },
    { key: 'phone', label: labels.phone, kind: 'text', choices: [] },
    { key: 'notes', label: labels.notes, kind: 'text', choices: [] },
    { key: 'createdAt', label: labels.createdAt, kind: 'date', choices: [] },
    { key: 'updatedAt', label: labels.updatedAt, kind: 'date', choices: [] },
  ]
  const customFields: FilterFieldDef[] = context.fields.map((field: ClientField) => ({
    key: field.id,
    label: field.label,
    kind: field.type,
    choices: field.choices.map((choice) => ({ value: choice.value, label: choice.label })),
  }))
  const filterFields = [...builtinFields, ...customFields]
  const selectedField = filterFields.find((field) => field.key === builderField) ?? builtinFields[0]
  const selectedOps = opsForKind(selectedField.kind)
  const effectiveOp = selectedOps.includes(builderOp) ? builderOp : selectedOps[0]
  const opLabel = (op: string) =>
    op === 'contains'
      ? labels.opContains
      : op === 'before'
        ? labels.opBefore
        : op === 'after'
          ? labels.opAfter
          : op === 'between'
            ? labels.opBetween
            : op === 'is_empty'
              ? labels.opIsEmpty
              : labels.opEquals
  const fieldLabel = (key: string) =>
    filterFields.find((field) => field.key === key)?.label ?? key
  const filterValueLabel = (filter: { field: string; op: string; value: string }) => {
    if (filter.op === 'is_empty') return labels.opIsEmpty
    const def = filterFields.find((field) => field.key === filter.field)
    if (def?.kind === 'yes_no') return filter.value === 'true' ? labels.yes : filter.value === 'false' ? labels.no : filter.value
    if (def?.kind === 'single_choice') {
      return filter.value
        .split(',')
        .map((part) => def.choices.find((choice) => choice.value === part)?.label ?? part)
        .join(', ')
    }
    if (def?.kind === 'date' && filter.op === 'between') {
      const [from = '', to = ''] = filter.value.split(',')
      return `${formatClientFilterDate(from, locale, labels.emptyValue)} ${labels.opBetween} ${formatClientFilterDate(to, locale, labels.emptyValue)}`
    }
    return filter.value
  }

  const columnDefs: { key: string; label: string; render: (client: (typeof context.clients)[number]) => string }[] = [
    { key: 'displayName', label: labels.displayName, render: (client) => client.displayName },
    { key: 'id', label: 'ID', render: (client) => client.id },
    { key: 'email', label: labels.email, render: (client) => blank(client.email) },
    { key: 'phone', label: labels.phone, render: (client) => blank(client.phone) },
    { key: 'notes', label: labels.notes, render: (client) => blank(client.notes) },
    { key: 'createdAt', label: labels.createdAt, render: (client) => formatDate(client.createdAt) },
    { key: 'updatedAt', label: labels.updatedAt, render: (client) => formatDate(client.updatedAt) },
    ...customFields.map((field) => ({
      key: field.key,
      label: field.label,
      render: (client: (typeof context.clients)[number]) => {
        const raw = client.customValues[field.key] ?? ''
        if (field.kind === 'yes_no' && raw !== '') return raw === 'true' ? labels.yes : labels.no
        return blank(raw)
      },
    })),
  ]
  const shownColumns = columnDefs
    .filter((column) => columns?.visible?.[column.key] ?? true)
    .sort((a, b) => {
      const order = columns?.order ?? []
      const ai = order.indexOf(a.key)
      const bi = order.indexOf(b.key)
      return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi)
    })

  function onAddFilter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const field = filterFields.find((item) => item.key === form.get('filter_field'))
    const op = String(form.get('filter_op') ?? '')
    if (!field || !opsForKind(field.kind).includes(op)) {
      setBuilderError(labels.invalidFilter)
      return
    }
    const value = String(form.get('filter_value') ?? '').trim()
    const valueTo = String(form.get('filter_value_to') ?? '').trim()
    let filterValue = value
    if (op === 'between') {
      if (!value || !valueTo) {
        setBuilderError(labels.value)
        return
      }
      filterValue = `${value},${valueTo}`
    } else if (op !== 'is_empty' && !value) {
      setBuilderError(labels.value)
      return
    }
    if (op === 'is_empty') filterValue = ''
    if (filterValue && (field.key === 'createdAt' || field.key === 'updatedAt')) {
      filterValue = filterValue.split(',').map((date) => `${date}T00:00:00Z`).join(',')
    }
    const next = [...(search.filter ?? []), `${field.key}:${op}:${filterValue}`]
    if (next.length > 20) {
      setBuilderError(labels.value)
      return
    }
    setBuilderError(null)
    window.location.href = hrefFor(pagePath, search, { filter: next, page: 1, archived: undefined })
  }

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <div className="ml-auto flex flex-wrap items-center gap-2">
            <ListViewSwitcher
              workspaceId={workspaceId}
              listKey="clients"
              csrf={data.csrf}
              initialViews={saved?.status === 'ok' ? saved.views : null}
              columnLabels={Object.fromEntries(columnDefs.map((column) => [column.key, column.label]))}
              currentQuery={(() => {
                const params = buildParams(search, {})
                params.delete('q')
                params.delete('page')
                params.delete('limit')
                params.delete('archived')
                return params.toString()
              })()}
              currentQ={search.q}
              canSave={archived === 'active'}
              locale={locale}
              onColumns={setColumns}
              onApplied={(query) => {
                window.location.href = `${pagePath}?${query || 'all=1'}`
              }}
            />
          {!isEmptyList && context.canCreate ? (
            <a className={buttonVariants({ variant: 'default', className: 'min-h-11' })} href={`${pagePath}/new`}>
              {labels.newClient}
            </a>
          ) : null}
        </div>
      </header>

      {!isEmptyList && !context.canUpdate ? (
        <p className="text-sm opacity-80">{labels.readOnly}</p>
      ) : null}

      {isEmptyList ? (
        <section className="flex min-h-64 flex-col items-center justify-center gap-4 px-4 text-center">
          <h2 className="text-xl font-semibold">{labels.emptyTitle}</h2>
          <p>{labels.emptyDescription}</p>
          {context.canCreate ? (
            <a className={buttonVariants({ variant: 'default', className: 'min-h-11' })} href={`${pagePath}/new`}>
              {labels.newClient}
            </a>
          ) : null}
        </section>
      ) : (
        <>
          <form
            method="get"
            action={pagePath}
            className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end"
          >
            <div>
              <label htmlFor="client-search" className="block font-medium">
                {labels.search}
              </label>
              <Input
                id="client-search"
                name="q"
                type="search"
                defaultValue={search.q ?? ''}
                placeholder={labels.searchPlaceholder}
                className="mt-1 min-h-11 w-full sm:w-auto"
              />
            </div>
            <div>
              <span id="client-archived-label" className="block font-medium">
                {labels.archivedLegend}
              </span>
              <div role="group" aria-labelledby="client-archived-label" className="mt-1 inline-flex flex-wrap gap-1">
                {(
                  [
                    ['active', labels.statusActive],
                    ['archived', labels.statusArchived],
                    ['all', labels.statusAll],
                  ] as const
                ).map(([value, label]) => (
                  <a
                    key={value}
                    className={buttonVariants({ variant: archived === value ? 'default' : 'outline', className: 'min-h-11' })}
                    href={hrefFor(pagePath, search, { archived: value, page: 1, filter: search.filter?.filter((f) => !f.startsWith('archiveStatus:')) })}
                    aria-current={archived === value ? 'true' : undefined}
                  >
                    {label}
                    {value === 'archived' && context.archivedCount > 0 ? ` (${context.archivedCount})` : ''}
                  </a>
                ))}
              </div>
            </div>
            {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
            {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
            {archived !== 'active' ? <input type="hidden" name="archived" value={archived} /> : null}
            {search.match ? <input type="hidden" name="match" value={search.match} /> : null}
            {(search.filter ?? []).map((filter) => (
              <input key={filter} type="hidden" name="filter" value={filter} />
            ))}
            {search.limit ? <input type="hidden" name="limit" value={String(search.limit)} /> : null}
            <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>
              {labels.search}
            </button>
            {search.q || hasFilters || archived !== 'active' ? (
              <a className="text-primary underline underline-offset-4 hover:text-primary/80 min-h-11 content-center" href={pagePath} onClick={() => undefined}>
                {labels.clearFilters}
              </a>
            ) : null}
          </form>

          {archived === 'archived' ? <p className="text-sm opacity-80">{labels.viewingArchived}</p> : null}

          {hasFilters ? (
            <div className="flex flex-col gap-3">
              <ul className="flex flex-wrap gap-2" aria-label={labels.addFilter}>
                {filters.map((filter, index) => {
                  const remaining = (search.filter ?? []).filter((_, i) => i !== index)
                  return (
                    <li key={`${filter.field}:${filter.op}:${filter.value}:${index}`} className="flex items-center gap-2">
                      <span className={badgeVariants({ variant: 'outline', className: 'gap-1 py-3' })}>
                        {fieldLabel(filter.field)} {opLabel(filter.op)} {filterValueLabel(filter)}
                        <a
                          className="text-primary underline underline-offset-4 hover:text-primary/80"
                          href={hrefFor(pagePath, search, { filter: remaining.length > 0 ? remaining : undefined, page: 1 })}
                          aria-label={`${labels.removeFilter}: ${fieldLabel(filter.field)}`}
                        >
                          ×
                        </a>
                      </span>
                    </li>
                  )
                })}
              </ul>
              {filters.length > 1 ? (
                <form method="get" action={pagePath} className="flex items-end gap-2">
                  <div>
                    <label htmlFor="client-match" className="block font-medium">
                      {labels.operator}
                    </label>
                    <NativeSelect
                      id="client-match"
                      name="match"
                      defaultValue={context.match}
                      className="mt-1 min-h-11"
                    >
                      <option value="all">{labels.matchAll}</option>
                      <option value="any">{labels.matchAny}</option>
                    </NativeSelect>
                  </div>
                  {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
                  {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
                  {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
                  {archived !== 'active' ? <input type="hidden" name="archived" value={archived} /> : null}
                  {(search.filter ?? []).map((filter) => (
                    <input key={filter} type="hidden" name="filter" value={filter} />
                  ))}
                  {search.limit ? <input type="hidden" name="limit" value={String(search.limit)} /> : null}
                  <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>
                    {labels.search}
                  </button>
                </form>
              ) : null}
            </div>
          ) : null}

          <form method="get" action={pagePath} onSubmit={onAddFilter} className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
            {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
            {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
            {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
            {archived !== 'active' ? <input type="hidden" name="archived" value={archived} /> : null}
            {search.match ? <input type="hidden" name="match" value={search.match} /> : null}
            {(search.filter ?? []).map((filter, index) => <input key={index} type="hidden" name="filter" value={filter} />)}
            {search.limit ? <input type="hidden" name="limit" value={String(search.limit)} /> : null}
            <noscript><p>{labels.configureHelp}</p></noscript>
            <div>
              <label htmlFor="filter-field" className="block font-medium">
                {labels.field}
              </label>
              <NativeSelect
                id="filter-field"
                ref={fieldRef}
                name="filter_field"
                className="mt-1 min-h-11 w-full sm:w-auto"
                defaultValue={selectedField.key}
                onChange={(event) => {
                  const next = filterFields.find((field) => field.key === event.target.value)
                  setBuilderField(event.target.value)
                  setBuilderOp(next ? opsForKind(next.kind)[0] : 'equals')
                }}
              >
                {filterFields.map((field) => (
                  <option key={field.key} value={field.key}>
                    {field.label}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div>
              <label htmlFor="filter-op" className="block font-medium">
                {labels.operator}
              </label>
              <NativeSelect
                ref={opRef}
                key={selectedField.key}
                id="filter-op"
                name="filter_op"
                className="mt-1 min-h-11 w-full sm:w-auto"
                defaultValue={effectiveOp}
                onChange={(event) => setBuilderOp(event.target.value)}
              >
                {selectedOps.map((op) => (
                  <option key={op} value={op}>
                    {opLabel(op)}
                  </option>
                ))}
              </NativeSelect>
            </div>
            {effectiveOp !== 'is_empty' ? (
              <div>
                <label htmlFor="filter-value" className="block font-medium">
                  {labels.value}
                </label>
                {selectedField.kind === 'yes_no' && effectiveOp === 'equals' ? (
                  <NativeSelect id="filter-value" name="filter_value" className="mt-1 min-h-11 w-full sm:w-auto" defaultValue={search.filter_value ?? 'true'}>
                    <option value="true">{labels.yes}</option>
                    <option value="false">{labels.no}</option>
                  </NativeSelect>
                ) : selectedField.kind === 'single_choice' && effectiveOp === 'equals' ? (
                  <NativeSelect id="filter-value" name="filter_value" className="mt-1 min-h-11 w-full sm:w-auto" defaultValue={search.filter_value ?? selectedField.choices[0]?.value ?? ''}>
                    {selectedField.choices.map((choice) => (
                      <option key={choice.value} value={choice.value}>
                        {choice.label}
                      </option>
                    ))}
                  </NativeSelect>
                ) : (
                  <Input
                    id="filter-value"
                    name="filter_value"
                    defaultValue={search.filter_value}
                    type={selectedField.kind === 'date' ? 'date' : selectedField.kind === 'number' ? 'number' : 'text'}
                    step={selectedField.kind === 'number' ? 'any' : undefined}
                    className="mt-1 min-h-11 w-full sm:w-auto"
                  />
                )}
              </div>
            ) : null}
            {effectiveOp === 'between' ? (
              <div>
                <label htmlFor="filter-value-to" className="block font-medium">
                  {labels.valueTo}
                </label>
                <Input
                  id="filter-value-to"
                  name="filter_value_to"
                  defaultValue={search.filter_value_to}
                  type={selectedField.kind === 'date' ? 'date' : selectedField.kind === 'number' ? 'number' : 'text'}
                  step={selectedField.kind === 'number' ? 'any' : undefined}
                  className="mt-1 min-h-11 w-full sm:w-auto"
                />
              </div>
            ) : null}
            <noscript><button type="submit" name="filter_action" value="configure" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>{labels.configureFilter}</button></noscript>
            <button type="submit" name="filter_action" value="add" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}>
              {labels.addFilter}
            </button>
            {builderError || nativeBuilderError ? (
              <p role="alert" className="text-destructive">
                {nativeBuilderError ? labels.invalidFilter : builderError}
              </p>
            ) : null}
          </form>

          {context.clients.length === 0 ? (
            context.total > 0 ? (
              <p role="status" className="text-sm opacity-80">
                {labels.rowsPastEnd.replace('{total}', String(context.total))}{' '}
                <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={hrefFor(pagePath, search, { page: 1 })}>
                  {labels.firstPage}
                </a>
              </p>
            ) : hasFilters || search.q ? (
              <div role="status" className="text-sm opacity-80">
                <p>{labels.noMatches}</p>
                <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={pagePath}>
                  {labels.clearFilters}
                </a>
              </div>
            ) : archived === 'archived' ? (
              <p role="status" className="text-sm opacity-80">
                {labels.noArchived}
              </p>
            ) : (
              <div className="flex flex-col items-center gap-4 px-4 text-center">
                <h2 className="text-xl font-semibold">{labels.emptyTitle}</h2>
                <p>{labels.emptyDescription}</p>
                {context.canCreate ? (
                  <a className={buttonVariants({ variant: 'default', className: 'min-h-11' })} href={`${pagePath}/new`}>
                    {labels.newClient}
                  </a>
                ) : null}
              </div>
            )
          ) : (
            <div className="overflow-x-auto rounded-lg">
              <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border" aria-label={labels.title}>
                <thead>
                  <tr>
                    {shownColumns.map((column) => {
                      const active = search.sort === column.key
                      const direction = active ? (search.order === 'desc' ? 'descending' : 'ascending') : undefined
                      return (
                        <th key={column.key} aria-sort={direction}>
                          {column.key === 'id' ? column.label : (
                            <a href={sortHref(pagePath, search, column.key)} aria-label={labels.sortBy.replace('{name}', column.label)}>
                              {column.label}
                              {active ? (search.order === 'desc' ? ' ↓' : ' ↑') : ''}
                            </a>
                          )}
                        </th>
                      )
                    })}
                  </tr>
                </thead>
                <tbody>
                  {context.clients.map((client) => (
                    <tr key={client.id}>
                      {shownColumns.map((column, index) => (
                        <td key={column.key}>
                          {index === 0 ? (
                            <a className="text-primary underline underline-offset-4 hover:text-primary/80" href={`${base}/clients/${client.id}`}>
                              {column.render(client)}
                            </a>
                          ) : (
                            column.render(client)
                          )}
                          {index === 0 && client.archivedAt ? (
                            <span className={badgeVariants({ variant: 'outline', className: 'ml-2' })}>{labels.archived}</span>
                          ) : null}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {context.total > 0 ? (
            <nav className="flex flex-wrap items-center gap-3" aria-label={labels.title}>
              {page > 1 ? (
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor(pagePath, search, { page: page - 1 })}>
                  {labels.previous}
                </a>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'min-h-11 pointer-events-none opacity-50' })} aria-disabled="true">
                  {labels.previous}
                </span>
              )}
              <span role="status" className="text-sm">
                {labels.pageOf.replace('{page}', String(page)).replace('{pages}', String(pageCount))}
              </span>
              {page < pageCount ? (
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={hrefFor(pagePath, search, { page: page + 1 })}>
                  {labels.next}
                </a>
              ) : (
                <span className={buttonVariants({ variant: 'outline', className: 'min-h-11 pointer-events-none opacity-50' })} aria-disabled="true">
                  {labels.next}
                </span>
              )}
              <form method="get" action={pagePath} className="ml-auto flex items-end gap-2">
                <div>
                  <label htmlFor="client-limit" className="block text-sm font-medium">
                    {labels.pageSize}
                  </label>
                  <NativeSelect id="client-limit" name="limit" defaultValue={String(limit)} className="mt-1 min-h-11">
                    {[10, 25, 50, 100].map((size) => (
                      <option key={size} value={size}>
                        {size}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
                {search.q ? <input type="hidden" name="q" value={search.q} /> : null}
                {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
                {search.order ? <input type="hidden" name="order" value={search.order} /> : null}
                {archived !== 'active' ? <input type="hidden" name="archived" value={archived} /> : null}
                {search.match ? <input type="hidden" name="match" value={search.match} /> : null}
                {(search.filter ?? []).map((filter) => (
                  <input key={filter} type="hidden" name="filter" value={filter} />
                ))}
                <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>
                  {labels.search}
                </button>
              </form>
            </nav>
          ) : null}
        </>
      )}
    </div>
  )
}
