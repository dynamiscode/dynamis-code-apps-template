import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { ClientFollowUpSettings } from '../../../../components/ClientFollowUpSettings'
import { PageHeader } from '../../../../components/PageHeader'
import { withCommonLabels, useLabels } from '../../../../lib/locale'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../lib/route-id'
import { pageStackClass } from '../../../../lib/table-classes'
import { factsFromWorkspace, isGateVisible } from '../../../../settings/facts'
import { defineSettingsPage } from '../../../../settings/types'

const rootApi = getRouteApi('__root__')

const LABELS = withCommonLabels({
  title: 'Client follow-ups',
  description: 'Approved follow-up email for complimentary attendance.',
}, {
  title: 'Seguimientos de clientes',
  description: 'Correo de seguimiento aprobado para asistencia de cortesía.',
})

export const settings = defineSettingsPage({
  id: 'clientFollowups',
  scope: 'clients',
  path: '/workspaces/$workspaceId/settings/client-followups',
  label: { en: 'Client follow-ups', es: 'Seguimientos de clientes' },
  order: 70,
  icon: 'clientFollowups',
  gate: { feature: 'clients', roles: ['owner', 'admin'], anyPermissions: ['workspace:update'] },
})

type FollowUpWorkspace = {
  id: number
  permissions: readonly string[]
  features: readonly string[]
  role: string
}

export function followUpSettingsAllowed(workspaceId: string, current: FollowUpWorkspace | null | undefined): boolean {
  if (!current || String(current.id) !== workspaceId) return false
  return isGateVisible(settings.gate, factsFromWorkspace(current))
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/client-followups')({
  pendingComponent: RoutePending,
  component: ClientFollowUpSettingsPage,
})

function ClientFollowUpSettingsPage() {
  const { workspaceId } = Route.useParams()
  const shell = rootApi.useLoaderData()?.shell
  return <ClientFollowUpSettingsPageContent workspaceId={workspaceId} current={shell?.currentWorkspace} />
}

export function ClientFollowUpSettingsPageContent({
  workspaceId,
  current,
}: {
  workspaceId: string
  current?: FollowUpWorkspace | null
}) {
  const labels = useLabels(LABELS)
  const validId = parseRouteId(workspaceId)
  if (validId === null || !followUpSettingsAllowed(workspaceId, current)) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} description={labels.description} />
      <ClientFollowUpSettings workspaceId={validId} />
    </div>
  )
}
