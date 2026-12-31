import { receivableKey } from '../../../../lib/receivable-key'
import { Alert } from '../../../../components/ui/alert'
import { CustomerGrantSection } from '../../../../components/CustomerGrantSection'
import { CourtesyStatus } from '../../../../components/CourtesyStatus'
import { ClientAttendanceHistory } from '../../../../components/ClientAttendanceHistory'
import { ClientFollowUpsSection, FollowUpEventPanel } from '../../../../components/ClientFollowUps'
import { Badge } from '../../../../components/ui/badge'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Collapsible } from '../../../../components/ui/collapsible'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { SelectField, ComboboxField, NumberField, DateField, useAppForm } from '../../../../lib/app-form'
import { createFileRoute, defer, Link, notFound } from '@tanstack/react-router'
import { settingsPageById } from '../../../../settings-manifest.gen'
import { SettingsLink } from '../../../../settings/SettingsLink'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import { DeferredSection } from '../../../../components/DeferredSection'
import { z } from 'zod'
import {
  addClientTimelineEntry,
  archiveClient,
  clearClientValue,
  clientDetailOptions,
  sendClientEmailVerification,
  attestClientEmailVerification,
  updateClientOnboarding,
  setClientValue,
  unarchiveClient,
  updateClientField,
} from '../../../../server/client-detail'
import type { ClientDetailOutcome } from '../../../../server/client-detail'
import { loadClientBookings } from '../../../../server/client-bookings'
import { reviewQueueOptions } from '../../../../server/review-cases'
import type { ReviewQueue } from '../../../../server/review-cases'
import type { ClientDetailValue, PostSelectView } from '../../../../server/private-ui-types'
import { createLabels, withCommonLabels, useLocale, type Locale, useLabels } from '../../../../lib/locale'
import { applyWorkspaceTerms } from '../../../../lib/workspace-terms'
import { RoutePending } from '../../../../lib/route-boundaries'
import { DeniedScreen } from '../../../../lib/status-screen'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { normalizeDeferredRedirect } from '../../../../lib/deferred-redirect'
import { headingPageClass, headingSectionClass } from '../../../../lib/table-classes'
import { UndoToast } from '../../../../components/UndoToast'
import { AskAIButton } from '../../../../components/AskAIButton'
import { ClientReceivableReminders } from '../../../../components/ClientReceivableReminders'
import { ClientOnboardingChecklist } from '../../../../components/ClientOnboardingChecklist'
import { Checkbox } from '../../../../components/ui/checkbox'
import { Timeline, TimelineConnector, TimelineDescription, TimelineItem, TimelineMarker, TimelineTime, TimelineTitle } from '../../../../components/ui/timeline'


// Legacy client-detail strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  back: 'Back to clients', title: 'Clients', displayName: 'Display name', email: 'Email', phone: 'Phone', notes: 'Notes',
  optional: '(optional)', edit: 'Edit', save: 'Save value', cancel: 'Cancel', saving: 'Saving…',
  valueNone: 'Not set', readOnly: 'You can view clients you have access to.',
  customFields: 'Custom fields', valuesNone: 'No custom fields are defined yet.',
  clear: 'Clear value', increase: 'Increase', decrease: 'Decrease', chooseValue: 'Choose a value', yes: 'Yes', no: 'No',
  possibleDuplicate: 'Possible duplicate client. Review existing clients before proceeding.',
  archivedStatus: 'This client is archived. It is hidden from the default view.',
  archive: 'Archive', unarchive: 'Unarchive', manageFields: 'Manage custom fields',
  archiveConfirm: 'Archive this client? It will be hidden from the active clients and can be restored.',
  archivedToast: 'Client archived.', undo: 'Undo', dismissToast: 'Dismiss',
  changed: 'This client changed. Review the current values and try again.',
  nameRequired: 'The display name is required.', emailInvalid: 'The email address is invalid.',
  valueRequired: 'Enter a value. To remove a value, use Clear.', valueInvalid: 'The value is invalid.',
  valueOption: "Choose one of this field's options.", fieldArchived: 'This custom field is archived.',
  invalid: 'The client values are invalid.', forbidden: 'You do not have permission to make this change.',
  failure: 'Something went wrong. Try again.',
  notFound: 'Client not found.', notFoundBody: 'The requested client was not found.',
  timeline: 'Timeline', timelineEmpty: 'No timeline entries yet.', timelineAdd: 'Add entry',
  timelineText: 'Text', timelineType: 'Type', timelineChannel: 'Channel', timelineAuthor: 'Author',
  timelineDeletedAuthor: 'Deleted user', timelineCorrects: 'Corrects entry', timelineNone: 'None',
  timelineRequired: 'Text is required.', timelineLong: 'Text must be 2,000 characters or fewer.',
  timelineTypeError: 'Choose a valid entry type.', timelineChannelError: 'Choose a valid channel.',
  timelineCorrectionError: 'Choose an entry from this client.', timelineInvalid: 'The entry is invalid.',
  previous: 'Previous page', next: 'Next page', reload: 'Reload',
  engagements: 'Engagements', engagementsEmpty: 'No work yet.', stage: 'Stage',
  nextAction: 'Next action', noNextAction: 'No next action set', due: 'Due', owner: 'Owner',
  bookings: 'Upcoming bookings', bookingsAll: 'Client bookings',
  viewBookings: 'View all bookings', upcoming: 'Upcoming', past: 'Past', backSummary: 'Back to client',
  newEngagement: 'Create engagement', noOpenStage: 'The workspace has no open stage.',
  setupStages: 'Set up stages', askAdmin: 'Ask a workspace administrator to set up an open stage.',
}, {
  back: 'Volver a clientes', title: 'Clientes', displayName: 'Nombre para mostrar', email: 'Correo electrónico', phone: 'Teléfono', notes: 'Notas',
  optional: '(opcional)', edit: 'Editar', save: 'Guardar valor', cancel: 'Cancelar', saving: 'Guardando…',
  valueNone: 'Sin establecer', readOnly: 'Puedes ver los clientes a los que tienes acceso.',
  customFields: 'Campos personalizados', valuesNone: 'Aún no hay campos personalizados definidos.',
  clear: 'Borrar valor', increase: 'Aumentar', decrease: 'Reducir', chooseValue: 'Elige un valor', yes: 'Sí', no: 'No',
  possibleDuplicate: 'Posible cliente duplicado. Revisa los clientes existentes antes de continuar.',
  archivedStatus: 'Este cliente está archivado. No aparece en la vista predeterminada.',
  archive: 'Archivar', unarchive: 'Desarchivar', manageFields: 'Administrar campos personalizados',
  archiveConfirm: '¿Archivar este cliente? Se ocultará de los clientes activos y podrá restaurarse.',
  archivedToast: 'Cliente archivado.', undo: 'Deshacer', dismissToast: 'Descartar',
  changed: 'Este cliente cambió. Revisa los valores actuales e inténtalo de nuevo.',
  nameRequired: 'El nombre para mostrar es obligatorio.', emailInvalid: 'La dirección de correo electrónico no es válida.',
  valueRequired: 'Escribe un valor. Para quitar un valor, usa Borrar.', valueInvalid: 'El valor no es válido.',
  valueOption: 'Elija una de las opciones de este campo.', fieldArchived: 'Este campo personalizado está archivado.',
  invalid: 'Los valores del cliente no son válidos.', forbidden: 'No tienes permiso para hacer este cambio.',
  failure: 'Algo salió mal. Vuelve a intentarlo.',
  notFound: 'Cliente no encontrado.', notFoundBody: 'No se encontró el cliente solicitado.',
  timeline: 'Cronología', timelineEmpty: 'Aún no hay entradas en la cronología.', timelineAdd: 'Agregar entrada',
  timelineText: 'Texto', timelineType: 'Tipo', timelineChannel: 'Canal', timelineAuthor: 'Autor',
  timelineDeletedAuthor: 'Usuario eliminado', timelineCorrects: 'Corrige la entrada', timelineNone: 'Ninguna',
  timelineRequired: 'El texto es obligatorio.', timelineLong: 'El texto debe tener 2.000 caracteres o menos.',
  timelineTypeError: 'Elige un tipo de entrada válido.', timelineChannelError: 'Elige un canal válido.',
  timelineCorrectionError: 'Elige una entrada de este cliente.', timelineInvalid: 'La entrada no es válida.',
  previous: 'Página anterior', next: 'Página siguiente', reload: 'Recargar',
  engagements: 'Gestiones', engagementsEmpty: 'Aún no hay trabajo.', stage: 'Etapa',
  nextAction: 'Próxima acción', noNextAction: 'No se ha establecido una próxima acción', due: 'Fecha límite', owner: 'Responsable',
  bookings: 'Próximas reservas', bookingsAll: 'Reservas del cliente',
  viewBookings: 'Ver todas las reservas', upcoming: 'Próximas', past: 'Pasadas', backSummary: 'Volver al cliente',
  newEngagement: 'Crear gestión', noOpenStage: 'El espacio de trabajo no tiene una etapa abierta.',
  setupStages: 'Configurar etapas', askAdmin: 'Pide a un administrador del espacio de trabajo que agregue una etapa abierta.',
})

