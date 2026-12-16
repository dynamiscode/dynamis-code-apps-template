import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { useLocation, useMatch } from '@tanstack/react-router'
import { buttonVariants } from './ui/button'
import type { ShellContext, ShellWorkspace } from '../server/private-ui-types'
import { AssistantPanel } from './AssistantPanel'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    skip: 'Skip to content', menu: 'Menu', closeMenu: 'Close menu', workspaceNav: 'Workspace navigation',
    accountNav: 'Account navigation', account: 'Account', workspace: 'Workspace', home: 'Home',
    members: 'Members & invitations', settings: 'Settings', audit: 'Audit history', export: 'Export',
    notifications: 'Notifications', language: 'Language settings', security: 'Security', sessions: 'Sessions',
    switchWorkspace: 'Switch workspace', signOut: 'Sign out', breadcrumb: 'Breadcrumb',
    catalog: 'Catalog', clients: 'Clients', engagements: 'Engagements', actionQueue: 'Action queue', files: 'Files',
    scheduling: 'Scheduling', transactions: 'Transactions', webhooks: 'Webhooks', tokens: 'API tokens',
    provisioning: 'Provisioning (SCIM)', invitations: 'Invitations', roles: 'Roles', role: 'Role', newRole: 'New role', general: 'General',
    email: 'Email', currencies: 'Currencies', intake: 'Intake', managed: 'Managed workspaces',
    askAI: 'Ask AI',
  },
  es: {
    skip: 'Saltar al contenido', menu: 'Menú', closeMenu: 'Cerrar menú', workspaceNav: 'Navegación del espacio de trabajo',
    accountNav: 'Navegación de la cuenta', account: 'Cuenta', workspace: 'Espacio de trabajo', home: 'Inicio',
    members: 'Miembros e invitaciones', settings: 'Configuración', audit: 'Historial de auditoría', export: 'Exportar',
    notifications: 'Notificaciones', language: 'Configuración de idioma', security: 'Seguridad', sessions: 'Sesiones',
    switchWorkspace: 'Cambiar espacio de trabajo', signOut: 'Cerrar sesión', breadcrumb: 'Ruta de navegación',
    catalog: 'Catálogo', clients: 'Clientes', engagements: 'Compromisos', actionQueue: 'Cola de acciones', files: 'Archivos',
    scheduling: 'Programación', transactions: 'Transacciones', webhooks: 'Webhooks', tokens: 'Tokens de API',
    provisioning: 'Aprovisionamiento (SCIM)', invitations: 'Invitaciones', roles: 'Roles', role: 'Rol', newRole: 'Nuevo rol', general: 'General',
    email: 'Correo electrónico', currencies: 'Monedas', intake: 'Admisión', managed: 'Espacios gestionados',
    askAI: 'Preguntar a IA',
  },
}

const SEGMENT_LABEL: Record<string, string> = {
  settings: 'settings', members: 'members', audit: 'audit', export: 'export', account: 'account',
  notifications: 'notifications', language: 'language', security: 'security', sessions: 'sessions',
  catalog: 'catalog', clients: 'clients', engagements: 'engagements', files: 'files',
  scheduling: 'scheduling', transactions: 'transactions', webhooks: 'webhooks', tokens: 'tokens',
  provisioning: 'provisioning', invitations: 'invitations', roles: 'roles', general: 'general',
  email: 'email', currencies: 'currencies', intake: 'intake', managed: 'managed', 'managed-workspaces': 'managed',
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return '?'
  return parts.slice(0, 2).map((p) => p[0]!.toUpperCase()).join('')
}

function workspacePath(id: number, suffix = ''): string {
  return `/workspaces/${id}${suffix}`
}

/** Button-triggered menu: Escape/outside close restores focus to the trigger; arrows move between items. */
function Menu({ buttonLabel, children, alignEnd = false }: { buttonLabel: ReactNode; children: ReactNode; alignEnd?: boolean }) {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!open) return
    const onPointer = (event: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false)
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false)
        buttonRef.current?.focus()
      }
    }
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('pointerdown', onPointer)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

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
          className={`absolute z-40 mt-2 w-64 max-w-[90vw] rounded-md border border-border bg-surface p-2 text-foreground shadow-lg [&_a]:flex [&_a]:min-h-11 [&_a]:items-center [&_a]:rounded-md [&_a]:px-3 [&_a:hover]:bg-muted [&_button]:min-h-11 [&_button]:w-full [&_button]:rounded-md [&_button]:px-3 [&_button]:text-left [&_button:hover]:bg-muted ${alignEnd ? 'right-0' : 'left-0'}`}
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

