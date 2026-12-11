import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import type { ManagedInvitationSummary, ManagedWorkspaceSummary } from '../../../../../server/private-ui-types'
import { loadManagedWorkspaces } from '../../../../../server/managed-workspaces'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Managed workspaces', home: 'Home',
    signedOut: 'Sign in to view managed workspaces.',
    denied: 'Managed workspaces not available', deniedBody: 'This workspace is not available with your current permissions.',
    workspaces: 'Managed workspaces', emptyWorkspaces: 'No managed workspaces yet.',
    descendants: 'Other managed descendants (read only)',
    invitations: 'Workspace creation invitations', emptyInvitations: 'No creation invitations yet.',
    invitationsScroll: 'Scroll horizontally to see all invitation details.',
    invitationsTable: 'Workspace creation invitations table',
    email: 'Email', status: 'Status', expires: 'Expires',
    status_accepted: 'Accepted', status_declined: 'Declined', status_expired: 'Expired', status_pending: 'Pending', status_revoked: 'Revoked',
    deliveryUnknown: 'Delivery status is unknown. Check with the recipient before resending.',
    deliveryFailed: 'Sending the invitation reported an error. Delivery may have occurred.',
    create: 'Invite someone to create a workspace',
    singleMode: 'Workspace creation and resending are unavailable in single-workspace mode. You can still revoke invitations.',
    offerExplanation: 'The recipient owns the new workspace. Management grants do not give access to workspace data.',
    connections: 'Connections', limits: 'Limits', features: 'Feature restrictions',
    presets: 'Management presets', presetInvite: 'Create an invitation using a preset', presetApply: 'Apply a preset',
  },
  es: {
    title: 'Espacios de trabajo gestionados', home: 'Inicio',
    signedOut: 'Inicia sesión para ver los espacios de trabajo gestionados.',
    denied: 'Espacios de trabajo gestionados no disponibles', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    workspaces: 'Espacios de trabajo gestionados', emptyWorkspaces: 'Todavía no hay espacios de trabajo gestionados.',
    descendants: 'Otros descendientes gestionados (solo lectura)',
    invitations: 'Invitaciones para crear espacios de trabajo', emptyInvitations: 'Todavía no hay invitaciones de creación.',
    invitationsScroll: 'Desplázate horizontalmente para ver todos los detalles de las invitaciones.',
    invitationsTable: 'Tabla de invitaciones para crear espacios de trabajo',
    email: 'Correo electrónico', status: 'Estado', expires: 'Vence',
    status_accepted: 'Aceptada', status_declined: 'Rechazada', status_expired: 'Caducada', status_pending: 'Pendiente', status_revoked: 'Revocada',
    deliveryUnknown: 'Se desconoce el estado de entrega. Consulta al destinatario antes de reenviar.',
    deliveryFailed: 'Se informó de un error al enviar la invitación. Es posible que se haya entregado.',
    create: 'Invitar a alguien a crear un espacio de trabajo',
    singleMode: 'No se pueden crear espacios ni reenviar invitaciones en el modo de espacio único. Aún puedes revocar invitaciones.',
    offerExplanation: 'La persona destinataria será propietaria del nuevo espacio. Los permisos de gestión no dan acceso a los datos del espacio.',
    connections: 'Conexiones', limits: 'Límites', features: 'Restricciones de funciones',
    presets: 'Preajustes de administración', presetInvite: 'Crear una invitación con un preajuste', presetApply: 'Aplicar un preajuste',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/')({
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadManagedWorkspaces({ data: { workspaceId } })
  },
  component: ManagedWorkspacesPage,
})

