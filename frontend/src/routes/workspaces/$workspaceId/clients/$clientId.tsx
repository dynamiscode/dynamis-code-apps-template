import { Alert } from '../../../../components/ui/alert'
import { Badge } from '../../../../components/ui/badge'
import { NativeSelect } from '../../../../components/ui/native-select'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { useEffect, useRef, useState } from 'react'
import { useAppForm } from '../../../../lib/app-form'
import { createFileRoute, getRouteApi, Link, notFound, redirect } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import {
  addClientTimelineEntry,
  archiveClient,
  clearClientValue,
  clientDetailOptions,
  handleClientDetailNative,
  setClientValue,
  unarchiveClient,
  updateClientField,
} from '../../../../server/client-detail'
import type { ClientDetailOutcome } from '../../../../server/client-detail'
import type { ClientDetailValue } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

// Legacy client-detail strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    back: 'Back to clients', title: 'Clients', displayName: 'Display name', email: 'Email', phone: 'Phone', notes: 'Notes',
    optional: '(optional)', edit: 'Edit', save: 'Save value', cancel: 'Cancel', saving: 'Saving…',
    valueNone: 'Not set', readOnly: 'You can view clients you have access to.',
    customFields: 'Custom fields', valuesNone: 'No custom fields are defined yet.',
    clear: 'Clear value', chooseValue: 'Choose a value', yes: 'Yes', no: 'No',
    possibleDuplicate: 'Possible duplicate client. Review existing clients before proceeding.',
    archivedStatus: 'This client is archived. It is hidden from the default list.',
    archive: 'Archive', unarchive: 'Unarchive', manageFields: 'Manage custom fields',
    archiveConfirm: 'Archive this client? It will be hidden from the active list and can be restored.',
    changed: 'This client changed. Review the current values and try again.',
    nameRequired: 'The display name is required.', emailInvalid: 'The email address is invalid.',
    valueRequired: 'Enter a value. To remove a value, use Clear.', valueInvalid: 'The value is invalid.',
    valueOption: "Choose one of this field's options.", fieldArchived: 'This custom field is archived.',
    invalid: 'The client values are invalid.', forbidden: 'You do not have permission to make this change.',
    failure: 'Something went wrong. Try again.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    notFound: 'Client not found.', notFoundBody: 'The requested client was not found.',
    timeline: 'Timeline', timelineEmpty: 'No timeline entries yet.', timelineAdd: 'Add entry',
    timelineText: 'Text', timelineType: 'Type', timelineChannel: 'Channel', timelineAuthor: 'Author',
    timelineDeletedAuthor: 'Deleted user', timelineCorrects: 'Corrects entry', timelineNone: 'None',
    timelineRequired: 'Text is required.', timelineLong: 'Text must be 2,000 characters or fewer.',
    timelineTypeError: 'Choose a valid entry type.', timelineChannelError: 'Choose a valid channel.',
    timelineCorrectionError: 'Choose an entry from this client.', timelineInvalid: 'The entry is invalid.',
    previous: 'Previous page', next: 'Next page', reload: 'Reload',
    engagements: 'Engagements', engagementsEmpty: 'No work yet.', stage: 'Stage',
    newEngagement: 'Create engagement', noOpenStage: 'The workspace has no open stage.',
    setupStages: 'Set up stages', askAdmin: 'Ask a workspace administrator to set up an open stage.',
  },
  es: {
    back: 'Volver a clientes', title: 'Clientes', displayName: 'Nombre para mostrar', email: 'Correo electrónico', phone: 'Teléfono', notes: 'Notas',
    optional: '(opcional)', edit: 'Editar', save: 'Guardar valor', cancel: 'Cancelar', saving: 'Guardando…',
    valueNone: 'Sin establecer', readOnly: 'Puedes ver los clientes a los que tienes acceso.',
    customFields: 'Campos personalizados', valuesNone: 'Aún no hay campos personalizados definidos.',
    clear: 'Borrar valor', chooseValue: 'Elige un valor', yes: 'Sí', no: 'No',
    possibleDuplicate: 'Posible cliente duplicado. Revisa los clientes existentes antes de continuar.',
    archivedStatus: 'Este cliente está archivado. No aparece en la lista predeterminada.',
    archive: 'Archivar', unarchive: 'Desarchivar', manageFields: 'Administrar campos personalizados',
    archiveConfirm: '¿Archivar este cliente? Se ocultará de la lista activa y podrá restaurarse.',
    changed: 'Este cliente cambió. Revisa los valores actuales e inténtalo de nuevo.',
    nameRequired: 'El nombre para mostrar es obligatorio.', emailInvalid: 'La dirección de correo electrónico no es válida.',
    valueRequired: 'Escribe un valor. Para quitar un valor, usa Borrar.', valueInvalid: 'El valor no es válido.',
    valueOption: 'Elija una de las opciones de este campo.', fieldArchived: 'Este campo personalizado está archivado.',
    invalid: 'Los valores del cliente no son válidos.', forbidden: 'No tienes permiso para hacer este cambio.',
    failure: 'Algo salió mal. Vuelve a intentarlo.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    notFound: 'Cliente no encontrado.', notFoundBody: 'No se encontró el cliente solicitado.',
    timeline: 'Cronología', timelineEmpty: 'Aún no hay entradas en la cronología.', timelineAdd: 'Agregar entrada',
    timelineText: 'Texto', timelineType: 'Tipo', timelineChannel: 'Canal', timelineAuthor: 'Autor',
    timelineDeletedAuthor: 'Usuario eliminado', timelineCorrects: 'Corrige la entrada', timelineNone: 'Ninguna',
    timelineRequired: 'El texto es obligatorio.', timelineLong: 'El texto debe tener 2.000 caracteres o menos.',
    timelineTypeError: 'Elige un tipo de entrada válido.', timelineChannelError: 'Elige un canal válido.',
    timelineCorrectionError: 'Elige una entrada de este cliente.', timelineInvalid: 'La entrada no es válida.',
    previous: 'Página anterior', next: 'Página siguiente', reload: 'Recargar',
    engagements: 'Gestiones', engagementsEmpty: 'Aún no hay trabajo.', stage: 'Etapa',
    newEngagement: 'Crear gestión', noOpenStage: 'El espacio de trabajo no tiene una etapa abierta.',
    setupStages: 'Configurar etapas', askAdmin: 'Pide a un administrador del espacio de trabajo que agregue una etapa abierta.',
  },
}

