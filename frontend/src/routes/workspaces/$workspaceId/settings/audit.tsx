import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { loadWorkspaceAuditHistory } from '../../../../server/audit-history'
import type { AuditHistoryEvent } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    eyebrow: 'Data & activity',
    title: 'Audit history',
    description: 'Shows up to 100 recent workspace events. Payment method IDs are shown; other target IDs, metadata, request details, and source addresses are hidden.',
    time: 'Time',
    event: 'Event',
    actor: 'Actor',
    authMethod: 'Authentication',
    action: 'Action',
    outcome: 'Outcome',
    target: 'Target',
    unknownActor: 'Unknown actor',
    none: 'No audit events.',
    scrollHelp: 'Scroll horizontally, or focus the table and use the arrow keys.',
    outcomeSuccess: 'Success',
    outcomeFailure: 'Failed',
    categoryName: 'Expense category',
    categoryBefore: 'Previous category name',
    categoryAfter: 'New category name',
    signedOut: 'Sign in to view audit history.',
    denied: 'Audit history not available',
    deniedBody: 'Audit history is not available with your current permissions.',
    unavailable: 'Audit history not available',
    unavailableBody: 'This workspace is not available with your current permissions.',
    home: 'Home',
  },
  es: {
    eyebrow: 'Datos y actividad',
    title: 'Historial de auditoría',
    description: 'Muestra hasta 100 eventos recientes del espacio de trabajo. Se muestran los identificadores de métodos de pago; se ocultan otros identificadores de destino, los metadatos, los detalles de solicitud y las direcciones de origen.',
    time: 'Hora',
    event: 'Evento',
    actor: 'Actor',
    authMethod: 'Autenticación',
    action: 'Acción',
    outcome: 'Resultado',
    target: 'Destino',
    unknownActor: 'Actor desconocido',
    none: 'No hay eventos de auditoría.',
    scrollHelp: 'Desplázate horizontalmente o enfoca la tabla y usa las teclas de flecha.',
    outcomeSuccess: 'Correcto',
    outcomeFailure: 'Fallido',
    categoryName: 'Categoría de gasto',
    categoryBefore: 'Nombre anterior de la categoría',
    categoryAfter: 'Nuevo nombre de la categoría',
    signedOut: 'Inicia sesión para ver el historial de auditoría.',
    denied: 'Historial de auditoría no disponible',
    deniedBody: 'El historial de auditoría no está disponible con tus permisos actuales.',
    unavailable: 'Historial de auditoría no disponible',
    unavailableBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    home: 'Inicio',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/audit')({
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceAuditHistory({ data: { workspaceId } })
  },
  component: WorkspaceAuditHistoryPage,
})

const SPANISH_MONTHS = [
  'enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio',
  'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre',
]

// formatAuditTime mirrors the legacy Go DateTime formatting (UTC): English
// "Jan 2, 2006 3:04 PM", Spanish "2 de enero de 2006 15:04".
function formatAuditTime(value: string, locale: Locale): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  if (locale === 'es') {
    const hh = String(date.getUTCHours()).padStart(2, '0')
    const mm = String(date.getUTCMinutes()).padStart(2, '0')
    return `${date.getUTCDate()} de ${SPANISH_MONTHS[date.getUTCMonth()]} de ${date.getUTCFullYear()} ${hh}:${mm}`
  }
  return new Intl.DateTimeFormat('en', {
    month: 'short', day: 'numeric', year: 'numeric',
    hour: 'numeric', minute: '2-digit', hour12: true, timeZone: 'UTC',
  }).format(date)
}

function WorkspaceAuditHistoryPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="cursor-pointer underline" href="/">{labels.home}</a>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status === 'unavailable') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{data.status === 'denied' ? labels.deniedBody : labels.unavailableBody}</p>
      </main>
    )
  }

  const events = data.audit.events

  function actorLabel(event: AuditHistoryEvent): string {
    if (event.actorUserId > 0) return event.actorEmail !== '' ? event.actorEmail : String(event.actorUserId)
    return labels.unknownActor
  }

  function outcomeLabel(event: AuditHistoryEvent): string {
    if (event.outcome === 'success') return labels.outcomeSuccess
    if (event.outcome === 'failure') return labels.outcomeFailure
    return event.outcome
  }

  return (
    <main>
      <p className="eyebrow">{labels.eyebrow}</p>
      <h1 className="text-2xl font-bold wrap-anywhere">{labels.title}</h1>
      <p className="settings-intro">{labels.description}</p>
      {events.length > 0 ? (
        <>
          <p id="audit-table-scroll-help">{labels.scrollHelp}</p>
          <div
            className="table-scroll"
            role="region"
            tabIndex={0}
            aria-label={labels.title}
            aria-describedby="audit-table-scroll-help"
            style={{ overflowX: 'auto' }}
          >
            <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-base-200">
              <caption className="sr-only">{labels.title}</caption>
              <thead>
                <tr>
                  <th scope="col">{labels.time}</th>
                  <th scope="col">{labels.event}</th>
                  <th scope="col">{labels.actor}</th>
                  <th scope="col">{labels.authMethod}</th>
                  <th scope="col">{labels.action}</th>
                  <th scope="col">{labels.outcome}</th>
                  <th scope="col">{labels.target}</th>
                </tr>
              </thead>
              <tbody>
                {events.map((event, index) => (
                  <tr key={`${event.createdAt}-${event.eventType}-${index}`}>
                    <td>{formatAuditTime(event.createdAt, locale)}</td>
                    <td className="max-w-64 whitespace-normal wrap-anywhere"><code>{event.eventType}</code></td>
                    <td className="max-w-64 whitespace-normal wrap-anywhere">
                      {event.actorUserId > 0 && event.actorEmail === ''
                        ? <code>{actorLabel(event)}</code>
                        : actorLabel(event)}
                    </td>
                    <td className="max-w-64 whitespace-normal wrap-anywhere"><code>{event.authMethod}</code></td>
                    <td className="max-w-64 whitespace-normal wrap-anywhere">
                      <code>{event.action}</code>
                      {event.categoryName !== '' ? <p>{labels.categoryName}: {event.categoryName}</p> : null}
                      {event.categoryPreviousName !== '' && event.categoryNewName !== '' ? (
                        <>
                          <p>{labels.categoryBefore}: {event.categoryPreviousName}</p>
                          <p>{labels.categoryAfter}: {event.categoryNewName}</p>
                        </>
                      ) : null}
                    </td>
                    <td className="max-w-64 whitespace-normal wrap-anywhere">{outcomeLabel(event)}</td>
                    <td className="max-w-64 whitespace-normal wrap-anywhere">
                      <code>{event.targetType}</code>
                      {event.targetLabel !== '' ? <code> {event.targetLabel}</code> : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      ) : (
        <p className="empty-state">{labels.none}</p>
      )}
    </main>
  )
}