function ManagedWorkspacesPage() {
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
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const overview = data.overview
  const base = `/workspaces/${overview.workspaceId}/settings/managed-workspaces`
  const targets = (workspace: ManagedWorkspaceSummary, direct: boolean) => (
    <>
      {' · '}
      <a className="cursor-pointer underline" href={`${base}/${workspace.id}/connections`}>{labels.connections}</a>
      {' · '}
      <a className="cursor-pointer underline" href={`${base}/${workspace.id}/limits`}>{labels.limits}</a>
      {' · '}
      <a className="cursor-pointer underline" href={`${base}/${workspace.id}/features`}>{labels.features}</a>
      {direct ? (
        <>
          {' · '}
          <a className="cursor-pointer underline" href={`${base}/presets/apply/${workspace.id}`}>{labels.presetApply}</a>
        </>
      ) : null}
    </>
  )
  const statusLabel = (invitation: ManagedInvitationSummary): string => labels[`status_${invitation.status}`] ?? invitation.status
  const expiresLabel = (invitation: ManagedInvitationSummary): string =>
    new Date(invitation.expiresAt).toLocaleString(locale === 'es' ? 'es' : 'en')

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>

      <section aria-labelledby="managed-workspaces-title">
        <h2 id="managed-workspaces-title" className="text-lg font-semibold">{labels.workspaces}</h2>
        {overview.workspaces.length === 0 ? (
          <p className="mt-2 text-sm opacity-80">{labels.emptyWorkspaces}</p>
        ) : (
          <ul className="mt-2 flex flex-col gap-1">
            {overview.workspaces.map((workspace) => (
              <li key={workspace.id}>
                <a className="cursor-pointer underline" href={`${base}/${workspace.id}/grants`}>{workspace.name}</a>
                {targets(workspace, true)}
              </li>
            ))}
          </ul>
        )}
        {overview.descendants.length > 0 ? (
          <>
            <h3 className="mt-4 font-semibold">{labels.descendants}</h3>
            <ul className="mt-2 flex flex-col gap-1">
              {overview.descendants.map((workspace) => (
                <li key={workspace.id}>
                  <a className="cursor-pointer underline" href={`${base}/${workspace.id}/grants`}>{workspace.name}</a>
                  {targets(workspace, false)}
                </li>
              ))}
            </ul>
          </>
        ) : null}
      </section>

      <section aria-labelledby="managed-invitations-title">
        <h2 id="managed-invitations-title" className="text-lg font-semibold">{labels.invitations}</h2>
        {overview.invitations.length === 0 ? (
          <p className="mt-2 text-sm opacity-80">{labels.emptyInvitations}</p>
        ) : (
          <>
            <p id="managed-invitations-scroll" className="mt-2 text-sm opacity-80">{labels.invitationsScroll}</p>
            <div className="mt-2 max-w-full overflow-x-auto" role="region" aria-label={labels.invitationsTable} aria-describedby="managed-invitations-scroll" tabIndex={0}>
              <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-base-200">
                <thead>
                  <tr>
                    <th scope="col">{labels.email}</th>
                    <th scope="col">{labels.status}</th>
                    <th scope="col">{labels.expires}</th>
                  </tr>
                </thead>
                <tbody>
                  {overview.invitations.map((invitation) => (
                    <tr key={invitation.id}>
                      <th scope="row">{invitation.email}</th>
                      <td>
                        {statusLabel(invitation)}
                        {invitation.status === 'pending' && invitation.deliveryUnknown ? (
                          <p>{labels.deliveryUnknown}</p>
                        ) : invitation.status === 'pending' && invitation.deliveryFailed ? (
                          <p>{labels.deliveryFailed}</p>
                        ) : null}
                      </td>
                      <td>{expiresLabel(invitation)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
      </section>

      <section aria-labelledby="managed-create-title">
        <h2 id="managed-create-title" className="text-lg font-semibold">{labels.create}</h2>
        {!overview.modeEnabled ? (
          <p className="mt-2 text-sm opacity-80">{labels.singleMode}</p>
        ) : null}
        <p className="mt-2 text-sm opacity-80">{labels.offerExplanation}</p>
        {overview.modeEnabled ? (
          <p className="mt-2">
            <a className="cursor-pointer underline" href={`${base}/presets/invitations/new`}>{labels.presetInvite}</a>
          </p>
        ) : null}
      </section>

      <p>
        <a className="cursor-pointer underline" href={`${base}/presets`}>{labels.presets}</a>
      </p>
    </div>
  )
}
