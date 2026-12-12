import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, useLocation, useMatch, useMatchRoute, useNavigate } from '@tanstack/react-router'
import { useIsMutating } from '@tanstack/react-query'
import { buttonVariants } from './ui/button'
import { cn } from '../lib/utils'
import { createLabels, type Locale } from '../lib/locale'
import type { ShellContext, ShellWorkspace } from '../server/private-ui-types'

const LABELS = createLabels({
    skip: 'Skip to content', menu: 'Menu', closeMenu: 'Close menu', workspaceNav: 'Workspace navigation',
    accountNav: 'Account navigation', account: 'Account', workspace: 'Workspace', home: 'Home',
    members: 'Members & invitations', settings: 'Settings', audit: 'Audit history', export: 'Export',
    notifications: 'Notifications', language: 'Language settings', security: 'Security', sessions: 'Sessions',
    switchWorkspace: 'Switch workspace', signOut: 'Sign out', breadcrumb: 'Breadcrumb', busy: 'Working…',
    catalog: 'Items', clients: 'Clients', engagements: 'Engagements', actionQueue: 'Action queue', files: 'Files',
    scheduling: 'Scheduling', transactions: 'Transactions', webhooks: 'Webhooks', tokens: 'API tokens',
    provisioning: 'Provisioning (SCIM)', invitations: 'Invitations', roles: 'Roles', role: 'Role', newRole: 'New role', general: 'General',
    email: 'Email', currencies: 'Currencies', intake: 'Intake', managed: 'Managed workspaces',
    navShortcuts: 'Workspace navigation keyboard shortcuts',
  }, {
    skip: 'Saltar al contenido', menu: 'Menú', closeMenu: 'Cerrar menú', workspaceNav: 'Navegación del espacio de trabajo',
    accountNav: 'Navegación de la cuenta', account: 'Cuenta', workspace: 'Espacio de trabajo', home: 'Inicio',
    members: 'Miembros e invitaciones', settings: 'Configuración', audit: 'Historial de auditoría', export: 'Exportar',
    notifications: 'Notificaciones', language: 'Configuración de idioma', security: 'Seguridad', sessions: 'Sesiones',
    switchWorkspace: 'Cambiar espacio de trabajo', signOut: 'Cerrar sesión', breadcrumb: 'Ruta de navegación', busy: 'Trabajando…',
    catalog: 'Elementos', clients: 'Clientes', engagements: 'Compromisos', actionQueue: 'Cola de acciones', files: 'Archivos',
    scheduling: 'Programación', transactions: 'Transacciones', webhooks: 'Webhooks', tokens: 'Tokens de API',
    provisioning: 'Aprovisionamiento (SCIM)', invitations: 'Invitaciones', roles: 'Roles', role: 'Rol', newRole: 'Nuevo rol', general: 'General',
    email: 'Correo electrónico', currencies: 'Monedas', intake: 'Admisión', managed: 'Espacios gestionados',
    navShortcuts: 'Atajos de teclado de navegación del espacio de trabajo',
  })

// Segment -> label key, derived from the en label keys (URL segments are
// single lowercase words); `managed-workspaces` is the only alias.
const SEGMENT_LABEL: Record<string, string> = {
  ...Object.fromEntries(Object.keys(LABELS.en).filter((key) => /^[a-z]+$/.test(key)).map((key) => [key, key])),
  'managed-workspaces': 'managed',
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return '?'
  return parts.slice(0, 2).map((p) => p[0]!.toUpperCase()).join('')
}

function workspacePath(id: number, suffix = ''): string {
  return `/workspaces/${id}${suffix}`
}

/**
 * Active-link test shared by workspace and account nav.
 * `exactRoot`: pathname must equal href (fuzzy would mark the root section
 * active on every subpage). `excludeSiblings`: settings precedence — active
 * on an exact match, or under href/ only when no sibling href prefixes the
 * pathname; useMatchRoute fuzzy matching cannot express that precedence.
 * Otherwise `link.matches()` supplies the per-link fuzzy route match.
 */
function isLinkActive(
  link: { href: string; matches: () => boolean },
  pathname: string,
  { exactRoot = false, excludeSiblings }: { exactRoot?: boolean; excludeSiblings?: readonly { href: string }[] } = {},
): boolean {
  if (exactRoot) return pathname === link.href
  if (excludeSiblings) {
    return pathname === link.href || (pathname.startsWith(`${link.href}/`) && !excludeSiblings.some((sibling) => pathname.startsWith(sibling.href)))
  }
  return link.matches()
}

