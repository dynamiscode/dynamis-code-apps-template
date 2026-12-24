import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, useLocation, useMatch, useMatchRoute, useNavigate, useRouterState } from '@tanstack/react-router'
import { useIsMutating } from '@tanstack/react-query'
import { useShortcut } from '@ui-sdk/react/shortcuts'
import { buttonVariants } from './ui/button'
import { cn } from '../lib/utils'
import { createLabels, type Locale } from '../lib/locale'
import { focusRingClass } from './ui/class-names'
import { navDividerClass, navHeadingClass, navListClass, navSectionClass } from '../lib/table-classes'
import { ArrowLeftRight, Bell, Briefcase, Calendar, ChevronRight, Folder, House, Languages, LogOut, MessagesSquare, Monitor, Settings, ShieldCheck, Sparkles, Tag, User, Users, type LucideIcon } from 'lucide-react'
import { AccountNav } from './AccountNav'
import { CommandPalette } from './CommandPalette'
import { HelpMenu } from './HelpMenu'
import { Menu, type MenuItemDef } from './ui/menu'
import { TopbarLanguageMenu, TopbarThemeMenu } from './TopbarControls'
import { BrandMark } from './BrandMark'
import { SettingsNav } from './SettingsNav'
import { settingsPageForPath, settingsScopeForPath } from '../settings/facts'
import { ShortcutsHelp } from './ShortcutsHelp'
import { AssistantPanel } from './AssistantPanel'
import { assistantDraftFor, assistantDraftKey, safeConversationsReturnHref, withAssistantDraft } from '../lib/assistant-drafts'
import { AssistantLauncherContext } from '../lib/assistant-launcher'
import {
  ASSISTANT_PANEL_WIDTH_EVENT,
  ASSISTANT_PANEL_WIDTH_DEFAULT,
  readAssistantPanelWidth,
} from '../lib/assistant-panel-width'
import {
  appendAssistantReference,
  assistantReferencesFor,
  newAssistantReferenceKey,
  withAssistantReferences,
  type AssistantReferenceDraft,
  type AssistantReferenceInput,
} from '../lib/assistant-references'
import type { ShellContext, ShellWorkspace } from '../server/private-ui-types'
import { signOutCurrentSession } from '../server/sessions'

const LABELS = createLabels({
    skip: 'Skip to content', menu: 'Menu', closeMenu: 'Close menu', workspaceNav: 'Workspace navigation',
    accountNav: 'Account navigation', account: 'Account', workspace: 'Workspace', home: 'Home',
    overview: 'Overview', work: 'Work', business: 'Business', configure: 'Configure',
    members: 'Members & invitations', settings: 'Settings', audit: 'Audit history', export: 'Export',
    notifications: 'Notifications', language: 'Language settings', security: 'Security', sessions: 'Sessions',
    switchWorkspace: 'Switch workspace', allWorkspaces: 'All workspaces', signOut: 'Sign out', breadcrumb: 'Breadcrumb', busy: 'Working…',
    catalog: 'Catalog', clients: 'Clients', engagements: 'Engagements', actionQueue: 'Action queue', reviewCases: 'Review cases', files: 'Files',
    scheduling: 'Scheduling', transactions: 'Transactions', financeAccounts: 'Accounts', cards: 'Cards', financialPosition: 'Financial position', cashClosing: 'Cash closing', comparison: 'Comparison', obligations: 'Obligations', reports: 'Reports', receivables: 'Receivables', debts: 'Debts', payables: 'Payables', suppliers: 'Suppliers', webhooks: 'Webhooks', tokens: 'API tokens',
    provisioning: 'Provisioning (SCIM)', invitations: 'Invitations', roles: 'Roles', role: 'Role', newRole: 'New role', new: 'New', general: 'General',
    email: 'Email', currencies: 'Currencies', intake: 'Intake', managed: 'Managed workspaces',
    askAI: 'Ask AI', ai: 'AI preferences', conversations: 'Conversations',
  }, {
    skip: 'Saltar al contenido', menu: 'Menú', closeMenu: 'Cerrar menú', workspaceNav: 'Navegación del espacio de trabajo',
    accountNav: 'Navegación de la cuenta', account: 'Cuenta', workspace: 'Espacio de trabajo', home: 'Inicio',
    overview: 'Resumen', work: 'Trabajo', business: 'Negocios', configure: 'Configuración',
    members: 'Miembros e invitaciones', settings: 'Configuración', audit: 'Historial de auditoría', export: 'Exportar',
    notifications: 'Notificaciones', language: 'Configuración de idioma', security: 'Seguridad', sessions: 'Sesiones',
    switchWorkspace: 'Cambiar espacio de trabajo', allWorkspaces: 'Todos los espacios', signOut: 'Cerrar sesión', breadcrumb: 'Ruta de navegación', busy: 'Trabajando…',
    catalog: 'Catálogo', clients: 'Clientes', engagements: 'Compromisos', actionQueue: 'Cola de acciones', reviewCases: 'Casos de revisión', files: 'Archivos',
    scheduling: 'Programación', transactions: 'Transacciones', financeAccounts: 'Cuentas', cards: 'Tarjetas', financialPosition: 'Situación financiera', cashClosing: 'Cierre de caja', comparison: 'Comparación', obligations: 'Obligaciones', reports: 'Informes', receivables: 'Cuentas por cobrar', debts: 'Deudas', payables: 'Cuentas por pagar', suppliers: 'Proveedores', webhooks: 'Webhooks', tokens: 'Tokens de API',
    provisioning: 'Aprovisionamiento (SCIM)', invitations: 'Invitaciones', roles: 'Roles', role: 'Rol', newRole: 'Nuevo rol', new: 'Nuevo', general: 'General',
    email: 'Correo electrónico', currencies: 'Monedas', intake: 'Admisión', managed: 'Espacios gestionados',
    askAI: 'Preguntar a IA', ai: 'Preferencias de IA', conversations: 'Conversaciones',
  })