const TYPE_LABELS: Record<Locale, Record<string, string>> = {
  en: { note: 'Note', call: 'Call', visit: 'Visit', document: 'Document', update: 'Update', change: 'Change', delay: 'Delay' },
  es: { note: 'Nota', call: 'Llamada', visit: 'Visita', document: 'Documento', update: 'Actualización', change: 'Cambio', delay: 'Demora' },
}
const CHANNEL_LABELS: Record<Locale, Record<string, string>> = {
  en: { '': 'None', phone: 'Phone', whatsapp: 'WhatsApp', email: 'Email', in_person: 'In person', other: 'Other' },
  es: { '': 'Ninguno', phone: 'Teléfono', whatsapp: 'WhatsApp', email: 'Correo electrónico', in_person: 'En persona', other: 'Otro' },
}

const rootApi = getRouteApi('__root__')

// Manual semantics kept: string-only, Number(value) > 0 (Infinity kept), else 1 (key always present).
const clientDetailSearchSchema = z.object({
  timeline_page: z.string().transform((value) => Number(value)).pipe(z.union([z.number().positive(), z.literal(Infinity)])).catch(1).prefault('1'),
})

// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/clients/$clientId')({
  pendingComponent: RoutePending,
  validateSearch: clientDetailSearchSchema,
  loaderDeps: ({ search }) => ({ timelinePage: search.timeline_page }),
  loader: async ({ params, deps, context }) => {
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(params.clientId)}`
    // QUERY-17: client detail is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    const result = await context.queryClient.query(
      clientDetailOptions({ workspaceId: Number(params.workspaceId), clientId: params.clientId, timelinePage: deps.timelinePage }),
    )
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    // loadClientDetail collapses 403/404 to 'denied'; both surface as not-found.
    if (result.status === 'denied') throw notFound()
    if (result.status === 'ok') return { ...result, headTitle: result.context.client.displayName }
    return result
  },
  head: ({ loaderData }) => ({
    meta: [{ title: loaderData?.status === 'ok' ? loaderData.headTitle : 'Client' }],
  }),
  server: { handlers: { POST: ({ request, params }) => handleClientDetailNative(request, params.workspaceId, params.clientId) } },
  component: ClientDetailPage,
  notFoundComponent: ClientNotFound,
})

function ClientNotFound() {
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  return (
    <main role="alert">
      <h1 className="text-2xl font-bold">{labels.notFound}</h1>
      <p className="mt-2">{labels.notFoundBody}</p>
      <p className="mt-4"><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/clients" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
    </main>
  )
}

type Labels = Record<string, string>
type NativeFormProps = { actionPath: string; csrf: string; locale: Locale; version: number }
type ProblemLike = { code?: string; fields?: Record<string, string> } | null

function problemText(labels: Labels, outcome: ClientDetailOutcome<unknown>, kind: 'field' | 'value' | 'timeline'): string {
  const problem = outcome.problem as ProblemLike
  const code = problem?.code
  if (outcome.status === 412 || code === 'client-changed') return labels.changed
  if (outcome.status === 403 || code === 'client-detail-denied') return labels.forbidden
  if (code === 'client-field-archived') return labels.fieldArchived
  const fields = problem?.fields ?? {}
  if (kind === 'timeline') {
    if (fields.text?.includes('2000') || fields.text?.includes('2,000') || fields.text?.includes('2.000')) return labels.timelineLong
    if (fields.text) return labels.timelineRequired
    if (fields.type) return labels.timelineTypeError
    if (fields.channel) return labels.timelineChannelError
    if (fields.correctsId) return labels.timelineCorrectionError
    return labels.timelineInvalid
  }
  if (fields.displayName) return labels.nameRequired
  if (fields.email) return labels.emailInvalid
  if (fields.value?.includes('options') || fields.value?.includes('opciones')) return labels.valueOption
  if (fields.value) return kind === 'value' ? labels.valueRequired : labels.valueInvalid
  return labels.invalid
}

function ClientDetailPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // (workspaceId + clientId + validated timeline_page) before this
  // component commits — so the suspense read resolves synchronously in
  // both paths and never suspends cold (no mismatch). Suspend-on-page-
  // change can only occur if the cache entry is absent at commit (e.g.
  // evicted), which the route pendingComponent above covers inside the
  // shell. Signed-out/denied never reach this component (the loader
  // throws redirect/notFound first — ROUTER-14 unchanged), so loaderData
  // — the same query() result, narrowed to ok — stays only as the type
  // fallback for unreachable non-ok refetch values; it is never a cold
  // read. No keepPreviousData: switching clientId must never flash the
  // previous client's data/forms. Params + timeline_page search stay
  // the source of truth above.
  const { data: queryData } = useSuspenseQuery(
    clientDetailOptions({ workspaceId: Number(params.workspaceId), clientId: params.clientId, timelinePage: search.timeline_page }),
  )
  const data = queryData.status === 'ok' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [confirmArchive, setConfirmArchive] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const confirmRef = useRef<HTMLButtonElement>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (confirmArchive) confirmRef.current?.focus() }, [confirmArchive])


  const context = data.status === 'ok' ? data.context : null
  if (!context) return null
  const workspaceId = context.workspaceId
  const clientId = context.client.id || params.clientId
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const version = context.client.version
  const base = `/workspaces/${encodeURIComponent(params.workspaceId)}`
  const native: NativeFormProps = { actionPath: `${base}/clients/${encodeURIComponent(clientId)}`, csrf, locale, version }
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['client-detail', { workspaceId, clientId }] })

  async function run<T>(action: () => Promise<ClientDetailOutcome<T>>, kind: 'field' | 'value' | 'timeline'): Promise<boolean> {
    setBusy(true)
    setError(null)
    try {
      const outcome = await action()
      if (outcome.status >= 200 && outcome.status < 300) {
        await refresh()
        return true
      }
      setError(problemText(labels, outcome, kind))
      return false
    } catch {
      setError(labels.failure)
      return false
    } finally {
      setBusy(false)
    }
  }

  const archived = Boolean(context.client.archivedAt)

  return (
    <div className="flex flex-col gap-4">
      <p><a href={`${base}/clients`} className="underline underline-offset-2">{labels.back}</a></p>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h1 className="min-w-0 break-words text-2xl font-bold">{context.client.displayName}</h1>
        <div className="flex flex-wrap gap-2">
          {context.canManageFields ? (
            <a href={`${base}/settings/client-fields`} className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })}>{labels.manageFields}</a>
          ) : null}
          {!archived && context.canArchive ? (
            <>
              <Button type="button" variant="secondary" className="min-h-11" disabled={busy} onClick={() => setConfirmArchive(true)}>
                {labels.archive}
              </Button>
              <noscript>
                <form method="post" action={native.actionPath}>
                  <input type="hidden" name="csrf" value={csrf} />
                  <input type="hidden" name="locale" value={locale} />
                  <input type="hidden" name="operation" value="archive" />
                  <p>{labels.archiveConfirm}</p>
                  <p><label><input type="checkbox" name="confirm" value="yes" required /> {labels.archiveConfirm}</label></p>
                  <p><button type="submit" className="min-h-11">{labels.archive}</button></p>
                </form>
              </noscript>
            </>
          ) : null}
          {archived && context.canRestore ? (
            <form
              method="post"
              action={native.actionPath}
              onSubmit={(event) => {
                event.preventDefault()
                void run(() => unarchiveClient({ data: { workspaceId, clientId, csrf } }), 'field')
              }}
            >
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <input type="hidden" name="operation" value="unarchive" />
              <Button
                type="submit" variant="secondary" className="min-h-11" disabled={busy}
              >
                {labels.unarchive}
              </Button>
            </form>
          ) : null}
        </div>
      </div>

      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
          {error === labels.changed ? (
            <Button type="button" variant="secondary" size="sm" onClick={() => window.location.reload()}>{labels.reload}</Button>
          ) : null}
        </Alert>
      ) : null}

      {confirmArchive ? (
        <section role="alertdialog" aria-labelledby="archive-confirm-title" className="flex flex-col rounded-2xl bg-background p-6 shadow-xl">
          <h2 id="archive-confirm-title" className="font-semibold">{labels.archiveConfirm}</h2>
          <p className="mt-1 break-words">{context.client.displayName}</p>
          <form
            method="post"
            action={native.actionPath}
            className="mt-3 flex flex-wrap gap-2"
            onSubmit={async (event) => {
              event.preventDefault()
              if (await run(() => archiveClient({ data: { workspaceId, clientId, csrf } }), 'field')) setConfirmArchive(false)
            }}
          >
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="archive" />
            <input type="hidden" name="confirm" value="yes" />
            <Button
              ref={confirmRef} type="submit" className="min-h-11" disabled={busy}
            >
              {labels.archive}
            </Button>
            <Button type="button" variant="secondary" className="min-h-11" disabled={busy} onClick={() => setConfirmArchive(false)}>
              {labels.cancel}
            </Button>
          </form>
        </section>
      ) : null}

      {context.client.possibleDuplicate ? (
        <Alert role="status" variant="warning"><span>{labels.possibleDuplicate}</span></Alert>
      ) : null}
      {archived ? (
        <p role="status" className="status-line">{labels.archivedStatus}</p>
      ) : null}
      {!context.canUpdate ? <p className="status-line">{labels.readOnly}</p> : null}

      <section aria-labelledby="client-heading" className="flex flex-col rounded-2xl bg-background p-6 shadow-xl">
        <h2 id="client-heading" className="sr-only">{context.client.displayName}</h2>
        <dl className="grid grid-cols-1 gap-y-1">
          <CommonField
            native={native} labels={labels} field="display_name" label={labels.displayName} saved={context.client.displayName}
            inputType="text" maxLength={200} required canUpdate={context.canUpdate} busy={busy}
            onSave={(value) => run(() => updateClientField({ data: { workspaceId, clientId, csrf, body: { field: 'display_name', value, version } } }), 'field')}
          />
          <CommonField
            native={native} labels={labels} field="email" label={labels.email} saved={context.client.email}
            inputType="email" maxLength={254} canUpdate={context.canUpdate} busy={busy}
            onSave={(value) => run(() => updateClientField({ data: { workspaceId, clientId, csrf, body: { field: 'email', value, version } } }), 'field')}
          />
          <CommonField
            native={native} labels={labels} field="phone" label={labels.phone} saved={context.client.phone}
            inputType="tel" maxLength={50} canUpdate={context.canUpdate} busy={busy}
            onSave={(value) => run(() => updateClientField({ data: { workspaceId, clientId, csrf, body: { field: 'phone', value, version } } }), 'field')}
          />
        </dl>
        <div className="mt-6">
          <h3 className="text-sm font-semibold">{labels.notes}</h3>
          <NotesField
            native={native} labels={labels} saved={context.client.notes} canUpdate={context.canUpdate} busy={busy}
            onSave={(value) => run(() => updateClientField({ data: { workspaceId, clientId, csrf, body: { field: 'notes', value, version } } }), 'field')}
          />
        </div>
      </section>

      {context.customValuesVisible ? (
        <section aria-labelledby="custom-values-heading" className="flex flex-col rounded-2xl bg-background p-6 shadow-xl">
          <h2 id="custom-values-heading" className="text-xl font-bold">{labels.customFields}</h2>
          {context.customValues.length === 0 ? (
            <p className="mt-2">{labels.valuesNone}</p>
          ) : (
            <dl className="mt-3 grid grid-cols-1 gap-y-4">
              {context.customValues.map((row) => (
                <CustomValueField
                  native={native} key={row.fieldId} labels={labels} locale={locale} row={row}
                  canUpdate={context.canUpdate} busy={busy}
                  onSave={(value) => run(() => setClientValue({ data: { workspaceId, clientId, csrf, fieldId: row.fieldId, body: { value, version } } }), 'value')}
                  onClear={() => run(() => clearClientValue({ data: { workspaceId, clientId, csrf, fieldId: row.fieldId, body: { version } } }), 'value')}
                />
              ))}
            </dl>
          )}
        </section>
      ) : null}

      {context.engagementsEnabled ? (
        <section aria-labelledby="engagement-heading" className="flex flex-col rounded-2xl bg-background p-6 shadow-xl">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 id="engagement-heading" className="text-xl font-bold">{labels.engagements}</h2>
            {context.canCreateEngagement && !archived && context.hasOpenStage ? (
              <a href={`${base}/engagements/new?client=${encodeURIComponent(clientId)}`} className={buttonVariants({ className: 'min-h-11' })}>
                {labels.newEngagement}
              </a>
            ) : null}
          </div>
          {context.canCreateEngagement && context.canReadStages && !context.hasOpenStage ? (
            <div className="mt-2">
              <p>{labels.noOpenStage}</p>
              {context.canManageFields ? (
                <a href={`${base}/settings/engagement-stages`} className={buttonVariants({ variant: 'outline', size: 'sm', className: 'mt-2' })}>{labels.setupStages}</a>
              ) : <p className="mt-1">{labels.askAdmin}</p>}
            </div>
          ) : null}
          {context.engagements.length === 0 ? (
            <p className="mt-2">{labels.engagementsEmpty}</p>
          ) : (
            <ul className="mt-3 flex flex-col gap-2">
              {context.engagements.map((item) => (
                <li key={item.id}>
                  <a href={`${base}/engagements/${encodeURIComponent(item.id)}`} className="block rounded-2xl border border-border p-4 no-underline hover:bg-muted focus-visible:bg-muted">
                    <span className="block break-words font-semibold">{item.name}</span>
                    {item.stageName ? (
                      <span className="mt-1 block break-words text-sm">{labels.stage}: {item.stageName}</span>
                    ) : null}
                  </a>
                </li>
              ))}
            </ul>
          )}
        </section>
      ) : null}

      <section aria-labelledby="client-timeline-heading" className="flex flex-col rounded-2xl bg-background p-6 shadow-xl">
        <h2 id="client-timeline-heading" className="text-xl font-bold">{labels.timeline}</h2>
        {context.timeline.length === 0 ? (
          <p className="mt-2">{labels.timelineEmpty}</p>
        ) : (
          <ol className="mt-3 flex flex-col gap-4">
            {context.timeline.map((entry) => (
              <li key={entry.id} id={`timeline-${entry.id}`} className="border-t border-border pt-3">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant="secondary"><strong>{TYPE_LABELS[locale][entry.type] ?? entry.type}</strong></Badge>
                  {entry.channel ? <span className="text-sm">{CHANNEL_LABELS[locale][entry.channel] ?? entry.channel}</span> : null}
                  <time className="text-sm" dateTime={entry.createdAt}>{entry.createdAt.replace('T', ' ').replace(/Z$/, ' UTC')}</time>
                </div>
                <p className="my-2 whitespace-pre-wrap break-words">{entry.text}</p>
                {entry.correctsId ? (
                  <p className="text-sm">
                    {labels.timelineCorrects}:{' '}
                    <a href={`#timeline-${entry.correctsId}`} className="underline underline-offset-2">{entry.correctsId}</a>
                  </p>
                ) : null}
                <p className="text-sm">
                  {labels.timelineAuthor}: {entry.authorEmail || labels.timelineDeletedAuthor}
                </p>
              </li>
            ))}
          </ol>
        )}
        <nav aria-label={labels.timeline} className="mt-4 flex flex-wrap gap-2">
          {search.timeline_page > 1 ? (
            <a href={`?timeline_page=${search.timeline_page - 1}#client-timeline-heading`} className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })}>{labels.previous}</a>
          ) : null}
          {context.timelineHasMore ? (
            <a href={`?timeline_page=${search.timeline_page + 1}#client-timeline-heading`} className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })}>{labels.next}</a>
          ) : null}
        </nav>

        {context.canUpdate ? (
          <TimelineForm
            native={native} labels={labels} locale={locale} busy={busy}
            correctionOptions={context.timeline.map((entry) => ({ id: entry.id, text: entry.text }))}
            onSubmit={async (body) => {
              const ok = await run(
                () => addClientTimelineEntry({ data: { workspaceId, clientId, csrf, body } }),
                'timeline',
              )
              return ok
            }}
          />
        ) : null}
      </section>
    </div>
  )
}