/**
 * Dismissal for disclosure widgets. `outside` (pointerdown outside rootRef)
 * closes without focus restore; Escape and the returned `dismiss`/`onKeyDown`
 * handlers close and restore focus to `restoreRef`. Per-widget key handling
 * (menu arrows, sidebar-local Escape scope) stays at the call site.
 */
function useDismiss({
  open,
  onClose,
  rootRef,
  restoreRef,
  outside = false,
  documentEscape = false,
}: {
  open: boolean
  onClose: () => void
  rootRef?: { readonly current: HTMLElement | null }
  restoreRef?: { readonly current: HTMLElement | null }
  outside?: boolean
  documentEscape?: boolean
}) {
  const dismiss = useCallback(() => {
    onClose()
    restoreRef?.current?.focus()
  }, [onClose, restoreRef])

  useEffect(() => {
    if (!open || (!outside && !documentEscape)) return
    const onPointer = (event: PointerEvent) => {
      if (rootRef?.current && !rootRef.current.contains(event.target as Node)) onClose()
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') dismiss()
    }
    if (outside) document.addEventListener('pointerdown', onPointer)
    if (documentEscape) document.addEventListener('keydown', onKey)
    return () => {
      if (outside) document.removeEventListener('pointerdown', onPointer)
      if (documentEscape) document.removeEventListener('keydown', onKey)
    }
  }, [open, outside, documentEscape, onClose, rootRef, dismiss])

  const onKeyDown = (event: React.KeyboardEvent) => {
    if (event.key === 'Escape' && open) dismiss()
  }
  return { dismiss, onKeyDown }
}

/** Button-triggered menu: Escape/outside close restores focus to the trigger; arrows move between items. */
function Menu({ buttonLabel, children, alignEnd = false }: { buttonLabel: ReactNode; children: ReactNode; alignEnd?: boolean }) {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const closeMenu = useCallback(() => setOpen(false), [])
  useDismiss({ open, onClose: closeMenu, rootRef, restoreRef: buttonRef, outside: true, documentEscape: true })

  const onItemKeyDown = (event: React.KeyboardEvent) => {
    const items = [...(rootRef.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])]
    const index = items.indexOf(document.activeElement as HTMLElement)
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      const next = event.key === 'ArrowDown' ? Math.min(index + 1, items.length - 1) : Math.max(index - 1, 0)
      items[next < 0 ? 0 : next]?.focus()
    } else if (event.key === 'Home') {
      event.preventDefault()
      items[0]?.focus()
    } else if (event.key === 'End') {
      event.preventDefault()
      items[items.length - 1]?.focus()
    }
  }

  return (
    <div ref={rootRef} className="relative" onKeyDown={onItemKeyDown}>
      <button
        ref={buttonRef}
        type="button"
        className={buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11' })}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        {buttonLabel}
      </button>
      {open ? (
        <ul
          role="menu"
          className={cn('absolute z-40 mt-2 w-64 max-w-[90vw] rounded-md border border-input bg-background p-2 shadow-lg [&_a]:flex [&_a]:min-h-11 [&_a]:items-center [&_a]:rounded-md [&_a]:px-3 [&_a:hover]:bg-accent [&_a:hover]:text-accent-foreground [&_button]:min-h-11 [&_button]:w-full [&_button]:rounded-md [&_button]:px-3 [&_button]:text-left [&_button:hover]:bg-accent [&_button:hover]:text-accent-foreground', alignEnd ? 'right-0' : 'left-0')}
          onClick={(event) => {
            if ((event.target as HTMLElement).closest('a')) setOpen(false)
          }}
        >
          {children}
        </ul>
      ) : null}
    </div>
  )
}

function NavLink({ href, active, onClick, shortcut, children }: { href: string; active: boolean; onClick?: () => void; shortcut?: number; children: ReactNode }) {
  return (
    <li>
      <Link
        to={href}
        onClick={onClick}
        aria-current={active ? 'page' : undefined}
        aria-keyshortcuts={shortcut ? `Alt+${shortcut}` : undefined}
        title={shortcut ? `Alt+${shortcut}: ${children}` : undefined}
        className={cn('flex min-h-11 items-center rounded-md px-3 hover:bg-accent hover:text-accent-foreground', active && 'bg-accent font-semibold text-accent-foreground')}
      >
        {children}
      </Link>
    </li>
  )
}