// Segment -> label key, derived from the en label keys (URL segments are
// single lowercase words); `managed-workspaces` is the only alias.
const SEGMENT_LABEL: Record<string, string> = {
  ...Object.fromEntries(Object.keys(LABELS.en).filter((key) => /^[a-z]+$/.test(key)).map((key) => [key, key])),
  'managed-workspaces': 'managed',
  'review-cases': 'reviewCases',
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
 * active on every subpage). Otherwise `link.matches()` supplies the
 * per-link fuzzy route match. No remaining workspace sibling href prefixes
 * another link's pathname (settings subpages are reached via the settings
 * subnav, not sibling sidebar links), so plain fuzzy + exact-root needs
 * no precedence rule and yields at most one active sidebar link.
 */
function isLinkActive(
  link: { href: string; matches: () => boolean },
  pathname: string,
  { exactRoot = false }: { exactRoot?: boolean } = {},
): boolean {
  if (exactRoot) return pathname === link.href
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

function NavLink({ href, active, exact, onClick, shortcut, icon: Icon, children }: { href: string; active: boolean; exact?: boolean; onClick?: () => void; shortcut?: number; icon?: LucideIcon; children: ReactNode }) {
  return (
    <li>
      <Link
        to={href}
        activeOptions={{ exact: Boolean(exact) }}
        onClick={onClick}
        aria-current={active ? 'page' : undefined}
        aria-keyshortcuts={shortcut ? `Alt+${shortcut}` : undefined}
        className={cn('flex min-h-11 items-center gap-2 rounded-md px-3 hover:bg-accent hover:text-accent-foreground', active && 'bg-accent font-semibold text-accent-foreground shadow-[inset_2px_0_0_var(--color-primary)]')}
      >
        {Icon ? <Icon size={18} strokeWidth={2} aria-hidden="true" className="shrink-0" /> : null}{children}
      </Link>
    </li>
  )
}

function NavList({ links, onSelect }: { links: readonly { href: string; label: string; active?: boolean; exact?: boolean; shortcut?: number; icon?: LucideIcon }[]; onSelect?: () => void }) {
  return <>{links.map((link) => <NavLink key={link.href} href={link.href} exact={link.exact} onClick={onSelect} active={Boolean(link.active)} shortcut={link.shortcut} icon={link.icon}>{link.label}</NavLink>)}</>
}
function Breadcrumbs({ shell, labels, pathname }: { shell: ShellContext; labels: Record<string, string>; pathname: string }) {
  const roleMatch = useMatch({ from: '/workspaces/$workspaceId/settings/roles/$roleId', shouldThrow: false })
  const locale = shell.user.locale === 'es' ? 'es' : 'en'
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
    const settingsLabel = rest[0] === 'settings' && i >= 1
      ? (settingsPageForPath(href)?.label[locale] ?? settingsScopeForPath(href)?.label[locale])
      : undefined
    const label = isRoleDetail
      ? (segment === 'new' ? labels.newRole : roleName || labels.role)
      : settingsLabel ?? (key ? labels[key] : undefined) ?? segment.replace(/-/g, ' ').replace(/^\w/, (c) => c.toUpperCase())
    crumbs.push({ label: label!, href: i === rest.length - 1 ? undefined : href })
  })
  return (
    <nav aria-label={labels.breadcrumb} className="mb-2 max-w-full text-sm">
      <ol className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
        {crumbs.map((crumb, i) => (
          <li key={`${crumb.label}-${i}`} className="flex min-w-0 items-center gap-1.5">
            {i > 0 && <ChevronRight size={12} strokeWidth={2} aria-hidden="true" className="shrink-0 text-muted-foreground/50" />}
            {crumb.href && i < crumbs.length - 1 ? (
              <Link
                className={cn('block max-w-56 truncate rounded-sm px-1 py-0.5 text-muted-foreground underline-offset-4 hover:text-foreground hover:underline', focusRingClass)}
                activeOptions={{ exact: true }}
                to={crumb.href}
              >{crumb.label}</Link>
            ) : (
              <span className="block max-w-56 truncate px-1 py-0.5 font-medium text-foreground" aria-current={i === crumbs.length - 1 ? 'page' : undefined}>{crumb.label}</span>
            )}
          </li>
        ))}
      </ol>
    </nav>
  )
}