function NavLink({ href, active, children }: { href: string; active: boolean; children: ReactNode }) {
  return (
    <li>
      <a href={href} aria-current={active ? 'page' : undefined} className={`flex min-h-11 items-center rounded-md px-3 hover:bg-muted ${active ? 'bg-muted font-semibold' : ''}`}>
        {children}
      </a>
    </li>
  )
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
              <a className="block! [overflow-wrap:anywhere]" href={crumb.href}>{crumb.label}</a>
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
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const toggleRef = useRef<HTMLButtonElement>(null)
  const current: ShellWorkspace | null = shell.currentWorkspace
  const permissions = new Set(current?.permissions ?? [])
  const can = (permission: string) => permissions.has(permission)
  const features = new Set(current?.features ?? [])
  const displayName = shell.user.displayName.trim() || shell.user.email
  const [assistantByWorkspace, setAssistantByWorkspace] = useState<Record<string, { open: boolean; conversationId: string | null; draft: string }>>({})
  const assistantToggleRef = useRef<HTMLButtonElement>(null)
  const assistantKey = current ? String(current.id) : ''
  const assistantState = assistantKey ? assistantByWorkspace[assistantKey] ?? { open: false, conversationId: null, draft: '' } : { open: false, conversationId: null, draft: '' }
  const updateAssistant = useCallback((patch: Partial<{ open: boolean; conversationId: string | null; draft: string }>) => {
    if (!assistantKey) return
    setAssistantByWorkspace((previous) => {
      const existing = previous[assistantKey] ?? { open: false, conversationId: null, draft: '' }
      return { ...previous, [assistantKey]: { ...existing, ...patch } }
    })
  }, [assistantKey])
  const closeAssistant = useCallback(() => {
    updateAssistant({ open: false })
    assistantToggleRef.current?.focus()
  }, [updateAssistant])
  useEffect(() => {
    if (typeof window === 'undefined') return
    const conversation = new URLSearchParams(window.location.search).get('assistantConversation')
    if (conversation) updateAssistant({ open: true, conversationId: conversation })
  }, [updateAssistant])

  const workspaceLinks = current
    ? [
        { href: workspacePath(current.id), label: labels.home!, visible: can('workspace:read') },
        { href: workspacePath(current.id, '/clients'), label: labels.clients!, visible: features.has('clients') && can('clients:read') },
        { href: workspacePath(current.id, '/engagements'), label: labels.engagements!, visible: features.has('clients') && can('engagements:read') },
        { href: workspacePath(current.id, '/files'), label: labels.files!, visible: features.has('files') && (can('files:read') || can('files:create')) },
        { href: workspacePath(current.id, '/catalog'), label: labels.catalog!, visible: features.has('catalog') && (can('catalog_entries:read') || (can('catalog_entries:create') && can('prices:create') && can('currencies:read'))) },
        { href: workspacePath(current.id, '/transactions'), label: labels.transactions!, visible: features.has('transactions') && (can('transactions:read') || can('transactions:create')) },
        { href: workspacePath(current.id, '/scheduling'), label: labels.scheduling!, visible: features.has('catalog') && (can('scheduling_resources:read') || can('scheduling_resources:create') || can('working_hours:update') || (can('scheduling_resources:update') && can('members:read'))) },
        { href: workspacePath(current.id, '/settings/members'), label: labels.members!, visible: can('members:read') },
        { href: workspacePath(current.id, '/settings'), label: labels.settings!, visible: can('workspace:read') },
        { href: workspacePath(current.id, '/settings/audit'), label: labels.audit!, visible: can('audit:read') },
        { href: workspacePath(current.id, '/settings/export'), label: labels.export!, visible: can('workspace:export') },
      ].filter((link) => link.visible)
    : []

  const accountLinks = [
    { href: '/account', label: labels.account! },
    { href: '/notifications', label: labels.notifications! },
    { href: '/account/language', label: labels.language! },
    { href: '/account/security', label: labels.security! },
    { href: '/account/sessions', label: labels.sessions! },
  ]

  const closeSidebarOnEscape = (event: React.KeyboardEvent) => {
    if (event.key === 'Escape' && sidebarOpen) {
      setSidebarOpen(false)
      toggleRef.current?.focus()
    }
  }

  return (
    <div className="min-h-screen bg-muted text-foreground" onKeyDown={closeSidebarOnEscape}>
      <a href="#main-content" className={buttonVariants({ size: 'sm', className: 'skip-link' })}>
        {labels.skip}
      </a>
      <header className="sticky top-0 z-30 flex min-h-16 items-center justify-between bg-surface px-3 text-foreground shadow-sm">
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
                  <a
                    role="menuitem"
                    href={`/?workspaceId=${workspace.id}`}
                    aria-current={workspace.id === current.id ? 'true' : undefined}
                  >
                    <span>
                      <strong>{workspace.name}</strong>{' '}
                      <span className="opacity-70">{workspace.role}</span>
                    </span>
                  </a>
                </li>
              ))}
            </Menu>
          ) : current ? (
            <a className={buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11 max-w-[55vw] justify-start truncate text-base font-bold' })} href={workspacePath(current.id)}>
              {current.name}
            </a>
          ) : null}
        </div>
        <div className="flex items-center justify-end">
          {current && features.has('ai') ? (
            <button
              ref={assistantToggleRef}
              type="button"
              className={buttonVariants({ variant: 'ghost', size: 'sm' })}
              aria-expanded={assistantState.open}
              aria-controls="assistant-panel"
              aria-label={labels.askAI}
              onClick={() => {
                if (assistantState.open) closeAssistant()
                else updateAssistant({ open: true })
              }}
            >
              {labels.askAI}
            </button>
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
            {accountLinks.map((link) => (
              <li key={link.href}>
                <a role="menuitem" href={link.href} aria-current={pathname === link.href ? 'page' : undefined}>
                  {link.label}
                </a>
              </li>
            ))}
            {csrf ? <li><form action="/account/sessions" method="post"><input type="hidden" name="csrf" value={csrf} /><button role="menuitem" type="submit">{labels.signOut}</button></form></li> : null}
          </Menu>
        </div>
      </header>

      <div className="flex items-start">
        <aside
          id="app-sidebar"
          className={`${sidebarOpen ? 'block' : 'hidden'} fixed inset-y-0 left-0 z-40 w-72 max-w-[85vw] overflow-y-auto bg-surface pt-16 text-foreground shadow-lg lg:sticky lg:top-16 lg:pt-3 lg:z-0 lg:block lg:h-[calc(100vh-4rem)] lg:w-64 lg:shrink-0 lg:shadow-none`}
        >
          <nav aria-label={labels.workspaceNav} className="p-3">
            <ul className="w-full list-none p-0">
              <li className="px-3 py-2 text-sm font-semibold text-foreground">{labels.workspace}</li>
              {workspaceLinks.map((link) => (
                <NavLink key={link.href} href={link.href} active={pathname === link.href || (link.label === labels.settings && pathname.startsWith(`${link.href}/`) && !workspaceLinks.some((other) => other.label !== labels.settings && pathname.startsWith(other.href)))}>
                  {link.label}
                </NavLink>
              ))}
            </ul>
          </nav>
          <nav aria-label={labels.accountNav} className="p-3 pt-0">
            <ul className="w-full list-none p-0">
              <li className="px-3 py-2 text-sm font-semibold text-foreground">{labels.account}</li>
              {accountLinks.map((link) => (
                <NavLink key={link.href} href={link.href} active={pathname === link.href}>
                  {link.label}
                </NavLink>
              ))}
            </ul>
          </nav>
        </aside>
        {sidebarOpen ? (
          <button
            type="button"
            aria-label={labels.closeMenu}
            className="fixed inset-0 z-30 bg-black/40 lg:hidden"
            onClick={() => {
              setSidebarOpen(false)
              toggleRef.current?.focus()
            }}
          />
        ) : null}

        <div className="min-w-0 flex-1 px-3 py-2 sm:px-5">
          <Breadcrumbs shell={shell} labels={labels} pathname={pathname} />
          <main id="main-content" tabIndex={-1} className="mx-auto w-full max-w-5xl py-4 outline-none">
            {children}
          </main>
        </div>
        {current && features.has('ai') ? (
          <AssistantPanel
            workspaceId={Number(current.id)}
            csrf={csrf}
            locale={locale}
            open={assistantState.open}
            conversationId={assistantState.conversationId}
            draft={assistantState.draft}
            onConversationChange={(conversationId) => updateAssistant({ conversationId })}
            onDraftChange={(draft) => updateAssistant({ draft })}
            onClose={closeAssistant}
          />
        ) : null}
      </div>
    </div>
  )
}
