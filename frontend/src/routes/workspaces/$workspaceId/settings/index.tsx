import { createFileRoute, getRouteApi, useRouterState } from '@tanstack/react-router'
import type { WorkspaceSettingsLanding } from '../../../../server/private-ui-types'
import { loadWorkspaceSettings } from '../../../../server/workspace-settings'

type Locale = 'en' | 'es'
type Feature = 'clients' | 'transactions' | 'files'

interface Section {
  key: string
  suffix: string
  permissions?: string[]
  feature?: Feature
  roles?: string[]
  always?: boolean
}

// Go provides the permission, role, and feature facts; each target page
// re-validates access. This catalog only decides which links to render.
const GROUPS: { key: string; sections: Section[] }[] = [
  {
    key: 'workspace',
    sections: [
      { key: 'general', suffix: '/settings/general', permissions: ['workspace:read', 'workspace:update'] },
      { key: 'currencies', suffix: '/settings/currencies', permissions: ['currencies:read', 'currencies:update'] },
      { key: 'engagementStages', suffix: '/settings/engagement-stages', permissions: ['engagement_stages:read'] },
      { key: 'clientFields', suffix: '/settings/client-fields', permissions: ['client_fields:read', 'client_fields:create'], feature: 'clients' },
      { key: 'intake', suffix: '/settings/intake', permissions: ['public_intake:manage'], feature: 'clients' },
    ],
  },
  {
    key: 'people',
    sections: [
      { key: 'members', suffix: '/settings/members', permissions: ['members:read', 'members:delete'] },
      { key: 'invitations', suffix: '/settings/invitations', permissions: ['invitations:read', 'invitations:create', 'invitations:resend', 'invitations:delete'] },
      { key: 'roles', suffix: '/settings/roles', permissions: ['roles:read', 'roles:create', 'roles:update', 'roles:delete', 'roles:assign'] },
    ],
  },
  {
    key: 'integrations',
    sections: [
      { key: 'email', suffix: '/settings/email', permissions: ['workspace_email:read', 'workspace_email:update'] },
      { key: 'intakeEmailAuthority', suffix: '/settings/authorities/intake-email', permissions: ['workspace_email:update'] },
      { key: 'reminderAuthority', suffix: '/settings/authorities/reminders', permissions: ['workspace:update'] },
      { key: 'webhooks', suffix: '/settings/webhooks', permissions: ['webhooks:read', 'webhooks:create', 'webhooks:delete', 'webhooks:rotate'] },
      { key: 'provisioning', suffix: '/settings/provisioning', permissions: ['provisioning:manage'] },
      { key: 'tokens', suffix: '/settings/tokens', always: true },
      { key: 'memberTokens', suffix: '/settings/member-tokens', permissions: ['member_tokens:manage_others'] },
    ],
  },
  {
    key: 'transactions',
    sections: [
      { key: 'transactionSettings', suffix: '/settings/transactions', permissions: ['payment_methods:read', 'payment_methods:create', 'payment_methods:update', 'expense_categories:read', 'expense_categories:create', 'expense_categories:update', 'expense_categories:archive'], feature: 'transactions' },
      { key: 'expenseCategories', suffix: '/settings/transactions/categories', permissions: ['expense_categories:read', 'expense_categories:create'], feature: 'transactions' },
      { key: 'paymentMethods', suffix: '/settings/transactions/payment-methods', permissions: ['payment_methods:read', 'payment_methods:create'], feature: 'transactions' },
    ],
  },
  {
    key: 'data',
    sections: [
      { key: 'export', suffix: '/settings/export', permissions: ['exports:create'] },
      { key: 'filesExport', suffix: '/settings/files/export', permissions: ['exports:create'], feature: 'files' },
      { key: 'audit', suffix: '/settings/audit', permissions: ['audit:read'] },
    ],
  },
  {
    key: 'advanced',
    sections: [
      { key: 'ownership', suffix: '/settings/ownership', permissions: ['ownership:transfer'] },
      { key: 'managedWorkspaces', suffix: '/settings/managed-workspaces', permissions: ['invitations:read'], roles: ['owner', 'admin'] },
      { key: 'deletion', suffix: '/settings/deletion', roles: ['owner'] },
    ],
  },
]

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Workspace settings', settings: 'Settings', home: 'Home',
    signedOut: 'Sign in to view workspace settings.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    empty: 'No settings sections are available with your current permissions.',
    workspace: 'Workspace', people: 'People', integrations: 'Integrations', transactions: 'Transactions', data: 'Data', advanced: 'Advanced',
    general: 'General', currencies: 'Currencies', engagementStages: 'Engagement stages', clientFields: 'Client fields', intake: 'Intake',
    members: 'Members', invitations: 'Invitations', roles: 'Roles',
    email: 'Email', intakeEmailAuthority: 'Intake email', reminderAuthority: 'Reminders', webhooks: 'Webhooks', provisioning: 'Provisioning', tokens: 'API tokens', memberTokens: 'Member tokens',
    transactionSettings: 'Transaction settings', expenseCategories: 'Expense categories', paymentMethods: 'Payment methods',
    export: 'Workspace export', filesExport: 'Files export', audit: 'Audit history',
    ownership: 'Ownership transfer', managedWorkspaces: 'Managed workspaces', deletion: 'Delete workspace',
    owner: 'Owner', admin: 'Admin', member: 'Member', viewer: 'Viewer',
  },
  es: {
    title: 'Configuración del espacio de trabajo', settings: 'Configuración', home: 'Inicio',
    signedOut: 'Inicia sesión para ver la configuración del espacio de trabajo.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    empty: 'No hay secciones de configuración disponibles con tus permisos actuales.',
    workspace: 'Espacio de trabajo', people: 'Personas', integrations: 'Integraciones', transactions: 'Transacciones', data: 'Datos', advanced: 'Avanzado',
    general: 'General', currencies: 'Monedas', engagementStages: 'Etapas de compromiso', clientFields: 'Campos de cliente', intake: 'Admisión',
    members: 'Miembros', invitations: 'Invitaciones', roles: 'Roles',
    email: 'Correo electrónico', intakeEmailAuthority: 'Correo de admisión', reminderAuthority: 'Recordatorios', webhooks: 'Webhooks', provisioning: 'Aprovisionamiento', tokens: 'Tokens de API', memberTokens: 'Tokens de miembros',
    transactionSettings: 'Configuración de transacciones', expenseCategories: 'Categorías de gastos', paymentMethods: 'Métodos de pago',
    export: 'Exportación del espacio', filesExport: 'Exportación de archivos', audit: 'Historial de auditoría',
    ownership: 'Transferencia de propiedad', managedWorkspaces: 'Espacios administrados', deletion: 'Eliminar espacio de trabajo',
    owner: 'Propietario', admin: 'Administrador', member: 'Miembro', viewer: 'Visualizador',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/')({
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceSettings({ data: { workspaceId } })
  },
  component: WorkspaceSettingsPage,
})

function WorkspaceSettingsPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const pathname = useRouterState({ select: (state) => state.location.pathname })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="cursor-pointer underline" href="/">{labels.home}</a>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const landing: WorkspaceSettingsLanding = data.landing
  const permissions = new Set(landing.permissions)
  const base = `/workspaces/${landing.workspaceId}`
  const visible = (section: Section): boolean => {
    if (section.always) return true
    if (section.feature && !landing.features[section.feature]) return false
    if (section.roles && !section.roles.includes(landing.role)) return false
    return section.permissions?.some((permission) => permissions.has(permission)) ?? true
  }
  const groups = GROUPS.map((group) => ({
    key: group.key,
    sections: group.sections.filter(visible).map((section) => ({ ...section, href: `${base}${section.suffix}` })),
  })).filter((group) => group.sections.length > 0)
  const roleLabel = labels[landing.role]

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">
          {landing.workspaceName}
          {roleLabel ? ` · ${roleLabel}` : null}
        </p>
      </header>

      {groups.length === 0 ? (
        <p className="text-sm opacity-80">{labels.empty}</p>
      ) : (
        groups.map((group) => (
          <section key={group.key} aria-labelledby={`settings-${group.key}`}>
            <h2 id={`settings-${group.key}`} className="text-lg font-semibold">{labels[group.key]}</h2>
            <nav aria-label={labels[group.key]} className="mt-2">
              <ul className="flex flex-col [&_a]:block [&_a]:rounded-lg [&_a]:px-4 [&_a]:py-2 [&_a:hover]:bg-base-200 [&_a:focus-visible]:outline [&_a:focus-visible]:outline-2 w-full max-w-md rounded-2xl bg-base-100 p-2">
                {group.sections.map((section) => {
                  const active = pathname === section.href
                  return (
                    <li key={section.href}>
                      <a
                        href={section.href}
                        aria-current={active ? 'page' : undefined}
                        className={active ? 'font-semibold underline' : undefined}
                      >
                        {labels[section.key]}
                      </a>
                    </li>
                  )
                })}
              </ul>
            </nav>
          </section>
        ))
      )}
    </div>
  )
}
