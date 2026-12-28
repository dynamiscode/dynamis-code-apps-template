import { getRouteApi } from '@tanstack/react-router'
import { buttonVariants } from '../components/ui/button'
import { useLocale } from '../lib/locale'
import { cn } from '../lib/utils'
import { settingsPageByPath, settingsScopeById } from '../settings-manifest.gen'
import { factsFromWorkspace, scopeTarget } from './facts'
import { SettingsIcon } from './icons'
import { SettingsLink } from './SettingsLink'
import type { SettingsLabel, SettingsScopeId } from './types'

const rootApi = getRouteApi('__root__')

const settingsLabels: Partial<Record<SettingsScopeId, SettingsLabel>> = {
  clients: { en: 'Client settings', es: 'Configuración de clientes' },
  finance: { en: 'Finance settings', es: 'Configuración de finanzas' },
  ai: { en: 'AI assistant settings', es: 'Configuración del asistente de IA' },
}

// Feature header button: hidden when the scope has no visible target page.
export function FeatureSettingsLink({
  workspaceId,
  scope,
  className,
}: {
  workspaceId: string
  scope: SettingsScopeId
  className?: string
}) {
  const locale = useLocale()
  const shell = rootApi.useLoaderData()?.shell
  const current = shell?.currentWorkspace
  if (!current || String(current.id) !== workspaceId) return null
  const scopeMeta = settingsScopeById[scope]
  if (!scopeMeta) return null
  const facts = factsFromWorkspace(current)
  const target = scopeTarget(scope, facts)
  if (!target) return null
  const page = settingsPageByPath[target]
  const label = settingsLabels[scope] ?? page?.label ?? scopeMeta.label
  return (
    <SettingsLink
      workspaceId={workspaceId}
      path={target}
      className={cn(buttonVariants({ variant: 'outline', size: 'sm' }), className)}
    >
      <SettingsIcon iconKey={page?.id === 'filesExport' ? 'export' : 'general'} />
      {label[locale]}
    </SettingsLink>
  )
}
