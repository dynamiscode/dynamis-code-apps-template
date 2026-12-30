import { defineSettingsPage } from '../../../../settings/types'
import { RoleAssignments } from '../../../../components/RoleAssignments'
import { Alert } from '../../../../components/ui/alert'
import { Select } from '../../../../components/ui/select'
import { Badge } from '../../../../components/ui/badge'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useRef, useState } from 'react'
import { ArrowDown, ArrowUp, ChevronsUpDown } from 'lucide-react'
import { createFileRoute, Link, redirect } from '@tanstack/react-router'
import { RoutePending, TableRouteError, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { withCommonLabels, useLocale, formatDateMedium } from '../../../../lib/locale'
import { z } from 'zod'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFilter,
  type PaginationState,
  type SortingState,
} from '@tanstack/react-table'
import {headingPageClass, headingSectionClass, textLinkClass, MUTED_TEXT, pageStackClass, memberTableClass, stackedLabelClass, stickyTableHeadClass, tableDensityCellsClass, tableDensityClass, useTableDensity} from '../../../../lib/table-classes'
import { PageHeader } from '../../../../components/PageHeader'
import { panelVariants } from '../../../../components/ui/panel'
import { HiddenInputs } from '../../../../lib/search-hidden-inputs'
import { EmptyState } from '../../../../lib/empty-state'
import { useServerTable, type ServerTableFeatures } from '../../../../lib/server-table'
import { pageRecoveryHref, usePageRecovery } from '../../../../lib/table-helpers'
import {
  changeWorkspaceMemberRole,
  removeWorkspaceMember,
  workspaceMembersOptions,
  type WorkspaceMembersQuery,
} from '../../../../server/workspace-members'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../../server/list-views'
import type { WorkspaceMember } from '../../../../server/private-ui-types'
import { ListViewSwitcher } from '../../../../components/ListViewSwitcher'
import { ServerColumnSelector, useSyncedListColumns, visibleColumnPrefs } from '../../../../components/ColumnSelector'
import { FilterPanel } from '../../../../components/FilterPanel'
import { FilterCondition, FilterAddCondition, FilterActions } from '../../../../components/FilterCondition'
import { NativeSelectField, NumberField, showProblem, submitMutation, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'


const LABELS = withCommonLabels({
    title: 'Members',
    subtitle: 'People with access to this workspace.',
    home: 'Go home',
    denied: 'Members are not available.',
    deniedBody: 'You do not have permission to view members of this workspace.',
    roleHelp:
      'Owners and admins have full workspace access. Other members receive access from assigned roles. Only the owner can transfer ownership.',
    search: 'Search members',
    searchPlaceholder: 'Email or role',
    roleFilter: 'Role',
    allRoles: 'All roles',
    owner: 'Owner',
    admin: 'Admin',
    member: 'Member',
    viewer: 'Viewer',
    email: 'Email',
    role: 'Role',
    joined: 'Joined',
    actions: 'Actions',
    countOne: '1 member',
    countOther: '{count} members',
    none: 'No members match these filters.',
    empty: 'No members yet.',
    clearFilters: 'Clear filters',
    removeFilter: 'Remove filter',
    previous: 'Previous',
    next: 'Next',
    pageOf: 'Page {page} of {pages}',
    workspaceRoles: 'Workspace roles',
    assignmentNone: 'No roles assigned.',
    adminStatus: 'Admin status',
    adminChangeConsequence:
      "Admins have full workspace access. Demotion removes that access but preserves assigned roles.",
    fromRole: 'from',
    toRole: 'to',
    workspaceLabel: 'Workspace',
    changeRole: 'Change role',
    remove: 'Remove',
    transfer: 'Transfer ownership',
    removeConsequence:
      'This removes their workspace access, revokes their workspace tokens, and stops sharing workspace resources with them.',
    memberId: 'Member ID', increase: 'Increase', decrease: 'Decrease',
    blindConsequence:
      'Eligible members may be removed, losing workspace access and tokens. Owners and protected admins cannot be removed.',
    processed: 'The request was processed.',
    lastOwner: 'The final owner cannot be changed.',
    notFound: 'The requested member was not found.',
    invalidAction: 'The requested member action is invalid.',
    notificationFailed: 'The change was saved, but a notification could not be sent.',
    pendingOutgoing: 'Review pending ownership transfer',
    pendingIncoming: 'Review ownership transfer',
    transferConsequence:
      'Ownership changes only when the selected member accepts. You then become an admin.',
}, {
    title: 'Miembros',
    subtitle: 'Personas con acceso a este espacio de trabajo.',
    home: 'Ir al inicio',
    denied: 'Los miembros no están disponibles.',
    deniedBody: 'No tienes permiso para ver los miembros de este espacio de trabajo.',
    roleHelp:
      'Los propietarios y administradores tienen acceso completo. Otros miembros reciben acceso de los roles asignados. Solo el propietario puede transferir la propiedad.',
    search: 'Buscar miembros',
    searchPlaceholder: 'Correo o rol',
    roleFilter: 'Rol',
    allRoles: 'Todos los roles',
    owner: 'Propietario',
    admin: 'Administrador',
    member: 'Miembro',
    viewer: 'Lector',
    email: 'Correo',
    role: 'Rol',
    joined: 'Ingreso',
    actions: 'Acciones',
    countOne: '1 miembro',
    countOther: '{count} miembros',
    none: 'Ningún miembro coincide con estos filtros.',
    empty: 'Todavía no hay miembros.',
    clearFilters: 'Borrar filtros',
    removeFilter: 'Quitar filtro',
    previous: 'Anterior',
    next: 'Siguiente',
    pageOf: 'Página {page} de {pages}',
    workspaceRoles: 'Roles del espacio de trabajo',
    assignmentNone: 'Sin roles asignados.',
    adminStatus: 'Estado de administrador',
    adminChangeConsequence:
      'Los administradores tienen acceso completo. Quitar el rol elimina ese acceso pero conserva los roles asignados.',
    fromRole: 'de',
    toRole: 'a',
    workspaceLabel: 'Espacio de trabajo',
    changeRole: 'Cambiar rol',
    remove: 'Eliminar',
    transfer: 'Transferir propiedad',
    removeConsequence:
      'Esto quita su acceso al espacio de trabajo, revoca sus tokens y deja de compartir recursos con esa persona.',
    memberId: 'ID de miembro', increase: 'Aumentar', decrease: 'Reducir',
    blindConsequence:
      'Los miembros elegibles pueden eliminarse y perder acceso y tokens. Los propietarios y administradores protegidos no pueden eliminarse.',
    processed: 'La solicitud se procesó.',
    lastOwner: 'El propietario final no puede cambiarse.',
    notFound: 'No se encontró al miembro solicitado.',
    invalidAction: 'La acción solicitada no es válida.',
    notificationFailed: 'El cambio se guardó, pero no se pudo enviar una notificación.',
    pendingOutgoing: 'Revisar la transferencia de propiedad pendiente',
    pendingIncoming: 'Revisar la transferencia de propiedad',
    transferConsequence:
      'La propiedad cambia solo cuando el miembro seleccionado acepta. Luego serás administrador.',
  })

const SORTABLE_MEMBER_KEYS = ['email', 'role', 'created_at']

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator)
const textParam = z.string().min(1).optional().catch(undefined).prefault(undefined)
const membersSearchSchema = z.object({
  q: textParam,
  email: textParam,
  role: textParam,
  sort: z.string().refine((value) => SORTABLE_MEMBER_KEYS.includes(value.startsWith('-') ? value.slice(1) : value)).optional().catch(undefined).prefault(undefined),
  page: z.coerce.number().int().positive().optional().catch(undefined).prefault(undefined),
  limit: z.coerce.number().int().positive().max(100).optional().catch(undefined).prefault(undefined),
  native: z.enum(['processed', 'warning']).optional().catch(undefined).prefault(undefined),
})