const TYPE_LABELS = createLabels({ note: 'Note', call: 'Call', visit: 'Visit', document: 'Document', update: 'Update', change: 'Change', delay: 'Delay' }, { note: 'Nota', call: 'Llamada', visit: 'Visita', document: 'Documento', update: 'Actualización', change: 'Cambio', delay: 'Demora' })
const CHANNEL_LABELS = createLabels({ '': 'None', phone: 'Phone', whatsapp: 'WhatsApp', email: 'Email', in_person: 'In person', other: 'Other' }, { '': 'Ninguno', phone: 'Teléfono', whatsapp: 'WhatsApp', email: 'Correo electrónico', in_person: 'En persona', other: 'Otro' })
const MESSAGE_STATUS_LABELS = createLabels({
  queued: 'Queued — not sent yet', dispatching: 'Dispatching — not confirmed', accepted: 'Provider accepted — not yet delivered',
  delivered: 'Delivered to mail server — does not confirm reading', failed: 'Failed', unknown: 'Outcome unknown',
  suppressed: 'Not sent — suppressed', canceled: 'Canceled — not sent', reconciliation: 'Needs reconciliation',
}, {
  queued: 'En cola — aún no enviado', dispatching: 'Enviando — sin confirmar', accepted: 'Aceptado por el proveedor — aún no entregado',
  delivered: 'Entregado al servidor de correo — no confirma lectura', failed: 'Falló', unknown: 'Resultado desconocido',
  suppressed: 'No enviado — suprimido', canceled: 'Cancelado — no enviado', reconciliation: 'Requiere reconciliación',
})
const MESSAGE_REASON_LABELS = createLabels({
  withdrawn: 'Permission was withdrawn before sending.', 'consent-withdrawn': 'Permission was withdrawn before sending.',
  'consent-missing': 'No current permission or approved operational lawful basis.', 'email-unverified': 'The email address is not verified.',
  'address-mismatch': 'The address changed before sending.', 'address-changed': 'The address changed before sending.',
  'address-changed-after-grant': 'The address changed after permission was recorded.', 'client-archived': 'The client is archived.',
  'authority-revoked': 'The sender no longer has authority to send.', 'operational-basis-missing': 'The workspace has no approved operational email lawful basis.',
  'operational-basis-withdrawn': 'The workspace operational email approval was withdrawn.', 'operational-basis-changed': 'The approved operational email policy changed and must be approved again.',
  'provider-unavailable': 'The workspace Resend configuration is unavailable.',
  'provider-unsupported': 'The configured provider does not support idempotent dispatch.', 'provider-rejected': 'The provider rejected the message.',
  'provider-outcome-unknown': 'The provider outcome is unknown. Retry is limited to 24 hours.', 'retry-window-expired': 'The outcome is ambiguous after 24 hours; manual reconciliation is required.',
  'request-changed': 'The message content changed from the pending request; manual reconciliation is required.', 'template-unavailable': 'The approved template is unavailable.',
  'withdrawal-link-unavailable': 'The withdrawal link could not be created.', 'attempts-exhausted': 'Attempts were exhausted.', 'lease-lost': 'Another worker claimed the job.',
  'message-unavailable': 'The approved message is unavailable.', 'reconciled-not-sent': 'Staff confirmed with the provider that the message was not sent.',
}, {
  withdrawn: 'El permiso se retiró antes del envío.', 'consent-withdrawn': 'El permiso se retiró antes del envío.',
  'consent-missing': 'No hay permiso vigente ni base legal operativa aprobada.', 'email-unverified': 'La dirección de correo no está verificada.',
  'address-mismatch': 'La dirección cambió antes del envío.', 'address-changed': 'La dirección cambió antes del envío.',
  'address-changed-after-grant': 'La dirección cambió después de registrar el permiso.', 'client-archived': 'El cliente está archivado.',
  'authority-revoked': 'El remitente ya no tiene autoridad para enviar.', 'operational-basis-missing': 'El espacio de trabajo no tiene una base legal operativa aprobada.',
  'operational-basis-withdrawn': 'La aprobación de correo operativo del espacio de trabajo fue retirada.', 'operational-basis-changed': 'La política aprobada de correo operativo cambió y debe aprobarse de nuevo.',
  'provider-unavailable': 'La configuración de Resend del espacio de trabajo no está disponible.',
  'provider-unsupported': 'El proveedor configurado no admite envíos idempotentes.', 'provider-rejected': 'El proveedor rechazó el mensaje.',
  'provider-outcome-unknown': 'El resultado del proveedor es desconocido. Solo se reintenta dentro de 24 horas.', 'retry-window-expired': 'El resultado es ambiguo después de 24 horas; requiere reconciliación manual.',
  'request-changed': 'El contenido cambió respecto al envío pendiente; requiere reconciliación manual.', 'template-unavailable': 'La plantilla aprobada no está disponible.',
  'withdrawal-link-unavailable': 'No se pudo crear el enlace de retirada.', 'attempts-exhausted': 'Se agotaron los intentos.', 'lease-lost': 'Otro proceso reclamó el trabajo.',
  'message-unavailable': 'El mensaje aprobado no está disponible.', 'reconciled-not-sent': 'El personal confirmó con el proveedor que el mensaje no se envió.',
})


