// Shared workspace-settings catalog: single source for the settings landing
// (settings/index.tsx) and the persistent settings subnav (SettingsNav.tsx).
// Go provides the permission, role, and feature facts; each target page
// re-validates access. This catalog only decides which links to render.

export type Feature = 'clients' | 'transactions' | 'files' | 'ai' | 'finance'

export type SettingsTo =
  | '/workspaces/$workspaceId/settings/general'
  | '/workspaces/$workspaceId/settings/currencies'
  | '/workspaces/$workspaceId/settings/engagement-stages'
  | '/workspaces/$workspaceId/settings/client-fields'
  | '/workspaces/$workspaceId/settings/intake'
  | '/workspaces/$workspaceId/settings/reply-sources'
  | '/workspaces/$workspaceId/settings/members'
  | '/workspaces/$workspaceId/settings/invitations'
  | '/workspaces/$workspaceId/settings/roles'
  | '/workspaces/$workspaceId/settings/email'
  | '/workspaces/$workspaceId/settings/ai'
  | '/workspaces/$workspaceId/settings/authorities/intake-email'
  | '/workspaces/$workspaceId/settings/authorities/reminders'
  | '/workspaces/$workspaceId/settings/webhooks'
  | '/workspaces/$workspaceId/settings/stripe'
  | '/workspaces/$workspaceId/settings/receivable-reminders'
  | '/workspaces/$workspaceId/settings/provisioning'
  | '/workspaces/$workspaceId/settings/tokens'
  | '/workspaces/$workspaceId/settings/member-tokens'
  | '/workspaces/$workspaceId/settings/transactions'
  | '/workspaces/$workspaceId/settings/transactions/categories'
  | '/workspaces/$workspaceId/settings/transactions/payment-methods'
  | '/workspaces/$workspaceId/settings/export'
  | '/workspaces/$workspaceId/settings/files/export'
  | '/workspaces/$workspaceId/settings/audit'
  | '/workspaces/$workspaceId/settings/ownership'
  | '/workspaces/$workspaceId/settings/managed-workspaces'
  | '/workspaces/$workspaceId/settings/deletion'

export interface Section {
  key: string
  to: SettingsTo
  permissions?: string[]
  feature?: Feature
  roles?: string[]
  always?: boolean
}

export const GROUPS: { key: string; sections: Section[] }[] = [
  {
    key: 'workspace',
    sections: [
      { key: 'general', to: '/workspaces/$workspaceId/settings/general', permissions: ['workspace:read', 'workspace:update'] },
      { key: 'currencies', to: '/workspaces/$workspaceId/settings/currencies', permissions: ['currencies:read', 'currencies:update'] },
      { key: 'engagementStages', to: '/workspaces/$workspaceId/settings/engagement-stages', permissions: ['engagement_stages:read'] },
      { key: 'clientFields', to: '/workspaces/$workspaceId/settings/client-fields', permissions: ['client_fields:read', 'client_fields:create'], feature: 'clients' },
      { key: 'intake', to: '/workspaces/$workspaceId/settings/intake', permissions: ['public_intake:manage'], feature: 'clients' },
      { key: 'replySources', to: '/workspaces/$workspaceId/settings/reply-sources', permissions: ['workspace:update'], roles: ['owner', 'admin'], feature: 'clients' },
    ],
  },
  {
    key: 'people',
    sections: [
      { key: 'members', to: '/workspaces/$workspaceId/settings/members', permissions: ['members:read', 'members:delete'] },
      { key: 'invitations', to: '/workspaces/$workspaceId/settings/invitations', permissions: ['invitations:read', 'invitations:create', 'invitations:resend', 'invitations:delete'] },
      { key: 'roles', to: '/workspaces/$workspaceId/settings/roles', permissions: ['roles:read', 'roles:create', 'roles:update', 'roles:delete', 'roles:assign'] },
    ],
  },
  {
    key: 'integrations',
    sections: [
      { key: 'email', to: '/workspaces/$workspaceId/settings/email', permissions: ['workspace_email:read', 'workspace_email:update'] },
      { key: 'ai', to: '/workspaces/$workspaceId/settings/ai', feature: 'ai', roles: ['owner'] },
      { key: 'intakeEmailAuthority', to: '/workspaces/$workspaceId/settings/authorities/intake-email', permissions: ['workspace_email:update'] },
      { key: 'reminderAuthority', to: '/workspaces/$workspaceId/settings/authorities/reminders', permissions: ['workspace:update'] },
      { key: 'webhooks', to: '/workspaces/$workspaceId/settings/webhooks', permissions: ['webhooks:read', 'webhooks:create', 'webhooks:delete', 'webhooks:rotate'] },
      { key: 'stripe', to: '/workspaces/$workspaceId/settings/stripe', permissions: ['finance_accounts:read', 'webhooks:manage'], feature: 'finance' },
      { key: 'receivableReminders', to: '/workspaces/$workspaceId/settings/receivable-reminders', permissions: ['finance_accounts:read', 'finance_accounts:update'], roles: ['owner', 'admin'], feature: 'finance' },
      { key: 'provisioning', to: '/workspaces/$workspaceId/settings/provisioning', permissions: ['provisioning:manage'] },
      { key: 'tokens', to: '/workspaces/$workspaceId/settings/tokens', always: true },
      { key: 'memberTokens', to: '/workspaces/$workspaceId/settings/member-tokens', permissions: ['member_tokens:manage_others'] },
    ],
  },
  {
    key: 'transactions',
    sections: [
      { key: 'transactionSettings', to: '/workspaces/$workspaceId/settings/transactions', permissions: ['payment_methods:read', 'payment_methods:create', 'payment_methods:update', 'expense_categories:read', 'expense_categories:create', 'expense_categories:update', 'expense_categories:archive'], feature: 'transactions' },
      { key: 'expenseCategories', to: '/workspaces/$workspaceId/settings/transactions/categories', permissions: ['expense_categories:read', 'expense_categories:create'], feature: 'transactions' },
      { key: 'paymentMethods', to: '/workspaces/$workspaceId/settings/transactions/payment-methods', permissions: ['payment_methods:read', 'payment_methods:create'], feature: 'transactions' },
    ],
  },
  {
    key: 'data',
    sections: [
      { key: 'export', to: '/workspaces/$workspaceId/settings/export', permissions: ['exports:create'] },
      { key: 'filesExport', to: '/workspaces/$workspaceId/settings/files/export', permissions: ['exports:create'], feature: 'files' },
      { key: 'audit', to: '/workspaces/$workspaceId/settings/audit', permissions: ['audit:read'] },
    ],
  },
  {
    key: 'advanced',
    sections: [
      { key: 'ownership', to: '/workspaces/$workspaceId/settings/ownership', permissions: ['ownership:transfer'] },
      { key: 'managedWorkspaces', to: '/workspaces/$workspaceId/settings/managed-workspaces', permissions: ['invitations:read'], roles: ['owner', 'admin'] },
      { key: 'deletion', to: '/workspaces/$workspaceId/settings/deletion', roles: ['owner'] },
    ],
  },
]

