import { Bell, CreditCard, Download, Folder, Inbox, Mail, ReceiptText, Tag, type LucideIcon } from 'lucide-react'
import { SettingsLink } from '../settings/SettingsLink'
import type { WorkspaceRoutePath } from '../settings/types'
import { cn } from '../lib/utils'
import { focusRingClass } from './ui/class-names'

export interface HubTab {
  to?: WorkspaceRoutePath
  href?: string
  label: string
  active?: boolean
  icon?: LucideIcon
}

// Default icon by destination segment; callers may override via `icon`.
const TAB_ICONS: Record<string, LucideIcon> = {
  transactions: ReceiptText, categories: Tag, 'payment-methods': CreditCard,
  email: Mail, 'intake-email': Inbox, reminders: Bell,
  export: Download, 'files/export': Folder,
}

function tabIcon(tab: HubTab): LucideIcon | undefined {
  if (tab.icon) return tab.icon
  const segment = (tab.href ?? tab.to ?? '').split('/settings/')[1]
  if (!segment) return undefined
  return TAB_ICONS[segment] ?? TAB_ICONS[segment.split('/').pop() ?? '']
}

export function communicationsTabs(
  labels: { tabEmail: string; tabIntakeEmail: string; tabReminders: string },
  activeTo: HubTab['to'],
): HubTab[] {
  return [
    { to: '/workspaces/$workspaceId/settings/email', label: labels.tabEmail, active: activeTo === '/workspaces/$workspaceId/settings/email' },
    { to: '/workspaces/$workspaceId/settings/authorities/intake-email', label: labels.tabIntakeEmail, active: activeTo === '/workspaces/$workspaceId/settings/authorities/intake-email' },
    { to: '/workspaces/$workspaceId/settings/authorities/reminders', label: labels.tabReminders, active: activeTo === '/workspaces/$workspaceId/settings/authorities/reminders' },
  ]
}

// Shared tab bar for settings hubs (Money, Communications, Export).
// Callers pass the tabs they want visible; each page keeps its own
// permission filtering (Money filters, the others show all tabs).
export function HubTabs({ workspaceId, navLabel, tabs, variant = 'underline' }: {
  workspaceId: string
  navLabel: string
  tabs: HubTab[]
  variant?: 'underline' | 'pill'
}) {
  const tabClass = (active: boolean) => variant === 'pill'
    ? cn(
        'inline-flex min-h-11 items-center gap-2 rounded-md px-3 text-sm hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
        active && 'bg-accent font-semibold text-accent-foreground',
      )
    : cn(
        'flex min-h-11 items-center gap-2 border-b-2 px-3 text-sm focus-visible:outline-none',
        focusRingClass,
        active ? 'border-primary font-semibold' : 'border-transparent text-muted-foreground hover:bg-accent hover:text-accent-foreground',
      )
  return (
    <nav aria-label={navLabel}>
      <ul className={cn('flex flex-wrap gap-1', variant === 'underline' && 'border-b')}>
        {tabs.map((tab) => {
          const Icon = tabIcon(tab)
          if (tab.href) {
            return (
              <li key={tab.href}>
                <a href={tab.href} aria-current={tab.active ? 'page' : undefined} className={tabClass(Boolean(tab.active))}>
                  {Icon ? <Icon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" /> : null}{tab.label}
                </a>
              </li>
            )
          }
          if (!tab.to) return null
          return (
            <li key={tab.to}>
              <SettingsLink workspaceId={workspaceId} path={tab.to} activeOptions={{ exact: true }} aria-current={tab.active ? 'page' : undefined} className={tabClass(Boolean(tab.active))}>
                {Icon ? <Icon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" /> : null}{tab.label}
              </SettingsLink>
            </li>
          )
        })}
      </ul>
    </nav>
  )
}
