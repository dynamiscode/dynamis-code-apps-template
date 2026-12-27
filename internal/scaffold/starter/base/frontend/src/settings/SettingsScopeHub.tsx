import { getRouteApi } from '@tanstack/react-router'
import { ArrowLeft } from 'lucide-react'
import { PageHeader } from '../components/PageHeader'
import { MUTED_TEXT, pageStackClass } from '../lib/table-classes'
import { useLocale } from '../lib/locale'
import { factsFromWorkspace, visiblePages } from './facts'
import { SettingsLink } from './SettingsLink'
import { SettingsTabs } from './SettingsTabs'
import type { SettingsScopeMeta, WorkspaceRoutePath } from './types'

const rootApi = getRouteApi('__root__')

// Shared shell for feature scope hubs: back link, heading/job, visible page
// tabs, and the empty state when no pages are available.
export function SettingsScopeHub({
  workspaceId,
  scope,
  backPath,
  backLabel,
  navLabel,
  emptyLabel,
}: {
  workspaceId: string
  scope: SettingsScopeMeta
  backPath: WorkspaceRoutePath
  backLabel: string
  navLabel: string
  emptyLabel: string
}) {
  const locale = useLocale()
  const shell = rootApi.useLoaderData()?.shell
  const current = shell?.currentWorkspace
  if (!current || String(current.id) !== workspaceId) return null
  const facts = factsFromWorkspace(current)
  const pages = visiblePages(facts, scope.id)
  return (
    <div className={pageStackClass}>
      <div className="flex flex-wrap items-center gap-3">
        <SettingsLink
          workspaceId={workspaceId}
          path={backPath}
          className="inline-flex min-h-11 items-center gap-2 underline underline-offset-2"
        >
          <ArrowLeft size={16} aria-hidden="true" />{backLabel}
        </SettingsLink>
      </div>
      <PageHeader title={scope.label[locale]} description={scope.job?.[locale]} />
      <SettingsTabs workspaceId={workspaceId} scope={scope.id} facts={facts} navLabel={navLabel} />
      {pages.length === 0 ? <p className={MUTED_TEXT}>{emptyLabel}</p> : null}
    </div>
  )
}
