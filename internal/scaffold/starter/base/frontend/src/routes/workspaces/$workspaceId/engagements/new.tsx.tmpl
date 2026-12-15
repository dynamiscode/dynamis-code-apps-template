import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { Select } from '../../../../components/ui/select'
import { Textarea } from '../../../../components/ui/textarea'
import { useEffect, useRef, useState, type FormEvent, type MouseEvent } from 'react'
import { createFileRoute, getRouteApi, redirect } from '@tanstack/react-router'
import { createNewEngagement, handleNewEngagementPost, loadNewEngagement, type NewEngagementLoadResult } from '../../../../server/engagement-new'
import { loadEngagementStages } from '../../../../server/engagement-stages'
import { createNewClient } from '../../../../server/client-new'
import { StageSetup } from './-stage-setup'
import type { NewEngagementClientOption } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

// Legacy new-engagement strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    create: 'Create engagement', title: 'Engagements', back: 'Back to engagements',
    name: 'Name', client: 'Client', chooseClient: 'Choose a client', searchClients: 'Search clients',
    noClients: 'There are no clients yet. Create a client before creating an engagement.',
    noClientMatches: 'No clients match your search.', newClient: 'New client',
    stage: 'Stage', selectStage: 'Select an open stage',
    noOpenStage: 'The workspace has no open stage.', setupStages: 'Set up stages',
    addOpenStage: 'Add an open stage',
    addOpenStageBody: 'Engagements need an active Open stage. Add one in Manage stages.',
    manageStages: 'Manage stages',
    askAdmin: 'Ask a workspace administrator to set up an open stage.',
    notes: 'Notes', optional: '(optional)', advanced: 'Advanced',
    clientName: 'Client name', createClient: 'Create client', clientNameRequired: 'The display name is required.',
    requirements: 'Enter a name and select a client and stage to create an engagement.',
    invalidName: 'Enter a valid name of up to 200 characters.',
    invalidClient: 'Select an available client in this workspace.',
    invalidStage: 'Select a valid open stage.',
    invalidNotes: 'Notes must be valid text of at most 5,000 characters.',
    invalid: 'The engagement is invalid.',
    search: 'Search', previousPage: 'Previous page', nextPage: 'Next page', pages: 'Pages',
    cancel: 'Cancel', saving: 'Saving…', loading: 'Loading…',
    forbidden: 'You do not have permission to make this change.',
    failure: 'Something went wrong. Try again.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    unsaved: 'You have unsaved changes.', discard: 'Discard changes', keepEditing: 'Keep editing',
  },
  es: {
    create: 'Crear gestión', title: 'Gestiones', back: 'Volver a gestiones',
    name: 'Nombre', client: 'Cliente', chooseClient: 'Elige un cliente', searchClients: 'Buscar clientes',
    noClients: 'Aún no hay clientes. Crea un cliente antes de crear una gestión.',
    noClientMatches: 'Ningún cliente coincide con la búsqueda.', newClient: 'Nuevo cliente',
    stage: 'Etapa', selectStage: 'Selecciona una etapa abierta',
    noOpenStage: 'El espacio de trabajo no tiene una etapa abierta.', setupStages: 'Configurar etapas',
    addOpenStage: 'Añadir una etapa abierta',
    addOpenStageBody: 'Las gestiones necesitan una etapa abierta activa. Añade una en Gestionar etapas.',
    manageStages: 'Gestionar etapas',
    askAdmin: 'Pide a un administrador del espacio de trabajo que configure una etapa abierta.',
    notes: 'Notas', optional: '(opcional)', advanced: 'Opciones avanzadas',
    clientName: 'Nombre del cliente', createClient: 'Crear cliente', clientNameRequired: 'El nombre para mostrar es obligatorio.',
    requirements: 'Introduce un nombre y selecciona un cliente y una etapa para crear una gestión.',
    invalidName: 'Introduzca un nombre válido de hasta 200 caracteres.',
    invalidClient: 'Selecciona un cliente disponible de este espacio de trabajo.',
    invalidStage: 'Seleccione una etapa abierta válida.',
    invalidNotes: 'Las notas deben contener texto válido de hasta 5.000 caracteres.',
    invalid: 'La gestión no es válida.',
    search: 'Buscar', previousPage: 'Página anterior', nextPage: 'Página siguiente', pages: 'Páginas',
    cancel: 'Cancelar', saving: 'Guardando…', loading: 'Cargando…',
    forbidden: 'No tienes permiso para hacer este cambio.',
    failure: 'Algo salió mal. Vuelve a intentarlo.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    unsaved: 'Tienes cambios sin guardar.', discard: 'Descartar cambios', keepEditing: 'Seguir editando',
  },
}

