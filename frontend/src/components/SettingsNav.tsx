import { Link, getRouteApi, useRouterState } from '@tanstack/react-router'
import { createLabels, useLabels } from '../lib/locale'
import { HUB_GROUPS, firstVisibleSection, type Section, type SettingsFacts } from '../lib/settings-catalog'
import { navHeadingClass, navListClass, navSectionClass } from '../lib/table-classes'
import { ArrowLeft, ArrowRightLeft, Building2, Coins, Download, History, Inbox, KeyRound, ListOrdered, Mail, MailPlus, Network, ReceiptText, ScanText, Settings, ShieldCheck, Sparkles, Trash2, TriangleAlert, UserRound, Users, Webhook, type LucideIcon } from 'lucide-react'
import { cn } from '../lib/utils'
import { focusRingClass } from './ui/class-names'

const rootApi = getRouteApi('__root__')

const LABELS = createLabels({
  settingsNav: 'Workspace settings navigation', settings: 'Settings', backToWorkspace: 'Back to workspace',
  workspace: 'Workspace', peopleAccess: 'People & access', money: 'Money',
  communications: 'Communications', integrationsAccess: 'Integrations & access',
  dataAudit: 'Data & audit', dangerZone: 'Danger zone', dangerNote: 'Irreversible actions, owners only.',
  general: 'General', currencies: 'Currencies', engagementStages: 'Engagement stages', clientFields: 'Client fields', intake: 'Intake', replySources: 'Reply sources',
  members: 'Members', invitations: 'Invitations', roles: 'Roles',
  transactionSettings: 'Transaction settings', receivableReminders: 'Receivable reminders',
  email: 'Email', ai: 'AI assistant',
  webhooks: 'Webhooks', stripe: 'Stripe', provisioning: 'Provisioning', tokens: 'API tokens', memberTokens: 'Member tokens',
  export: 'Workspace export', audit: 'Audit history',
  managedWorkspaces: 'Managed workspaces',
  ownership: 'Ownership transfer', deletion: 'Delete workspace',
}, {
  settingsNav: 'Navegación de configuración del espacio de trabajo', settings: 'Configuración', backToWorkspace: 'Volver al espacio de trabajo',
  workspace: 'Espacio de trabajo', peopleAccess: 'Personas y acceso', money: 'Dinero',
  communications: 'Comunicaciones', integrationsAccess: 'Integraciones y acceso',
  dataAudit: 'Datos y auditoría', dangerZone: 'Zona de peligro', dangerNote: 'Acciones irreversibles, solo para propietarios.',
  general: 'General', currencies: 'Monedas', engagementStages: 'Etapas de compromiso', clientFields: 'Campos de cliente', intake: 'Admisión', replySources: 'Fuentes de respuesta',
  members: 'Miembros', invitations: 'Invitaciones', roles: 'Roles',
  transactionSettings: 'Configuración de transacciones', receivableReminders: 'Recordatorios de cuentas por cobrar',
  email: 'Correo electrónico', ai: 'Asistente de IA',
  webhooks: 'Webhooks', stripe: 'Stripe', provisioning: 'Aprovisionamiento', tokens: 'Tokens de API', memberTokens: 'Tokens de miembros',
  export: 'Exportación del espacio', audit: 'Historial de auditoría',
  managedWorkspaces: 'Espacios administrados',
  ownership: 'Transferencia de propiedad', deletion: 'Eliminar espacio de trabajo',
})

// Hub grouping lives in settings-catalog (HUB_GROUPS), shared with the
// landing. Hubs collapse to one entry each (Money, Communications, Export);
// personal tokens stays until its move to Account (later task), and
// managed-workspaces/danger entries stay reachable here until their own
// layouts land. Each entry links to its first visible section, so a user
// who can only see a hub alias never lands on a denied primary page.

const SECTION_ICONS: Record<string, LucideIcon> = {
  general: Settings, currencies: Coins, engagementStages: ListOrdered, clientFields: ScanText, intake: Inbox, replySources: ScanText,
  members: Users, invitations: MailPlus, roles: ShieldCheck,
  transactionSettings: ReceiptText, receivableReminders: ReceiptText, email: Mail, ai: Sparkles, webhooks: Webhook, stripe: ReceiptText, provisioning: Network,
  tokens: KeyRound, memberTokens: UserRound, export: Download, audit: History,
  managedWorkspaces: Building2, ownership: ArrowRightLeft, deletion: Trash2,
}

function SectionIcon({ sectionKey, size }: { sectionKey: string; size: 16 | 18 }) {
  const Icon = SECTION_ICONS[sectionKey]
  return Icon ? <Icon size={size} strokeWidth={2} aria-hidden="true" className="shrink-0" /> : null
}

const linkClass = (active: boolean, danger = false) =>
  cn(
    'flex min-h-11 items-center gap-2 rounded-md px-3 text-sm hover:bg-accent hover:text-accent-foreground focus-visible:outline-none',
    focusRingClass,
    danger && 'font-medium text-destructive hover:bg-destructive/10 hover:text-destructive',
    active && (danger ? 'bg-destructive/10 font-semibold text-destructive' : 'bg-accent font-semibold text-accent-foreground'),
  )

