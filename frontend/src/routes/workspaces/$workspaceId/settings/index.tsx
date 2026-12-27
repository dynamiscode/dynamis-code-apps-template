import { useState } from 'react'
import { createFileRoute, Link, useRouterState } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../lib/route-id'
import { createLabels, withCommonLabels, useLabels } from '../../../../lib/locale'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { workspaceSettingsOptions, type WorkspaceSettingsView } from '../../../../server/workspace-settings'
import {headingPageClass, headingSectionClass, textLinkClass, MUTED_TEXT} from '../../../../lib/table-classes'
import { HUB_GROUPS, isSectionVisible, firstVisibleSection, type HubGroup, type Section, type SettingsFacts } from '../../../../lib/settings-catalog'
import { Building2, Database, Mail, Network, ReceiptText, Users, type LucideIcon } from 'lucide-react'

// Icon keys mirror the SettingsNav section glyphs for the same areas.
const GROUP_ICONS: Record<string, LucideIcon> = {
  workspace: Building2,
  people: Users,
  money: ReceiptText,
  communications: Mail,
  integrations: Network,
  data: Database,
}

const LABELS = withCommonLabels({
    findSetting: 'Find a setting', noMatches: 'No matching settings.', ai: 'AI', expenseCategories: 'Expense categories', paymentMethods: 'Payment methods', filesExport: 'File export', intakeEmailAuthority: 'Intake email permissions', reminderAuthority: 'Reminder permissions',
  title: 'Workspace settings', settings: 'Settings',    signedOut: 'Sign in to view workspace settings.',
    areaAvailable: 'settings area available', areasAvailable: 'settings areas available',
    empty: 'No settings sections are available with your current permissions.',
    workspace: 'Workspace', peopleAccess: 'People & access', money: 'Money', communications: 'Communications', integrationsAccess: 'Integrations & access', dataAudit: 'Data & audit', dangerZone: 'Danger zone',
    workspaceJob: 'Name, currencies, stages, fields and intake for this workspace.', peopleJob: 'Members, invitations and roles.', moneyJob: 'Transaction settings, categories and payment methods.', communicationsJob: 'Email delivery and who may send intake and reminder mail.', integrationsJob: 'Webhooks, provisioning and API tokens.', dataJob: 'Export workspace and file data, review audit history.',

    general: 'General', currencies: 'Currencies', engagementStages: 'Engagement stages', clientFields: 'Client fields', intake: 'Intake', replySources: 'Reply sources',
    members: 'Members', invitations: 'Invitations', roles: 'Roles',
    email: 'Email', webhooks: 'Webhooks', stripe: 'Stripe', provisioning: 'Provisioning', tokens: 'API tokens', memberTokens: 'Member tokens',
    transactionSettings: 'Transaction settings', receivableReminders: 'Receivable reminders',
    export: 'Workspace export', audit: 'Audit history',
    ownership: 'Ownership transfer', managedWorkspaces: 'Managed workspaces', deletion: 'Delete workspace',
    owner: 'Owner', admin: 'Admin', member: 'Member', viewer: 'Viewer',
}, {
    findSetting: 'Buscar un ajuste', noMatches: 'Ningún ajuste coincide.', ai: 'Inteligencia artificial', expenseCategories: 'Categorías de gastos', paymentMethods: 'Métodos de pago', filesExport: 'Exportar archivos', intakeEmailAuthority: 'Permisos de correo de admisión', reminderAuthority: 'Permisos de recordatorios',
  title: 'Configuración del espacio de trabajo', settings: 'Configuración',    signedOut: 'Inicia sesión para ver la configuración del espacio de trabajo.',
    areaAvailable: 'área de configuración disponible', areasAvailable: 'áreas de configuración disponibles',
    empty: 'No hay secciones de configuración disponibles con tus permisos actuales.',
    workspace: 'Espacio de trabajo', peopleAccess: 'Personas y acceso', money: 'Dinero', communications: 'Comunicaciones', integrationsAccess: 'Integraciones y acceso', dataAudit: 'Datos y auditoría', dangerZone: 'Zona de peligro',
    workspaceJob: 'Nombre, monedas, etapas, campos y admisión de este espacio de trabajo.', peopleJob: 'Miembros, invitaciones y roles.', moneyJob: 'Configuración de transacciones, categorías y métodos de pago.', communicationsJob: 'Entrega de correo y quién puede enviar correos de admisión y recordatorios.', integrationsJob: 'Webhooks, aprovisionamiento y tokens de API.', dataJob: 'Exporta datos del espacio y de archivos, revisa el historial de auditoría.',

    general: 'General', currencies: 'Monedas', engagementStages: 'Etapas de gestión', clientFields: 'Campos de cliente', intake: 'Admisión', replySources: 'Fuentes de respuesta',
    members: 'Miembros', invitations: 'Invitaciones', roles: 'Roles',
    email: 'Correo electrónico', webhooks: 'Webhooks', stripe: 'Stripe', provisioning: 'Aprovisionamiento', tokens: 'Tokens de API', memberTokens: 'Tokens de miembros',
    transactionSettings: 'Configuración de transacciones', receivableReminders: 'Recordatorios de cuentas por cobrar',
    export: 'Exportación del espacio', audit: 'Historial de auditoría',
    ownership: 'Transferencia de propiedad', managedWorkspaces: 'Espacios administrados', deletion: 'Eliminar espacio de trabajo',
    owner: 'Propietario', admin: 'Administrador', member: 'Miembro', viewer: 'Visualizador',
  })



