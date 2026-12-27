export type SettingsFeature = 'clients' | 'transactions' | 'files' | 'ai' | 'finance'

export type SettingsScopeId =
  | 'workspace'
  | 'clients'
  | 'transactions'
  | 'finance'
  | 'files'
  | 'ai'
  | 'people'
  | 'communications'
  | 'integrations'
  | 'data'
  | 'managed'
  | 'danger'

// Settings destinations are workspace-scoped route ids. Manifest paths and
// SettingsLink inputs must stay inside this shape.
export type WorkspaceRoutePath = '/workspaces/$workspaceId' | `/workspaces/$workspaceId/${string}`

export interface SettingsLabel {
  en: string
  es: string
}

// Visibility rule order: always, then feature, then roles, then any-of
// permissions. Pages still re-validate authorization on the server.
export interface SettingsGate {
  feature?: SettingsFeature
  anyPermissions?: readonly string[]
  roles?: readonly string[]
  always?: boolean
}

export interface SettingsPageMeta {
  id: string
  scope: SettingsScopeId
  path: WorkspaceRoutePath
  label: SettingsLabel
  order: number
  icon?: string
  gate?: SettingsGate
  // Non-navigation pages (details, downloads, managed children) stay out of
  // nav, tabs, and scope target selection.
  hidden?: boolean
}

export interface SettingsScopeMeta {
  id: SettingsScopeId
  label: SettingsLabel
  order: number
  icon?: string
  job?: SettingsLabel
  feature?: SettingsFeature
  // Hub route path when the scope has a dedicated page.
  path?: WorkspaceRoutePath
}

export function defineSettingsPage<const T extends SettingsPageMeta>(meta: T): T {
  return meta
}

export function defineSettingsScope<const T extends SettingsScopeMeta>(meta: T): T {
  return meta
}