export interface SettingsFacts {
  permissions: ReadonlySet<string>
  hasFeature: (feature: Feature) => boolean
  role: string
}

// Same rule as the settings landing's `visible()`: `always` wins, then
// feature, then role, then any-of permissions (no permissions list = visible).
export function isSectionVisible(section: Section, facts: SettingsFacts): boolean {
  if (section.always) return true
  if (section.feature && !facts.hasFeature(section.feature)) return false
  if (section.roles && !section.roles.includes(facts.role)) return false
  return section.permissions?.some((permission) => facts.permissions.has(permission)) ?? true
}

export interface HubEntry {
  section: Section
  // Sibling pages folded into this hub entry (visibility + active match only).
  aliases: Section[]
  // Label key for the hub entry (the primary section's key).
  labelKey: string
}

export interface HubGroup {
  key: string
  labelKey: string
  jobKey?: string
  // Landing renders these below the cards, not as peer cards.
  separated?: boolean
  // Owner-only danger zone (nav + landing).
  danger?: boolean
  entries: HubEntry[]
}

const sectionByKey = new Map<string, Section>(GROUPS.flatMap((group) => group.sections.map((section) => [section.key, section] as const)))

function hubEntry(key: string, aliasKeys: string[] = []): HubEntry {
  const section = sectionByKey.get(key)
  if (!section) throw new Error(`Unknown settings section: ${key}`)
  return {
    section,
    labelKey: key,
    aliases: aliasKeys.map((aliasKey) => sectionByKey.get(aliasKey)).filter((alias): alias is Section => Boolean(alias)),
  }
}

// Inventory §4 grouping, shared by SettingsNav and the settings landing.
// Hubs collapse to one entry each (Money, Communications, Export).
export const HUB_GROUPS: HubGroup[] = [
  { key: 'workspace', labelKey: 'workspace', jobKey: 'workspaceJob', entries: [hubEntry('general'), hubEntry('currencies'), hubEntry('engagementStages'), hubEntry('clientFields'), hubEntry('intake'), hubEntry('replySources')] },
  { key: 'people', labelKey: 'peopleAccess', jobKey: 'peopleJob', entries: [hubEntry('members'), hubEntry('invitations'), hubEntry('roles')] },
  { key: 'money', labelKey: 'money', jobKey: 'moneyJob', entries: [hubEntry('receivableReminders'), hubEntry('transactionSettings', ['expenseCategories', 'paymentMethods'])] },
  { key: 'communications', labelKey: 'communications', jobKey: 'communicationsJob', entries: [hubEntry('email', ['intakeEmailAuthority', 'reminderAuthority'])] },
  { key: 'integrations', labelKey: 'integrationsAccess', jobKey: 'integrationsJob', entries: [hubEntry('ai'), hubEntry('webhooks'), hubEntry('stripe'), hubEntry('provisioning'), hubEntry('tokens'), hubEntry('memberTokens')] },
  { key: 'data', labelKey: 'dataAudit', jobKey: 'dataJob', entries: [hubEntry('export', ['filesExport']), hubEntry('audit')] },
  { key: 'managed', labelKey: 'managedWorkspaces', separated: true, entries: [hubEntry('managedWorkspaces')] },
  { key: 'danger', labelKey: 'dangerZone', separated: true, danger: true, entries: [hubEntry('ownership'), hubEntry('deletion')] },
]

// First visible section wins: a hub entry must link to a page the user can
// actually open, even when only an alias (sibling tab) is visible.
export function firstVisibleSection(entry: HubEntry, facts: SettingsFacts): Section | undefined {
  if (isSectionVisible(entry.section, facts)) return entry.section
  return entry.aliases.find((alias) => isSectionVisible(alias, facts))
}
