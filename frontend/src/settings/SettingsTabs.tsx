import { useRouterState } from '@tanstack/react-router'
import { HubTabs, type HubTab } from '../components/HubTabs'
import { useLocale } from '../lib/locale'
import { activeSettings, visiblePages, type SettingsFacts } from './facts'
import { settingsIcon } from './icons'
import type { SettingsScopeId } from './types'

// Scope leaf tabs: hidden pages stay out; one or no visible page renders no tabs.
export function SettingsTabs({
  workspaceId,
  scope,
  facts,
  navLabel,
  variant = 'underline',
}: {
  workspaceId: string
  scope: SettingsScopeId
  facts: SettingsFacts
  navLabel: string
  variant?: 'underline' | 'pill'
}) {
  const locale = useLocale()
  const pathname = useRouterState({ select: (state) => state.location.pathname })
  const pages = visiblePages(facts, scope)
  if (pages.length <= 1) return null
  const active = activeSettings(pathname)
  const tabs: HubTab[] = pages.map((page) => ({
    to: page.path,
    label: page.label[locale],
    icon: settingsIcon(page.icon ?? page.id),
    active: active.page?.id === page.id,
  }))
  return <HubTabs workspaceId={workspaceId} navLabel={navLabel} tabs={tabs} variant={variant} />
}