function CommonField(props: {
  native: NativeFormProps
  labels: Labels
  field: string
  label: string
  saved: string
  inputType: string
  maxLength: number
  required?: boolean
  canUpdate: boolean
  busy: boolean
  onSave: (value: string) => Promise<boolean>
}) {
  const { labels } = props
  const [editing, setEditing] = useState(false)
  const form = useAppForm({
    defaultValues: { value: props.saved },
    onSubmit: async ({ value }) => { if (await props.onSave(value.value)) setEditing(false) },
  })
  useEffect(() => { if (!editing) form.setFieldValue('value', props.saved) }, [props.saved, editing])
  const inputId = `inline-${props.field}`
  if (!props.canUpdate) {
    return (
      <>
        <dt className="mt-3 text-sm font-semibold first:mt-0">{props.label}{props.required ? '' : ` ${labels.optional}`}</dt>
        <dd className="min-w-0 break-words">{props.saved || <span className="status-line">{labels.valueNone}</span>}</dd>
      </>
    )
  }
  return (
    <>
      <dt className="mt-3 text-sm font-semibold first:mt-0">{props.label}{props.required ? '' : ` ${labels.optional}`}</dt>
      <dd className="min-w-0 break-words">
        {editing ? (
          <form className="flex flex-wrap items-end gap-2" method="post" action={props.native.actionPath} onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}>
            <input type="hidden" name="csrf" value={props.native.csrf} />
            <input type="hidden" name="locale" value={props.native.locale} />
            <input type="hidden" name="operation" value="field" />
            <input type="hidden" name="field" value={props.field} />
            <input type="hidden" name="version" value={props.native.version} />
            <div className="min-w-0 flex-1">
              <label htmlFor={inputId} className="sr-only">{props.label}</label>
              <form.AppField name="value">
                {(field) => (
                  <Input
                    id={inputId} name="value" type={props.inputType} required={props.required} maxLength={props.maxLength} autoComplete="off"
                    value={field.state.value} disabled={props.busy} onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur}
                    className="min-h-11 w-full"
                  />
                )}
              </form.AppField>
            </div>
            <Button type="submit" className="min-h-11" disabled={props.busy}>{labels.save}</Button>
            <Button type="button" variant="secondary" className="min-h-11" disabled={props.busy} onClick={() => setEditing(false)}>{labels.cancel}</Button>
          </form>
        ) : (
          <>
            <span className="flex flex-wrap items-center gap-2">
              <span className="min-w-0 break-words">{props.saved || labels.valueNone}</span>
              <Button type="button" variant="ghost" size="sm" className="min-h-11" disabled={props.busy} onClick={() => setEditing(true)}>{labels.edit}</Button>
            </span>
            <noscript>
              <form className="flex flex-wrap items-end gap-2" method="post" action={props.native.actionPath}>
                <input type="hidden" name="csrf" value={props.native.csrf} />
                <input type="hidden" name="locale" value={props.native.locale} />
                <input type="hidden" name="operation" value="field" />
                <input type="hidden" name="field" value={props.field} />
                <input type="hidden" name="version" value={props.native.version} />
                <div className="min-w-0 flex-1">
                  <label htmlFor={`${inputId}-noscript`} className="sr-only">{props.label}</label>
                  <input id={`${inputId}-noscript`} name="value" type={props.inputType} required={props.required} maxLength={props.maxLength} autoComplete="off" defaultValue={props.saved} className="min-h-11 w-full" />
                </div>
                <button type="submit" className="min-h-11">{labels.save}</button>
              </form>
            </noscript>
          </>
        )}
      </dd>
    </>
  )
}