function NavList({ links, variant, onSelect, shortcuts = false }: { links: readonly { href: string; label: string; active?: boolean }[]; variant: 'menu' | 'noscript' | 'sidebar'; onSelect?: () => void; shortcuts?: boolean }) {
  return <>{links.map((link, index) => variant === 'menu'
    ? <li key={link.href}><Link role="menuitem" to={link.href} aria-current={link.active ? 'page' : undefined}>{link.label}</Link></li>
    : variant === 'noscript'
      ? <li key={link.href}><a href={link.href}>{link.label}</a></li>
      : <NavLink key={link.href} href={link.href} onClick={onSelect} active={Boolean(link.active)} shortcut={shortcuts && index < 5 ? index + 1 : undefined}>{link.label}</NavLink>)}</>
}
function Breadcrumbs({ shell, labels, pathname }: { shell: ShellContext; labels: Record<string, string>; pathname: string }) {
  const roleMatch = useMatch({ from: '/workspaces/$workspaceId/settings/roles/$roleId', shouldThrow: false })
  const current = shell.currentWorkspace
  const crumbs: { label: string; href?: string }[] = []
  if (current) crumbs.push({ label: current.name, href: workspacePath(current.id) })
  else crumbs.push({ label: labels.home!, href: '/' })
  const segments = pathname.split('/').filter(Boolean)
  // Drop leading "workspaces/{id}" — the workspace crumb already names it.
  const rest = segments[0] === 'workspaces' ? segments.slice(2) : segments
  let href = segments[0] === 'workspaces' ? workspacePath(Number(segments[1])) : ''
  rest.forEach((segment, i) => {
    href = `${href}/${segment}`
    const key = segment === 'actions' && rest[0] === 'engagements' && i === 1 ? 'actionQueue' : SEGMENT_LABEL[segment]
    const isRoleDetail = i === 2 && rest[0] === 'settings' && rest[1] === 'roles'
    const roleName = roleMatch?.loaderData?.status === 'ok' ? roleMatch.loaderData.context.role?.name : undefined
    const label = isRoleDetail
      ? (segment === 'new' ? labels.newRole : roleName || labels.role)
      : (key ? labels[key] : undefined) ?? segment.replace(/-/g, ' ').replace(/^\w/, (c) => c.toUpperCase())
    crumbs.push({ label: label!, href: i === rest.length - 1 ? undefined : href })
  })
  return (
    <nav aria-label={labels.breadcrumb} className="max-w-full py-1 text-sm">
      <ol className="flex flex-wrap gap-x-2 whitespace-normal!">
        {crumbs.map((crumb, i) => (
          <li key={`${crumb.label}-${i}`} className="flex max-w-full min-w-0 items-start gap-2">
            {i > 0 && <span aria-hidden="true">/</span>}
            {crumb.href && i < crumbs.length - 1 ? (
              <Link className="block! [overflow-wrap:anywhere]" to={crumb.href}>{crumb.label}</Link>
            ) : (
              <span className="block! [overflow-wrap:anywhere]" aria-current={i === crumbs.length - 1 ? 'page' : undefined}>{crumb.label}</span>
            )}
          </li>
        ))}
      </ol>
    </nav>
  )
}