export function SettingsNav({ workspaceId, onSelect, variant = 'sidebar' }: { workspaceId: string; onSelect?: () => void; variant?: 'sidebar' | 'compact' }) {
  const labels = useLabels(LABELS)
  const shell = rootApi.useLoaderData()?.shell
  const pathname = useRouterState({ select: (state) => state.location.pathname })
  const current = shell?.currentWorkspace
  if (!current || String(current.id) !== workspaceId) return null

  const features = new Set(current.features)
  const facts: SettingsFacts = {
    permissions: new Set(current.permissions),
    hasFeature: (feature) => features.has(feature),
    role: current.role,
  }
  const base = `/workspaces/${workspaceId}`
  const settingsHref = `${base}/settings`
  const hrefOf = (section: Section) => section.to.replace('/workspaces/$workspaceId', base)

  const groups = HUB_GROUPS.map((group) => ({
    ...group,
    entries: group.entries
      // Danger group is owner-only, on top of each entry's own catalog
      // filter (deletion is role-gated; ownership transfer is
      // permission-gated). Pages still re-validate access.
      .map((hubEntry) => ({ hubEntry, target: firstVisibleSection(hubEntry, facts) }))
      .filter((navEntry) => (!group.danger || facts.role === 'owner') && navEntry.target !== undefined)
      .map((navEntry) => ({ ...navEntry, href: hrefOf(navEntry.target!), aliasHrefs: navEntry.hubEntry.aliases.map(hrefOf) })),
  })).filter((group) => group.entries.length > 0)

  // Longest matching href/alias wins so only one entry is current, and
  // detail pages (roles/$roleId, money hub tabs, mail authorities, file
  // export, managed-workspaces targets) keep their hub entry current.
  let activeHref: string | null = null
  for (const navEntry of groups.flatMap((group) => group.entries)) {
    for (const href of [navEntry.href, ...navEntry.aliasHrefs]) {
      if ((pathname === href || pathname.startsWith(`${href}/`)) && (!activeHref || href.length > activeHref.length)) {
        activeHref = navEntry.href
      }
    }
  }
  const renderGroups = () =>
    groups.map((group) => {
      const headingId = `settings-nav-${group.key}`
      const noteId = `${headingId}-note`
      return (
        <section
          key={group.key}
          aria-labelledby={headingId}
          aria-describedby={group.danger ? noteId : undefined}
          className={cn(navSectionClass, group.danger && 'mt-8 border-t-2 border-destructive pt-5')}
        >
          <h2 id={headingId} className={cn(navHeadingClass, group.danger && 'text-destructive')}>
            {group.danger && <TriangleAlert size={16} strokeWidth={2} aria-hidden="true" className="mr-1.5 inline-block align-middle" />}
            {labels[group.labelKey]}
          </h2>
          {group.danger && (
            <p id={noteId} className="mt-1 px-3 text-xs text-muted-foreground">{labels.dangerNote}</p>
          )}
          <ul aria-labelledby={headingId} className={cn('w-full list-none p-0', navListClass)}>
            {group.entries.map((navEntry) => (
              <li key={navEntry.hubEntry.section.key}>
                <Link
                  to={navEntry.target!.to}
                  params={{ workspaceId }}
                  activeOptions={{ exact: false }}
                  onClick={onSelect}
                  aria-current={navEntry.href === activeHref ? 'page' : undefined}
                  className={linkClass(navEntry.href === activeHref, Boolean(group.danger))}
                >
                  <SectionIcon sectionKey={navEntry.hubEntry.section.key} size={18} />
                  {labels[navEntry.hubEntry.labelKey]}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )
    })

  const backToWorkspace = (className?: string) => (
    <Link
      to="/workspaces/$workspaceId"
      params={{ workspaceId }}
      activeOptions={{ exact: true }}
      onClick={onSelect}
      className={cn(linkClass(false), 'font-medium', className)}
    >
      <ArrowLeft size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />{labels.backToWorkspace}
    </Link>
  )

  const overview = () => (
    <Link
      to="/workspaces/$workspaceId/settings"
      params={{ workspaceId }}
      activeOptions={{ exact: true }}
      onClick={onSelect}
      aria-current={pathname === settingsHref ? 'page' : undefined}
      className={linkClass(pathname === settingsHref)}
    >
      <Settings size={18} strokeWidth={2} aria-hidden="true" className="shrink-0" />{labels.settings}
    </Link>
  )

  // Compact (<lg) row above content: same links/active booleans, flat
  // (no group headings, so no duplicate heading ids with the sidebar
  // copy). aria-current stays sidebar-only — on mobile the drawer
  // aside is display:none until opened, and when open two visible
  // copies would duplicate aria-current; compact carries visual
  // active styling only.
  if (variant === 'compact') {
    return (
      <nav aria-label={labels.settingsNav}>
        <ul className="flex list-none gap-1 overflow-x-auto p-0">
          <li className="shrink-0">{backToWorkspace()}</li>
          <li>
            <Link
              to="/workspaces/$workspaceId/settings"
              params={{ workspaceId }}
              activeOptions={{ exact: true }}
              className={cn(linkClass(pathname === settingsHref), 'shrink-0 whitespace-nowrap')}
            >
              <Settings size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />{labels.settings}
            </Link>
          </li>
          {groups.flatMap((group) => group.entries.map((navEntry) => (
            <li key={navEntry.hubEntry.section.key}>
              <Link
                to={navEntry.target!.to}
                params={{ workspaceId }}
                activeOptions={{ exact: true }}
                className={cn(linkClass(navEntry.href === activeHref, Boolean(group.danger)), 'shrink-0 whitespace-nowrap')}
              >
                <SectionIcon sectionKey={navEntry.hubEntry.section.key} size={16} />
                {labels[navEntry.hubEntry.labelKey]}
              </Link>
            </li>
          )))}
        </ul>
      </nav>
    )
  }

  // Rendered inside the AppShell sidebar (/settings/** panel swap):
  // one nav, no second aside/details copy. The shell drawer is the
  // mobile surface.
  return (
    <nav aria-label={labels.settingsNav} className="p-3">
      {backToWorkspace('mb-1')}
      {overview()}
      {renderGroups()}
    </nav>
  )
}
