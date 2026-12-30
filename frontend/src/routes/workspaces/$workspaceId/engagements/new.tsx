import { Button, buttonVariants } from '../../../../components/ui/button'
import { Collapsible } from '../../../../components/ui/collapsible'
import { Combobox } from '../../../../components/ui/combobox'
import { Input } from '../../../../components/ui/input'
import { Select } from '../../../../components/ui/select'
import { Textarea } from '../../../../components/ui/textarea'
import { useCallback, useEffect, useImperativeHandle, type Ref, useRef, useState, type MouseEvent } from 'react'
import { useSelector } from '@tanstack/react-form'
import { createFileRoute, getRouteApi, useBlocker, useNavigate } from '@tanstack/react-router'
import { useQuery, useQueryClient, useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { UserPlus } from 'lucide-react'
import { z } from 'zod'
import { applyProblem, busyFormOptions, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { createNewEngagement, loadNewEngagement, newEngagementOptions, type NewEngagementView } from '../../../../server/engagement-new'
import { StageSetup } from './-stage-setup'
import { NewClientDialog } from '../clients/-new-client-dialog'
import { engagementStagesOptions } from '../../../../server/engagement-stages'
import type { NewEngagementClientOption } from '../../../../server/private-ui-types'
import { withCommonLabels, useLocale, useLabels } from '../../../../lib/locale'
import { applyWorkspaceTerms } from '../../../../lib/workspace-terms'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { settingsPageById } from '../../../../settings-manifest.gen'
import { SettingsLink } from '../../../../settings/SettingsLink'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { engagementEntry, useEngagementDraft } from './-engagement-draft'
import {headingPageClass, MUTED_TEXT, formErrorClass, formFieldClass, formLabelClass, pageStackClass} from '../../../../lib/table-classes'


// Legacy new-engagement strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  create: 'Create engagement', title: 'Engagements', back: 'Back to engagements',
  name: 'Name', client: 'Client', chooseClient: 'Choose a client', searchClients: 'Search clients',
  noClients: 'There are no clients yet. Create a client before creating engagements.',
  askForClient: 'No clients are available. Ask a workspace administrator to add a client.',
  noClientMatches: 'No clients match your search.', newClient: 'New client',
  stage: 'Stage', selectStage: 'Select an open stage',
  noOpenStage: 'The workspace has no open stage.', setupStages: 'Set up stages',
  addOpenStage: 'Add an open stage',
  addOpenStageBody: 'Engagements need an active Open stage. Add one in Manage stages.',
  manageStages: 'Manage stages',
  askAdmin: 'Ask a workspace administrator to set up an open stage.',
  notes: 'Notes', optional: '(optional)', advanced: 'Advanced',
  clientName: 'Client name', createClient: 'Create client',
  clientNameRequired: 'The display name is required.',
  clientCapacity: 'The shared client limit has been reached. Permanently delete an unneeded client or contact your workspace manager to change the limit.',
  clientCapacityUncertain: 'Client capacity could not be checked. Try again or contact your workspace manager.',
  requirements: 'Enter a name and select a client and stage to create engagements.',
  invalidName: 'Enter a valid name of up to 200 characters.',
  invalidClient: 'Select an available client in this workspace.',
  invalidStage: 'Select a valid open stage.',
  invalidNotes: 'Notes must be valid text of at most 5,000 characters.',
  invalid: 'The engagement is invalid.',
  search: 'Search', previousPage: 'Previous page', nextPage: 'Next page', pages: 'Pages',
  clearClient: 'Clear client', cancel: 'Cancel', saving: 'Saving…', loading: 'Loading…',
  forbidden: 'You do not have permission to make this change.',
  failure: 'Something went wrong. Try again.',
  unsaved: 'Discard the engagement draft?', discard: 'Discard changes', keepEditing: 'Keep editing',
  clientDraft: 'Discard the client draft?', bothDrafts: 'Discard the client and engagement drafts?',
}, {
  create: 'Crear gestión', title: 'Gestiones', back: 'Volver a gestiones',
  name: 'Nombre', client: 'Cliente', chooseClient: 'Elige un cliente', searchClients: 'Buscar clientes',
  noClients: 'Aún no hay clientes. Crea un cliente antes de crear gestiones.',
  askForClient: 'No hay clientes disponibles. Pide a un administrador del espacio de trabajo que añada un cliente.',
  noClientMatches: 'Ningún cliente coincide con la búsqueda.', newClient: 'Nuevo cliente',
  stage: 'Etapa', selectStage: 'Selecciona una etapa abierta',
  noOpenStage: 'El espacio de trabajo no tiene una etapa abierta.', setupStages: 'Configurar etapas',
  addOpenStage: 'Añadir una etapa abierta',
  addOpenStageBody: 'Las gestiones necesitan una etapa abierta activa. Añade una en Gestionar etapas.',
  manageStages: 'Gestionar etapas',
  askAdmin: 'Pide a un administrador del espacio de trabajo que configure una etapa abierta.',
  notes: 'Notas', optional: '(opcional)', advanced: 'Opciones avanzadas',
  clientName: 'Nombre del cliente', createClient: 'Crear cliente',
  clientNameRequired: 'El nombre para mostrar es obligatorio.',
  clientCapacity: 'Se alcanzó el límite compartido de clientes. Elimina permanentemente un cliente que ya no necesites o consulta al gestor del espacio para cambiar el límite.',
  clientCapacityUncertain: 'No se pudo comprobar la capacidad de clientes. Vuelve a intentarlo o consulta al gestor del espacio.',
  requirements: 'Introduce un nombre y selecciona un cliente y una etapa para crear gestiones.',
  invalidName: 'Introduzca un nombre válido de hasta 200 caracteres.',
  invalidClient: 'Selecciona un cliente disponible de este espacio de trabajo.',
  invalidStage: 'Seleccione una etapa abierta válida.',
  invalidNotes: 'Las notas deben contener texto válido de hasta 5.000 caracteres.',
  invalid: 'La gestión no es válida.',
  search: 'Buscar', previousPage: 'Página anterior', nextPage: 'Página siguiente', pages: 'Páginas',
  clearClient: 'Borrar cliente', cancel: 'Cancelar', saving: 'Guardando…', loading: 'Cargando…',
  forbidden: 'No tienes permiso para hacer este cambio.',
  failure: 'Algo salió mal. Vuelve a intentarlo.',
  unsaved: '¿Descartar el borrador de la gestión?', discard: 'Descartar cambios', keepEditing: 'Seguir editando',
  clientDraft: '¿Descartar el borrador del cliente?', bothDrafts: '¿Descartar los borradores del cliente y de la gestión?',
})


// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator).
const textParam = z.string().min(1).optional().catch(undefined).prefault(undefined)
const newEngagementSearchSchema = z.object({
  client: textParam,
  q: textParam,
  page: z.union([z.string(), z.number()]).transform(Number).pipe(z.number().int().positive()).optional().catch(undefined).prefault(undefined),
})

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/new')({
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Create engagement' }] }),
  validateSearch: newEngagementSearchSchema,
  loaderDeps: ({ search }) => ({ client: search.client, q: search.q, page: search.page }),
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: { client?: string; q?: string; page?: number }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    const result = await context.queryClient.query(newEngagementOptions({ workspaceId, client: deps.client, q: deps.q, page: deps.page }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo: engagementEntry(workspaceId, deps) })
    }
    return result
  },
  component: NewEngagementPage,
})

type FieldErrors = { name?: string; client?: string; stage?: string; notes?: string }

function NewEngagementPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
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
  return <NewEngagementContent key={engagementEntry(routeWorkspaceId, search)} workspaceIdNum={routeWorkspaceId} loaderData={loaderData} params={params} search={search} />
}

export function NewEngagementContent(props: Parameters<typeof EngagementForm>[0]) {
  const actor = getRouteApi('__root__').useLoaderData()?.shell?.user.id
  return <EngagementForm key={`${actor}:${props.params.workspaceId}`} {...props} />
}