function NotesField(props: {
  native: NativeFormProps
  labels: Labels
  saved: string
  canUpdate: boolean
  busy: boolean
  onSave: (value: string) => Promise<boolean>
}) {
  const { labels } = props
  const [editing, setEditing] = useState(false)
  const form = useAppForm({
    defaultValues: { value: props.saved },
    onSubmit: async ({ value }) => { if (await props.onSave(value.value)) setEditing(false) },
  })
  useEffect(() => { if (!editing) form.setFieldValue('value', props.saved) }, [props.saved, editing])
  if (!props.canUpdate) {
    return props.saved ? (
      <p className="whitespace-pre-wrap break-words">{props.saved}</p>
    ) : <p className="status-line">{labels.valueNone}</p>
  }
  if (!editing) {
    return (
      <div>
        <p className="whitespace-pre-wrap break-words">{props.saved || labels.valueNone}</p>
        <Button type="button" variant="ghost" size="sm" className="mt-1 min-h-11" disabled={props.busy} onClick={() => setEditing(true)}>{labels.edit}</Button>
        <noscript>
          <form method="post" action={props.native.actionPath}>
            <input type="hidden" name="csrf" value={props.native.csrf} />
            <input type="hidden" name="locale" value={props.native.locale} />
            <input type="hidden" name="operation" value="field" />
            <input type="hidden" name="field" value="notes" />
            <input type="hidden" name="version" value={props.native.version} />
            <label htmlFor="inline-notes-noscript" className="sr-only">{labels.notes}</label>
            <textarea id="inline-notes-noscript" name="value" maxLength={5000} defaultValue={props.saved} className="min-h-24 w-full" />
            <button type="submit" className="min-h-11">{labels.save}</button>
          </form>
        </noscript>
      </div>
    )
  }
  return (
    <form method="post" action={props.native.actionPath} onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}>
      <input type="hidden" name="csrf" value={props.native.csrf} />
      <input type="hidden" name="locale" value={props.native.locale} />
      <input type="hidden" name="operation" value="field" />
      <input type="hidden" name="field" value="notes" />
      <input type="hidden" name="version" value={props.native.version} />
      <label htmlFor="inline-notes" className="sr-only">{labels.notes}</label>
      <form.AppField name="value">
        {(field) => (
          <Textarea
            id="inline-notes" name="value" maxLength={5000} value={field.state.value} disabled={props.busy}
            onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur} className="min-h-24 w-full"
          />
        )}
      </form.AppField>
      <div className="mt-2 flex flex-wrap gap-2">
        <Button type="submit" className="min-h-11" disabled={props.busy}>{labels.save}</Button>
        <Button type="button" variant="secondary" className="min-h-11" disabled={props.busy} onClick={() => setEditing(false)}>{labels.cancel}</Button>
      </div>
    </form>
  )
}