const rootApi = getRouteApi('__root__')

const PAGE_LIMIT = 25

type PickerState = {
  clients: NewEngagementClientOption[]
  total: number
  page: number
  search: string
}

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/new')({
  server: { handlers: { POST: ({ request, params }) => handleNewEngagementPost(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Create engagement' }] }),
  validateSearch: (search: Record<string, unknown>): { client?: string; q?: string; page?: number } => {
    const page = typeof search.page === 'string' ? Number(search.page) : undefined
    return {
      client: typeof search.client === 'string' && search.client ? search.client : undefined,
      q: typeof search.q === 'string' && search.q ? search.q : undefined,
      page: page !== undefined && Number.isInteger(page) && page > 0 ? page : undefined,
    }
  },
  loaderDeps: ({ search }) => ({ client: search.client, q: search.q, page: search.page }),
  loader: ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/new`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadNewEngagement({ data: { workspaceId, client: deps.client, q: deps.q, page: deps.page } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: NewEngagementPage,
})

type FieldErrors = { name?: string; client?: string; stage?: string; notes?: string }

function NewEngagementPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  return <NewEngagementContent data={data} params={params} />
}

export function NewEngagementContent({ data, params, onClose, onCreated, onBusyChange }: {
  data: NewEngagementLoadResult
  params: { workspaceId: string }
  onClose?: () => void
  onCreated?: () => void
  onBusyChange?: (busy: boolean) => void
}) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const errorRef = useRef<HTMLDivElement>(null)
  const keepRef = useRef<HTMLButtonElement>(null)
  const nameRef = useRef<HTMLInputElement>(null)

  const initial = data.status === 'ok' ? data.context : null
  const [name, setName] = useState('')
  const [clientId, setClientId] = useState(initial?.selectedClient?.id ?? '')
  const [stageId, setStageId] = useState('')
  const [notes, setNotes] = useState('')
  const [picker, setPicker] = useState<PickerState>({
    clients: initial?.clients ?? [],
    total: initial?.total ?? 0,
    page: initial?.page ?? 1,
    search: initial?.search ?? '',
  })
  const [selectedClient, setSelectedClient] = useState<NewEngagementClientOption | null>(initial?.selectedClient ?? null)
  const [pickerBusy, setPickerBusy] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>(
    initial?.invalidClient ? { client: labels.invalidClient } : {},
  )
  const [confirmDiscard, setConfirmDiscard] = useState(false)
  const [enhanced, setEnhanced] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [quickOpen, setQuickOpen] = useState(false)
  const [quickName, setQuickName] = useState('')
  const [quickError, setQuickError] = useState<string | null>(null)
  const [quickBusy, setQuickBusy] = useState(false)
  const [stageLookup, setStageLookup] = useState<{ active: boolean; open: boolean } | null>(null)

  useEffect(() => { onBusyChange?.(busy || quickBusy) }, [busy, quickBusy, onBusyChange])
  const dirty = name !== '' || clientId !== '' || stageId !== '' || notes !== ''
  const showDirtyWarning = dirty && !busy && !submitted

  useEffect(() => { setEnhanced(true) }, [])
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (confirmDiscard) keepRef.current?.focus() }, [confirmDiscard])

  useEffect(() => {
    if (data.status !== 'ok' || data.context.stages.length > 0) return
    const workspaceId = data.context.workspaceId
    let active = true
    void loadEngagementStages({ data: { workspaceId } }).then((result) => {
      if (!active) return
      if (result.status === 'ok') {
        const activeStages = result.context.stages.filter((stage) => !stage.archived)
        setStageLookup({
          active: activeStages.length > 0,
          open: activeStages.some((stage) => stage.kind === 'open'),
        })
      } else if (result.status === 'signed-out') {
        window.location.href = `/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}/engagements/new`)}`
      } else {
        setStageLookup({ active: true, open: false })
      }
    }).catch(() => { if (active) setStageLookup({ active: true, open: false }) })
    return () => { active = false }
  }, [data])

  useEffect(() => {
    if (!showDirtyWarning) return
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [showDirtyWarning])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const workspacePath = `/workspaces/${encodeURIComponent(params.workspaceId)}`
  const engagementsPath = `${workspacePath}/engagements`
  const backHref = engagementsPath

  function guardDiscard(event: MouseEvent) {
    if (!dirty || busy) return
    event.preventDefault()
    setConfirmDiscard(true)
  }

  function onCancel() {
    if (busy || quickBusy) return
    if (onClose) { onClose(); return }
    if (dirty) { setConfirmDiscard(true); return }
    window.location.href = backHref
  }

  async function reloadPicker(search: string, page: number) {
    setPickerBusy(true)
    try {
      const result: NewEngagementLoadResult = await loadNewEngagement({
        data: { workspaceId, q: search || undefined, page },
      })
      if (result.status === 'ok') {
        setPicker({
          clients: result.context.clients,
          total: result.context.total,
          page: result.context.page,
          search: result.context.search,
        })
      } else if (result.status === 'signed-out') {
        window.location.href = `/login?return_to=${encodeURIComponent(`${workspacePath}/engagements/new`)}`
      } else {
        setError(labels.forbidden)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setPickerBusy(false)
    }
  }

  async function createClient() {
    const displayName = quickName.trim()
    if (!displayName) { setQuickError(labels.clientNameRequired); return }
    setQuickBusy(true)
    setQuickError(null)
    try {
      const outcome = await createNewClient({ data: { workspaceId, csrf, body: { displayName, email: '', phone: '', notes: '' } } })
      if ((outcome.status === 201 || outcome.status === 200) && outcome.result?.client.id) {
        const client = outcome.result.client
        setPicker((current) => ({ ...current, clients: [{ id: client.id, displayName: client.displayName }, ...current.clients], total: current.total + 1 }))
        setSelectedClient({ id: client.id, displayName: client.displayName })
        setClientId(client.id)
        setFieldErrors((current) => ({ ...current, client: undefined }))
        setQuickOpen(false)
        setQuickName('')
      } else {
        if (outcome.status === 401) window.location.href = `/login?return_to=${encodeURIComponent(`${workspacePath}/engagements/new`)}`
        setQuickError(outcome.status === 403 ? labels.forbidden : outcome.problem?.detail ?? labels.failure)
      }
    } catch {
      setQuickError(labels.failure)
    } finally {
      setQuickBusy(false)
    }
  }

  function showProblem(code: string | undefined, status: number, fields: Record<string, string> | undefined) {
    const next: FieldErrors = {}
    if (fields?.name) next.name = labels.invalidName
    if (fields?.client) next.client = labels.invalidClient
    if (fields?.stage) next.stage = labels.invalidStage
    if (fields?.notes) next.notes = labels.invalidNotes
    setFieldErrors(next)
    if (code === 'engagement-no-open-stage') {
      setError(labels.noOpenStage)
    } else if (code === 'new-engagement-denied' || status === 403) {
      setError(labels.forbidden)
    } else if (code === 'engagement-invalid') {
      setError(next.name || next.client || next.stage || next.notes || labels.invalid)
    } else {
      setError(labels.failure)
    }
  }

  async function onSubmit(event: FormEvent) {
    event.preventDefault()
    setBusy(true); setError(null); setFieldErrors({}); setConfirmDiscard(false)
    let navigating = false
    try {
      const outcome = await createNewEngagement({
        data: { workspaceId, csrf, body: { name, clientId, stageId, notes } },
      })
      if ((outcome.status === 201 || outcome.status === 200) && outcome.result) {
        navigating = true
        setSubmitted(true)
        if (onCreated) { onCreated(); return }
        const engagement = outcome.result.engagement
        // Write-only creators cannot read the list, so return them home.
        window.location.href = engagement.id ? engagementsPath : workspacePath
        return
      }
      if (outcome.problem) showProblem(outcome.problem.code, outcome.status, outcome.problem.fields)
      else setError(labels.failure)
    } catch {
      setError(labels.failure)
    } finally {
      if (!navigating) setBusy(false)
    }
  }

  const stages = context?.stages ?? []
  const stageLookupPending = stages.length === 0 && stageLookup === null
  const noOpenStage = stages.length === 0 && !stageLookup?.open
  const hasActiveStages = stages.length > 0 || Boolean(stageLookup?.active)
  const hasPrev = picker.page > 1
  const hasNext = picker.page * PAGE_LIMIT < picker.total
  // Keep a preselected client selectable even when it is not on the current picker page.
  const selectedOption =
    selectedClient && selectedClient.id === clientId && !picker.clients.some((c) => c.id === clientId)
      ? selectedClient
      : null

  if (noOpenStage) {
    const header = !onClose ? (
      <>
        <p><a href={backHref} className="text-primary underline underline-offset-4" onClick={guardDiscard}>{labels.back}</a></p>
        <div><h1 className="text-2xl font-bold">{labels.create}</h1><p className="text-sm opacity-80">{labels.title}</p></div>
      </>
    ) : null
    if (stageLookupPending) {
      return (
        <div className="flex flex-col gap-6">
          {header}
          <p role="status" className="text-sm text-muted-foreground">{labels.loading}</p>
          <noscript>
            <p>
              <a className="text-primary underline underline-offset-4" href={`${workspacePath}/settings/engagement-stages`}>
                {labels.manageStages}
              </a>
            </p>
          </noscript>
        </div>
      )
    }
    return (
      <div className="flex flex-col gap-6">
        {header}
        {hasActiveStages ? (
          <section aria-labelledby="no-open-stage-title" className="rounded-md border border-border bg-card text-card-foreground">
            <div className="p-6 sm:p-8">
              <h2 id="no-open-stage-title" className="text-lg font-semibold">{labels.addOpenStage}</h2>
              <p className="mt-1 text-sm text-muted-foreground">{labels.addOpenStageBody}</p>
              <p className="mt-3">
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${workspacePath}/settings/engagement-stages`}>
                  {labels.manageStages}
                </a>
              </p>
              {!context?.canManageFields ? <p className="mt-2 text-sm">{labels.askAdmin}</p> : null}
            </div>
          </section>
        ) : (
          <StageSetup
            workspaceId={workspaceId}
            locale={locale}
            canReadStages
            onSaved={() => undefined}
            onCreate={() => window.location.reload()}
          />
        )}
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-6">
      {!onClose ? (
        <>
          <p><a href={backHref} className="text-primary underline underline-offset-4" onClick={guardDiscard}>{labels.back}</a></p>
          <div><h1 className="text-2xl font-bold">{labels.create}</h1><p className="text-sm opacity-80">{labels.title}</p></div>
        </>
      ) : null}

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive p-4 text-foreground outline-none">
          <span>{error}</span>
        </div>
      ) : null}

      {confirmDiscard ? (
        <div role="alertdialog" aria-labelledby="discard-title" aria-describedby="discard-body" className="flex flex-col items-start gap-3 rounded-md border border-border bg-muted p-4">
          <div>
            <h2 id="discard-title" className="font-semibold">{labels.unsaved}</h2>
            <p id="discard-body" className="mt-1 text-sm">{labels.unsaved}</p>
          </div>
          <div className="flex flex-wrap gap-2">
            <a
              href={backHref}
              className={buttonVariants({ variant: 'destructive', className: 'min-h-11' })}
              onClick={() => setConfirmDiscard(false)}
            >
              {labels.discard}
            </a>
            <Button
              ref={keepRef}
              type="button"
              variant="outline" className="min-h-11"
              onClick={() => { setConfirmDiscard(false); nameRef.current?.focus() }}
            >
              {labels.keepEditing}
            </Button>
          </div>
        </div>
      ) : null}


      <section aria-labelledby="new-engagement-title" className={onClose ? undefined : 'rounded-md border border-border bg-surface text-foreground'}>
        <div className={onClose ? undefined : 'p-6 sm:p-8'}>
          <h2 id="new-engagement-title" className="sr-only">{labels.create}</h2>
          <form method="post" action={`${workspacePath}/engagements/new`} className="flex flex-col gap-4" noValidate onSubmit={(event) => void onSubmit(event)}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="page" value={picker.page} />
            <div>
              <label htmlFor="engagement-name" className="mt-1 block font-medium">{labels.name}</label>
              <Input
                ref={nameRef}
                id="engagement-name" name="name" type="text" required maxLength={200} autoComplete="off"
                value={name} disabled={busy}
                aria-invalid={fieldErrors.name ? true : undefined}
                aria-describedby={fieldErrors.name ? 'engagement-name-error' : undefined}
                onChange={(event) => setName(event.target.value)}
                className="mt-1 min-h-11 w-full max-w-md"
              />
              {fieldErrors.name ? (
                <p id="engagement-name-error" className="mt-1 text-sm text-foreground">{fieldErrors.name}</p>
              ) : null}
            </div>

            <div>
              <label htmlFor="engagement-client" className="mt-1 block font-medium">{labels.client}</label>
              <Select id="engagement-client" name="client" required value={clientId} disabled={busy || pickerBusy} aria-invalid={fieldErrors.client ? true : undefined} aria-describedby="engagement-create-requirements engagement-client-error" onValueChange={(next) => {
                const id = typeof next === 'string' ? next : ''
                setSelectedClient(picker.clients.find((client) => client.id === id) ?? (selectedClient?.id === id ? selectedClient : null))
                setClientId(id)
              }} className="mt-1 min-h-11 w-full max-w-md" items={[{ value: '', label: labels.chooseClient }, ...(selectedOption ? [{ value: String(selectedOption.id), label: selectedOption.displayName }] : []), ...picker.clients.map((client) => (
                  ({ value: String(client.id), label: client.displayName })
                ))]} />
              <p id="engagement-client-error" className="mt-1 text-sm text-foreground">
                {fieldErrors.client ?? ''}
              </p>
              {picker.clients.length === 0 && !selectedOption ? (
                picker.search ? (
                  <p role="status" className="mt-1 text-sm">{labels.noClientMatches}</p>
                ) : (
                  <div className="mt-2">
                    <p role="status" className="rounded-md border border-border bg-muted p-4">{labels.noClients}</p>
                    <p className="mt-3">
                      <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${workspacePath}/clients/new`}>
                        {labels.newClient}
                      </a>
                    </p>
                  </div>
                )
              ) : null}
              <div className="mt-3 flex flex-wrap items-end gap-2">
                <div>
                  <label htmlFor="engagement-client-search" className="block font-medium">
                    {labels.searchClients} {labels.optional}
                  </label>
                  <Input
                    id="engagement-client-search" name="q" type="search" maxLength={200} autoComplete="off"
                    value={picker.search} disabled={busy || pickerBusy}
                    aria-describedby={pickerBusy ? 'engagement-client-search-loading' : undefined}
                    onChange={(event) => setPicker((current) => ({ ...current, search: event.target.value }))}
                    className="mt-1 min-h-11 w-full max-w-md"
                  />
                </div>
                <Button
                  type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" className="min-h-11" disabled={busy || pickerBusy}
                  onClick={() => void reloadPicker(picker.search, 1)}
                >
                  {labels.search}
                </Button>
                {pickerBusy ? (
                  <span id="engagement-client-search-loading" role="status" className="text-sm">{labels.loading}</span>
                ) : null}
              </div>
              <div className="mt-3">
                <Button type="button" variant="outline" disabled={busy || quickBusy} aria-expanded={quickOpen} onClick={() => { setQuickOpen(!quickOpen); setQuickError(null) }}>{labels.newClient}</Button>
                {quickOpen ? (
                  <div className="mt-3">
                    <label htmlFor="engagement-quick-client" className="block font-medium">{labels.clientName}</label>
                    <Input id="engagement-quick-client" value={quickName} maxLength={200} disabled={busy || quickBusy} aria-invalid={Boolean(quickError)} aria-describedby={quickError ? 'engagement-quick-error' : undefined} onChange={(event) => setQuickName(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); void createClient() } }} />
                    {quickError ? <p id="engagement-quick-error" role="alert">{quickError}</p> : null}
                    <Button type="button" disabled={busy || quickBusy} onClick={() => void createClient()}>{quickBusy ? labels.saving : labels.createClient}</Button>
                  </div>
                ) : null}
              </div>
              {hasPrev || hasNext ? (
                <nav aria-label={labels.pages} className="mt-3 flex flex-wrap gap-2">
                  {hasPrev ? (
                    <Button
                      type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" size="sm" className="min-h-11" disabled={busy || pickerBusy}
                      onClick={() => void reloadPicker(picker.search, picker.page - 1)}
                    >
                      {labels.previousPage}
                    </Button>
                  ) : null}
                  {hasNext ? (
                    <Button
                      type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" size="sm" className="min-h-11" disabled={busy || pickerBusy}
                      onClick={() => void reloadPicker(picker.search, picker.page + 1)}
                    >
                      {labels.nextPage}
                    </Button>
                  ) : null}
                </nav>
              ) : null}
            </div>

            <div>
              <label htmlFor="engagement-stage" className="mt-1 block font-medium">{labels.stage}</label>
              <Select id="engagement-stage" name="stage" required value={stageId} disabled={busy} aria-invalid={fieldErrors.stage ? true : undefined} aria-describedby={fieldErrors.stage ? 'engagement-stage-error' : undefined} onValueChange={(next) => setStageId((typeof next === 'string' ? next : ''))} className="mt-1 min-h-11 w-full max-w-md" items={[{ value: '', label: labels.selectStage }, ...stages.map((stage) => (
                  ({ value: String(stage.id), label: stage.name })
                ))]} />
              {fieldErrors.stage ? (
                <p id="engagement-stage-error" className="mt-1 text-sm text-foreground">{fieldErrors.stage}</p>
              ) : null}
            </div>

            <details open={fieldErrors.notes ? true : undefined}>
              <summary className="min-h-11 cursor-pointer font-medium">{labels.advanced}</summary>
              <label htmlFor="engagement-notes" className="mt-1 block font-medium">
                {labels.notes} {labels.optional}
              </label>
              <Textarea
                id="engagement-notes" name="notes" maxLength={5000}
                value={notes} disabled={busy}
                aria-invalid={fieldErrors.notes ? true : undefined}
                aria-describedby={fieldErrors.notes ? 'engagement-notes-error' : undefined}
                onChange={(event) => setNotes(event.target.value)}
                className="mt-1 min-h-11 w-full max-w-md"
              />
              {fieldErrors.notes ? (
                <p id="engagement-notes-error" className="mt-1 text-sm text-foreground">{fieldErrors.notes}</p>
              ) : null}
            </details>

            <p id="engagement-create-requirements">{labels.requirements}</p>
            <div className="flex flex-wrap items-center gap-2">
              <Button type="submit" className="min-h-11" disabled={busy || quickBusy} aria-busy={busy || undefined} aria-describedby="engagement-create-requirements">
                {labels.create}
              </Button>
              <Button type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" className="min-h-11" disabled={busy || quickBusy} onClick={onCancel}>
                {labels.cancel}
              </Button>
              {busy ? <span role="status" aria-live="polite" className="text-sm">{labels.saving}</span> : null}
            </div>
          </form>
        </div>
      </section>
    </div>
  )
}