function EngagementForm({ workspaceIdNum, loaderData, params, panelTarget, search, onCreated, onClose, cancelRef, onBusyChange }: {
  panelTarget?: string
  workspaceIdNum: number
  loaderData: NewEngagementView
  params: { workspaceId: string }
  search: { client?: string; q?: string; page?: number }
  onCreated?: () => void
  onClose?: () => void
  cancelRef?: Ref<() => void>
  onBusyChange?: (busy: boolean) => void
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). 'signed-out' cannot arrive
  // from the loader (it redirects), so a refetch returning it keeps the
  // loader-provided view, as before. Form/pacer state below is untouched.
  // Any cold suspend is covered by the route pendingComponent.
  const { data: queryData } = useSuspenseQuery(
    newEngagementOptions({ workspaceId: workspaceIdNum, client: search.client, q: search.q, page: search.page }),
  )
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const rootData = getRouteApi('__root__').useLoaderData()
  const locale = useLocale()
  const initial = data.status === 'ok' ? data : null
  const labels = applyWorkspaceTerms(LABELS[locale], locale, initial?.context.workItemLabelSingular, initial?.context.workItemLabelPlural)
  const errorRef = useRef<HTMLDivElement>(null)
  const keepRef = useRef<HTMLButtonElement>(null)
  const nameRef = useRef<HTMLInputElement>(null)
  const [selectedClient, setSelectedClient] = useState<NewEngagementClientOption | null>(initial?.selectedClient ?? null)
  const [knownClients] = useState(() => {
    const map = new Map<string, NewEngagementClientOption>()
    for (const client of initial?.clients ?? []) map.set(client.id, client)
    if (initial?.selectedClient) map.set(initial.selectedClient.id, initial.selectedClient)
    return map
  })
  const [createdClients, setCreatedClients] = useState<NewEngagementClientOption[]>([])
  const [clientQuery, setClientQuery] = useState('')
  const [clientPickerOpen, setClientPickerOpen] = useState(false)
  const [newClientOpen, setNewClientOpen] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>(
    initial?.invalidClient ? { client: labels.invalidClient } : {},
  )
  const [confirmDiscard, setConfirmDiscard] = useState(false)
  const [enhanced, setEnhanced] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [busyKey, setBusyKey] = useState<string | null>(null)
  const [advancedOverride, setAdvancedOverride] = useState<boolean | null>(null)

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const workspacePath = `/workspaces/${encodeURIComponent(params.workspaceId)}`
  const engagementStagesPage = settingsPageById.engagementStages
  const engagementsPath = `${workspacePath}/engagements`
  const canRead = rootData?.shell?.currentWorkspace?.permissions.includes('engagements:read')
  const canCreateClient = rootData?.shell?.currentWorkspace?.permissions.includes('clients:create')
  const backHref = canRead ? engagementsPath : workspacePath
  const backLabel = canRead ? labels.back : (locale === 'es' ? 'Volver al espacio de trabajo' : 'Back to workspace')
  const serverStages = data.status === 'ok' ? data.stages : []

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
          draft.clear()
          setSubmitted(true)
          if (onCreated) { onCreated(); return }
          const engagement = outcome.result.engagement
          // Write-only creators cannot read the list, so return them home.
          await navigate(engagement.id
            ? { ignoreBlocker: true, to: '/workspaces/$workspaceId/engagements', params: { workspaceId: params.workspaceId } }
            : { ignoreBlocker: true, to: '/workspaces/$workspaceId', params: { workspaceId: params.workspaceId } })
          return
        }
        if (outcome.status === 401) return reauthenticate()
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
  const draft = useEngagementDraft(rootData?.shell?.user.id, workspaceId, panelTarget ?? search, initial, (saved, client, stageId) => {
    form.setFieldValue('name', saved.name)
    form.setFieldValue('notes', saved.notes)
    form.setFieldValue('clientId', client?.id ?? '')
    form.setFieldValue('stageId', stageId)
    setSelectedClient(client ?? null)
    setFieldErrors({
      client: saved.clientId && !client ? labels.invalidClient : undefined,
      stage: saved.stageId && !stageId ? labels.invalidStage : undefined,
    })
    if (canCreateClient && saved.nested === true) setNewClientOpen(true)
  })
  function reauthenticate() {
    if (!draft.resume(form.state.values)) setError(labels.failure)
  }
  const busy = busyKey !== null || submitted || draft.checking || draft.redirecting
  useEffect(() => { onBusyChange?.(busy) }, [busy, onBusyChange])
  const clientId = useSelector(form.store, (state) => state.values.clientId)
  const notesValue = useSelector(form.store, (state) => state.values.notes)
  // FORM-15: dirty compares against the form defaults (preselected client /
  // first open stage), so an untouched form is clean.
  const dirty = useSelector(form.store, (state) =>
    state.values.name !== '' || state.values.clientId !== (initial?.selectedClient?.id ?? '') || state.values.stageId !== (initial?.stages[0]?.id ?? '') || state.values.notes !== '')
  const shouldBlockNav = useCallback(() => true, [])
  const blocker = useBlocker({
    shouldBlockFn: shouldBlockNav,
    disabled: !dirty || submitted || newClientOpen || draft.redirecting,
    withResolver: true,
  })
  useEffect(() => {
    if (blocker.status !== 'blocked') return
    if (busy) blocker.reset()
    else setConfirmDiscard(true)
  }, [blocker, busy])

  useEffect(() => { setEnhanced(true) }, [])
  useEffect(() => { if (error) { setAdvancedOverride(null); errorRef.current?.focus() } }, [error])
  useEffect(() => { if (confirmDiscard) keepRef.current?.focus() }, [confirmDiscard])

  useImperativeHandle(cancelRef, () => onCancel)

  const stageContextQuery = useQuery({
    ...engagementStagesOptions({ workspaceId }),
    enabled: data.status === 'ok' && serverStages.length === 0,
    retry: false,
  })

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  function guardDiscard(event: MouseEvent) {
    if (!dirty && !(busy || newClientOpen)) return
    event.preventDefault()
    onCancel()
  }

  function onCancel() {
    if (busy || newClientOpen) return
    if (dirty) { setConfirmDiscard(true); return }
    leave()
  }

  function leave() {
    draft.clear()
    if (onClose) { onClose(); return }
    void navigate({
      to: canRead ? '/workspaces/$workspaceId/engagements' : '/workspaces/$workspaceId',
      params, ignoreBlocker: true,
    })
  }

  function onDiscard(event: MouseEvent) {
    draft.clear()
    event.preventDefault()
    setConfirmDiscard(false)
    if (blocker.status === 'blocked') blocker.proceed()
    else leave()
  }

  function onKeepEditing() {
    setConfirmDiscard(false)
    if (blocker.status === 'blocked') blocker.reset()
    requestAnimationFrame(() => nameRef.current?.focus())
  }

  const searchClients = useCallback(async (query: string) => {
    const result = await loadNewEngagement({ data: { workspaceId, q: query.trim() || undefined, page: 1 } })
    if (result.status === 'signed-out') {
      reauthenticate()
      throw new Error('signed-out')
    }
    if (result.status === 'denied') throw new Error('new-engagement-denied')
    const serverClients = result.context.clients.map((client) => ({ id: client.id, displayName: client.displayName }))
    for (const client of serverClients) knownClients.set(client.id, client)
    const needle = query.trim().toLowerCase()
    const localMatches = createdClients.filter((client) => !needle || client.displayName.toLowerCase().includes(needle))
    return [...localMatches, ...serverClients]
      .filter((client, index, all) => all.findIndex((item) => item.id === client.id) === index)
      .map((client, _, matches) => ({
        value: client.id,
        label: matches.some(other => other.id !== client.id && other.displayName === client.displayName)
          ? `${client.displayName} · #${client.id}`
          : client.displayName,
      }))
  }, [workspaceId, workspacePath, knownClients, createdClients])

  const stages = serverStages
  const stageContext = stages.length === 0 && stageContextQuery.data?.status === 'ok' ? stageContextQuery.data.context : null
  const knownActiveStages = stageContext ? stageContext.stages.filter((stage) => !stage.archived) : null
  const openStages = knownActiveStages ? knownActiveStages.filter((stage) => stage.kind === 'open') : stages
  const noOpenStage = openStages.length === 0
  const stageLookupPending = stages.length === 0 && stageContextQuery.isPending
  const noActiveStages = knownActiveStages !== null && knownActiveStages.length === 0
  const advancedOpen = advancedOverride ?? Boolean(error || notesValue || fieldErrors.notes)

  if (noOpenStage) {
    const header = !onClose ? (
      <>
        <p>
          <a href={backHref} className="text-primary underline underline-offset-4">{backLabel}</a>
        </p>
        <div>
          <h1 className={headingPageClass}>{labels.create}</h1>
          <p className={MUTED_TEXT}>{labels.title}</p>
        </div>
      </>
    ) : null
    if (stageLookupPending) {
      return (
        <div className={pageStackClass}>
          {header}
          <p role="status" className={MUTED_TEXT}>{labels.loading}</p>
        </div>
      )
    }
    return (
      <div className={pageStackClass}>
        {header}
        {noActiveStages ? (
          <StageSetup
            workspaceId={workspaceId}
            locale={locale}
            canReadStages
            onSaved={() => { void queryClient.invalidateQueries({ queryKey: ['workspace-engagements', { workspaceId }] }) }}
            onCreate={() => { void queryClient.invalidateQueries({ queryKey: ['new-engagement', { workspaceId }] }) }}
          />
        ) : (
          <section aria-labelledby="no-open-stage-title" className="rounded-md border border-border bg-card text-card-foreground">
            <div className="p-6 sm:p-8">
              <h2 id="no-open-stage-title" className="text-lg font-semibold">{labels.addOpenStage}</h2>
              <p className="mt-1 text-sm text-muted-foreground">{labels.addOpenStageBody}</p>
              {engagementStagesPage ? (
                <p className="mt-3">
                  <SettingsLink workspaceId={params.workspaceId} path={engagementStagesPage.path} className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>
                    {labels.manageStages}
                  </SettingsLink>
                </p>
              ) : null}
              {!context?.canManageFields ? <p className="mt-2 text-sm">{labels.askAdmin}</p> : null}
            </div>
          </section>
        )}
      </div>
    )
  }

  return (
    <div className={pageStackClass}>
      {!onClose ? (
        <>
          <p>
            <a href={backHref} className="text-primary underline underline-offset-4" onClick={guardDiscard}>{backLabel}</a>
          </p>
          <div>
            <h1 className={headingPageClass}>{labels.create}</h1>
            <p className={MUTED_TEXT}>{labels.title}</p>
          </div>
        </>
      ) : null}

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive p-4 text-foreground outline-none">
          <span>{error}</span>
        </div>
      ) : null}

      {draft.restored && <p role="status">{locale === 'es' ? 'Borrador restaurado. Revisa los datos antes de crear la gestión.' : 'Draft restored. Review the details before creating the engagement.'}</p>}
      {confirmDiscard ? (
        <div role="alertdialog" aria-labelledby="discard-title" className="flex flex-col items-start gap-3 rounded-md border border-border bg-muted p-4">
          <h2 id="discard-title" className="font-semibold">{labels.unsaved}</h2>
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


      <section inert={confirmDiscard} aria-labelledby="new-engagement-title" className={onClose ? undefined : 'rounded-md border border-border bg-card text-card-foreground'}>
        <div className={onClose ? undefined : 'p-6 sm:p-8'}>
          <h2 id="new-engagement-title" className="sr-only">{labels.create}</h2>
          <form className="flex flex-col gap-4" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
            <input type="hidden" name="page" value={search.page ?? 1} />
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
              <form.AppField name="clientId">
                {(field) => (
                  <>
                    <label htmlFor="engagement-client" className={formLabelClass}>{labels.client}</label>
                    <Combobox
                      id="engagement-client"
                      open={clientPickerOpen}
                      onOpenChange={setClientPickerOpen}
                      value={field.state.value}
                      disabled={busy}
                      onValueChange={(next) => {
                        const id = typeof next === 'string' ? next : ''
                        const chosen = id ? knownClients.get(id) ?? (selectedClient?.id === id ? selectedClient : null) : null
                        setSelectedClient(chosen)
                        field.handleChange(id)
                        if (chosen) setFieldErrors((current) => { const next = { ...current }; delete next.client; return next })
                        setClientPickerOpen(false)
                      }}
                      onBlur={field.handleBlur}
                      loader={searchClients}
                      loaderOptions={{ debounce: 300, immediate: true }}
                      onQueryChange={(query) => setClientQuery(query)}
                      itemToLabel={(id) => selectedClient?.id === id ? selectedClient.displayName : knownClients.get(id)?.displayName ?? id}
                      placeholder={labels.chooseClient}
                      aria-label={labels.client}
                      aria-invalid={fieldErrors.client ? true : undefined}
                      aria-describedby={fieldErrors.client ? 'engagement-client-hint engagement-client-error' : 'engagement-client-hint'}
                      triggerLabel={labels.searchClients}
                      clearLabel={labels.clearClient}
                      emptyMessage={clientQuery.trim() ? labels.noClientMatches : canCreateClient ? labels.noClients : labels.askForClient}
                      loadingMessage={labels.loading}
                      loadErrorMessage={labels.failure}
                      className={FIELD_CLASS}
                      error={Boolean(fieldErrors.client)}
                      footer={canCreateClient && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => { setClientPickerOpen(false); setNewClientOpen(true) }}
                          className="flex w-full items-center gap-2 rounded-sm px-2 py-2 text-left text-base outline-none transition-colors hover:bg-accent focus-visible:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 md:text-sm"
                        >
                          <UserPlus size={16} aria-hidden="true" className="shrink-0 text-muted-foreground" />
                          <span className="flex-1">{labels.newClient}</span>
                        </button>
                      )}
                    />
                  </>
                )}
              </form.AppField>
                <p id="engagement-client-hint" className="text-sm text-muted-foreground">
                  {locale === 'es' ? 'Escribe un nombre para acotar los primeros 25 resultados.' : 'Showing up to 25 search results. Type a name to narrow the list.'}
                </p>
              {fieldErrors.client ? <p id="engagement-client-error" className={formErrorClass}>{fieldErrors.client}</p> : null}
            </div>

            <div className={formFieldClass}>
              <label htmlFor="engagement-stage" className={formLabelClass}>{labels.stage}</label>
              <form.AppField name="stageId">
                {(field) => (
                  <Select id="engagement-stage" name="stage" required value={field.state.value} disabled={busy} aria-invalid={fieldErrors.stage ? true : undefined} aria-describedby={fieldErrors.stage ? 'engagement-stage-error' : undefined} onValueChange={(next) => field.handleChange((typeof next === 'string' ? next : ''))} onBlur={field.handleBlur} className={FIELD_CLASS} items={[{ value: '', label: labels.selectStage }, ...stages.map((stage) => (
                      ({ value: String(stage.id), label: stage.name })
                    ))]} />
                )}
              </form.AppField>
              {fieldErrors.stage ? (
                <p id="engagement-stage-error" className={formErrorClass}>{fieldErrors.stage}</p>
              ) : null}
            </div>

            <Collapsible
              open={advancedOpen}
              onOpenChange={setAdvancedOverride}
              trigger={labels.advanced}
              // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
              triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden"
              panelClassName="mt-3"
            >
              <div className={formFieldClass}>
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
            </Collapsible>

            <p id="engagement-create-requirements">{labels.requirements}</p>
            <div className="flex flex-wrap items-center gap-2">
              <Button type="submit" className="min-h-11" disabled={busy} aria-busy={busy || undefined} aria-describedby="engagement-create-requirements">
                {labels.create}
              </Button>
              <Button type="button" style={enhanced ? undefined : { display: 'none' }} variant="outline" className="min-h-11" disabled={busy} onClick={onCancel}>
                {labels.cancel}
              </Button>
              {busy ? <span role="status" aria-live="polite" className="text-sm">{labels.saving}</span> : null}
            </div>
          </form>
        </div>
      </section>
      {canCreateClient && <NewClientDialog
        open={newClientOpen}
        parentDraft={{ dirty, labels, key: draft.key, on401: () => draft.resume({ ...form.state.values, nested: true }), redirecting: draft.redirecting, clear: draft.clear }}
        onClose={() => {
          draft.finishClient(form.state.values.clientId)
          setNewClientOpen(false)
        }}
        workspaceId={workspaceId}
        csrf={csrf}
        returnTo={`${engagementsPath}/new`}
        onCreated={(client) => {
          if (!client.id) { setError(labels.failure); return }
          const option = { id: client.id, displayName: client.displayName }
          knownClients.set(option.id, option)
          setCreatedClients((current) => current.some((item) => item.id === option.id) ? current : [option, ...current])
          setSelectedClient(option)
          form.setFieldValue('clientId', option.id)
          setFieldErrors((current) => { const next = { ...current }; delete next.client; return next })
        }}
      />}
    </div>
  )
}