type AssistantWorkspaceState = {
  open: boolean
  conversationId: string | null
  drafts: Record<string, string>
  references: Record<string, AssistantReferenceDraft[]>
  focusReferenceKey: string | null
}
const emptyAssistantState: AssistantWorkspaceState = {
  open: false, conversationId: null, drafts: {}, references: {}, focusReferenceKey: null,
}
// The router may remount the shell during route-data revalidation. Keep the
// open panel, active conversation, drafts, and reference chips in tab memory
// so in-app navigation never closes or clears the assistant.
let assistantStateCache: Record<string, AssistantWorkspaceState> = {}

export function AppShell({ shell, csrf, children }: { shell: ShellContext; csrf: string | null; children: ReactNode }) {
  const locale: Locale = shell.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const pathname = useLocation({ select: (location) => location.pathname })
  const searchStr = useRouterState({ select: (state) => state.location.searchStr })
  const wideContent = /^\/workspaces\/[^/]+\/(?:clients|engagements|files|catalog|transactions|scheduling)\/?$/.test(pathname)
  const matchRoute = useMatchRoute()
  const mutating = useIsMutating()
  const navigate = useNavigate()
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const toggleRef = useRef<HTMLButtonElement>(null)
  const current: ShellWorkspace | null = shell.currentWorkspace
  const permissions = new Set(current?.permissions ?? [])
  const can = (permission: string) => permissions.has(permission)
  const canReadReports = can('finance_accounts:read') || (can('payables:read') && can('suppliers:read') && can('currencies:read') && can('expense_categories:read')) || (can('inventory:read') && can('catalog_entries:read') && can('prices:read') && can('currencies:read'))
  const features = new Set(current?.features ?? [])
  const displayName = shell.user.displayName.trim() || shell.user.email

  const visibleWorkspaceLinks = current
    ? [
        { to: '/workspaces/$workspaceId' as const, label: labels.home!, icon: House, group: 0, visible: can('workspace:read') },
        { to: '/workspaces/$workspaceId/conversations' as const, label: labels.conversations!, icon: MessagesSquare, group: 0, visible: features.has('ai') },
        { to: '/workspaces/$workspaceId/clients' as const, label: labels.clients!, icon: Users, group: 1, visible: features.has('clients') && can('clients:read') },
        { to: '/workspaces/$workspaceId/engagements' as const, label: labels.engagements!, icon: Briefcase, group: 1, visible: features.has('clients') && can('engagements:read') },
        { to: '/workspaces/$workspaceId/review-cases' as const, label: labels.reviewCases!, icon: Briefcase, group: 1, visible: features.has('clients') && can('review_cases:read') },
        { to: '/workspaces/$workspaceId/files' as const, label: labels.files!, icon: Folder, group: 1, visible: features.has('files') && (can('files:read') || can('files:create')) },
        { to: '/workspaces/$workspaceId/catalog' as const, label: labels.catalog!, icon: Tag, group: 2, visible: features.has('catalog') && (can('catalog_entries:read') || (can('catalog_entries:create') && can('prices:create') && can('currencies:read'))) },
        { to: '/workspaces/$workspaceId/transactions' as const, label: labels.transactions!, icon: ArrowLeftRight, group: 2, visible: features.has('transactions') && (can('transactions:read') || can('transactions:create')) },
        { to: '/workspaces/$workspaceId/scheduling' as const, label: labels.scheduling!, icon: Calendar, group: 2, visible: features.has('catalog') && (can('scheduling_resources:read') || can('scheduling_resources:create') || can('working_hours:update') || (can('scheduling_resources:update') && can('members:read'))) },
        { to: '/workspaces/$workspaceId/settings' as const, label: labels.settings!, icon: Settings, group: 3, visible: can('workspace:read') || can('workspace:export') || can('members:read') || can('audit:read') || can('exports:create') },
        // href is derived from the typed `to` template below (single source).
      ].filter((link) => link.visible).map((link) => ({ ...link, href: link.to.replace('$workspaceId', String(current.id)) }))
    : []
  const workspaceId = current ? String(current.id) : ''
  const workspaceLinks = visibleWorkspaceLinks.map((link, index) => ({
    ...link,
    exact: link.to === '/workspaces/$workspaceId',
    shortcut: index < 5 ? index + 1 : undefined,
    // Root links match exactly (fuzzy would mark Home on every subpage);
    // section links match fuzzily so subpages keep their section active.
    // Settings fuzzy now covers every /settings/** subpage (incl. members,
    // audit, export, managed-workspaces, danger zone) with no sibling
    // sidebar link nested under it to double-activate.
    active: isLinkActive(
      { href: link.href, matches: () => Boolean(matchRoute({ to: link.to, params: { workspaceId }, includeSearch: false, caseSensitive: true })) },
      pathname,
      link.to === '/workspaces/$workspaceId' ? { exactRoot: true } : {},
    ),
  }))

  // Alt+1..5 pilot: first five visible workspace links only. event.code (not
  // key) so macOS Option+digit glyphs still match; ignored while typing or
  // with Ctrl/Cmd/Shift held.
  // SDK-029/SDK-039 evaluation: kept hand-rolled. SDK useShortcut matches
  // Digit codes equivalently, but adoption needs five fixed registrations
  // for this dynamic first-five href list, and SDK page shortcuts pause
  // only under a modal — AppShell menus are now SDK layers (SDK-038) but
  // a Menu is a non-modal popup, so the [role="menu"] guard below still
  // has no verified useShortcut equivalent. Revisit if the SDK pauses
  // page shortcuts inside Menu or a harness proves it does.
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

  // P14 help/search keys: '?' opens the
  // shortcuts dialog, '/' focuses the first search field on the page.
  // SDK-029: adopted useShortcut. Its guards reproduce the old hand-rolled
  // ones — plain keys blocked while typing, repeat/composing ignored —
  // and page shortcuts pause while a blocking layer (the shortcuts Dialog
  // itself) is open, replacing the old `dialog[open]` check, which never
  // matched SDK Dialogs. `when` preserves the off-while-open short-circuit.
  // Delta: SDK preventDefaults '/' even when no search field exists.
  // Plain same-origin <a> links keep the shell, active
  // assistant conversation, draft and reference chips by navigating client-side.
  useEffect(() => {
    const onClick = (event: MouseEvent) => {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
      const anchor = event.target instanceof Element ? event.target.closest('a[href]') : null
      if (!(anchor instanceof HTMLAnchorElement)) return
      if (anchor.target || anchor.hasAttribute('download') || anchor.getAttribute('rel') === 'external') return
      const raw = anchor.getAttribute('href') ?? ''
      if (raw === '' || raw.startsWith('#') || raw.startsWith('mailto:') || raw.startsWith('tel:')) return
      let url: URL
      try { url = new URL(raw, window.location.href) } catch { return }
      if (url.origin !== window.location.origin) return
      if (url.pathname.startsWith('/_internal/') || /\/(?:download|stream)$/.test(url.pathname) || /\/(?:login|logout|auth|oauth)(?:\/|$)/.test(url.pathname)) return
      if (url.pathname === window.location.pathname && url.search === window.location.search && url.hash === '') return
      event.preventDefault()
      void navigate({ href: `${url.pathname}${url.search}${url.hash}` })
    }
    document.addEventListener('click', onClick)
    return () => document.removeEventListener('click', onClick)
  }, [navigate])
  // Route GET search/filter forms through the router so the shell (and open assistant panel) stays mounted.
  useEffect(() => {
    const onSubmit = (event: SubmitEvent) => {
      if (event.defaultPrevented) return
      const form = event.target instanceof HTMLFormElement ? event.target : null
      if (!form) return
      if ((form.getAttribute('method') ?? 'get').toLowerCase() !== 'get') return
      if (form.target && form.target !== '_self') return
      const rawAction = form.getAttribute('action') || window.location.href
      let url: URL
      try { url = new URL(rawAction, window.location.href) } catch { return }
      if (url.origin !== window.location.origin) return
      if (url.pathname.startsWith('/_internal/') || /\/(?:download|stream)$/.test(url.pathname) || /\/(?:login|logout|auth|oauth)(?:\/|$)/.test(url.pathname)) return
      const data = new FormData(form)
      const params = new URLSearchParams()
      for (const [key, value] of data.entries()) {
        if (typeof value === 'string') params.append(key, value)
      }
      event.preventDefault()
      setSidebarOpen(false)
      const query = params.toString()
      void navigate({ href: `${url.pathname}${query ? `?${query}` : ''}${url.hash}` })
    }
    document.addEventListener('submit', onSubmit)
    return () => document.removeEventListener('submit', onSubmit)
  }, [navigate])
  const [assistantByWorkspace, setAssistantByWorkspace] = useState<Record<string, AssistantWorkspaceState>>(() => assistantStateCache)
  useEffect(() => { assistantStateCache = assistantByWorkspace }, [assistantByWorkspace])
  const [assistantWidth, setAssistantWidth] = useState(ASSISTANT_PANEL_WIDTH_DEFAULT)
  const assistantToggleRef = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const sync = () => setAssistantWidth(readAssistantPanelWidth(window.innerWidth))
    const onWidth = (event: Event) => {
      const detail = (event as CustomEvent<number>).detail
      if (typeof detail === 'number') setAssistantWidth(detail)
    }
    sync()
    window.addEventListener('resize', sync)
    window.addEventListener(ASSISTANT_PANEL_WIDTH_EVENT, onWidth)
    return () => {
      window.removeEventListener('resize', sync)
      window.removeEventListener(ASSISTANT_PANEL_WIDTH_EVENT, onWidth)
    }
  }, [])
  const assistantWorkspaceKey = current ? String(current.id) : ''
  const assistantState = assistantWorkspaceKey
    ? assistantByWorkspace[assistantWorkspaceKey] ?? emptyAssistantState
    : emptyAssistantState
  const updateAssistant = useCallback((patch: Partial<AssistantWorkspaceState>) => {
    if (!assistantWorkspaceKey) return
    setAssistantByWorkspace((previous) => {
      const existing = previous[assistantWorkspaceKey] ?? emptyAssistantState
      return { ...previous, [assistantWorkspaceKey]: { ...existing, ...patch } }
    })
  }, [assistantWorkspaceKey])
  const updateAssistantDraft = useCallback((conversationId: string | null, draft: string) => {
    if (!assistantWorkspaceKey) return
    setAssistantByWorkspace((previous) => {
      const existing = previous[assistantWorkspaceKey] ?? emptyAssistantState
      return {
        ...previous,
        [assistantWorkspaceKey]: {
          ...existing,
          drafts: withAssistantDraft(existing.drafts, conversationId, draft),
        },
      }
    })
  }, [assistantWorkspaceKey])
  const updateAssistantReferences = useCallback((conversationId: string | null, references: AssistantReferenceDraft[]) => {
    if (!assistantWorkspaceKey) return
    setAssistantByWorkspace((previous) => {
      const existing = previous[assistantWorkspaceKey] ?? emptyAssistantState
      return {
        ...previous,
        [assistantWorkspaceKey]: {
          ...existing,
          references: withAssistantReferences(existing.references, conversationId, references),
        },
      }
    })
  }, [assistantWorkspaceKey])
  const openWithReference = useCallback((reference: AssistantReferenceInput, label: string, summary?: string) => {
    if (!assistantWorkspaceKey) return
    const key = newAssistantReferenceKey()
    const draft: AssistantReferenceDraft = {
      key, kind: reference.kind, type: reference.type,
      id: reference.id, query: reference.query,
      label, summary, available: null,
    }
    const conversationId = assistantState.conversationId
    const referenceSlot = assistantDraftKey(conversationId)
    setAssistantByWorkspace((previous) => {
      const existing = previous[assistantWorkspaceKey] ?? emptyAssistantState
      const current = existing.references[referenceSlot] ?? []
      return {
        ...previous,
        [assistantWorkspaceKey]: {
          ...existing,
          open: true,
          focusReferenceKey: key,
          references: withAssistantReferences(
            existing.references, conversationId, appendAssistantReference(current, draft),
          ),
        },
      }
    })
  }, [assistantWorkspaceKey, assistantState.conversationId])
  const closeAssistant = useCallback(() => {
    updateAssistant({ open: false })
    assistantToggleRef.current?.focus()
  }, [updateAssistant])
  useEffect(() => {
    if (!assistantWorkspaceKey) return
    const params = new URLSearchParams(searchStr)
    const conversation = params.get('assistantConversation')
    if (!conversation) return
    updateAssistant({ open: true, conversationId: conversation })
  }, [assistantWorkspaceKey, searchStr, updateAssistant])
  const assistantReturnHref = current
    ? safeConversationsReturnHref(current.id, new URLSearchParams(searchStr).get('assistantReturn'))
    : undefined
  const [shortcutsOpen, setShortcutsOpen] = useState(false)
  useShortcut('?', () => setShortcutsOpen(true), { when: () => !shortcutsOpen })
  useShortcut('/', () => {
    const search = Array.from(document.querySelectorAll<HTMLInputElement>('input[type="search"]'))
      .find((input) => !input.disabled && input.getClientRects().length > 0)
    search?.focus()
  }, { when: () => !shortcutsOpen })

  const accountLinks = [
    { to: '/account' as const, label: labels.account!, icon: User },
    { to: '/account/ai' as const, label: labels.ai!, icon: Sparkles },
    { to: '/notifications' as const, label: labels.notifications!, icon: Bell },
    { to: '/account/language' as const, label: labels.language!, icon: Languages },
    { to: '/account/security' as const, label: labels.security!, icon: ShieldCheck },
    { to: '/account/sessions' as const, label: labels.sessions!, icon: Monitor },
  ].map((link) => ({
    ...link,
    exact: link.to === '/account',
    href: link.to.replace('$workspaceId', workspaceId),
    // /account root matches exactly; fuzzy would duplicate aria-current
    // with /account/* links on every account subpage.
    active: isLinkActive(
      { href: link.to, matches: () => Boolean(matchRoute({ to: link.to, includeSearch: false, caseSensitive: true })) },
      pathname,
      link.to === '/account' ? { exactRoot: true } : {},
    ),
  }))

  // Sidebar groups (P2): visibility filtering stays per link above;
  // empty groups drop their heading.
  const sidebarGroups = [
    { heading: labels.overview!, group: 0 },
    { heading: labels.work!, group: 1 },
    { heading: labels.business!, group: 2 },
    { heading: labels.configure!, group: 3 },
  ].map((group) => ({ ...group, links: workspaceLinks.filter((link) => link.group === group.group) })).filter((group) => group.links.length > 0 || (group.group === 2 && current && features.has('finance') && (canReadReports || can('finance_accounts:create') || can('suppliers:create'))))

  // Panel swap (P1): /settings/** shows SettingsNav, /account/** the
  // account subnav — never both panels, so each visible nav context
  // keeps exactly one aria-current. verify-email keeps the workspace
  // panel (one-shot flow, no persistent account nav).
  const settingsWorkspaceId = /^\/workspaces\/([^/]+)\/settings(?:\/|$)/.exec(pathname)?.[1]
  const inSettings = Boolean(current && settingsWorkspaceId === String(current.id) && !/\/managed-workspaces(?:\/|$)/.test(pathname))
  const inAccount = (pathname === '/account' || pathname.startsWith('/account/')) && !pathname.startsWith('/account/verify-email')

  const closeSidebar = useCallback(() => setSidebarOpen(false), [])
  const sidebarDismiss = useDismiss({ open: sidebarOpen, onClose: closeSidebar, restoreRef: toggleRef, documentEscape: true })

  return (
    <AssistantLauncherContext.Provider
      value={{ available: Boolean(current && features.has('ai')), openWithReference }}
    >
    <div className="min-h-screen bg-muted text-foreground" onKeyDown={sidebarDismiss.onKeyDown}>
      <a href="#main-content" className={buttonVariants({ size: 'sm', className: 'skip-link' })}>
        {labels.skip}
      </a>
      <header className="relative z-30 flex min-h-14 flex-wrap items-center justify-between bg-background px-3 shadow-sm sm:sticky sm:top-0">
        <div className="flex w-full min-w-0 items-center gap-1 sm:w-auto">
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
          <span className="hidden sm:inline-flex"><BrandMark className="text-primary" /></span>
          {current && (shell.workspaces.length > 1 || shell.multiWorkspaceEnabled) ? (
            <Menu
              trigger={<><span className="min-w-0 truncate">{current.name}</span> <span aria-hidden="true">▾</span></>}
              triggerClassName="min-w-0 shrink"
              items={[{
                type: 'group',
                label: labels.switchWorkspace,
                items: shell.workspaces.map((workspace) => ({
                  value: String(workspace.id),
                  label: <span><strong>{workspace.name}</strong>{' '}<span className="text-muted-foreground">{workspace.role}</span></span>,
                  current: workspace.id === current.id,
                  render: <Link to="/workspaces/$workspaceId" params={{ workspaceId: String(workspace.id) }} />,
                })),
              }, ...(shell.multiWorkspaceEnabled ? [
                { type: 'separator' as const },
                {
                  value: 'all-workspaces',
                  label: labels.allWorkspaces,
                  render: <Link to="/" />,
                },
              ] : [])]}
            />
          ) : current ? (
            <Link className={buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11 min-w-0 max-w-full shrink justify-start text-base font-bold' })} to="/workspaces/$workspaceId" params={{ workspaceId: String(current.id) }}>
              <span className="truncate">{current.name}</span>
            </Link>
          ) : null}
        </div>
        <div className="flex w-full shrink-0 items-center justify-end sm:w-auto">
          {mutating > 0 ? (
            <span role="status" className="mr-2 inline-flex items-center">
              <span aria-hidden="true" className="h-2 w-2 animate-pulse rounded-full bg-primary" />
              <span className="sr-only">{labels.busy}</span>
            </span>
          ) : null}
          {current && features.has('ai') ? (
            <button
              ref={assistantToggleRef}
              type="button"
              className={buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11' })}
              aria-expanded={assistantState.open}
              aria-controls="assistant-panel"
              aria-label={labels.askAI}
              onClick={() => {
                if (assistantState.open) closeAssistant()
                else updateAssistant({ open: true })
              }}
            >
              <Sparkles size={16} strokeWidth={2} aria-hidden="true" />
              <span className="hidden sm:inline">{labels.askAI}</span>
            </button>
          ) : null}
          <TopbarThemeMenu csrf={csrf} displayName={shell.user.displayName} timezone={shell.user.timezone} savedLocale={shell.user.locale} savedTheme={shell.user.theme} locale={locale} />
          <TopbarLanguageMenu csrf={csrf} displayName={shell.user.displayName} timezone={shell.user.timezone} savedLocale={shell.user.locale} savedTheme={shell.user.theme} locale={locale} />
          <CommandPalette destinations={[...workspaceLinks, ...accountLinks]} locale={locale} />
          <HelpMenu locale={locale} onOpenShortcuts={() => setShortcutsOpen(true)} />
          <Menu
            align="end"
            triggerClassName="min-w-0 shrink"
            trigger={
              <>
                <span aria-hidden="true" className="inline-flex">
                  <span className="grid h-8 w-8 place-items-center rounded-full bg-primary text-sm font-semibold text-primary-foreground">
                    {initials(displayName)}
                  </span>
                </span>
                <span className="sr-only">{labels.account}: {displayName}</span>
              </>
            }
            items={[
              {
                type: 'group',
                label: (
                  <>
                    {displayName}
                    <span className="block text-xs font-normal normal-case text-muted-foreground">{shell.user.email}</span>
                  </>
                ),
                items: accountLinks.map((link) => ({
                  value: link.href,
                  label: link.label,
                  icon: <link.icon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />,
                  current: link.active,
                  render: <Link to={link.href} activeOptions={{ exact: Boolean(link.exact) }} />,
                })),
              },
              ...(csrf ? [{
                value: 'sign-out',
                label: labels.signOut,
                icon: <LogOut size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />,
                onSelect: () => { void signOutCurrentSession({ data: { csrf } }).then((result) => { if (result.ok) window.location.assign('/login') }) },
              }] satisfies MenuItemDef[] : []),
            ]}
          />
        </div>
      </header>

      <div
        className={cn('flex items-start', current && features.has('ai') && assistantState.open && 'assistant-main-frame')}
        style={current && features.has('ai') && assistantState.open ? { ['--assistant-panel-width' as string]: `${assistantWidth}px` } : undefined}
      >
        <aside
          id="app-sidebar"
          className={cn(sidebarOpen ? 'block' : 'hidden', 'fixed inset-y-0 left-0 z-40 w-64 max-w-(--max-width-overlay) overflow-y-auto bg-background pt-14 shadow-pop lg:sticky lg:top-(--topbar-h) lg:pt-3 lg:z-0 lg:block lg:h-[calc(100dvh-var(--topbar-h))] lg:shrink-0 lg:shadow-none')}
        >
          {inSettings ? (
            <SettingsNav workspaceId={workspaceId} onSelect={closeSidebar} />
          ) : inAccount ? (
            <AccountNav onSelect={closeSidebar} />
          ) : (
            <nav aria-label={labels.workspaceNav} className="p-3">
              {sidebarGroups.map((group) => (
                <div key={group.heading} className={cn(navSectionClass, navDividerClass)}>
                  <h2 className={navHeadingClass}>{group.heading}</h2>
                  <ul className={cn('w-full list-none p-0', navListClass)}>
                    <NavList links={group.links} onSelect={closeSidebar} />
                    {group.group === 2 && current && features.has('finance') && (can('finance_accounts:read') || can('finance_accounts:create')) && <NavLink href={`/workspaces/${current.id}/finance/accounts`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/accounts`)} icon={ArrowLeftRight}>{labels.financeAccounts}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && ['owner', 'admin'].includes(current.role) && can('finance_accounts:read') && <NavLink href={`/workspaces/${current.id}/finance/cards`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/cards`)} icon={ArrowLeftRight}>{labels.cards}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && can('finance_accounts:read') && <NavLink href={`/workspaces/${current.id}/finance/position`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/position`)} icon={ArrowLeftRight}>{labels.financialPosition}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && can('finance_accounts:read') && <NavLink href={`/workspaces/${current.id}/finance/closing`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/closing`)} icon={ArrowLeftRight}>{labels.cashClosing}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && can('finance_accounts:read') && <NavLink href={`/workspaces/${current.id}/finance/comparison`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/comparison`)} icon={ArrowLeftRight}>{labels.comparison}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && can('finance_accounts:read') && <NavLink href={`/workspaces/${current.id}/finance/obligations`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/obligations`)} icon={ArrowLeftRight}>{labels.obligations}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && canReadReports && <NavLink href={`/workspaces/${current.id}/finance/reports`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/reports`)} icon={ArrowLeftRight}>{labels.reports}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && can('finance_accounts:read') && <NavLink href={`/workspaces/${current.id}/finance/receivables`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/receivables`)} icon={ArrowLeftRight}>{labels.receivables}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && can('finance_accounts:read') && <NavLink href={`/workspaces/${current.id}/finance/debts`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/debts`)} icon={ArrowLeftRight}>{labels.debts}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && can('payables:read') && <NavLink href={`/workspaces/${current.id}/finance/payables`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/payables`)} icon={ArrowLeftRight}>{labels.payables}</NavLink>}
                    {group.group === 2 && current && features.has('finance') && (can('suppliers:read') || can('suppliers:create')) && <NavLink href={`/workspaces/${current.id}/finance/suppliers`} onClick={closeSidebar} active={pathname.startsWith(`/workspaces/${current.id}/finance/suppliers`)} icon={Users}>{labels.suppliers}</NavLink>}
                  </ul>
                </div>
              ))}
            </nav>
          )}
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
          <main id="main-content" tabIndex={-1} className={cn('w-full py-4 outline-none', wideContent ? 'px-1 lg:px-2' : 'mx-auto max-w-5xl')}>
            {children}
          </main>
        </div>
        {current && features.has('ai') ? (
          <AssistantPanel
            key={assistantWorkspaceKey}
            workspaceId={Number(current.id)}
            csrf={csrf}
            open={assistantState.open}
            conversationId={assistantState.conversationId}
            draft={assistantDraftFor(assistantState.drafts, assistantState.conversationId)}
            references={assistantReferencesFor(assistantState.references, assistantState.conversationId)}
            focusReferenceKey={assistantState.focusReferenceKey}
            conversationsHref={assistantReturnHref}
            canReviewProviders={current.role === 'owner'}
            onConversationChange={(conversationId) => updateAssistant({ conversationId })}
            onDraftChange={(draft) => updateAssistantDraft(assistantState.conversationId, draft)}
            onReferencesChange={(references) => updateAssistantReferences(assistantState.conversationId, references)}
            onClose={closeAssistant}
          />
        ) : null}
      </div>
      <ShortcutsHelp open={shortcutsOpen} onClose={() => setShortcutsOpen(false)} locale={locale} />
    </div>
    </AssistantLauncherContext.Provider>
  )
}