// Manual semantics kept: string-only, Number(value) > 0 (Infinity kept), else 1 (key always present).
const clientDetailSearchSchema = z.object({
  timeline_page: z.string().transform((value) => Number(value)).pipe(z.union([z.number().positive(), z.literal(Infinity)])).catch(1).prefault('1'),
  list: z.string().optional().catch(undefined),
  bookings: z.literal('all').optional().catch(undefined),
  period: z.enum(['upcoming', 'past']).catch('upcoming').prefault('upcoming'),
  booking_page: z.coerce.number().int().min(1).max(100000).catch(1).prefault(1),
  messages_page: z.coerce.number().int().min(1).max(1000000).catch(1).prefault(1),
})

// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.

export function bookingReadState(result: Awaited<ReturnType<typeof loadClientBookings>>, filtered: boolean) {
  if (result.status === 'not-found') return 'missing'
  if (result.status !== 'ok') return 'denied'
  if (!result.data.bookings.length) return filtered ? 'noMatches' : 'empty'
}

export const Route = createFileRoute('/workspaces/$workspaceId/clients/$clientId')({
  pendingComponent: RoutePending,
  validateSearch: clientDetailSearchSchema,
  loaderDeps: ({ search }) => ({ timelinePage: search.timeline_page, messagesPage: search.messages_page, bookings: search.bookings, period: search.period, bookingPage: search.booking_page }),
  loader: async ({ params, deps, context }) => {
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(params.clientId)}`
    // QUERY-17: client detail is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    const result = await context.queryClient.query(
      clientDetailOptions({ workspaceId: Number(params.workspaceId), clientId: params.clientId, timelinePage: deps.timelinePage, messagesPage: deps.messagesPage }),
    )
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    // loadClientDetail collapses 403/404 to 'denied'; both surface as not-found.
    if (result.status === 'denied') throw notFound()
    if (result.status === 'ok') {
      const workspaceId = Number(params.workspaceId)
      const clientId = result.context.client.id
      const bookings = defer(normalizeDeferredRedirect(loadClientBookings({ data: {
        workspaceId, clientId,
        period: deps.bookings ? deps.period : 'upcoming', page: deps.bookings ? deps.bookingPage : 1,
        limit: deps.bookings ? 20 : 5,
      } }).then((bookings) => {
        if (bookings.status === 'signed-out') throwSignedOut({ returnTo })
        return bookings
      })))
      const reviewCases = defer(normalizeDeferredRedirect(context.queryClient.fetchQuery(reviewQueueOptions({ workspaceId, status: 'open', assigneeId: '', clientId, page: 1 }))))
      return { ...result, bookings, reviewCases, headTitle: result.context.client.displayName }
    }
    return result
  },
  head: ({ loaderData }) => ({
    meta: [{ title: loaderData?.status === 'ok' ? loaderData.headTitle : 'Client' }],
  }),
  component: ClientDetailPage,
  notFoundComponent: () => {
    const params = Route.useParams()
    const labels = useLabels(LABELS)
    return (
      <DeniedScreen title={labels.notFound} body={labels.notFoundBody}>
        <p className="mt-4"><Link className="underline underline-offset-2" to="/workspaces/$workspaceId/clients" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link></p>
      </DeniedScreen>
    )
  },
})

type Labels = Record<string, string>
type ReviewCasesResult = PostSelectView<{ queue: ReviewQueue; csrf: string | null; requestKey: string }>
type NativeFormProps = { actionPath: string; csrf: string; locale: Locale; version: number }
type ProblemLike = { code?: string; fields?: Record<string, string> } | null

function problemText(labels: Labels, outcome: ClientDetailOutcome<unknown>, kind: 'field' | 'value' | 'timeline' | 'onboarding' | 'onboarding'): string {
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
    clientDetailOptions({ workspaceId: Number(params.workspaceId), clientId: params.clientId, timelinePage: search.timeline_page, messagesPage: search.messages_page }),
  )
  const data = queryData.status === 'ok' ? queryData : loaderData
  const clientId = data.status === 'ok' ? (data.context.client.id || params.clientId) : params.clientId
  const locale = useLocale()
  const baseLabels = LABELS[locale]
  const queryClient = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [confirmArchive, setConfirmArchive] = useState(false)
  const [showUndoArchive, setShowUndoArchive] = useState(false)
  const [reviewReplacement, setReviewReplacement] = useState<{ source: Promise<ReviewCasesResult>; promise: Promise<ReviewCasesResult> } | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const confirmRef = useRef<HTMLButtonElement>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (confirmArchive) confirmRef.current?.focus() }, [confirmArchive])


  const shell = Route.useRouteContext().shell
  const financeEnabled = shell?.workspaces.some((workspace) => String(workspace.id) === params.workspaceId && workspace.features?.includes('finance') && workspace.permissions?.includes('finance_accounts:read')) ?? false
  const context = data.status === 'ok' ? data.context : null
  const labels = applyWorkspaceTerms(baseLabels, locale, context?.workItemLabelSingular, context?.workItemLabelPlural)
  if (!context) return null
  const workspaceId = context.workspaceId
  const clientFieldsPage = settingsPageById.clientFields
  const engagementStagesPage = settingsPageById.engagementStages
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const version = context.client.version
  const base = `/workspaces/${encodeURIComponent(params.workspaceId)}`
  const native: NativeFormProps = { actionPath: `${base}/clients/${encodeURIComponent(clientId)}${search.list ? `?${new URLSearchParams({ list: search.list })}` : ''}`, csrf, locale, version }
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['client-detail', { workspaceId, clientId }] })

  async function run<T>(action: () => Promise<ClientDetailOutcome<T>>, kind: 'field' | 'value' | 'timeline' | 'onboarding'): Promise<boolean> {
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
  const workspaceIdNumber = Number(params.workspaceId)
  const bookingInput = {
    workspaceId: workspaceIdNumber, clientId,
    period: search.bookings ? search.period : 'upcoming', page: search.bookings ? search.booking_page : 1,
    limit: search.bookings ? 20 : 5,
  } as const
  const reviewInput = { workspaceId: workspaceIdNumber, status: 'open', assigneeId: '', clientId, page: 1 }
  const loadBookings = () => loadClientBookings({ data: bookingInput }).then((bookings) => {
    if (bookings.status === 'signed-out') throwSignedOut({ returnTo: `${base}/clients/${encodeURIComponent(clientId)}` })
    return bookings
  })
  const loaderReviewCases = loaderData.status === 'ok' ? loaderData.reviewCases : null
  const reviewCasesPromise: Promise<ReviewCasesResult> | null = reviewReplacement && reviewReplacement.source === loaderReviewCases ? reviewReplacement.promise : loaderReviewCases
  const loadReviewCases = (): Promise<ReviewCasesResult> => {
    const next = queryClient.fetchQuery(reviewQueueOptions(reviewInput))
    if (loaderReviewCases) setReviewReplacement({ source: loaderReviewCases, promise: next })
    return next
  }
  const bookingPromise = loaderData.status === 'ok' ? loaderData.bookings : null
  const deferredLabels = locale === 'es'
    ? { retry: 'Volver a intentar', bookings: 'No se pudieron cargar las reservas.', bookingsLoading: 'Cargando reservas…', review: 'No se pudieron cargar los casos abiertos.', reviewLoading: 'Cargando casos abiertos…' }
    : { retry: 'Try again', bookings: 'Bookings could not be loaded.', bookingsLoading: 'Loading bookings…', review: 'Open cases could not be loaded.', reviewLoading: 'Loading open cases…' }
  const bookingParams = (extra: Record<string, string>) => new URLSearchParams({
    ...(search.list ? { list: search.list } : {}), ...extra,
  }).toString()
  const clientURL = `${base}/clients/${encodeURIComponent(clientId)}`
  const preferencePath = `${clientURL}/communication-preferences`
  const listQuery = search.list ? `&${new URLSearchParams({ list: search.list })}` : ''

  return (
    <div className="flex flex-col gap-4">
      <section className="pb-2">
        <div className="relative flex flex-col gap-2">
          <p><a href={`${base}/clients${search.list ? `?${search.list}` : ''}`} className="text-sm font-medium text-muted-foreground underline underline-offset-2">{labels.back}</a></p>
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="flex min-w-0 flex-col gap-2">
              <h1 className="min-w-0 break-words text-stat leading-tight font-semibold tracking-tight">{context.client.displayName}</h1>
              {context.client.email || context.client.phone ? (
                <p className="max-w-xl text-base text-muted-foreground">{[context.client.email, context.client.phone].filter(Boolean).join(' · ')}</p>
              ) : null}
            </div>
            <div className="flex flex-wrap gap-2">
          <AskAIButton
            reference={{ kind: 'record', type: 'client', id: clientId }}
            label={context.client.displayName}
          />
          {context.canManageFields && clientFieldsPage ? (
            <SettingsLink workspaceId={String(workspaceId)} path={clientFieldsPage.path} className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })}>{labels.manageFields}</SettingsLink>
          ) : null}
          {!archived && context.canArchive ? (
            <Button type="button" variant="secondary" className="min-h-11" disabled={busy} onClick={() => setConfirmArchive(true)}>
              {labels.archive}
            </Button>
          ) : null}
          {archived && context.canRestore ? (
            <form
              onSubmit={(event) => {
                event.preventDefault()
                void run(() => unarchiveClient({ data: { workspaceId, clientId, csrf } }), 'field')
              }}
            >
              <Button
                type="submit" variant="secondary" className="min-h-11" disabled={busy}
              >
                {labels.unarchive}
              </Button>
            </form>
          ) : null}
            </div>
          </div>
        </div>
      </section>

      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
          {error === labels.changed ? (
            <Button type="button" variant="secondary" size="sm" onClick={() => window.location.reload()}>{labels.reload}</Button>
          ) : null}
        </Alert>
      ) : null}

      {confirmArchive ? (
        <section role="alertdialog" aria-labelledby="archive-confirm-title" className="flex flex-col rounded-lg border border-border bg-card p-6 shadow-card">
          <h2 id="archive-confirm-title" className="font-semibold">{labels.archiveConfirm}</h2>
          <p className="mt-1 break-words">{context.client.displayName}</p>
          <form
            className="mt-3 flex flex-wrap gap-2"
            onSubmit={async (event) => {
              event.preventDefault()
              if (await run(() => archiveClient({ data: { workspaceId, clientId, csrf } }), 'field')) {
                setConfirmArchive(false)
                setShowUndoArchive(true)
              }
            }}
          >
            <input type="hidden" name="operation" value="archive" />
            <label className="flex w-full min-h-11 items-center gap-2">
              <Checkbox name="confirm" value="yes" required />
              {labels.archiveConfirm}
            </label>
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
      {showUndoArchive ? (
        <UndoToast
          message={labels.archivedToast}
          undoLabel={labels.undo}
          dismissLabel={labels.dismissToast}
          onDismiss={() => setShowUndoArchive(false)}
          onUndo={async () => {
            setShowUndoArchive(false)
            await run(() => unarchiveClient({ data: { workspaceId, clientId, csrf } }), 'field')
          }}
        />
      ) : null}
      {!context.canUpdate ? <p className="status-line">{labels.readOnly}</p> : null}

      <CustomerGrantSection grant={data.customerGrant} workspaceId={workspaceId} clientId={clientId} csrf={csrf} locale={locale} />
      {data.courtesy ? <CourtesyStatus courtesy={data.courtesy} workspace={params.workspaceId} locale={locale} /> : null}
      {data.courtesyUnavailable ? <p role="status">{locale === 'es' ? 'No se pudo cargar la sesión de cortesía.' : 'Complimentary session status is unavailable.'}</p> : null}
      <ClientAttendanceHistory history={data.attendanceHistory} unavailable={data.attendanceHistoryUnavailable} locale={locale} />
      {data.status === 'ok' ? <ClientFollowUpsSection workspaceId={workspaceId} clientId={clientId} csrf={csrf} locale={locale} context={data.followUp} unavailable={data.followUpUnavailable} /> : null}
      {data.status === 'ok' && data.preferencesUnavailable ? <p role="status">{locale === 'es' ? 'No se pudieron cargar las preferencias de comunicación.' : 'Communication preferences are unavailable.'}</p> : null}
      {data.status === 'ok' && data.preferences ? (
        <section aria-labelledby="communication-preferences-heading" className="flex flex-col gap-3 border-t border-border py-4">
          <h2 id="communication-preferences-heading" className={headingSectionClass}>{locale === 'es' ? 'Preferencias de comunicación' : 'Communication preferences'}</h2>
          <p>{locale === 'es' ? 'Registro del personal; no verifica la dirección de correo.' : 'Staff attestation; this does not verify the email address.'}</p>
          {(['operational', 'promotional'] as const).map((purpose) => {
            const item = data.preferences?.current[purpose]
            const title = purpose === 'operational' ? (locale === 'es' ? 'Correo operativo' : 'Operational email') : (locale === 'es' ? 'Correo promocional' : 'Promotional email')
            const state = !item ? (locale === 'es' ? 'Sin registrar' : 'Not recorded') : item.decision === 'granted' ? (locale === 'es' ? 'Permiso registrado' : 'Permission recorded') : (locale === 'es' ? 'Retirado' : 'Withdrawn')

            return <div key={purpose} className="border-t pt-3"><h3 className="font-semibold">{title}</h3><p>{state}{item ? ` — ${item.createdAt} — ${item.source}${item.actorId ? ` — ${locale === 'es' ? 'Registrado por' : 'Recorded by'} ${item.actorId}` : ''}` : ''}</p>{data.preferences?.canRecord ? <p className="mt-2 flex flex-wrap gap-4"><a className="underline" href={`${preferencePath}?purpose=${purpose}&decision=granted${listQuery}`}>{locale === 'es' ? 'Registrar permiso' : 'Record permission'}</a><a className="underline" href={`${preferencePath}?purpose=${purpose}&decision=withdrawn${listQuery}`}>{locale === 'es' ? 'Registrar retirada' : 'Record withdrawal'}</a></p> : null}</div>
          })}
          <p><a className="underline" href={`${preferencePath}?view=history${listQuery}`}>{locale === 'es' ? 'Ver historial' : 'View preference history'}</a> · <a className="underline" href={`${preferencePath}?view=dispatches${listQuery}`}>{locale === 'es' ? 'Ver historial de envíos' : 'View email delivery history'}</a></p>
        </section>
      ) : null}

      <section aria-labelledby="client-heading" className="flex flex-col border-t border-border py-4">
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
        {context.emailVerification ? (
          <div className="mt-4">
            <p role="status">
              {context.emailVerification.verified
                ? context.emailVerification.method === 'attestation'
                  ? (locale === 'es' ? 'Correo verificado por declaración del personal.' : 'Email verified by staff attestation.')
                  : (locale === 'es' ? 'Correo verificado mediante código.' : 'Email verified by code.')
                : context.emailVerification.challengeState === 'expired'
                  ? (locale === 'es' ? 'Correo sin verificar. El código venció.' : 'Email unverified. The code expired.')
                  : context.emailVerification.challengeState === 'pending'
                    ? (locale === 'es' ? 'Correo sin verificar. Código pendiente.' : 'Email unverified. Code pending.')
                    : (locale === 'es' ? 'Correo sin verificar.' : 'Email unverified.')}
            </p>
            {context.canVerifyEmail && context.client.email && !archived ? (
              <div className="mt-3 space-y-3">
                <EmailVerificationForms workspaceId={workspaceId} clientId={clientId} csrf={csrf} es={locale === 'es'} disabled={busy} onRefresh={() => { void refresh() }} />
              </div>
            ) : null}
          </div>
        ) : null}
        <div className="mt-6">
          <h3 className="text-sm font-semibold">{labels.notes}</h3>
          <NotesField
            native={native} labels={labels} saved={context.client.notes} canUpdate={context.canUpdate} busy={busy}
            onSave={(value) => run(() => updateClientField({ data: { workspaceId, clientId, csrf, body: { field: 'notes', value, version } } }), 'field')}
          />
        </div>
      </section>

      {context.customValuesVisible ? (
        <section aria-labelledby="custom-values-heading" className="flex flex-col border-t border-border py-4">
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

      {bookingPromise ? (
        <section aria-labelledby="bookings-heading" className="flex flex-col border-t border-border py-4">
          <h2 id="bookings-heading" className="text-xl font-bold">{search.bookings ? labels.bookingsAll : labels.bookings}</h2>
          {search.bookings ? (
            <nav aria-label={labels.bookingsAll} className="mt-3 flex flex-wrap gap-4">
              <a href={`${clientURL}?${bookingParams({ bookings: 'all', period: 'upcoming' })}`} aria-current={search.period === 'upcoming' ? 'page' : undefined}>{labels.upcoming}</a>
              <a href={`${clientURL}?${bookingParams({ bookings: 'all', period: 'past' })}`} aria-current={search.period === 'past' ? 'page' : undefined}>{labels.past}</a>
            </nav>
          ) : null}
          <DeferredSection
            promise={bookingPromise}
            retry={loadBookings}
            readState={(result) => bookingReadState(result, Boolean(search.bookings))}
            loadingLabel={deferredLabels.bookingsLoading}
            errorMessage={deferredLabels.bookings}
            retryLabel={deferredLabels.retry}
          >
            {(bookingResult) => bookingResult.status === 'ok' ? (
              <>
                <ul className="mt-3 flex flex-col gap-2">
                  {bookingResult.data.bookings.map((booking) => (
                    <li key={booking.id} className="flex flex-col gap-2">
                      <a className="block break-words underline underline-offset-2" href={booking.status === 'group'
                        ? `${base}/scheduling?${bookingParams({ groupSession: booking.id, client: clientId, period: search.bookings ? search.period : 'upcoming', page: String(search.bookings ? search.booking_page : 1) })}`
                        : `${base}/scheduling?${new URLSearchParams({
                          client: clientId, ...(search.list ? { list: search.list } : {}),
                          period: search.bookings ? search.period : 'upcoming',
                          page: String(search.bookings ? search.booking_page : 1), booking: booking.id,
                        })}#booking-${encodeURIComponent(booking.id)}`}>
                        {booking.start.replace('T', ' ')} · {booking.resourceName}{booking.entryName ? ` · ${booking.entryName}` : ''}
                      </a>
                      {booking.status === 'group' && data.status === 'ok' ? (
                        <FollowUpEventPanel workspaceId={workspaceId} clientId={clientId} csrf={csrf} locale={locale} bookingId={booking.id} idPrefix={`booking-${booking.id}`} context={data.followUp} unavailable={data.followUpUnavailable} onUpdated={() => { void refresh() }} />
                      ) : null}
                    </li>
                  ))}
                </ul>
                {search.bookings && bookingResult.data.hasNext ? <a href={`${clientURL}?${bookingParams({ bookings: 'all', period: search.period, booking_page: String(search.booking_page + 1) })}`}>{labels.next}</a> : null}
              </>
            ) : null}
          </DeferredSection>
          {search.bookings ? (
            <nav aria-label={labels.bookingsAll} className="mt-3 flex flex-wrap gap-4">
              {search.booking_page > 1 ? <a href={`${clientURL}?${bookingParams({ bookings: 'all', period: search.period, booking_page: String(search.booking_page - 1) })}`}>{labels.previous}</a> : null}
              <a href={`${clientURL}?${bookingParams({})}`}>{labels.backSummary}</a>
            </nav>
          ) : <p className="mt-3"><a href={`${clientURL}?${bookingParams({ bookings: 'all' })}`}>{labels.viewBookings}</a></p>}
        </section>
      ) : null}

      {financeEnabled && <p><a href={`${base}/finance/receivables?clientId=${encodeURIComponent(receivableKey(clientId))}`}>{locale === 'es' ? 'Cuentas por cobrar de este cliente' : 'Receivables for this client'}</a></p>}
      {context.engagementsEnabled ? (
        <section aria-labelledby="engagement-heading" className="flex flex-col border-t border-border py-4">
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
                engagementStagesPage ? <SettingsLink workspaceId={String(workspaceId)} path={engagementStagesPage.path} className={buttonVariants({ variant: 'outline', size: 'sm', className: 'mt-2' })}>{labels.setupStages}</SettingsLink> : null
              ) : <p className="mt-1">{labels.askAdmin}</p>}
            </div>
          ) : null}
          {context.engagements.length === 0 ? (
            <p className="mt-2">{labels.engagementsEmpty}</p>
          ) : (
            <ul className="mt-3 flex flex-col gap-2">
              {context.engagements.map((item) => (
                <li key={item.id}>
                  <a href={`${base}/engagements/${encodeURIComponent(item.id)}${search.list ? `?${new URLSearchParams({ list: search.list })}` : ''}`} className="block rounded-2xl border border-border p-4 no-underline hover:bg-muted focus-visible:bg-muted">
                    <span className="block break-words font-semibold">{item.name}</span>
                    {item.stageName ? (
                      <span className="mt-1 block break-words text-sm">{labels.stage}: {item.stageName}</span>
                    ) : null}
                    {item.open ? (
                      <span className="mt-1 block break-words text-sm">
                        {item.nextActionText ? `${labels.nextAction}: ${item.nextActionText}` : labels.noNextAction}
                        {item.nextActionDueDate ? ` · ${labels.due}: ${item.nextActionDueDate}` : ''}
                        {item.nextActionOwner ? ` · ${labels.owner}: ${item.nextActionOwner}` : ''}
                      </span>
                    ) : null}
                  </a>
                </li>
              ))}
            </ul>
          )}
        </section>
      ) : null}

      {reviewCasesPromise ? (
        <DeferredSection
          promise={reviewCasesPromise}
          retry={loadReviewCases}
          loadingLabel={deferredLabels.reviewLoading}
          errorMessage={deferredLabels.review}
          retryLabel={deferredLabels.retry}
        >
          {(cases) => cases.status === 'ok' ? <section aria-labelledby="review-cases-heading" className="flex flex-col border-t border-border py-4">
            <h2 id="review-cases-heading" className="text-xl font-bold">{locale === 'es' ? 'Casos abiertos' : 'Open cases'}</h2>
            {cases.queue.cases.length === 0 ? <p>{locale === 'es' ? 'No hay casos abiertos.' : 'No open cases.'}</p> : <ul>{cases.queue.cases.map((item) => <li key={item.id}><a className="underline" href={`${base}/review-cases/${encodeURIComponent(item.id)}?clientId=${encodeURIComponent(clientId)}`}>{item.reason}</a> — {item.nextAction} — {cases.queue.members.find((member) => member.id === item.assigneeId)?.email ?? (item.assigneeId === cases.queue.currentUserId ? (locale === 'es' ? 'Tú' : 'You') : (locale === 'es' ? 'No disponible' : 'Unavailable'))}</li>)}</ul>}
            <a className="underline" href={`${base}/review-cases?clientId=${encodeURIComponent(clientId)}`}>{locale === 'es' ? 'Ver historial de casos' : 'View case history'}</a>
            {cases.queue.canCreate && cases.queue.eligibleAssignees.length > 0 && <a className="underline" href={`${base}/review-cases/new?clientId=${encodeURIComponent(clientId)}`}>{locale === 'es' ? 'Crear caso' : 'Create case'}</a>}
          </section> : null}
        </DeferredSection>
      ) : null}
      {context.onboarding ? <ClientOnboardingChecklist state={context.onboarding} canUpdate={Boolean(context.canUpdateOnboarding) && !archived} transactions={Boolean(context.onboardingTransactions)} workspacePath={base} locale={locale} engagements={context.engagements} busy={busy} onSubmit={async (body) => run(() => updateClientOnboarding({ data: { workspaceId, clientId, csrf, body } }), 'onboarding')} /> : null}

      {data.status === 'ok' && (data.messagesUnavailable || data.outboundMessages.length > 0 || data.messagesPage > 1 || data.preferences) ? (
        <section aria-labelledby="outbound-messages-heading" className="flex flex-col gap-3 border-t border-border py-4">
          <h2 id="outbound-messages-heading" className="text-xl font-bold">{locale === 'es' ? 'Mensajes salientes' : 'Outbound messages'}</h2>
          <p>{locale === 'es' ? 'El historial refleja resultados reales del proveedor; aceptado no confirma entrega ni lectura.' : 'History reflects actual provider outcomes; accepted does not confirm delivery or reading.'}</p>
          {data.messagesUnavailable ? <p role="status">{locale === 'es' ? 'El historial de mensajes no está disponible.' : 'Message history is unavailable.'}</p> : null}
          {!data.messagesUnavailable && data.outboundMessages.length === 0 ? <p>{locale === 'es' ? 'No hay mensajes salientes registrados.' : 'No outbound messages recorded.'}</p> : null}
          {data.outboundMessages.length > 0 ? (
            <ol className="flex flex-col gap-4">
              {data.outboundMessages.map((item) => (
                <li key={item.id} className="border-t pt-3">
                  <p className="font-medium break-words">{item.subject}</p>
                  <p>{MESSAGE_STATUS_LABELS[locale][item.status] ?? item.status}</p>
                  <p>{locale === 'es' ? 'Destinatario' : 'Recipient'}: {item.recipientAddress} · {locale === 'es' ? 'Canal' : 'Channel'}: {locale === 'es' ? 'Correo electrónico' : 'Email'} · {item.purpose === 'operational' ? (locale === 'es' ? 'Operativo' : 'Operational') : (locale === 'es' ? 'Promocional' : 'Promotional')}</p>
                  <p>{locale === 'es' ? 'Intentos' : 'Attempts'}: {item.attemptCount} · {item.createdAt.replace('T', ' ').replace(/Z$/, ' UTC')}</p>
                  {item.lastError ? <p>{locale === 'es' ? 'Motivo' : 'Reason'}: {MESSAGE_REASON_LABELS[locale][item.lastError] ?? item.lastError}</p> : null}
                  {item.reconciliationDue && item.status !== 'canceled' ? <p role="status">{locale === 'es' ? 'Requiere reconciliación manual antes de un nuevo mensaje.' : 'Manual reconciliation is required before a new message.'}</p> : null}
                  {item.reconciliationNote ? <p>{locale === 'es' ? 'Reconciliación' : 'Reconciliation'}: {item.reconciliationNote}</p> : null}
                  <details className="mt-2">
                    <summary className="min-h-11 cursor-pointer">{locale === 'es' ? 'Ver mensaje' : 'View message'}</summary>
                    <p className="whitespace-pre-wrap break-words">{item.body}</p>
                  </details>
                </li>
              ))}
            </ol>
          ) : null}
          <nav aria-label={locale === 'es' ? 'Mensajes salientes' : 'Outbound messages'} className="flex flex-wrap gap-2">
            {data.messagesPage > 1 ? <a href={`?${new URLSearchParams({ messages_page: String(data.messagesPage - 1), ...(search.timeline_page > 1 ? { timeline_page: String(search.timeline_page) } : {}), ...(search.list ? { list: search.list } : {}) })}#outbound-messages-heading`} className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })}>{locale === 'es' ? 'Página anterior' : 'Previous messages'}</a> : null}
            {data.messagesHasMore ? <a href={`?${new URLSearchParams({ messages_page: String(data.messagesPage + 1), ...(search.timeline_page > 1 ? { timeline_page: String(search.timeline_page) } : {}), ...(search.list ? { list: search.list } : {}) })}#outbound-messages-heading`} className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })}>{locale === 'es' ? 'Página siguiente' : 'Next messages'}</a> : null}
          </nav>
        </section>
      ) : null}

      {data.status === 'ok' && data.receivableReminders.length > 0 ? <ClientReceivableReminders workspaceId={workspaceId} clientList={search.list} reminders={data.receivableReminders} locale={locale} /> : null}

      <section aria-labelledby="client-timeline-heading" className="flex flex-col border-t border-border py-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id="client-timeline-heading" className="text-xl font-bold">{labels.timeline}</h2>
          {data.status === 'ok' && !archived && data.preferences?.canRecord ? (
            <a href={`${clientURL}/messages/new${search.list ? `?${new URLSearchParams({ list: search.list })}` : ''}`} className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })}>{locale === 'es' ? 'Redactar mensaje' : 'Compose message'}</a>
          ) : null}
        </div>
        {context.timeline.length === 0 ? (
          <p className="mt-2">{labels.timelineEmpty}</p>
        ) : (
          <Timeline aria-label={labels.timeline} className="mt-3">
            {context.timeline.map((entry) => (
              <TimelineItem key={entry.id} id={`timeline-${entry.id}`}>
                <TimelineMarker />
                <TimelineConnector />
                <TimelineTitle className="flex flex-wrap items-center gap-2">
                  <Badge variant="secondary"><strong>{entry.type === 'message' ? (locale === 'es' ? 'Mensaje registrado' : 'Recorded message') : (TYPE_LABELS[locale][entry.type] ?? entry.type)}</strong></Badge>
                  {entry.direction ? <span>{entry.direction === 'incoming' ? (locale === 'es' ? 'Entrante' : 'Incoming') : (locale === 'es' ? 'Saliente' : 'Outgoing')}</span> : null}
                  {entry.channel ? <span className="text-sm font-normal">{CHANNEL_LABELS[locale][entry.channel] ?? entry.channel}</span> : null}
                </TimelineTitle>
                <TimelineTime dateTime={entry.createdAt}>{entry.type === 'message' ? (locale === 'es' ? 'Registrado: ' : 'Recorded: ') : ''}{entry.createdAt.replace('T', ' ').replace(/Z$/, ' UTC')}</TimelineTime>
                <TimelineDescription className="whitespace-pre-wrap break-words text-foreground">{entry.text}</TimelineDescription>
                {reviewCasesPromise ? (
                  <DeferredSection
                    promise={reviewCasesPromise}
                    loadingLabel={deferredLabels.reviewLoading}
                    errorMessage={deferredLabels.review}
                    retryLabel={deferredLabels.retry}
                    fallback={null}
                    errorFallback={null}
                  >
                    {(cases) => cases.status === 'ok' && cases.queue.canCreate && cases.queue.eligibleAssignees.length > 0 ? <a className="underline" href={`${base}/review-cases/new?clientId=${encodeURIComponent(clientId)}&sourceId=${encodeURIComponent(entry.id)}`}>{locale === 'es' ? 'Crear caso desde esta entrada' : 'Create case from this entry'}</a> : null}
                  </DeferredSection>
                ) : null}
                {entry.correctsId ? (
                  <TimelineDescription>
                    {labels.timelineCorrects}:{' '}
                    <a href={`?timeline_page=${entry.correctsPage ?? search.timeline_page}#timeline-${entry.correctsId}`} className="underline underline-offset-2">{entry.correctsId}</a>
                  </TimelineDescription>
                ) : null}
                <TimelineDescription>
                  {labels.timelineAuthor}: {entry.authorEmail || labels.timelineDeletedAuthor}
                </TimelineDescription>
              </TimelineItem>
            ))}
          </Timeline>
        )}
        <nav aria-label={labels.timeline} className="mt-4 flex flex-wrap gap-2">
          {search.timeline_page > 1 ? (
            <a href={`?${new URLSearchParams({ timeline_page: String(search.timeline_page - 1), ...(search.list ? { list: search.list } : {}) })}#client-timeline-heading`} className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })}>{labels.previous}</a>
          ) : null}
          {context.timelineHasMore ? (
            <a href={`?${new URLSearchParams({ timeline_page: String(search.timeline_page + 1), ...(search.list ? { list: search.list } : {}) })}#client-timeline-heading`} className={buttonVariants({ variant: 'secondary', size: 'sm', className: 'min-h-11' })}>{labels.next}</a>
          ) : null}
        </nav>

        {context.canUpdate && data.status === 'ok' ? (
          <RecordMessageForm requestKey={data.messageRequestKey} correctionOptions={context.timeline} locale={locale} busy={busy} onSubmit={async (body) => run(() => addClientTimelineEntry({ data: { workspaceId, clientId, csrf, body } }), 'timeline')} />
        ) : null}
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
          <form className="flex flex-wrap items-end gap-2" onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}>
            <div className="min-w-0 flex-1">
              <form.AppField name="value">
                {(field) => (
                  <field.TextField
                    id={inputId} name="value" label={props.label} labelClassName="sr-only" type={props.inputType} required={props.required} maxLength={props.maxLength} autoComplete="off"
                    disabled={props.busy} className="min-h-11 w-full"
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
      </div>
    )
  }
  return (
    <form onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}>
      <form.AppField name="value">
        {(field) => (
          <field.TextareaField
            id="inline-notes" name="value" label={labels.notes} labelClassName="sr-only" maxLength={5000} disabled={props.busy} className="min-h-24 w-full"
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
          </>
        ) : (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}
          >
            <input type="hidden" name="operation" value="value" />
            <input type="hidden" name="fieldId" value={row.fieldId} />
            <div className="min-w-0 basis-full sm:flex-1">
              <form.AppField name="value">
                {(field) => row.type === 'yes_no' ? (
                  <SelectField id={inputId} name="value" label={row.label} labelClassName="sr-only" disabled={props.busy} className="min-h-11 w-full" items={[{ value: '', label: labels.chooseValue, disabled: true }, { value: 'true', label: labels.yes }, { value: 'false', label: labels.no }]} />
                ) : row.type === 'single_choice' ? (
                  <SelectField id={inputId} name="value" label={row.label} labelClassName="sr-only" disabled={props.busy} className="min-h-11 w-full" items={[{ value: '', label: labels.chooseValue, disabled: true }, ...row.choices.map((choice) => (
                      ({ value: String(choice.value), label: choice.label })
                    ))]} />
                ) : row.type === 'date' ? (
                  <DateField
                    id={inputId} name="value" label={row.label} labelClassName="sr-only"
                    disabled={props.busy} className="min-h-11 w-full"
                  />
                ) : row.type === 'number' ? (
                  <NumberField
                    id={inputId} name="value" label={row.label} labelClassName="sr-only" incrementLabel={labels.increase} decrementLabel={labels.decrease}
                    disabled={props.busy} className="min-h-11 w-full"
                  />
                ) : (
                  <field.TextField
                    id={inputId} name="value" label={row.label} labelClassName="sr-only" type="text"
                    disabled={props.busy} className="min-h-11 w-full"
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

function EmailVerificationForms({ workspaceId, clientId, csrf, es, disabled, onRefresh }: { workspaceId: number; clientId: string; csrf: string; es: boolean; disabled: boolean; onRefresh: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  async function send() {
    if (busy || disabled) return
    setBusy(true); setError(null); setNotice(null)
    try {
      const outcome = await sendClientEmailVerification({ data: { workspaceId, clientId, csrf } })
      if (outcome.status >= 200 && outcome.status < 300) { setNotice(es ? 'Se envió un código de verificación.' : 'A verification code was sent.'); return }
      setError(es ? 'No se pudo completar la verificación. Inténtalo de nuevo.' : 'Verification could not be completed. Try again.')
    } catch { setError(es ? 'No se pudo completar la verificación. Inténtalo de nuevo.' : 'Verification could not be completed. Try again.') } finally { setBusy(false) }
  }
  async function attest(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || disabled) return
    const form = new FormData(event.currentTarget)
    setBusy(true); setError(null); setNotice(null)
    try {
      const outcome = await attestClientEmailVerification({ data: { workspaceId, clientId, csrf, evidence: String(form.get('evidence') ?? '') } })
      if (outcome.status >= 200 && outcome.status < 300) { setNotice(es ? 'Correo verificado por declaración del personal.' : 'Email verified by staff attestation.'); onRefresh(); return }
      setError(es ? 'No se pudo completar la verificación. Inténtalo de nuevo.' : 'Verification could not be completed. Try again.')
    } catch { setError(es ? 'No se pudo completar la verificación. Inténtalo de nuevo.' : 'Verification could not be completed. Try again.') } finally { setBusy(false) }
  }
  return <div className="mt-3 space-y-3">
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
    {notice ? <p role="status">{notice}</p> : null}
    <form noValidate onSubmit={(event) => { event.preventDefault(); void send() }}>
      <Button type="submit" variant="secondary" disabled={busy || disabled}>{es ? 'Enviar código de verificación' : 'Send verification code'}</Button>
    </form>
    <form noValidate className="space-y-2" onSubmit={(event) => void attest(event)}>
      <label htmlFor="email-attestation-evidence" className="block">{es ? 'Referencia de la evidencia' : 'Evidence reference'}</label>
      <input id="email-attestation-evidence" name="evidence" required maxLength={1000} className="min-h-11 w-full rounded-md border border-input bg-background px-3" />
      <p>{es ? 'La declaración del personal no es una prueba independiente de identidad.' : 'Staff attestation is not independent proof of identity.'}</p>
      <Button type="submit" variant="secondary" disabled={busy || disabled}>{es ? 'Registrar declaración' : 'Record staff attestation'}</Button>
    </form>
  </div>
}

function RecordMessageForm({ requestKey, correctionOptions, locale, busy, onSubmit }: { requestKey: string; correctionOptions: { id: string; text: string }[]; locale: Locale; busy: boolean; onSubmit: (body: { type: 'message'; channel: string; direction: string; text: string; requestKey: string; correctsId: string | null }) => Promise<boolean> }) {
  const es = locale === 'es'
  const [submitting, setSubmitting] = useState(false)
  const disabled = Boolean(busy || submitting)
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (disabled) return
    const formElement = event.currentTarget
    const data = new FormData(formElement)
    setSubmitting(true)
    try {
      const ok = await onSubmit({
        type: 'message', channel: String(data.get('channel') ?? ''), direction: String(data.get('direction') ?? ''),
        text: String(data.get('text') ?? ''), requestKey, correctsId: String(data.get('correctsId') ?? '') || null,
      })
      if (ok) formElement.reset()
    } finally { setSubmitting(false) }
  }
  return (
    <form noValidate onSubmit={(event) => void submit(event)} className="mt-6 border-t border-border pt-4">
      <h3 className={headingSectionClass}>{es ? 'Registrar mensaje' : 'Record message'}</h3>
      <p className="mt-2">{es ? 'Esto registra el mensaje; no lo envía.' : 'This records the message; it does not send it.'}</p>
      <label className="mt-3 block" htmlFor="message-direction">{es ? 'Dirección' : 'Direction'}</label>
      <select id="message-direction" name="direction" required defaultValue="" className="mt-1 min-h-11 w-full rounded border border-border bg-background px-3">
        <option value="" disabled>{es ? 'Elige una dirección' : 'Choose a direction'}</option>
        <option value="incoming">{es ? 'Entrante' : 'Incoming'}</option>
        <option value="outgoing">{es ? 'Saliente' : 'Outgoing'}</option>
      </select>
      <label className="mt-3 block" htmlFor="message-channel">{es ? 'Canal' : 'Channel'}</label>
      <select id="message-channel" name="channel" required defaultValue="" className="mt-1 min-h-11 w-full rounded border border-border bg-background px-3">
        <option value="" disabled>{es ? 'Elige un canal' : 'Choose a channel'}</option>
        {Object.entries(CHANNEL_LABELS[locale]).filter(([value]) => value !== '').map(([value, label]) => <option key={value} value={value}>{label}</option>)}
      </select>
      <label className="mt-3 block" htmlFor="message-text">{es ? 'Texto' : 'Text'}</label>
      <textarea id="message-text" name="text" required maxLength={2000} className="mt-1 min-h-32 w-full rounded border border-border bg-background p-3" />
      <label className="mt-3 block" htmlFor="message-corrects">{es ? 'Corrige la entrada (opcional)' : 'Corrects entry (optional)'}</label>
      <select id="message-corrects" name="correctsId" defaultValue="" className="mt-1 min-h-11 w-full rounded border border-border bg-background px-3">
        <option value="">{es ? 'Ninguna' : 'None'}</option>
        {correctionOptions.map((entry) => <option key={entry.id} value={entry.id}>{entry.id} — {entry.text}</option>)}
      </select>
      <button type="submit" disabled={disabled} className={buttonVariants({ className: 'mt-3 min-h-11' })}>{es ? 'Registrar mensaje' : 'Record message'}</button>
    </form>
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
      onSubmit={(e) => { e.preventDefault(); void form.handleSubmit() }}
    >
      <input type="hidden" name="operation" value="timeline" />
      <h3 className={headingSectionClass}>{labels.timelineAdd}</h3>
      <div className="mt-3">
        <form.AppField name="text">
          {(field) => (
            <field.TextareaField
              id="timeline-text" name="text" label={labels.timelineText} labelClassName="block font-medium" required maxLength={2000} disabled={props.busy}
              aria-invalid={fieldError ? true : undefined}
              aria-describedby={fieldError ? 'timeline-text-error' : undefined}
              className="mt-1 min-h-32 w-full"
            />
          )}
        </form.AppField>
        {fieldError ? <p id="timeline-text-error" role="alert" className="mt-1 text-sm text-destructive">{fieldError}</p> : null}
      </div>
      <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <form.AppField name="type">
            {(field) => (
              <SelectField id="timeline-type" name="type" label={labels.timelineType} labelClassName="block font-medium" disabled={props.busy} className="mt-1 min-h-11 w-full" items={[...Object.entries(TYPE_LABELS[locale]).map(([value, label]) => (
                  ({ value: String(value), label: label })
                ))]} />
            )}
          </form.AppField>
        </div>
        <div>
          <form.AppField name="channel">
            {(field) => (
              <SelectField id="timeline-channel" name="channel" label={<>{labels.timelineChannel} {labels.optional}</>} labelClassName="block font-medium" disabled={props.busy} className="mt-1 min-h-11 w-full" items={[...Object.entries(CHANNEL_LABELS[locale]).map(([value, label]) => (
                  ({ value: String(value), label: label })
                ))]} />
            )}
          </form.AppField>
        </div>
      </div>
      <Collapsible className="mt-3" trigger={<>{labels.timelineCorrects} {labels.optional}</>} triggerClassName="px-0 py-0 hover:bg-transparent" panelClassName="mt-2">
          <form.AppField name="correctsId">
            {(field) => (
              <ComboboxField id="timeline-corrects" name="correctsId" label={<>{labels.timelineCorrects} {labels.optional}</>} labelClassName="block font-medium" disabled={props.busy} className="mt-1 min-h-11 w-full" items={[{ value: '', label: labels.timelineNone }, ...props.correctionOptions.map((entry) => (
                  ({ value: String(entry.id), label: `${entry.id} — ${entry.text}` })
                ))]} />
            )}
          </form.AppField>
      </Collapsible>
      <Button type="submit" className="mt-3 min-h-11" disabled={props.busy} aria-busy={props.busy || undefined}>
        {labels.timelineAdd}
      </Button>
    </form>
  )
}