function displayFor(labels: Labels, row: ClientDetailValue): string {
  if (row.value == null) return labels.valueNone
  if (row.type === 'yes_no') return row.value === 'true' ? labels.yes : labels.no
  return row.displayValue || row.value
}

function CustomValueField(props: {
  native: NativeFormProps
  labels: Labels
  locale: Locale
  row: ClientDetailValue
  canUpdate: boolean
  busy: boolean
  onSave: (value: string) => Promise<boolean>
  onClear: () => Promise<boolean>
}) {
  const { labels, row } = props
  const [editing, setEditing] = useState(false)
  const form = useAppForm({
    defaultValues: { value: row.value ?? '' },
    onSubmit: async ({ value }) => { if (await props.onSave(value.value)) setEditing(false) },
  })
  useEffect(() => { if (!editing) form.setFieldValue('value', row.value ?? '') }, [row.value, editing])
  const inputId = `value-${row.fieldId}`
  const display = displayFor(labels, row)
  return (
    <div>
      <dt className="text-sm font-semibold">{row.label}</dt>
      <dd className="min-w-0 break-words">
        {!props.canUpdate || !editing ? (
          <>
            <span className="flex flex-wrap items-center gap-2">
              <span>{display}</span>
              {props.canUpdate ? (
                <Button type="button" variant="ghost" size="sm" className="min-h-11" disabled={props.busy} onClick={() => setEditing(true)}>{labels.edit}</Button>
              ) : null}
            </span>
            {props.canUpdate ? (
              <noscript>
                <form className="flex flex-wrap items-end gap-2" method="post" action={props.native.actionPath}>
                  <input type="hidden" name="csrf" value={props.native.csrf} />
                  <input type="hidden" name="locale" value={props.native.locale} />
                  <input type="hidden" name="operation" value="value" />
                  <input type="hidden" name="fieldId" value={row.fieldId} />
                  <input type="hidden" name="version" value={props.native.version} />
                  <label htmlFor={`${inputId}-noscript`} className="sr-only">{row.label}</label>
                  {row.type === 'yes_no' ? (
                    <select id={`${inputId}-noscript`} name="value" required defaultValue={row.value ?? ''} className="min-h-11 w-full">
                      <option value="" disabled>{labels.chooseValue}</option>
                      <option value="true">{labels.yes}</option>
                      <option value="false">{labels.no}</option>
                    </select>
                  ) : row.type === 'single_choice' ? (
                    <select id={`${inputId}-noscript`} name="value" required defaultValue={row.value ?? ''} className="min-h-11 w-full">
                      <option value="" disabled>{labels.chooseValue}</option>
                      {row.choices.map((choice) => (
                        <option key={choice.value} value={choice.value}>{choice.label}</option>
                      ))}
                    </select>
                  ) : (
                    <input id={`${inputId}-noscript`} name="value" type={row.type === 'date' ? 'date' : row.type === 'number' ? 'number' : 'text'} defaultValue={row.value ?? ''} className="min-h-11 w-full" />
                  )}
                  <button type="submit" className="min-h-11">{labels.save}</button>
                </form>
                {row.value != null ? (
                  <form method="post" action={props.native.actionPath}>
                    <input type="hidden" name="csrf" value={props.native.csrf} />
                    <input type="hidden" name="locale" value={props.native.locale} />
                    <input type="hidden" name="operation" value="clear-value" />
                    <input type="hidden" name="fieldId" value={row.fieldId} />
                    <input type="hidden" name="version" value={props.native.version} />
                    <button type="submit" className="min-h-11">{labels.clear}</button>
                  </form>
                ) : null}
              </noscript>
            ) : null}
          </>
        ) : (
          <form
            className="flex flex-wrap items-end gap-2"
            method="post"
            action={props.native.actionPath}
            onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}
          >
            <input type="hidden" name="csrf" value={props.native.csrf} />
            <input type="hidden" name="locale" value={props.native.locale} />
            <input type="hidden" name="operation" value="value" />
            <input type="hidden" name="fieldId" value={row.fieldId} />
            <input type="hidden" name="version" value={props.native.version} />
            <div className="min-w-0 flex-1">
              <label htmlFor={inputId} className="sr-only">{row.label}</label>
              <form.AppField name="value">
                {(field) => row.type === 'yes_no' ? (
                  <NativeSelect id={inputId} name="value" value={field.state.value} disabled={props.busy} onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur} className="min-h-11 w-full">
                    <option value="" disabled>{labels.chooseValue}</option>
                    <option value="true">{labels.yes}</option>
                    <option value="false">{labels.no}</option>
                  </NativeSelect>
                ) : row.type === 'single_choice' ? (
                  <NativeSelect id={inputId} name="value" value={field.state.value} disabled={props.busy} onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur} className="min-h-11 w-full">
                    <option value="" disabled>{labels.chooseValue}</option>
                    {row.choices.map((choice) => (
                      <option key={choice.value} value={choice.value}>{choice.label}</option>
                    ))}
                  </NativeSelect>
                ) : (
                  <Input
                    id={inputId} name="value" type={row.type === 'date' ? 'date' : row.type === 'number' ? 'number' : 'text'}
                    value={field.state.value} disabled={props.busy} onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur}
                    className="min-h-11 w-full"
                  />
                )}
              </form.AppField>
            </div>
            <Button type="submit" className="min-h-11" disabled={props.busy}>{labels.save}</Button>
            {row.value != null ? (
              <Button
                type="button" variant="secondary" className="min-h-11" disabled={props.busy}
                onClick={() => void props.onClear().then((ok) => { if (ok) setEditing(false) })}
              >
                {labels.clear}
              </Button>
            ) : null}
            <Button type="button" variant="secondary" className="min-h-11" disabled={props.busy} onClick={() => setEditing(false)}>{labels.cancel}</Button>
          </form>
        )}
      </dd>
    </div>
  )
}

