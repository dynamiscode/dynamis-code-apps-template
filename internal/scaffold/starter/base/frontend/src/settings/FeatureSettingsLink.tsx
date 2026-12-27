import { getRouteApi } from '@tanstack/react-router'
import { buttonVariants } from '../components/ui/button'
import { useLocale } from '../lib/locale'
import { cn } from '../lib/utils'
import { settingsScopeById } from '../settings-manifest.gen'
import { factsFromWorkspace, scopeTarget } from './facts'
import { SettingsIcon } from './icons'
import { SettingsLink } from './SettingsLink'
import type { SettingsScopeId } from './types'

const rootApi = getRouteApi('__root__')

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
  return (
    <SettingsLink
      workspaceId={workspaceId}
      path={target}
      className={cn(buttonVariants({ variant: 'outline', size: 'sm' }), className)}
    >
      <SettingsIcon iconKey={scopeMeta.icon ?? scopeMeta.id} />
      {scopeMeta.label[locale]}
    </SettingsLink>
  )
}
