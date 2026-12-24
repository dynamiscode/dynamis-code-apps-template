import { createFileRoute } from '@tanstack/react-router'
import { createLabels, useLabels } from '../../../../../lib/locale'
import { SettingsScopeHub } from '../../../../../settings/SettingsScopeHub'
import { defineSettingsScope } from '../../../../../settings/types'

const LABELS = createLabels({
  back: 'Back to clients',
  nav: 'Clients settings',
  empty: 'No client settings are available with your current permissions.',
}, {
  back: 'Volver a clientes',
  nav: 'Configuración de clientes',
  empty: 'No hay configuración de clientes disponible con tus permisos actuales.',
})

export const settingsScope = defineSettingsScope({
  id: 'clients',
  path: '/workspaces/$workspaceId/settings/clients',
  label: { en: 'Clients', es: 'Clientes' },
  job: {
    en: 'Client fields, intake, reply sources, engagement stages and follow-ups.',
    es: 'Campos de cliente, admisión, fuentes de respuesta, etapas de compromiso y seguimientos.',
  },
  order: 20,
  icon: 'clients',
  feature: 'clients',
})

export const Route = createFileRoute('/workspaces/$workspaceId/settings/clients/')({
  component: ClientsSettingsHubRoute,
})

function ClientsSettingsHubRoute() {
  const { workspaceId } = Route.useParams()
  return <ClientsSettingsHub workspaceId={workspaceId} />
}

export function ClientsSettingsHub({ workspaceId }: { workspaceId: string }) {
  const labels = useLabels(LABELS)
  return (
    <SettingsScopeHub
      workspaceId={workspaceId}
      scope={settingsScope}
      backPath="/workspaces/$workspaceId/clients"
      backLabel={labels.back}
      navLabel={labels.nav}
      emptyLabel={labels.empty}
    />
  )
}