function TimelineForm(props: {
  native: NativeFormProps
  labels: Labels
  locale: Locale
  busy: boolean
  correctionOptions: { id: string; text: string }[]
  onSubmit: (body: { type: string; channel: string; text: string; correctsId: string | null }) => Promise<boolean>
}) {
  const { labels, locale } = props
  const [fieldError, setFieldError] = useState<string | null>(null)
  const form = useAppForm({
    defaultValues: { text: '', type: 'note', channel: '', correctsId: '' },
    onSubmit: async ({ value }) => {
      setFieldError(null)
      if (!value.text.trim()) { setFieldError(labels.timelineRequired); return }
      const ok = await props.onSubmit({ type: value.type, channel: value.channel, text: value.text, correctsId: value.correctsId || null })
      if (ok) { form.setFieldValue('text', ''); form.setFieldValue('correctsId', '') }
    },
  })
  return (
    <form
      className="mt-6 border-t border-border pt-4"
      method="post"
      action={props.native.actionPath}
      onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}
    >
      <input type="hidden" name="csrf" value={props.native.csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="operation" value="timeline" />
      <h3 className="text-lg font-semibold">{labels.timelineAdd}</h3>
      <div className="mt-3">
        <label htmlFor="timeline-text" className="block font-medium">{labels.timelineText}</label>
        <form.AppField name="text">
          {(field) => (
            <Textarea
              id="timeline-text" name="text" required maxLength={2000} value={field.state.value} disabled={props.busy}
              aria-invalid={fieldError ? true : undefined}
              aria-describedby={fieldError ? 'timeline-text-error' : undefined}
              onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur} className="mt-1 min-h-32 w-full"
            />
          )}
        </form.AppField>
        {fieldError ? <p id="timeline-text-error" className="mt-1 text-sm text-destructive">{fieldError}</p> : null}
      </div>
      <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label htmlFor="timeline-type" className="block font-medium">{labels.timelineType}</label>
          <form.AppField name="type">
            {(field) => (
              <NativeSelect id="timeline-type" name="type" value={field.state.value} disabled={props.busy} onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur} className="mt-1 min-h-11 w-full">
                {Object.entries(TYPE_LABELS[locale]).map(([value, label]) => (
                  <option key={value} value={value}>{label}</option>
                ))}
              </NativeSelect>
            )}
          </form.AppField>
        </div>
        <div>
          <label htmlFor="timeline-channel" className="block font-medium">{labels.timelineChannel} {labels.optional}</label>
          <form.AppField name="channel">
            {(field) => (
              <NativeSelect id="timeline-channel" name="channel" value={field.state.value} disabled={props.busy} onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur} className="mt-1 min-h-11 w-full">
                {Object.entries(CHANNEL_LABELS[locale]).map(([value, label]) => (
                  <option key={value} value={value}>{label}</option>
                ))}
              </NativeSelect>
            )}
          </form.AppField>
        </div>
      </div>
      <details className="mt-3">
        <summary className="cursor-pointer font-medium">{labels.timelineCorrects} {labels.optional}</summary>
        <div className="mt-2">
          <label htmlFor="timeline-corrects" className="block font-medium">{labels.timelineCorrects} {labels.optional}</label>
          <form.AppField name="correctsId">
            {(field) => (
              <NativeSelect id="timeline-corrects" name="correctsId" value={field.state.value} disabled={props.busy} onChange={(e) => field.handleChange(e.target.value)} onBlur={field.handleBlur} className="mt-1 min-h-11 w-full">
                <option value="">{labels.timelineNone}</option>
                {props.correctionOptions.map((entry) => (
                  <option key={entry.id} value={entry.id}>{entry.id} — {entry.text}</option>
                ))}
              </NativeSelect>
            )}
          </form.AppField>
        </div>
      </details>
      <Button type="submit" className="mt-3 min-h-11" disabled={props.busy} aria-busy={props.busy || undefined}>
        {labels.timelineAdd}
      </Button>
    </form>
  )
}
