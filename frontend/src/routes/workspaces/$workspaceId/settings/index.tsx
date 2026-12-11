import { createFileRoute, getRouteApi, Link, useRouterState } from '@tanstack/react-router'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { workspaceSettingsOptions, type WorkspaceSettingsView } from '../../../../server/workspace-settings'

type Locale = 'en' | 'es'
type Feature = 'clients' | 'transactions' | 'files'

type SettingsTo =
  | '/workspaces/$workspaceId/settings/general'
  | '/workspaces/$workspaceId/settings/currencies'
  | '/workspaces/$workspaceId/settings/engagement-stages'
  | '/workspaces/$workspaceId/settings/client-fields'
  | '/workspaces/$workspaceId/settings/intake'
  | '/workspaces/$workspaceId/settings/members'
  | '/workspaces/$workspaceId/settings/invitations'
  | '/workspaces/$workspaceId/settings/roles'
  | '/workspaces/$workspaceId/settings/email'
  | '/workspaces/$workspaceId/settings/authorities/intake-email'
  | '/workspaces/$workspaceId/settings/authorities/reminders'
  | '/workspaces/$workspaceId/settings/webhooks'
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

interface Section {
  key: string
  to: SettingsTo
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
      { key: 'general', to: '/workspaces/$workspaceId/settings/general', permissions: ['workspace:read', 'workspace:update'] },
      { key: 'currencies', to: '/workspaces/$workspaceId/settings/currencies', permissions: ['currencies:read', 'currencies:update'] },
      { key: 'engagementStages', to: '/workspaces/$workspaceId/settings/engagement-stages', permissions: ['engagement_stages:read'] },
      { key: 'clientFields', to: '/workspaces/$workspaceId/settings/client-fields', permissions: ['client_fields:read', 'client_fields:create'], feature: 'clients' },
      { key: 'intake', to: '/workspaces/$workspaceId/settings/intake', permissions: ['public_intake:manage'], feature: 'clients' },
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
      { key: 'intakeEmailAuthority', to: '/workspaces/$workspaceId/settings/authorities/intake-email', permissions: ['workspace_email:update'] },
      { key: 'reminderAuthority', to: '/workspaces/$workspaceId/settings/authorities/reminders', permissions: ['workspace:update'] },
      { key: 'webhooks', to: '/workspaces/$workspaceId/settings/webhooks', permissions: ['webhooks:read', 'webhooks:create', 'webhooks:delete', 'webhooks:rotate'] },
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

// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/')({
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceSettingsPage,
})

function WorkspaceSettingsPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspaceSettingsContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspaceSettingsStatusView data={loaderData} />
  }
  return <WorkspaceSettingsContent workspaceIdNum={routeWorkspaceId} />
}

function WorkspaceSettingsStatusView({ data }: { data: WorkspaceSettingsView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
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
  return null
}

function WorkspaceSettingsContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so SSR dehydrated entry /
  // client-nav loader await resolve synchronously at commit; any cold
  // suspend is covered by pendingComponent inside the shell.
  // signed-out arrives here as a resolved value (loader does not redirect
  // on this route) and keeps its render below, unchanged.
  const { data } = useSuspenseQuery(workspaceSettingsOptions({ workspaceId: workspaceIdNum }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const pathname = useRouterState({ select: (state) => state.location.pathname })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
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

  const landing = data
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
    sections: group.sections.filter(visible).map((section) => ({ ...section, href: section.to.replace('/workspaces/$workspaceId', base) })),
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
              <ul className="flex flex-col [&_a]:block [&_a]:rounded-lg [&_a]:px-4 [&_a]:py-2 [&_a:hover]:bg-muted [&_a:focus-visible]:outline [&_a:focus-visible]:outline-2 w-full max-w-md rounded-2xl bg-background p-2">
                {group.sections.map((section) => {
                  const active = pathname === section.href
                  return (
                    <li key={section.href}>
                      <Link
                        to={section.to}
                        params={{ workspaceId: String(landing.workspaceId) }}
                        aria-current={active ? 'page' : undefined}
                        className={active ? 'font-semibold underline' : undefined}
                      >
                        {labels[section.key]}
                      </Link>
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
