import { Link, getRouteApi, useLocation } from '@tanstack/react-router'
import { createLabels, useLabels } from '../lib/locale'
import { navHeadingClass, navListClass, navMenuLinkClass } from '../lib/table-classes'
import { ArrowLeft, Bell, Languages, LayoutGrid, Monitor, ShieldCheck } from 'lucide-react'
import { cn } from '../lib/utils'

const rootApi = getRouteApi('__root__')

const LABELS = createLabels({
  nav: 'Account', backToWorkspace: 'Back to workspace',
  overview: 'Overview',
  language: 'Language',
  security: 'Security',
  sessions: 'Sessions',
  notifications: 'Notifications',
}, {
  nav: 'Cuenta', backToWorkspace: 'Volver al espacio de trabajo',
  overview: 'Resumen',
  language: 'Idioma',
  security: 'Seguridad',
  sessions: 'Sesiones',
  notifications: 'Notificaciones',
})

// T7 slot: personal tokens page mounts at /account/tokens; add
// { to: '/account/tokens', key: 'tokens', exact: false } here (plus labels).
const NAV = [
  { to: '/account', key: 'overview', exact: true, icon: LayoutGrid },
  { to: '/account/language', key: 'language', exact: false, icon: Languages },
  { to: '/account/security', key: 'security', exact: false, icon: ShieldCheck },
  { to: '/account/sessions', key: 'sessions', exact: false, icon: Monitor },
  // Notifications stays top-level (/notifications, account-scoped feed);
  // linked as-is, it is not moved under this layout.
  { to: '/notifications', key: 'notifications', exact: false, icon: Bell },
]

export function AccountNav({ onSelect, variant = 'sidebar' }: { onSelect?: () => void; variant?: 'sidebar' | 'compact' }) {
  const labels = useLabels(LABELS)
  const pathname = useLocation({ select: (location) => location.pathname })
  const compact = variant === 'compact'
  const shell = rootApi.useLoaderData()?.shell
  const backHref = shell?.currentWorkspace ? `/workspaces/${shell.currentWorkspace.id}` : null
  const backLink = backHref ? (
    <Link
      to={backHref}
      activeOptions={{ exact: true }}
      onClick={onSelect}
      className={cn(navMenuLinkClass, 'mb-1 gap-2 font-medium', compact && 'shrink-0 whitespace-nowrap')}
    >
      <ArrowLeft size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />{labels.backToWorkspace}
    </Link>
  ) : null
  // Compact (<lg) row: same active booleans (overview exact), visual
  // active only — aria-current stays sidebar-only so an open mobile
  // drawer never shows two currents (see SettingsNav compact).
  return (
    <nav aria-label={labels.nav} className={compact ? undefined : 'p-3'}>
      {backLink}
      {!compact && <h2 className={navHeadingClass}>{labels.nav}</h2>}
      <ul className={compact ? 'flex list-none gap-1 overflow-x-auto p-0' : cn('w-full list-none p-0', navListClass)}>
        {NAV.map((item) => {
          const active = item.exact
            ? pathname === item.to
            : pathname === item.to || pathname.startsWith(`${item.to}/`)
          return (
            <li key={item.to}>
              <Link
                to={item.to}
                activeOptions={{ exact: item.exact }}
                onClick={onSelect}
                aria-current={!compact && active ? 'page' : undefined}
                className={cn(navMenuLinkClass, 'gap-2', compact && 'shrink-0 whitespace-nowrap', active && 'bg-accent font-semibold text-accent-foreground')}
              >
                <item.icon size={compact ? 16 : 18} strokeWidth={2} aria-hidden="true" className="shrink-0" />
                {labels[item.key]}
              </Link>
            </li>
          )
        })}
      </ul>
    </nav>
  )
}