export function AppShell({ shell, csrf, children }: { shell: ShellContext; csrf: string | null; children: ReactNode }) {
  const locale: Locale = shell.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const pathname = useLocation({ select: (location) => location.pathname })
  const matchRoute = useMatchRoute()
  const mutating = useIsMutating()
  const navigate = useNavigate()
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const toggleRef = useRef<HTMLButtonElement>(null)
  const current: ShellWorkspace | null = shell.currentWorkspace
  const permissions = new Set(current?.permissions ?? [])
  const can = (permission: string) => permissions.has(permission)
  const features = new Set(current?.features ?? [])
  const displayName = shell.user.displayName.trim() || shell.user.email

  const visibleWorkspaceLinks = current
    ? [
        { to: '/workspaces/$workspaceId' as const, label: labels.home!, visible: can('workspace:read') },
        { to: '/workspaces/$workspaceId/clients' as const, label: labels.clients!, visible: features.has('clients') && can('clients:read') },
        { to: '/workspaces/$workspaceId/engagements' as const, label: labels.engagements!, visible: features.has('clients') && can('engagements:read') },
        { to: '/workspaces/$workspaceId/files' as const, label: labels.files!, visible: features.has('files') && (can('files:read') || can('files:create')) },
        { to: '/workspaces/$workspaceId/catalog' as const, label: labels.catalog!, visible: features.has('catalog') && (can('catalog_entries:read') || (can('catalog_entries:create') && can('prices:create') && can('currencies:read'))) },
        { to: '/workspaces/$workspaceId/transactions' as const, label: labels.transactions!, visible: features.has('transactions') && (can('transactions:read') || can('transactions:create')) },
        { to: '/workspaces/$workspaceId/scheduling' as const, label: labels.scheduling!, visible: features.has('catalog') && (can('scheduling_resources:read') || can('scheduling_resources:create') || can('working_hours:update') || (can('scheduling_resources:update') && can('members:read'))) },
        { to: '/workspaces/$workspaceId/settings/members' as const, label: labels.members!, visible: can('members:read') },
        { to: '/workspaces/$workspaceId/settings' as const, label: labels.settings!, visible: can('workspace:read') },
        { to: '/workspaces/$workspaceId/settings/audit' as const, label: labels.audit!, visible: can('audit:read') },
        { to: '/workspaces/$workspaceId/settings/export' as const, label: labels.export!, visible: can('workspace:export') },
        // href is derived from the typed `to` template below (single source).
      ].filter((link) => link.visible).map((link) => ({ ...link, href: link.to.replace('$workspaceId', String(current.id)) }))
    : []
  const workspaceId = current ? String(current.id) : ''
  const workspaceLinks = visibleWorkspaceLinks.map((link) => ({
    ...link,
    // Root links match exactly (fuzzy would mark Home on every subpage);
    // section links match fuzzily so subpages keep their section active.
    // Settings keeps the manual rule (exact, or under /settings/ unless a sibling link matches): useMatchRoute fuzzy matching cannot express that precedence.
    active: isLinkActive(
      { href: link.href, matches: () => Boolean(matchRoute({ to: link.to, params: { workspaceId }, includeSearch: false, caseSensitive: true })) },
      pathname,
      link.to === '/workspaces/$workspaceId'
        ? { exactRoot: true }
        : link.to === '/workspaces/$workspaceId/settings'
          ? { excludeSiblings: visibleWorkspaceLinks.filter((other) => other.to !== link.to) }
          : {},
    ),
  }))

  // Alt+1..5 pilot: first five visible workspace links only. event.code (not
  // key) so macOS Option+digit glyphs still match; ignored while typing or
  // with Ctrl/Cmd/Shift held.
  const shortcutHrefs = workspaceLinks.slice(0, 5).map((link) => link.href).join(',')
  useEffect(() => {
    const hrefs = shortcutHrefs ? shortcutHrefs.split(',') : []
    if (hrefs.length === 0) return
    const onKey = (event: KeyboardEvent) => {
      if (!event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || event.repeat) return
      const match = /^Digit([1-5])$/.exec(event.code)
      if (!match) return
      const target = event.target instanceof HTMLElement ? event.target : null
      if (target?.isContentEditable || target?.closest('input, textarea, select, [contenteditable]')) return
      if (target?.closest('[role="dialog"], [role="menu"]')) return
      const href = hrefs[Number(match[1]) - 1]
      if (!href) return
      event.preventDefault()
      setSidebarOpen(false)
      void navigate({ to: href })
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [shortcutHrefs, navigate])

  const accountLinks = [
    { to: '/account' as const, label: labels.account! },
    { to: '/notifications' as const, label: labels.notifications! },
    { to: '/account/language' as const, label: labels.language! },
    { to: '/account/security' as const, label: labels.security! },
    { to: '/account/sessions' as const, label: labels.sessions! },
  ].map((link) => ({
    ...link,
    href: link.to.replace('$workspaceId', workspaceId),
    // /account root matches exactly; fuzzy would duplicate aria-current
    // with /account/* links on every account subpage.
    active: isLinkActive(
      { href: link.to, matches: () => Boolean(matchRoute({ to: link.to, includeSearch: false, caseSensitive: true })) },
      pathname,
      link.to === '/account' ? { exactRoot: true } : {},
    ),
  }))

  const closeSidebar = useCallback(() => setSidebarOpen(false), [])
  const sidebarDismiss = useDismiss({ open: sidebarOpen, onClose: closeSidebar, restoreRef: toggleRef })

  return (
    <div className="min-h-screen bg-muted text-foreground" onKeyDown={sidebarDismiss.onKeyDown}>
      <a href="#main-content" className={buttonVariants({ size: 'sm', className: 'skip-link' })}>
        {labels.skip}
      </a>
      <header className="sticky top-0 z-30 flex min-h-16 items-center justify-between bg-background px-3 shadow-sm">
        <div className="flex min-w-0 items-center gap-1">
          <button
            ref={toggleRef}
            type="button"
            className={buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11 lg:hidden' })}
            aria-expanded={sidebarOpen}
            aria-controls="app-sidebar"
            aria-label={sidebarOpen ? labels.closeMenu : labels.menu}
            onClick={() => setSidebarOpen((v) => !v)}
          >
            <span aria-hidden="true">☰</span>
          </button>
          {current && shell.workspaces.length > 1 ? (
            <Menu buttonLabel={<>{current.name} <span aria-hidden="true">▾</span></>}>
              <li className="px-3 py-2 text-sm font-semibold text-foreground">{labels.switchWorkspace}</li>
              {shell.workspaces.map((workspace) => (
                <li key={workspace.id}>
                  <Link
                    role="menuitem"
                    to="/"
                    search={{ workspaceId: String(workspace.id) }}
                    aria-current={workspace.id === current.id ? 'true' : undefined}
                  >
                    <span>
                      <strong>{workspace.name}</strong>{' '}
                      <span className="opacity-70">{workspace.role}</span>
                    </span>
                  </Link>
                </li>
              ))}
            </Menu>
          ) : current ? (
            <Link className={buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11 max-w-[55vw] justify-start truncate text-base font-bold' })} to="/workspaces/$workspaceId" params={{ workspaceId: String(current.id) }}>
              {current.name}
            </Link>
          ) : null}
        </div>
        <div className="flex items-center justify-end">
          {mutating > 0 ? (
            <span role="status" className="mr-2 inline-flex items-center">
              <span aria-hidden="true" className="h-2 w-2 animate-pulse rounded-full bg-primary" />
              <span className="sr-only">{labels.busy}</span>
            </span>
          ) : null}
          <Menu
            alignEnd
            buttonLabel={
              <>
                <span aria-hidden="true" className="inline-flex">
                  <span className="grid h-8 w-8 place-items-center rounded-full bg-primary text-sm font-semibold text-primary-foreground">
                    {initials(displayName)}
                  </span>
                </span>
                <span className="sr-only">{labels.account}: {displayName}</span>
              </>
            }
          >
            <li className="px-3 py-2 text-sm font-semibold text-foreground">
              {displayName}
              <span className="block text-xs font-normal normal-case opacity-70">{shell.user.email}</span>
            </li>
            <NavList links={accountLinks} variant="menu" />
            {csrf ? <li><form action="/account/sessions" method="post"><input type="hidden" name="csrf" value={csrf} /><button role="menuitem" type="submit">{labels.signOut}</button></form></li> : null}
          </Menu>
        </div>
      </header>
      <noscript>
        <nav aria-label={labels.workspaceNav}><ul><NavList links={workspaceLinks} variant="noscript" /></ul></nav>
        <nav aria-label={labels.accountNav}><ul><NavList links={accountLinks} variant="noscript" /></ul>{csrf ? <form action="/account/sessions" method="post"><input type="hidden" name="csrf" value={csrf} /><button type="submit">{labels.signOut}</button></form> : null}</nav>

      </noscript>

      <div className="flex items-start">
        <aside
          id="app-sidebar"
          className={cn(sidebarOpen ? 'block' : 'hidden', 'fixed inset-y-0 left-0 z-40 w-72 max-w-[85vw] overflow-y-auto bg-background pt-16 shadow-lg lg:sticky lg:top-16 lg:pt-3 lg:z-0 lg:block lg:h-[calc(100vh-4rem)] lg:w-64 lg:shrink-0 lg:shadow-none')}
        >
          <nav aria-label={labels.workspaceNav} className="p-3">
            <ul className="w-full list-none p-0">
              <li className="px-3 py-2 text-sm font-semibold text-foreground">{labels.workspace}</li>
              <NavList links={workspaceLinks} variant="sidebar" shortcuts onSelect={() => setSidebarOpen(false)} />
            </ul>
          </nav>
          <nav aria-label={labels.accountNav} className="p-3 pt-0">
            <ul className="w-full list-none p-0">
              <li className="px-3 py-2 text-sm font-semibold text-foreground">{labels.account}</li>
              <NavList links={accountLinks} variant="sidebar" onSelect={() => setSidebarOpen(false)} />
            </ul>
          </nav>
        </aside>
        {sidebarOpen ? (
          <button
            type="button"
            aria-label={labels.closeMenu}
            className="fixed inset-0 z-30 bg-black/40 lg:hidden"
            onClick={sidebarDismiss.dismiss}
          />
        ) : null}

        <div className="min-w-0 flex-1 px-3 py-2 sm:px-5">
          <Breadcrumbs shell={shell} labels={labels} pathname={pathname} />
          <main id="main-content" tabIndex={-1} className="mx-auto w-full max-w-5xl py-4 outline-none">
            {children}
          </main>
        </div>
      </div>
    </div>
  )
}