type MembersSearch = z.infer<typeof membersSearchSchema>

// List identity for the query key: validated search fields only. `native`
// is a render flag, not data identity, so it stays out of the key.
function membersQueryFor(workspaceId: number, search: MembersSearch): WorkspaceMembersQuery {
  return {
    workspaceId,
    q: search.q,
    email: search.email,
    role: search.role,
    sort: search.sort,
    page: search.page,
    limit: search.limit,
  }
}



export const settings = defineSettingsPage({ id: 'members', scope: 'people', path: '/workspaces/$workspaceId/settings/members', label: { en: 'Members', es: 'Miembros' }, order: 701, icon: 'members', gate: { anyPermissions: ['members:read', 'members:delete'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/members')({
  validateSearch: membersSearchSchema,

  loaderDeps: ({ search }: { search: MembersSearch }) => search,
  loader: async ({ params, deps, location, context }: { params: { workspaceId: string }; deps: MembersSearch; location: { searchStr: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    // QUERY-10/17: members is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before. This await
    // is the mandatory prefetch for the component's useSuspenseQuery:
    // the same key resolves before render on SSR and client navigation.
    // ROUTER-43: start independent ListViews alongside page query; gate
    // below (ok/!blind) discards it.
    const savedPromise = loadWorkspaceListViews({ data: { workspaceId, list: 'members' } })
    savedPromise.catch(() => {})
    const page = await context.queryClient.query(workspaceMembersOptions(membersQueryFor(workspaceId, deps)))
    const saved = page.status === 'ok' && !page.context.blind ? await savedPromise : null
    const resolved = resolveDefaultListView(saved, location.searchStr)
    if (resolved.redirectQuery) throw redirect({ href: `/workspaces/${workspaceId}/settings/members?${resolved.redirectQuery}` })
    if (page.status === 'ok' && !page.context.blind) {
      const href = pageRecoveryHref(`/workspaces/${params.workspaceId}/settings/members`, location.searchStr, deps.page, page.total, page.limit)
      if (href) throw redirect({ href })
    }
    return { page, saved: resolved.result }
  },
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  component: WorkspaceMembersPage,
})

function searchFor(search: MembersSearch, overrides: Partial<MembersSearch>): MembersSearch {
  const merged = { ...search, ...overrides }
  return {
    q: merged.q || undefined,
    email: merged.email || undefined,
    role: merged.role || undefined,
    sort: merged.sort || undefined,
    page: merged.page && merged.page > 1 ? merged.page : undefined,
    limit: merged.limit || undefined,
    native: undefined,
  }
}

function sortSearch(search: MembersSearch, key: string): MembersSearch {
  const current = sortingFromSearch(search)[0]
  return searchFor(search, { sort: current?.id === key && !current.desc ? `-${key}` : key, page: undefined })
}

function pageSearch(search: MembersSearch, page: number): MembersSearch {
  return searchFor(search, { page })
}

// Table features/setup shared via lib/server-table (useServerTable).

function sortingFromSearch(search: MembersSearch): SortingState {
  // Go defaults an absent sort to `email` ascending (internal/uiapi/members.go).
  const raw = search.sort ?? 'email'
  const desc = raw.startsWith('-')
  const id = desc ? raw.slice(1) : raw
  return SORTABLE_MEMBER_KEYS.includes(id) ? [{ id, desc }] : [{ id: 'email', desc: false }]
}

function columnFiltersFromSearch(search: MembersSearch): ColumnFilter[] {
  const filters: ColumnFilter[] = []
  if (search.email) filters.push({ id: 'email', value: search.email })
  if (search.role) filters.push({ id: 'role', value: search.role })
  return filters
}

type MemberLabels = (typeof LABELS)['en']

// One useAppForm instance per row: hooks cannot be called in the row map.
function MemberRoleForm({ member, labels, subject, onRoleChange }: {
  member: WorkspaceMember
  labels: MemberLabels
  subject: string
  onRoleChange: (member: WorkspaceMember, role: 'admin' | 'member', confirm: boolean) => Promise<void>
}) {
  const current = member.role === 'admin' ? 'admin' : 'member'
  const form = useAppForm({
    defaultValues: { role: current, confirmRole: false },
    onSubmit: async ({ value }) => {
      if (!value.confirmRole || value.role === current || (value.role !== 'admin' && value.role !== 'member')) return
      await onRoleChange(member, value.role, true)
    },
  })
  return (
    <form onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
      data-webmcp-tool="member-role-update-v1"
      data-webmcp-id={member.shortId}><form.AppForm>
      <form.AppField name="role" listeners={{ onChange: () => form.setFieldValue('confirmRole', false) }}>
        {(field) => (
          <NativeSelectField id={`role-${member.id}`} name="role" label={labels.adminStatus} labelClassName="block text-sm font-medium" className="mt-1 min-h-11 w-full">
            <option value="admin">{labels.admin}</option>
            <option value="member">{labels.member}</option>
          </NativeSelectField>
        )}
      </form.AppField>
      <form.Subscribe selector={(state) => state.values.role}>
        {(role) => (
          <>
            {role !== current ? (
              <fieldset className="mt-3 min-w-0">
                <legend className="text-sm">{labels.adminChangeConsequence}</legend>
                <form.AppField name="confirmRole">
                  {(field) => (
                    <field.CheckboxField id={`confirm-role-${member.id}`} name="confirm_role" value="yes" required
                      label={<span>{labels.changeRole} · {subject} · {labels.fromRole} {labels[current]} {labels.toRole} {role === 'admin' ? labels.admin : labels.member}</span>}
                      wrapperClassName="mt-2 flex min-h-11 items-center gap-2 text-sm" />
                  )}
                </form.AppField>
              </fieldset>
            ) : null}
            <form.SubmitButton data-webmcp-control="" data-webmcp-focus-disabled="" aria-disabled={role === current}
              onClick={(event) => { if (role === current) event.preventDefault() }}
              className="mt-2 min-h-11 w-full aria-disabled:opacity-50 sm:w-auto">
              {labels.changeRole}
            </form.SubmitButton>
          </>
        )}
      </form.Subscribe>
    </form.AppForm></form>
  )
}

function MemberRemoveForm({ member, labels, subject, onRemove }: {
  member: WorkspaceMember
  labels: MemberLabels
  subject: string
  onRemove: (memberId: number, confirm: boolean, blind: boolean) => Promise<void>
}) {
  const form = useAppForm({
    defaultValues: { confirmRemove: false },
    onSubmit: async ({ value }) => {
      if (value.confirmRemove) await onRemove(member.id, true, false)
    },
  })
  return (
    <form onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
      data-webmcp-tool="member-remove-v1"
      data-webmcp-id={member.shortId}><form.AppForm>
      <p id={`remove-consequence-${member.id}`} className={MUTED_TEXT}>
        {labels.removeConsequence}
      </p>
      <form.AppField name="confirmRemove">
        {(field) => (
          <field.CheckboxField id={`confirm-remove-${member.id}`} name="confirm_remove" value="yes" required aria-describedby={`remove-consequence-${member.id}`} label={<span>{labels.remove} · {subject}</span>} wrapperClassName="mt-2 flex min-h-11 items-center gap-2 text-sm" />
        )}
      </form.AppField>
      <form.SubmitButton data-webmcp-control="" aria-label={`${labels.remove} · ${subject}`} variant="destructive" className="mt-2 min-h-11 w-full sm:w-auto">
        {labels.remove}
      </form.SubmitButton>
    </form.AppForm></form>
  )
}



function BlindRemoveForm({ labels, workspace, onSubmitRemove }: {
  labels: MemberLabels
  workspace: string
  onSubmitRemove: (memberId: number, confirm: boolean) => Promise<void>
}) {
  const form = useAppForm({
    defaultValues: { memberId: '', confirmRemove: false },
    onSubmit: async ({ value }) => {
      const id = Number(value.memberId)
      if (!value.confirmRemove || !Number.isSafeInteger(id) || id < 1) return
      await onSubmitRemove(id, true)
      form.setFieldValue('confirmRemove', false)
    },
  })
  return (
    <form onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}><form.AppForm>
      <form.AppField name="memberId" listeners={{ onChange: () => form.setFieldValue('confirmRemove', false) }}>
        {() => (
          <NumberField id="blind-member-id" name="member_id" min={1} required incrementLabel={labels.increase} decrementLabel={labels.decrease} label={labels.memberId} labelClassName="block font-medium" className={FIELD_CLASS} />
        )}
      </form.AppField>
      <p id="blind-consequence" className="mt-2 text-sm text-muted-foreground">{labels.blindConsequence}</p>
      <form.Subscribe selector={(state) => state.values.memberId}>
        {(id) => (
          <form.AppField name="confirmRemove">
            {(field) => (
              <field.CheckboxField name="confirm_remove" value="yes" required disabled={!id} aria-describedby="blind-consequence" label={<span>{labels.remove} · {labels.memberId} {id} · {workspace}</span>} wrapperClassName="mt-4 flex min-h-11 items-center gap-2 [overflow-wrap:anywhere]" />
            )}
          </form.AppField>
        )}
      </form.Subscribe>
      <form.SubmitButton variant="destructive" className="mt-4 min-h-11 w-full sm:w-auto">
        {labels.remove}
      </form.SubmitButton>
    </form.AppForm></form>
  )
}

function WorkspaceMembersPage() {
  const search: MembersSearch = Route.useSearch()
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const { saved } = Route.useLoaderData()
  const density = useTableDensity()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // before this component commits — so the suspense read resolves
  // synchronously in both paths and never suspends cold (no mismatch, no
  // loader-page fallback needed). Suspend-on-keychange can only occur if
  // the cache entry is absent at commit (e.g. evicted), which the route
  // pendingComponent above covers inside the shell. signed-out/denied
  // arrive as resolved values, not throws, so the branches below render
  // them unchanged; only a failed load throws, to the error boundary.
  // Search params stay the source of truth above.
  const { data } = useSuspenseQuery(
    workspaceMembersOptions(membersQueryFor(Number(workspaceIdParam), search)),
  )
  usePageRecovery(search.page, data.status === 'ok' && !data.context.blind ? data.total : undefined, data.status === 'ok' ? data.limit : undefined)
  const queryClient = useQueryClient()
  const navigate = Route.useNavigate()
  const [filterOpen, setFilterOpen] = useState(false)
  const [filterFields, setFilterFields] = useState<Array<'email' | 'role'>>([])
  const [actionError, setActionError] = useState<string | null>(null)
  const [actionWarning, setActionWarning] = useState(search.native === 'warning')
  const [blindProcessed, setBlindProcessed] = useState(false)
  const [columnPrefs, setColumnPrefs] = useSyncedListColumns(
    workspaceIdParam,
    'members',
    saved?.status === 'ok' ? saved.views : null,
  )
  const errorRef = useRef<HTMLDivElement>(null)
  const locale = useLocale()
  const shell = Route.useRouteContext().shell
  const labels = LABELS[locale]

  const roleLabel = (role: string) =>
    role === 'owner'
      ? labels.owner
      : role === 'admin'
        ? labels.admin
        : role === 'viewer'
          ? labels.viewer
          : labels.member

  const columnOptions = [
    { key: 'email', label: labels.email },
    { key: 'id', label: labels.memberId },
    { key: 'role', label: labels.role },
    { key: 'created_at', label: labels.joined },
  ]
  // Server-backed column prefs are applied before the table; email is the
  // fixed identifier and stays pinned first.
  const columns = visibleColumnPrefs(columnOptions, columnPrefs, ['email'])
  const tableColumns: ColumnDef<ServerTableFeatures, WorkspaceMember>[] = columns.map((column) => ({
    id: column.key,
    header: column.label,
    accessorFn: (member: WorkspaceMember) =>
      column.key === 'created_at'
        ? member.createdAt
        : column.key === 'email'
          ? member.email
          : column.key === 'role'
            ? member.role
            : member.id,
    enableSorting: column.key !== 'id',
    enableColumnFilter: column.key === 'email' || column.key === 'role',
    enableGlobalFilter: column.key === 'email' || column.key === 'role',
    cell: ({ getValue }) =>
      column.key === 'role'
        ? roleLabel(String(getValue()))
        : column.key === 'created_at'
          ? formatDateMedium(locale, String(getValue()), 'UTC')
          : getValue(),
  }))

  const seededSorting = sortingFromSearch(search)
  const seededColumnFilters = columnFiltersFromSearch(search)
  const seededPagination: PaginationState = {
    pageIndex:
      data.status === 'ok' ? Math.max(0, data.page - 1) : Math.max(0, (search.page ?? 1) - 1),
    // Go limit 0 means "all rows" (single page); clamp to the finite row
    // total (min 1) instead of Infinity, which breaks Table page math and
    // whose onPaginationChange drop would fall back to Go's default limit.
    pageSize:
      search.limit ??
      (data.status === 'ok' ? (data.limit > 0 ? data.limit : Math.max(data.total, 1)) : 25),
  }

  // State is seeded from URL search and synced back to the same params.
  // <Link> sort/pagination links and the GET filter form stay primary; these
  // handlers are the programmatic sync-back path.
  const syncSearch = (patch: Partial<MembersSearch>) => {
    void navigate({ replace: true, search: (prev: MembersSearch) => ({ ...prev, ...patch }) })
  }

  const table = useServerTable({
    columns: tableColumns,
    getRowId: (row) => String(row.id),
    data: data.status === 'ok' ? data.members : [],
    rowCount: data.status === 'ok' ? data.total : 0,
    sorting: seededSorting,
    columnFilters: seededColumnFilters,
    globalFilter: search.q || undefined,
    pagination: seededPagination,
    onSortingChange: (next) => {
      const first = next[0]
      syncSearch({ sort: first ? `${first.desc ? '-' : ''}${first.id}` : undefined, page: undefined })
    },
    onColumnFiltersChange: (next) => {
      const valueOf = (id: string) => {
        const value = next.find((filter) => filter.id === id)?.value
        return typeof value === 'string' && value !== '' ? value : undefined
      }
      syncSearch({ email: valueOf('email'), role: valueOf('role'), page: undefined })
    },
    onGlobalFilterChange: (next) => {
      syncSearch({ q: typeof next === 'string' && next !== '' ? next : undefined, page: undefined })
    },
    onPaginationChange: (next) => {
      syncSearch({
        page: next.pageIndex + 1,
        limit: Number.isFinite(next.pageSize) ? next.pageSize : undefined,
      })
    },
  })

  // Reachable despite the layout beforeLoad redirect: the shell check runs
  // before this page's own query, so a session that expires or is revoked
  // in between (or a denied workspace for the branch below) lands here.
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">
            {labels.home}
          </Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status !== 'ok') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const members = data.context
  const csrfToken = data.csrf ?? ''
  const workspaceId = members.workspaceId
  const workspace = `${shell?.workspaces.find(item => item.id === workspaceId)?.name || labels.workspaceLabel} (#${workspaceId})`
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/settings/members`
  const page = members.page
  const limit = members.limit
  const pageCount = limit > 0 ? Math.max(1, Math.ceil(members.total / limit)) : 1

  const problemText = (problem: { code?: string; detail?: string } | null) =>
    showProblem(problem, {
      'last-owner': labels.lastOwner,
      'member-not-found': labels.notFound,
      'member-invalid': labels.invalidAction,
      'member-role-invalid': labels.invalidAction,
      'members-denied': labels.deniedBody,
    }, problem?.detail ?? labels.invalidAction)

  const showError = (message: string) => {
    setActionError(message)
    setActionWarning(false)
    requestAnimationFrame(() => errorRef.current?.focus())
  }

  async function submitRoleChange(member: WorkspaceMember, role: 'admin' | 'member', confirm: boolean) {
    await submitMutation({
      fn: () => changeWorkspaceMemberRole({
        data: {
          workspaceId,
          body: { memberId: member.id, role, confirm },
          csrf: csrfToken,
        },
      }),
      setError: showError,
      problemText: (problem) => problemText(problem),
      failureText: labels.invalidAction,
      loginReturnTo: pagePath,
      onSuccess: async (result) => {
        setActionError(null)
        setActionWarning(Boolean(result?.notificationWarning))
        await queryClient.invalidateQueries({ queryKey: ['workspace-members', { workspaceId }] })
      },
    })
  }

  async function submitRemove(memberId: number, confirm: boolean, blind: boolean) {
    await submitMutation({
      fn: () => removeWorkspaceMember({
        data: {
          workspaceId,
          body: { memberId, confirm },
          csrf: csrfToken,
        },
      }),
      setError: showError,
      problemText: (problem) => problemText(problem),
      failureText: labels.invalidAction,
      loginReturnTo: pagePath,
      onSuccess: async (result) => {
        if (result?.removedSelf && !blind) {
          window.location.href = '/?membership=left'
          return
        }
        setActionError(null)
        setActionWarning(Boolean(result?.notificationWarning))
        if (blind) setBlindProcessed(true)
        await queryClient.invalidateQueries({ queryKey: ['workspace-members', { workspaceId }] })
      },
    })
  }


  if (members.blind) {
    return (
      <div className={pageStackClass}>
        <PageHeader title={labels.title} description={labels.subtitle} />
        {blindProcessed || search.native ? (
          <Alert variant="success" role="status">
            <span>{labels.processed}</span>
          </Alert>
        ) : null}
        {actionError ? (
          <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
            <span>{actionError}</span>
          </Alert>
        ) : null}
        <section aria-labelledby="blind-remove-title" className={panelVariants({ className: 'p-0' })}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="blind-remove-title" className={headingSectionClass}>
              {labels.remove}
            </h2>
            <BlindRemoveForm key={workspaceId} labels={labels} workspace={workspace} onSubmitRemove={async (memberId, confirm) => { await submitRemove(memberId, confirm, true) }} />
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} description={labels.subtitle}
        actions={shell?.workspaces.find(item => item.id === workspaceId)?.permissions.includes('invitations:create') ? (
          <Link to="/workspaces/$workspaceId/settings/invitations" params={{ workspaceId: String(workspaceId) }}
            className={buttonVariants({ className: 'min-h-11' })}>
            {locale === 'es' ? 'Invitar a una persona' : 'Invite someone'}
          </Link>
        ) : undefined}
      />
      <details className="text-sm">
        <summary className="min-h-11 cursor-pointer content-center font-medium">{locale === 'es' ? 'Cómo funcionan los roles' : 'How roles work'}</summary>
        <p className={MUTED_TEXT}>{labels.roleHelp}</p>
      </details>
      {members.pendingOwnership === 'outgoing' ? (
        <p role="status" className="text-sm">
          {labels.pendingOutgoing}
        </p>
      ) : null}
      {members.pendingOwnership === 'incoming' ? (
        <p role="status" className="text-sm">
          {labels.pendingIncoming}
        </p>
      ) : null}

      {search.native === 'processed' ? <Alert variant="success" role="status"><span>{labels.processed}</span></Alert> : null}
      {actionWarning ? (
        <Alert variant="warning" role="status" >
          <span>{labels.notificationFailed}</span>
        </Alert>
      ) : null}
      {actionError ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{actionError}</span>
        </Alert>
      ) : null}

      <p role="status" className="text-sm">
        {members.total === 1 ? labels.countOne : labels.countOther.replace('{count}', String(members.total))}
      </p>

      {search.email || search.role ? (
        <ul className="flex flex-wrap gap-2" aria-label={locale === 'es' ? 'Filtros' : 'Filters'}>
          {(['email', 'role'] as const).filter((field) => search[field]).map((field) => (
            <li key={field}><Badge variant="outline" className="gap-2 py-3">
              {field === 'email' ? labels.email : labels.role}: {field === 'role' && search.role && ['owner', 'admin', 'member', 'viewer'].includes(search.role) ? roleLabel(search.role) : search[field]}
              <a href={`${pagePath}?${new URLSearchParams(Object.entries({ q: search.q, email: field === 'email' ? undefined : search.email, role: field === 'role' ? undefined : search.role, sort: search.sort, limit: search.limit, all: '1' }).filter((entry) => entry[1] !== undefined).map(([key, value]) => [key, String(value)]))}`} aria-label={`${labels.removeFilter}: ${field === 'email' ? labels.email : labels.role}`}>×</a>
            </Badge></li>
          ))}
        </ul>
      ) : null}
      <div className="flex flex-wrap items-end gap-3">
        {members.members.length > 0 && <ServerColumnSelector
          workspaceId={workspaceId}
          listKey="members"
          csrf={data.csrf}
          columns={columnPrefs}
          options={columnOptions}
          fixedKeys={['email']}
          locale={locale}
          panelId="members-columns"
          onColumnsChange={setColumnPrefs}
        />}
        <form method="get" action={pagePath}>
          <label htmlFor="member-search" className="block font-medium">{labels.search}</label>
          <Input id="member-search" name="q" type="search" defaultValue={search.q ?? ''} placeholder={labels.searchPlaceholder} className="mt-1 min-h-11" />
          <HiddenInputs fields={[['email', search.email], ['role', search.role], ['sort', search.sort], ['limit', search.limit], ['all', '1']]} />
          <Button type="submit" variant="outline" className="mt-2 min-h-11">{labels.search}</Button>
        </form>
        <FilterPanel count={Number(Boolean(search.email)) + Number(Boolean(search.role))} labels={{ filters: locale === 'es' ? 'Filtros' : 'Filters' }} open={filterOpen} onOpenChange={(open) => {
          if (open) setFilterFields((['email', 'role'] as const).filter((field) => Boolean(search[field])))
          setFilterOpen(open)
        }}>
          <form key={String(filterOpen)} method="get" action={pagePath} className="flex flex-col gap-3 p-4">
            <HiddenInputs fields={[['q', search.q], ['sort', search.sort], ['limit', search.limit], ['all', '1']]} />
            {filterFields.map((field, index) => (
              <FilterCondition key={field} field={
                <label htmlFor={`member-filter-field-${index}`} className="flex flex-col gap-1">{locale === 'es' ? 'Campo' : 'Field'}
                  <Select
                    id={`member-filter-field-${index}`}
                    className="min-h-11"
                    value={field}
                    onValueChange={(next) => {
                      const selected = (['email', 'role'] as const).find((item) => item === next)
                      if (selected) setFilterFields(filterFields.map((item, i) => i === index ? selected : item))
                    }}
                    items={(['email', 'role'] as const).map((item) => ({ value: item, label: item === 'email' ? labels.email : labels.role, disabled: item !== field && filterFields.includes(item) }))}
                  />
                </label>
                } operator={<span className="min-h-11 content-center">{field === 'email' ? (locale === 'es' ? 'contiene' : 'contains') : (locale === 'es' ? 'es' : 'is')}</span>} value={
                <label className="flex flex-col gap-1">{locale === 'es' ? 'Valor' : 'Value'}
                  {field === 'email' ? <Input name="email" defaultValue={search.email ?? ''} /> : <Select name="role" defaultValue={search.role ?? ''} items={[{ value: '', label: labels.allRoles }, { value: 'owner', label: labels.owner }, { value: 'admin', label: labels.admin }, { value: 'member', label: labels.member }, ...(search.role && !['owner', 'admin', 'member'].includes(search.role) ? [{ value: search.role, label: search.role === 'viewer' ? labels.viewer : search.role }] : [])]} />}
                </label>
                } onRemove={() => setFilterFields(filterFields.filter((item) => item !== field))} removeLabel={`${labels.removeFilter}: ${field === 'email' ? labels.email : labels.role}`} />
            ))}
            {filterFields.length < 2 ? <FilterAddCondition label={locale === 'es' ? 'Agregar condición' : 'Add condition'} onClick={() => {
              const next = (['email', 'role'] as const).find((field) => !filterFields.includes(field))
              if (next) setFilterFields([...filterFields, next])
            }} /> : null}
            <FilterActions cancelLabel={locale === 'es' ? 'Cancelar' : 'Cancel'} applyLabel={locale === 'es' ? 'Aplicar' : 'Apply'} onCancel={() => setFilterOpen(false)} />
          </form>
        </FilterPanel>
        <ListViewSwitcher
          workspaceId={workspaceId}
          listKey="members"
          csrf={data.csrf}
          initialViews={saved?.status === 'ok' ? saved.views : null}
          currentQuery={new URLSearchParams(
            Object.entries({ email: search.email, role: search.role, sort: search.sort })
              .filter((entry): entry is [string, string] => Boolean(entry[1])),
          ).toString()}
          currentQ={search.q}
          locale={locale}
          onApplied={(query) => {
            window.location.href = `${pagePath}?${query || 'all=1'}`
          }}
        />
        {search.q || search.role || search.email ? (
          <a className="underline min-h-11 content-center" href={`${pagePath}?${new URLSearchParams(Object.entries({ sort: search.sort, limit: search.limit, all: '1' }).filter((entry) => entry[1] !== undefined).map(([key, value]) => [key, String(value)]))}`}>{labels.clearFilters}</a>
        ) : null}
      </div>

      {members.members.length === 0 ? (
        <EmptyState as="p" role="status" className={MUTED_TEXT} description={search.q || search.role || search.email ? labels.none : labels.empty} />

      ) : (
        <>
        <p id="members-table-scroll" className="sr-only">{labels.tableScroll}</p>
        <div className="@container max-w-full overflow-x-auto rounded-2xl focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" role="region" aria-label={labels.title} aria-describedby="members-table-scroll" tabIndex={0}>
          <table className={`w-full text-left text-sm [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${tableDensityCellsClass} ${tableDensityClass(density)} ${stickyTableHeadClass} ${memberTableClass}`}>
            <caption className="sr-only">{labels.title}</caption>
            <thead>
              <tr>
                {table.getHeaderGroups()[0]?.headers.map((header) => (
                  <th key={header.id} scope="col" className={header.column.id === 'id' ? '@max-3xl:sr-only' : undefined} aria-sort={seededSorting[0]?.id === header.column.id ? (seededSorting[0].desc ? 'descending' : 'ascending') : undefined}>
                    {header.column.id === 'id' ? (
                      <table.FlexRender header={header} />
                    ) : (
                      <Link to="/workspaces/$workspaceId/settings/members" params={{ workspaceId: String(workspaceId) }} search={sortSearch(search, header.column.id)} className="inline-flex min-h-11 items-center gap-1 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
                        <table.FlexRender header={header} />
                        {seededSorting[0]?.id === header.column.id ? (
                          seededSorting[0].desc ? <ArrowDown size={12} aria-hidden="true" /> : <ArrowUp size={12} aria-hidden="true" />
                        ) : (
                          <ChevronsUpDown size={12} aria-hidden="true" className="text-muted-foreground" />
                        )}
                      </Link>
                    )}
                  </th>
                ))}
                <th scope="col" className="@max-3xl:sr-only"><span className="sr-only">{labels.actions}</span></th>
              </tr>
            </thead>
            <tbody>
              {table.getRowModel().rows.map((row) => {
                const member = row.original
                const subject = `${member.email} (#${member.id}) · ${workspace}`
                const isSelf = member.userId === members.currentUserId
                const showRoles =
                  members.canAssignWorkspaceRoles &&
                  (members.currentRole === 'owner' || members.currentRole === 'admin' || !isSelf)
                const showRoleForm =
                  members.canDelete && members.canTransfer && member.role !== 'owner' && !isSelf
                const showRemoveForm =
                  members.canDelete && !isSelf && member.role !== 'owner' && (member.role !== 'admin' || members.canTransfer)
                const showTransfer = members.canTransfer && member.role !== 'owner' && !isSelf
                return (
                  <tr key={member.id}>
                    {row.getAllCells().map((cell) => (
                      <td key={cell.id} className={cell.column.id === 'email' ? 'font-semibold' : cell.column.id === 'role' ? '@3xl:whitespace-nowrap' : undefined}>
                        <span aria-hidden="true" className={stackedLabelClass}>{cell.column.columnDef.header as string}: </span>
                        <table.FlexRender cell={cell} />
                      </td>
                    ))}
                    <td>
                      <div key={`${subject}:${member.role}`} className="flex flex-col gap-4 [overflow-wrap:anywhere]">
                        {showRoles ? (
                          <p className="text-sm">
                            {labels.workspaceRoles}:{' '}
                            {member.workspaceRoles.length === 0 && labels.assignmentNone}
                            {member.assignments ? (
                              <RoleAssignments key={workspaceId} workspaceId={workspaceId} member={member} editable={!isSelf && member.role === 'member'} />
                            ) : member.workspaceRoles.length === 0 ? (
                              null
                            ) : (
                              <span className="flex flex-wrap gap-1">
                                {member.workspaceRoles.map((name) => (
                                  <Badge key={name} className="max-w-full whitespace-normal">
                                    {name}
                                  </Badge>
                                ))}
                              </span>
                            )}
                          </p>
                        ) : null}
                        {showRoleForm || showRemoveForm || showTransfer ? (
                          <details>
                            <summary className="min-h-11 cursor-pointer content-center font-medium underline underline-offset-4">
                              {locale === 'es' ? 'Gestionar acceso' : 'Manage access'}<span className="sr-only"> · {member.email}</span>
                            </summary>
                            <div className="mt-2 flex flex-col gap-4">
                              {showRoleForm ? (
                                <MemberRoleForm member={member} labels={labels} subject={subject} onRoleChange={submitRoleChange} />
                              ) : null}
                              {showRemoveForm ? (
                                <MemberRemoveForm member={member} labels={labels} subject={subject} onRemove={submitRemove} />
                              ) : null}
                              {showTransfer ? (
                                <>
                                  <p className="text-sm text-muted-foreground">{labels.transferConsequence}</p>
                                  <Link
                                    to="/workspaces/$workspaceId/settings/ownership"
                                    params={{ workspaceId: String(workspaceId) }}
                                    search={{ memberId: String(member.id) }}
                                    className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}
                                    data-webmcp-tool="ownership-transfer-v1"
                                    data-webmcp-id={member.shortId}
                                  >
                                    {labels.transfer}
                                  </Link>
                                </>
                              ) : null}
                            </div>
                          </details>
                        ) : null}
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        </>
      )}

      {pageCount > 1 ? (
        <nav aria-label={labels.title} className="flex flex-wrap items-center gap-4">
          {page > 1 ? (
            <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/members" params={{ workspaceId: String(workspaceId) }} search={pageSearch(search, page - 1)}>
              {labels.previous}
            </Link>
          ) : null}
          <span className="text-sm">
            {labels.pageOf.replace('{page}', String(page)).replace('{pages}', String(pageCount))}
          </span>
          {page < pageCount ? (
            <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/members" params={{ workspaceId: String(workspaceId) }} search={pageSearch(search, page + 1)}>
              {labels.next}
            </Link>
          ) : null}
        </nav>
      ) : null}
    </div>
  )
}
