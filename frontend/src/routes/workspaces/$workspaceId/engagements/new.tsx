import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { NativeSelect } from '../../../../components/ui/native-select'
import { Textarea } from '../../../../components/ui/textarea'
import { useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'
import { useSelector } from '@tanstack/react-form'
import { createFileRoute, useBlocker, useNavigate } from '@tanstack/react-router'
import { useQuery, useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { useAsyncDebouncer } from '@tanstack/react-pacer'
import { applyProblem, busyFormOptions, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { createNewEngagement, handleNewEngagementPost, newEngagementOptions, type NewEngagementView } from '../../../../server/engagement-new'
import { createNewClient } from '../../../../server/client-new'
import type { NewEngagementClientOption } from '../../../../server/private-ui-types'
import { withCommonLabels, useLocale, useLabels } from '../../../../lib/locale'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { throwSignedOut, goToLogin } from '../../../../lib/auth-redirects'
import {headingPageClass, MUTED_TEXT, formErrorClass, formFieldClass, formLabelClass, pageStackClass} from '../../../../lib/table-classes'


// Legacy new-engagement strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  create: 'Create engagement', title: 'Engagements', back: 'Back to engagements',
  name: 'Name', client: 'Client', chooseClient: 'Choose a client', searchClients: 'Search clients',
  noClients: 'There are no clients yet. Create a client before creating an engagement.',
  noClientMatches: 'No clients match your search.', newClient: 'New client',
  stage: 'Stage', selectStage: 'Select an open stage',
  noOpenStage: 'The workspace has no open stage.', setupStages: 'Set up stages',
  askAdmin: 'Ask a workspace administrator to set up an open stage.',
  notes: 'Notes', optional: '(optional)', advanced: 'Advanced',
  clientName: 'Client name', createClient: 'Create client',
  clientNameRequired: 'The display name is required.',
  clientCapacity: 'The shared client limit has been reached. Permanently delete an unneeded client or contact your workspace manager to change the limit.',
  clientCapacityUncertain: 'Client capacity could not be checked. Try again or contact your workspace manager.',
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
  unsaved: 'You have unsaved changes.', discard: 'Discard changes', keepEditing: 'Keep editing',
}, {
  create: 'Crear gestión', title: 'Gestiones', back: 'Volver a gestiones',
  name: 'Nombre', client: 'Cliente', chooseClient: 'Elige un cliente', searchClients: 'Buscar clientes',
  noClients: 'Aún no hay clientes. Crea un cliente antes de crear una gestión.',
  noClientMatches: 'Ningún cliente coincide con la búsqueda.', newClient: 'Nuevo cliente',
  stage: 'Etapa', selectStage: 'Selecciona una etapa abierta',
  noOpenStage: 'El espacio de trabajo no tiene una etapa abierta.', setupStages: 'Configurar etapas',
  askAdmin: 'Pide a un administrador del espacio de trabajo que configure una etapa abierta.',
  notes: 'Notas', optional: '(opcional)', advanced: 'Opciones avanzadas',
  clientName: 'Nombre del cliente', createClient: 'Crear cliente',
  clientNameRequired: 'El nombre para mostrar es obligatorio.',
  clientCapacity: 'Se alcanzó el límite compartido de clientes. Elimina permanentemente un cliente que ya no necesites o consulta al gestor del espacio para cambiar el límite.',
  clientCapacityUncertain: 'No se pudo comprobar la capacidad de clientes. Vuelve a intentarlo o consulta al gestor del espacio.',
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
  unsaved: 'Tienes cambios sin guardar.', discard: 'Descartar cambios', keepEditing: 'Seguir editando',
})


// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.

const PAGE_LIMIT = 25

type PickerState = {
  clients: NewEngagementClientOption[]
  total: number
  page: number
  search: string
}

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator).
// page: string-only as manual (numeric input -> undefined), then positive integer.
const textParam = z.string().min(1).optional().catch(undefined).prefault(undefined)
const newEngagementSearchSchema = z.object({
  client: textParam,
  q: textParam,
  page: z.string().transform((value) => Number(value)).pipe(z.number().int().positive()).optional().catch(undefined).prefault(undefined),
})

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/new')({
  pendingComponent: RoutePending,
  server: { handlers: { POST: ({ request, params }) => handleNewEngagementPost(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Create engagement' }] }),
  validateSearch: newEngagementSearchSchema,
  loaderDeps: ({ search }) => ({ client: search.client, q: search.q, page: search.page }),
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: { client?: string; q?: string; page?: number }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/new`
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    const result = await context.queryClient.query(newEngagementOptions({ workspaceId, client: deps.client, q: deps.q, page: deps.page }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    return result
  },
  component: NewEngagementPage,
})

type FieldErrors = { name?: string; client?: string; stage?: string; notes?: string }

function NewEngagementPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids render via
  // NewEngagementContent, whose options the loader already prefetched
  // through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <NewEngagementContent workspaceIdNum={routeWorkspaceId} loaderData={loaderData} />
}

function NewEngagementContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: NewEngagementView }) {
  const params = Route.useParams()
  const navigate = useNavigate()
  const search = Route.useSearch()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). 'signed-out' cannot arrive
  // from the loader (it redirects), so a refetch returning it keeps the
  // loader-provided view, as before. Form/pacer state below is untouched.
  // Any cold suspend is covered by the route pendingComponent.
  const { data: queryData } = useSuspenseQuery(
    newEngagementOptions({ workspaceId: workspaceIdNum, client: search.client, q: search.q, page: search.page }),
  )
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const locale = useLocale()
  const labels = LABELS[locale]
  const errorRef = useRef<HTMLDivElement>(null)
  const keepRef = useRef<HTMLButtonElement>(null)
  const nameRef = useRef<HTMLInputElement>(null)

  const initial = data.status === 'ok' ? data : null
  const [picker, setPicker] = useState<PickerState>({
    clients: initial?.clients ?? [],
    total: initial?.total ?? 0,
    page: initial?.page ?? 1,
    search: initial?.search ?? '',
  })
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>(
    initial?.invalidClient ? { client: labels.invalidClient } : {},
  )
  const [confirmDiscard, setConfirmDiscard] = useState(false)
  const [enhanced, setEnhanced] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [busyKey, setBusyKey] = useState<string | null>(null)
  const [quickClientOpen, setQuickClientOpen] = useState(false)
  const [quickClientName, setQuickClientName] = useState('')
  const [quickClientError, setQuickClientError] = useState<string | null>(null)
  const [quickBusy, setQuickBusy] = useState(false)
  const quickClientNameRef = useRef<HTMLInputElement>(null)

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const workspacePath = `/workspaces/${encodeURIComponent(params.workspaceId)}`
  const engagementsPath = `${workspacePath}/engagements`
  const backHref = engagementsPath

  const form = useAppForm(busyFormOptions({
    busyKey: 'create', setBusy: setBusyKey,
    defaultValues: { name: '', clientId: initial?.selectedClient?.id ?? '', stageId: initial?.stages[0]?.id ?? '', notes: '' },
    onSubmit: async (value) => {
      setError(null); setFieldErrors({}); setConfirmDiscard(false)
      try {
        const outcome = await createNewEngagement({
          data: { workspaceId, csrf, body: value },
        })
        if ((outcome.status === 201 || outcome.status === 200) && outcome.result) {
          setSubmitted(true)
          const engagement = outcome.result.engagement
          // Canonical detail route (DCS-421); a write-only create (empty id,
          // concealed by Go) lands on the workspace home, matching the
          // legacy 204 result destination.
          await navigate(engagement.id
            ? { to: '/workspaces/$workspaceId/engagements/$engagementId', params: { workspaceId: params.workspaceId, engagementId: engagement.id } }
            : { to: '/workspaces/$workspaceId', params: { workspaceId: params.workspaceId } })
          return
        }
        if (outcome.problem) {
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'engagement-no-open-stage': labels.noOpenStage,
              'new-engagement-denied': labels.forbidden,
              'engagement-invalid': labels.invalid,
            },
            statusMap: { 403: labels.forbidden },
            fieldMap: {
              name: labels.invalidName, client: labels.invalidClient,
              stage: labels.invalidStage, notes: labels.invalidNotes,
            },
            setFieldErrors,
            fieldErrorCodes: ['engagement-invalid'],
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/new`),
          })
        } else setError(labels.failure)
      } catch {
        setError(labels.failure)
      }
    },
  }))
  // Busy spanned the whole JS submit, including the navigation after success:
  // busyKey covers the in-flight submit (helper clears it in finally); the
  // submitted latch keeps busy set until that navigation lands.
  const busy = busyKey !== null || submitted
  const clientId = useSelector(form.store, (state) => state.values.clientId)
  const notesValue = useSelector(form.store, (state) => state.values.notes)
  // FORM-15: dirty compares against the form defaults (preselected client /
  // first open stage), so an untouched form is clean.
  const dirty = useSelector(form.store, (state) =>
    state.values.name !== '' || state.values.clientId !== (initial?.selectedClient?.id ?? '') || state.values.stageId !== (initial?.stages[0]?.id ?? '') || state.values.notes !== '' || quickClientName !== '')
  const showDirtyWarning = dirty && !busy && !submitted
  // ROUTER-37: block client-side nav while dirty, surfacing the same discard
  // dialog. The native beforeunload effect below stays the document-nav guard
  // (enableBeforeUnload:false); clean/busy/submitted keeps showDirtyWarning
  // false, so clean and post-success navigation stay free.
  const shouldBlockNav = useCallback(() => true, [])
  const blocker = useBlocker({
    shouldBlockFn: shouldBlockNav,
    disabled: !showDirtyWarning,
    enableBeforeUnload: false,
    withResolver: true,
  })
  useEffect(() => {
    if (blocker.status === 'blocked') setConfirmDiscard(true)
  }, [blocker.status])

  useEffect(() => { setEnhanced(true) }, [])
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (confirmDiscard) keepRef.current?.focus() }, [confirmDiscard])
  useEffect(() => { if (quickClientOpen) quickClientNameRef.current?.focus() }, [quickClientOpen])

  useEffect(() => {
    if (!showDirtyWarning) return
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [showDirtyWarning])

  // QUERY-11: the picker search stays useQuery, deliberately not suspense.
  // Its identity (debounced keystrokes / page turns) is client-driven
  // local state, never loaderDeps or URL search, and suspense has no
  // `enabled` to express "only after first interaction": the initial
  // picker state above already comes from the loader view, so mount must
  // not refetch. The pacer debouncer below only commits query identity;
  // responses are keyed by it, so a stale in-flight fetch can never
  // overwrite a newer picker state (replacing the old seq/abort guard).
  const [committedPicker, setCommittedPicker] = useState<{ search: string; page: number } | null>(null)
  const committedPickerRef = useRef<{ search: string; page: number } | null>(null)
  const pickerQuery = useQuery({
    ...newEngagementOptions({
      workspaceId,
      q: committedPicker?.search || undefined,
      page: committedPicker?.page,
    }),
    enabled: committedPicker !== null,
    // Single attempt, as the manual reload did; the error surfaces below.
    retry: false,
  })
  const pickerBusy = pickerQuery.isFetching
  useEffect(() => {
    const result = pickerQuery.data
    if (!result) return
    if (result.status === 'ok') {
      // Sync list fields only; picker.search stays the text being typed.
      setPicker((current) => ({
        ...current,
        clients: result.clients,
        total: result.total,
        page: result.page,
      }))
    } else if (result.status === 'signed-out') {
      goToLogin(`${workspacePath}/engagements/new`)
    } else {
      setError(labels.forbidden)
    }
  }, [pickerQuery.data, workspacePath, labels.forbidden])
  useEffect(() => {
    if (pickerQuery.error) setError(labels.failure)
  }, [pickerQuery.error, labels.failure])

  function commitPicker(search: string, page: number) {
    if (committedPickerRef.current?.search === search && committedPickerRef.current?.page === page) {
      void pickerQuery.refetch()
      return
    }
    const next = { search, page }
    committedPickerRef.current = next
    setCommittedPicker(next)
  }

  // Trailing-only: the first keystroke must not fire a partial-query request.
  const pickerSearch = useAsyncDebouncer(
    async (search: string) => {
      commitPicker(search, 1)
    },
    { wait: 300, leading: false, trailing: true },
  )

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  function guardDiscard(event: MouseEvent) {
    if (!dirty || busy) return
    event.preventDefault()
    setConfirmDiscard(true)
  }

  function onCancel() {
    if (busy) return
    if (dirty) { setConfirmDiscard(true); return }
    void navigate({ to: '/workspaces/$workspaceId/engagements', params: { workspaceId: params.workspaceId } })
  }

  function onDiscard(event: MouseEvent) {
    setConfirmDiscard(false)
    if (blocker.status === 'blocked') {
      // Proceed to the blocked destination instead of the anchor's href.
      event.preventDefault()
      blocker.proceed()
    }
  }

  function onKeepEditing() {
    setConfirmDiscard(false)
    if (blocker.status === 'blocked') blocker.reset()
    nameRef.current?.focus()
  }

  function reloadPickerNow(search: string, page: number) {
    pickerSearch.cancel()
    pickerSearch.abort()
    commitPicker(search, page)
  }

  // Quick-create lives outside a nested <form> (invalid inside the engagement
  // form): a div whose button/Enter path calls the existing client action.
  async function onQuickCreateClient() {
    const displayName = quickClientName.trim()
    if (!displayName) { setQuickClientError(labels.clientNameRequired); return }
    setQuickBusy(true); setQuickClientError(null)
    try {
      const outcome = await createNewClient({
        data: { workspaceId, csrf, body: { displayName, email: '', phone: '', notes: '' } },
      })
      if ((outcome.status === 201 || outcome.status === 200) && outcome.result) {
        const created = outcome.result.client
        // A write-only create can return an empty id (concealed by Go); there
        // is nothing to preselect then.
        if (!created.id) { setQuickClientError(labels.failure); return }
        setPicker((current) => current.clients.some((c) => c.id === created.id)
          ? current
          : { ...current, clients: [{ id: created.id, displayName: created.displayName }, ...current.clients], total: current.total + 1 })
        form.setFieldValue('clientId', created.id)
        setFieldErrors((current) => { const next = { ...current }; delete next.client; return next })
        setQuickClientName(''); setQuickClientOpen(false)
        document.getElementById('engagement-client')?.focus()
        return
      }
      const code = outcome.problem?.code
      setQuickClientError(
        code === 'client-capacity' ? labels.clientCapacity
        : code === 'client-capacity-uncertain' ? labels.clientCapacityUncertain
        : code === 'new-client-denied' || outcome.status === 403 ? labels.forbidden
        : code === 'client-invalid' && outcome.problem?.fields?.displayName ? labels.clientNameRequired
        : labels.failure,
      )
      if (outcome.status === 401) goToLogin(`${workspacePath}/engagements/new`)
    } catch {
      setQuickClientError(labels.failure)
    } finally {
      setQuickBusy(false)
    }
  }

  const stages = data.status === 'ok' ? data.stages : []
  const noOpenStage = stages.length === 0
  const hasPrev = picker.page > 1
  const hasNext = picker.page * PAGE_LIMIT < picker.total
  // Keep a preselected client selectable even when it is not on the current picker page.
  const selectedClient = data.status === 'ok' ? data.selectedClient : null
  const selectedOption =
    selectedClient && selectedClient.id === clientId && !picker.clients.some((c) => c.id === clientId)
      ? selectedClient
      : null
  const advancedOpen = Boolean(error || notesValue || fieldErrors.notes)

  return (
    <div className={pageStackClass}>
      <p>
        <a href={backHref} className="text-primary underline underline-offset-4" onClick={guardDiscard}>{labels.back}</a>
      </p>
      <div>
        <h1 className={headingPageClass}>{labels.create}</h1>
        <p className={MUTED_TEXT}>{labels.title}</p>
      </div>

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
              onClick={onDiscard}
            >
              {labels.discard}
            </a>
            <Button
              ref={keepRef}
              type="button"
              variant="outline" className="min-h-11"
              onClick={onKeepEditing}
            >
              {labels.keepEditing}
            </Button>
          </div>
        </div>
      ) : null}

      {noOpenStage ? (
        <section aria-labelledby="no-open-stage-title" className="rounded-md border border-border bg-card text-card-foreground">
          <div className="p-6 sm:p-8">
            <h2 id="no-open-stage-title" className="sr-only">{labels.noOpenStage}</h2>
            <p role="status">{labels.noOpenStage}</p>
            {context?.canManageFields ? (
              <p className="mt-3">
                <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${workspacePath}/settings/engagement-stages`}>
                  {labels.setupStages}
                </a>
              </p>
            ) : (
              <p className="mt-3">{labels.askAdmin}</p>
            )}
          </div>
        </section>
      ) : null}

      <section aria-labelledby="new-engagement-title" className="rounded-md border border-border bg-card text-card-foreground">
        <div className="p-6 sm:p-8">
          <h2 id="new-engagement-title" className="sr-only">{labels.create}</h2>
          <form method="post" action={`${workspacePath}/engagements/new`} className="flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="page" value={picker.page} />
            <div className={formFieldClass}>
              <label htmlFor="engagement-name" className={formLabelClass}>{labels.name}</label>
              <form.AppField name="name">
                {(field) => (
                  <Input
                    ref={nameRef}
                    id="engagement-name" name="name" type="text" required maxLength={200} autoComplete="off"
                    value={field.state.value} disabled={busy}
                    aria-invalid={fieldErrors.name ? true : undefined}
                    aria-describedby={fieldErrors.name ? 'engagement-name-error' : undefined}
                    onChange={(event) => field.handleChange(event.target.value)}
                    onBlur={field.handleBlur}
                    className={FIELD_CLASS}
                  />
                )}
              </form.AppField>
              {fieldErrors.name ? (
                <p id="engagement-name-error" className={formErrorClass}>{fieldErrors.name}</p>
              ) : null}
            </div>

            <div>
              <label htmlFor="engagement-client" className={formLabelClass}>{labels.client}</label>
              <form.AppField name="clientId">
                {(field) => (
                  <NativeSelect
                    id="engagement-client" name="client" required
                    value={field.state.value} disabled={busy || pickerBusy}
                    aria-invalid={fieldErrors.client ? true : undefined}
                    aria-describedby="engagement-create-requirements engagement-client-error"
                    onChange={(event) => field.handleChange(event.target.value)}
                    onBlur={field.handleBlur}
                    className={FIELD_CLASS}
                  >
                    <option value="">{labels.chooseClient}</option>
                    {selectedOption ? (
                      <option value={selectedOption.id}>{selectedOption.displayName}</option>
                    ) : null}
                    {picker.clients.map((client) => (
                      <option key={client.id} value={client.id}>{client.displayName}</option>
                    ))}
                  </NativeSelect>
                )}
              </form.AppField>
              <p id="engagement-client-error" className={formErrorClass}>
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
                  <label htmlFor="engagement-client-search" className={formLabelClass}>
                    {labels.searchClients} {labels.optional}
                  </label>
                  <Input
                    id="engagement-client-search" name="q" type="search" maxLength={200} autoComplete="off"
                    value={picker.search} disabled={busy || pickerBusy}
                    aria-describedby={pickerBusy ? 'engagement-client-search-loading' : undefined}
                    onChange={(event) => {
                      const value = event.target.value
                      setPicker((current) => ({ ...current, search: value }))
                      pickerSearch.abort()
                      void pickerSearch.maybeExecute(value)
                    }}
                    className={FIELD_CLASS}
                  />
                </div>
                <Button
                  type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" className="min-h-11" disabled={busy || pickerBusy}
                  onClick={() => reloadPickerNow(picker.search, 1)}
                >
                  {labels.search}
                </Button>
                <noscript><Button type="submit" name="intent" value="search" variant="outline" className="min-h-11">{labels.search}</Button></noscript>
                {pickerBusy ? (
                  <span id="engagement-client-search-loading" role="status" className="text-sm">{labels.loading}</span>
                ) : null}
              </div>
              {hasPrev || hasNext ? (
                <nav aria-label={labels.pages} className="mt-3 flex flex-wrap gap-2">
                  {hasPrev ? (
                    <Button
                      type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" size="sm" className="min-h-11" disabled={busy || pickerBusy}
                      onClick={() => reloadPickerNow(picker.search, picker.page - 1)}
                    >
                      {labels.previousPage}
                    </Button>
                  ) : null}
                  {hasNext ? (
                    <Button
                      type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" size="sm" className="min-h-11" disabled={busy || pickerBusy}
                      onClick={() => reloadPickerNow(picker.search, picker.page + 1)}
                    >
                      {labels.nextPage}
                    </Button>
                  ) : null}
                  <noscript>
                    {hasPrev ? <Button type="submit" name="intent" value="previous" variant="outline" size="sm" className="min-h-11">{labels.previousPage}</Button> : null}
                    {hasNext ? <Button type="submit" name="intent" value="next" variant="outline" size="sm" className="min-h-11">{labels.nextPage}</Button> : null}
                  </noscript>
                </nav>
              ) : null}
              <div className="mt-3">
                <Button
                  type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" className="min-h-11" disabled={busy || pickerBusy || quickBusy} aria-expanded={quickClientOpen}
                  onClick={() => { if (quickClientOpen) setQuickClientName(''); setQuickClientOpen(!quickClientOpen); setQuickClientError(null) }}
                >
                  {labels.newClient}
                </Button>
                {picker.clients.length > 0 || selectedOption ? (
                  <noscript>
                    <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${workspacePath}/clients/new`}>{labels.newClient}</a>
                  </noscript>
                ) : null}
              </div>
              {quickClientOpen ? (
                <div className="mt-3">
                  <label htmlFor="engagement-quick-client-name" className={formLabelClass}>{labels.clientName}</label>
                  <div className="mt-1 flex flex-wrap items-start gap-2">
                    <Input
                      ref={quickClientNameRef}
                      id="engagement-quick-client-name" type="text" maxLength={200} autoComplete="off"
                      value={quickClientName} disabled={busy || pickerBusy || quickBusy}
                      aria-invalid={quickClientError ? true : undefined}
                      aria-describedby={quickClientError ? 'engagement-quick-client-error' : undefined}
                      onChange={(event) => setQuickClientName(event.target.value)}
                      onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); void onQuickCreateClient() } }}
                      className={FIELD_CLASS}
                    />
                    <Button type="button" variant="default" className="min-h-11" disabled={busy || pickerBusy || quickBusy} onClick={() => void onQuickCreateClient()}>
                      {quickBusy ? labels.saving : labels.createClient}
                    </Button>
                    <Button
                      type="button" variant="outline" className="min-h-11" disabled={busy || pickerBusy || quickBusy}
                      onClick={() => { setQuickClientOpen(false); setQuickClientName(''); setQuickClientError(null) }}
                    >
                      {labels.cancel}
                    </Button>
                  </div>
                  {quickClientError ? (
                    <p id="engagement-quick-client-error" role="alert" className={formErrorClass}>{quickClientError}</p>
                  ) : null}
                </div>
              ) : null}
            </div>

            <div className={formFieldClass}>
              <label htmlFor="engagement-stage" className={formLabelClass}>{labels.stage}</label>
              <form.AppField name="stageId">
                {(field) => (
                  <NativeSelect
                    id="engagement-stage" name="stage" required
                    value={field.state.value} disabled={busy}
                    aria-invalid={fieldErrors.stage ? true : undefined}
                    aria-describedby={fieldErrors.stage ? 'engagement-stage-error' : undefined}
                    onChange={(event) => field.handleChange(event.target.value)}
                    onBlur={field.handleBlur}
                    className={FIELD_CLASS}
                  >
                    <option value="">{labels.selectStage}</option>
                    {stages.map((stage) => (
                      <option key={stage.id} value={stage.id}>{stage.name}</option>
                    ))}
                  </NativeSelect>
                )}
              </form.AppField>
              {fieldErrors.stage ? (
                <p id="engagement-stage-error" className={formErrorClass}>{fieldErrors.stage}</p>
              ) : null}
            </div>

            <details open={advancedOpen || undefined}>
              <summary className="cursor-pointer font-medium">{labels.advanced}</summary>
              <div className={`mt-3 ${formFieldClass}`}>
                <label htmlFor="engagement-notes" className={formLabelClass}>
                  {labels.notes} {labels.optional}
                </label>
                <form.AppField name="notes">
                  {(field) => (
                    <Textarea
                      id="engagement-notes" name="notes" maxLength={5000}
                      value={field.state.value} disabled={busy}
                      aria-invalid={fieldErrors.notes ? true : undefined}
                      aria-describedby={fieldErrors.notes ? 'engagement-notes-error' : undefined}
                      onChange={(event) => field.handleChange(event.target.value)}
                      onBlur={field.handleBlur}
                      className={FIELD_CLASS}
                    />
                  )}
                </form.AppField>
                {fieldErrors.notes ? (
                  <p id="engagement-notes-error" className={formErrorClass}>{fieldErrors.notes}</p>
                ) : null}
              </div>
            </details>

            <p id="engagement-create-requirements">{labels.requirements}</p>
            <div className="flex flex-wrap items-center gap-2">
              <Button type="submit" className="min-h-11" disabled={busy} aria-busy={busy || undefined} aria-describedby="engagement-create-requirements">
                {labels.create}
              </Button>
              <Button type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" className="min-h-11" disabled={busy} onClick={onCancel}>
                {labels.cancel}
              </Button>
              <noscript><a href={backHref} className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{labels.cancel}</a></noscript>
              {busy ? <span role="status" aria-live="polite" className="text-sm">{labels.saving}</span> : null}
            </div>
          </form>
        </div>
      </section>
    </div>
  )
}
