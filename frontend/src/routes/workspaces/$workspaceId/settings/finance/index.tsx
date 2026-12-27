import { createFileRoute } from '@tanstack/react-router'
import { createLabels, useLabels } from '../../../../../lib/locale'
import { SettingsScopeHub } from '../../../../../settings/SettingsScopeHub'
import { defineSettingsScope } from '../../../../../settings/types'

const LABELS = createLabels({
  back: 'Back to finance',
  nav: 'Finance settings',
  empty: 'No finance settings are available with your current permissions.',
}, {
  back: 'Volver a finanzas',
  nav: 'Configuración de finanzas',
  empty: 'No hay configuración de finanzas disponible con tus permisos actuales.',
})

export const settingsScope = defineSettingsScope({
  id: 'finance',
  path: '/workspaces/$workspaceId/settings/finance',
  label: { en: 'Finance', es: 'Finanzas' },
  job: {
    en: 'Stripe connections and overdue receivable reminders.',
    es: 'Conexiones de Stripe y recordatorios de cuentas por cobrar vencidas.',
  },
  order: 40,
  icon: 'finance',
  feature: 'finance',
})

export const Route = createFileRoute('/workspaces/$workspaceId/settings/finance/')({
  component: FinanceSettingsHubRoute,
})

function FinanceSettingsHubRoute() {
  const { workspaceId } = Route.useParams()
  return <FinanceSettingsHub workspaceId={workspaceId} />
}

export function FinanceSettingsHub({ workspaceId }: { workspaceId: string }) {
  const labels = useLabels(LABELS)
  return (
    <SettingsScopeHub
      workspaceId={workspaceId}
      scope={settingsScope}
      backPath="/workspaces/$workspaceId/finance/accounts"
      backLabel={labels.back}
      navLabel={labels.nav}
      emptyLabel={labels.empty}
    />
  )
}