// Hub grouping lives in settings-catalog (HUB_GROUPS), shared with
// SettingsNav. Cards are single group choices linking to the group's
// first visible entry; managed workspaces and the danger zone render
// below as separated sections, not peer cards.

export const Route = createFileRoute('/workspaces/$workspaceId/settings/')({
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceSettingsPage,
})

function WorkspaceSettingsPage() {
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via WorkspaceSettingsContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspaceSettingsContent workspaceIdNum={routeWorkspaceId} />
}

function WorkspaceSettingsContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so SSR dehydrated entry /
  // client-nav loader await resolve synchronously at commit; any cold
  // suspend is covered by pendingComponent inside the shell.
  // signed-out arrives here as a resolved value (loader does not redirect
  // on this route) and keeps its render below, unchanged.
  const { data } = useSuspenseQuery(workspaceSettingsOptions({ workspaceId: workspaceIdNum }))
  const labels = useLabels(LABELS)
  const [query, setQuery] = useState('')
  const normalize = (value: string) => value.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().trim()
  const term = normalize(query)
  const pathname = useRouterState({ select: (state) => state.location.pathname })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const landing = data
  const permissions = new Set(landing.permissions)
  const base = `/workspaces/${landing.workspaceId}`
  const facts: SettingsFacts = { permissions, hasFeature: (feature) => feature === 'finance' ? 'finance' in landing.features && landing.features.finance === true : Boolean(landing.features[feature]), role: landing.role }
  const visibleGroups = (defs: HubGroup[]) => defs.map((group) => ({
    ...group,
    entries: group.entries
      // Danger zone is owner-only here too, on top of each entry's own
      // catalog filter (mirrors SettingsNav). Pages re-validate access.
      .flatMap((entry) => term ? [entry.section, ...entry.aliases]
        .filter((section) => isSectionVisible(section, facts) && normalize(labels[group.labelKey] + ' ' + labels[section.key]).includes(term))
        .map((section) => ({ ...entry, section, aliases: [] })) : [entry])
      .map((hubEntry) => ({ hubEntry, target: firstVisibleSection(hubEntry, facts) }))
      .filter((entry) => (!group.danger || facts.role === 'owner') && entry.target !== undefined)
      .map((entry) => ({ target: entry.target as Section, href: (entry.target as Section).to.replace('/workspaces/$workspaceId', base) })),
  })).filter((group) => group.entries.length > 0)
  const cards = visibleGroups(HUB_GROUPS.filter((group) => !group.separated))
  const separated = visibleGroups(HUB_GROUPS.filter((group) => group.separated))
  const roleLabel = labels[landing.role]
  const groupCount = cards.length + separated.length

  return (
    <div className="flex flex-col gap-8">
      <section>
        <div className="flex flex-col gap-1">
          <p className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
            <Building2 size={16} aria-hidden />
            {landing.workspaceName}
          </p>
          <h1 className={headingPageClass}>
            {labels.title}
          </h1>
          <p className="max-w-xl text-sm text-muted-foreground">
            {groupCount} {groupCount === 1 ? labels.areaAvailable : labels.areasAvailable}
            {roleLabel ? ` · ${roleLabel}` : null}
          </p>
        </div>
      </section>

      <input type="search" value={query} onChange={(event) => setQuery(event.target.value)}
        aria-label={labels.findSetting} placeholder={labels.findSetting}
        className="min-h-11 w-full max-w-md rounded-md border border-input bg-background px-3" />
      {cards.length === 0 && separated.length === 0 ? (
        <p className={MUTED_TEXT} role="status">{term ? labels.noMatches : labels.empty}</p>
      ) : (
        <>
          <div className="divide-y divide-border border-y border-border">
            {cards.map((group) => {
              const target = group.entries[0].target
              const active = pathname === group.entries[0].href
              const GroupIcon = GROUP_ICONS[group.key]
              return (
                <section key={group.key} aria-labelledby={`settings-${group.key}`} className="relative py-3 hover:bg-muted">
                  <div className="flex items-start gap-3">
                    {GroupIcon ? (
                      <span aria-hidden="true" className="flex size-6 shrink-0 items-center justify-center text-muted-foreground">
                        <GroupIcon size={19} strokeWidth={1.75} aria-hidden="true" />
                      </span>
                    ) : null}
                    <div className="min-w-0">
                      <h2 id={`settings-${group.key}`} className={headingSectionClass}>
                        <Link
                          to={target.to}
                          params={{ workspaceId: String(landing.workspaceId) }}
                          activeOptions={{ exact: true }}
                          aria-current={active ? 'page' : undefined}
                          className={term ? "hover:underline" : "after:absolute after:inset-0 hover:underline"}
                        >
                          {labels[group.labelKey]}
                        </Link>
                      </h2>
                      {!term && <p className="mt-1 text-sm text-muted-foreground">{labels[group.jobKey!]}</p>}
                      {group.entries.filter(({ target }) => term || target.key === 'stripe').map(({ target, href }) => <p key={href} className="relative mt-2"><Link to={target.to} params={{ workspaceId: String(landing.workspaceId) }} className={`${textLinkClass} inline-flex min-h-11 items-center`}>{labels[target.key]}</Link></p>)}
                    </div>
                  </div>
                </section>
              )
            })}
          </div>

          {separated.map((group) => (
            <section key={group.key} aria-labelledby={`settings-separated-${group.key}`} className="border-t pt-4">
              <h2 id={`settings-separated-${group.key}`} className={headingSectionClass}>{labels[group.labelKey]}</h2>
              <nav aria-label={labels[group.labelKey]} className="mt-2">
                <ul className="flex flex-col [&_a]:block [&_a]:rounded-lg [&_a]:px-4 [&_a]:py-2 [&_a:hover]:bg-muted [&_a:focus-visible]:outline [&_a:focus-visible]:outline-2 w-full max-w-md">
                  {group.entries.map(({ target, href }) => {
                    const active = pathname === href
                    return (
                      <li key={href}>
                        <Link
                          to={target.to}
                          params={{ workspaceId: String(landing.workspaceId) }}
                          activeOptions={{ exact: true }}
                          aria-current={active ? 'page' : undefined}
                          className={active ? 'font-semibold underline' : undefined}
                        >
                          {labels[target.key]}
                        </Link>
                      </li>
                    )
                  })}
                </ul>
              </nav>
            </section>
          ))}
        </>
      )}
    </div>
  )
}
