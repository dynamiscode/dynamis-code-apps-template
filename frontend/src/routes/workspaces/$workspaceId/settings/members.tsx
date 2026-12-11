import { Alert } from '../../../../components/ui/alert'
import { Checkbox } from '../../../../components/ui/checkbox'
import { NativeSelect } from '../../../../components/ui/native-select'
import { Badge } from '../../../../components/ui/badge'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  changeWorkspaceMemberRole,
  loadWorkspaceMembers,
  removeWorkspaceMember,
} from '../../../../server/workspace-members'
import { loadWorkspaceListViews, resolveDefaultListView } from '../../../../server/list-views'
import type { ListViewsContext, WorkspaceMember } from '../../../../server/private-ui-types'
import { ListViewSwitcher } from '../../../../components/ListViewSwitcher'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Members',
    subtitle: 'People with access to this workspace.',
    signedOut: 'You are signed out.',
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
    clearFilters: 'Clear filters',
    previous: 'Previous',
    next: 'Next',
    workspaceRoles: 'Workspace roles',
    assignmentNone: 'No roles assigned.',
    adminStatus: 'Admin status',
    adminChangeConsequence:
      "Admins have full workspace access. Demotion removes that access but preserves assigned roles.",
    adminChangeConfirm: "I understand this changes the member's admin status.",
    changeRole: 'Change role',
    remove: 'Remove',
    transfer: 'Transfer ownership',
    removeConfirm: 'Remove this member?',
    removeConsequence:
      'This removes their workspace access, revokes their workspace tokens, and stops sharing workspace resources with them.',
    memberId: 'Member ID',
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
  },
  es: {
    title: 'Miembros',
    subtitle: 'Personas con acceso a este espacio de trabajo.',
    signedOut: 'Has cerrado sesión.',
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
    clearFilters: 'Borrar filtros',
    previous: 'Anterior',
    next: 'Siguiente',
    workspaceRoles: 'Roles del espacio de trabajo',
    assignmentNone: 'Sin roles asignados.',
    adminStatus: 'Estado de administrador',
    adminChangeConsequence:
      'Los administradores tienen acceso completo. Quitar el rol elimina ese acceso pero conserva los roles asignados.',
    adminChangeConfirm: 'Entiendo que esto cambia el estado de administrador del miembro.',
    changeRole: 'Cambiar rol',
    remove: 'Eliminar',
    transfer: 'Transferir propiedad',
    removeConfirm: '¿Eliminar este miembro?',
    removeConsequence:
      'Esto quita su acceso al espacio de trabajo, revoca sus tokens y deja de compartir recursos con esa persona.',
    memberId: 'ID de miembro',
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
  },
}

type MembersSearch = {
  q?: string
  email?: string
  role?: string
  sort?: string
  page?: number
  limit?: number
  native?: string
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/members')({
  // Keep server-only dependencies out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../server/workspace-members-form')).handleWorkspaceMembersForm(request, Number(params.workspaceId)) } },
  validateSearch: (search: Record<string, unknown>): MembersSearch => {
    const text = (value: unknown) => (typeof value === 'string' && value !== '' ? value : undefined)
    const pageRaw = Number(search.page)
    const limitRaw = Number(search.limit)
    return {
      q: text(search.q),
      email: text(search.email),
      role: text(search.role),
      sort: text(search.sort),
      page: Number.isInteger(pageRaw) && pageRaw > 0 ? pageRaw : undefined,
      limit: Number.isInteger(limitRaw) && limitRaw > 0 && limitRaw <= 100 ? limitRaw : undefined,
      native: search.native === 'processed' || search.native === 'warning' ? search.native : undefined,
    }
  },
  loaderDeps: ({ search }: { search: MembersSearch }) => search,
  loader: async ({ params, deps, location }: { params: { workspaceId: string }; deps: MembersSearch; location: { searchStr: string } }) => {
    const workspaceId = Number(params.workspaceId)
    const page = await loadWorkspaceMembers({ data: { workspaceId, ...deps } })
    const saved = page.status === 'ok' && !page.members.blind
      ? await loadWorkspaceListViews({ data: { workspaceId, list: 'members' } })
      : null
    const resolved = resolveDefaultListView(saved, location.searchStr)
    if (resolved.redirectQuery) throw redirect({ href: `/workspaces/${workspaceId}/settings/members?${resolved.redirectQuery}` })
    return { page, saved: resolved.result }
  },
  component: WorkspaceMembersPage,
})

function sortHref(path: string, search: MembersSearch, key: string): string {
  const params = new URLSearchParams()
  if (search.q) params.set('q', search.q)
  if (search.email) params.set('email', search.email)
  if (search.role) params.set('role', search.role)
  const current = search.sort ?? 'email'
  params.set('sort', current === key ? `-${key}` : key)
  if (search.limit) params.set('limit', String(search.limit))
  return `${path}?${params.toString()}`
}

function pageHref(path: string, search: MembersSearch, page: number): string {
  const params = new URLSearchParams()
  if (search.q) params.set('q', search.q)
  if (search.email) params.set('email', search.email)
  if (search.role) params.set('role', search.role)
  if (search.sort) params.set('sort', search.sort)
  params.set('page', String(page))
  if (search.limit) params.set('limit', String(search.limit))
  return `${path}?${params.toString()}`
}

function WorkspaceMembersPage() {
  const search: MembersSearch = Route.useSearch()
  const { page: data, saved } = Route.useLoaderData()
  const router = useRouter()
  const [actionError, setActionError] = useState<string | null>(null)
  const [actionWarning, setActionWarning] = useState(search.native === 'warning')
  const [blindProcessed, setBlindProcessed] = useState(false)
  const [columnPrefs, setColumnPrefs] = useState<Pick<ListViewsContext, 'visible' | 'order'> | null>(
    saved?.status === 'ok' ? saved.views : null,
  )
  const errorRef = useRef<HTMLDivElement>(null)
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user?.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="cursor-pointer underline" href="/">
            {labels.home}
          </a>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status !== 'ok') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const members = data.members
  const csrfToken = data.csrf ?? ''
  const workspaceId = members.workspaceId
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/settings/members`
  const page = members.page
  const limit = members.limit
  const pageCount = limit > 0 ? Math.max(1, Math.ceil(members.total / limit)) : 1
  const columns = [
    { key: 'id', label: labels.memberId },
    { key: 'email', label: labels.email },
    { key: 'role', label: labels.role },
    { key: 'created_at', label: labels.joined },
  ].filter((column) => columnPrefs?.visible?.[column.key] ?? column.key !== 'id')
    .sort((a, b) => {
      const order = columnPrefs?.order ?? []
      const ai = order.indexOf(a.key)
      const bi = order.indexOf(b.key)
      return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi)
    })

  const problemText = (problem: { code?: string; detail?: string } | null) => {
    switch (problem?.code) {
      case 'last-owner':
        return labels.lastOwner
      case 'member-not-found':
        return labels.notFound
      case 'member-invalid':
      case 'member-role-invalid':
        return labels.invalidAction
      case 'members-denied':
        return labels.deniedBody
      default:
        return problem?.detail ?? labels.invalidAction
    }
  }

  const showError = (message: string) => {
    setActionError(message)
    setActionWarning(false)
    requestAnimationFrame(() => errorRef.current?.focus())
  }

  async function onRoleSubmit(event: FormEvent<HTMLFormElement>, member: WorkspaceMember) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const role = String(form.get('role') ?? 'member')
    try {
      const result = await changeWorkspaceMemberRole({
        data: {
          workspaceId,
          body: { memberId: member.id, role: role as 'admin' | 'member', confirm: form.get('confirm_role') === 'yes' },
          csrf: csrfToken,
        },
      })
      if (result.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
        return
      }
      if (result.problem) {
        showError(problemText(result.problem))
        return
      }
      setActionError(null)
      setActionWarning(Boolean(result.result?.notificationWarning))
      await router.invalidate()
    } catch {
      showError(labels.invalidAction)
    }
  }

  async function onRemoveSubmit(event: FormEvent<HTMLFormElement>, memberId: number, blind: boolean) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    try {
      const result = await removeWorkspaceMember({
        data: {
          workspaceId,
          body: { memberId, confirm: form.get('confirm_remove') === 'yes' },
          csrf: csrfToken,
        },
      })
      if (result.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
        return
      }
      if (result.problem) {
        showError(problemText(result.problem))
        return
      }
      if (result.result?.removedSelf && !blind) {
        window.location.href = '/?membership=left'
        return
      }
      setActionError(null)
      setActionWarning(Boolean(result.result?.notificationWarning))
      if (blind) setBlindProcessed(true)
      await router.invalidate()
    } catch {
      showError(labels.invalidAction)
    }
  }

  const roleLabel = (role: string) =>
    role === 'owner'
      ? labels.owner
      : role === 'admin'
        ? labels.admin
        : role === 'viewer'
          ? labels.viewer
          : labels.member

  if (members.blind) {
    return (
      <div className="flex flex-col gap-8">
        <header>
          <h1 className="text-2xl font-bold">{labels.title}</h1>
          <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
        </header>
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
        <section aria-labelledby="blind-remove-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="blind-remove-title" className="text-lg font-semibold">
              {labels.remove}
            </h2>
            <form
              method="post"
              onSubmit={(event) => {
                const value = Number(new FormData(event.currentTarget).get('member_id'))
                void onRemoveSubmit(event, value, true)
              }}
            >
              <input type="hidden" name="csrf" value={csrfToken} />
              <input type="hidden" name="action" value="remove" />
              <input type="hidden" name="blind" value="1" />
              <label htmlFor="blind-member-id" className="block font-medium">
                {labels.memberId}
              </label>
              <Input
                id="blind-member-id"
                name="member_id"
                type="number"
                min={1}
                required
                className="mt-1 min-h-11 w-full max-w-md"
              />
              <p className="mt-2 text-sm opacity-80">{labels.blindConsequence}</p>
              <label className="mt-4 flex min-h-11 items-center gap-2">
                <Checkbox name="confirm_remove" value="yes" required  />
                <span>{labels.removeConfirm}</span>
              </label>
              <Button type="submit" variant="destructive" className="mt-4 min-h-11 w-full sm:w-auto">
                {labels.remove}
              </Button>
            </form>
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
      </header>
      <ListViewSwitcher
        workspaceId={workspaceId}
        listKey="members"
        csrf={data.csrf}
        initialViews={saved?.status === 'ok' ? saved.views : null}
        columnLabels={{ id: labels.memberId, email: labels.email, role: labels.role, created_at: labels.joined }}
        currentQuery={new URLSearchParams(
          Object.entries({ email: search.email, role: search.role, sort: search.sort })
            .filter((entry): entry is [string, string] => Boolean(entry[1])),
        ).toString()}
        currentQ={search.q}
        locale={locale}
        onColumns={setColumnPrefs}
        onApplied={(query) => {
          window.location.href = `${pagePath}?${query || 'all=1'}`
        }}
      />

      <p className="text-sm opacity-80">{labels.roleHelp}</p>
      {members.canTransfer ? <p className="text-sm opacity-80">{labels.transferConsequence}</p> : null}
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

      <form method="get" action={pagePath} className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end">
        <div>
          <label htmlFor="member-search" className="block font-medium">
            {labels.search}
          </label>
          <Input
            id="member-search"
            name="q"
            type="search"
            defaultValue={search.q ?? ''}
            placeholder={labels.searchPlaceholder}
            className="mt-1 min-h-11 w-full sm:w-auto"
          />
        </div>
        <div>
          <label htmlFor="member-role-filter" className="block font-medium">
            {labels.roleFilter}
          </label>
          <NativeSelect
            id="member-role-filter"
            name="role"
            defaultValue={search.role ?? ''}
            className="mt-1 min-h-11 w-full sm:w-auto"
          >
            <option value="">{labels.allRoles}</option>
            <option value="owner">{labels.owner}</option>
            <option value="admin">{labels.admin}</option>
            <option value="member">{labels.member}</option>
          </NativeSelect>
        </div>
        {search.sort ? <input type="hidden" name="sort" value={search.sort} /> : null}
        {search.limit ? <input type="hidden" name="limit" value={String(search.limit)} /> : null}
        <Button type="submit" variant="outline" className="min-h-11 w-full sm:w-auto">
          {labels.search}
        </Button>
        {search.q || search.role || search.email ? (
          <a className="cursor-pointer underline min-h-11 content-center" href={`${pagePath}${search.sort ? `?sort=${search.sort}` : ''}`}>
            {labels.clearFilters}
          </a>
        ) : null}
      </form>

      {members.members.length === 0 ? (
        <p role="status" className="text-sm opacity-80">
          {labels.none}
        </p>
      ) : (
        <div className="overflow-x-auto rounded-2xl">
          <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border">
            <thead>
              <tr>
                {columns.map((column) => (
                  <th key={column.key}>
                    {column.key === 'id' ? column.label : (
                      <a href={sortHref(pagePath, search, column.key)} aria-label={`${column.label} sort`}>
                        {column.label}
                      </a>
                    )}
                  </th>
                ))}
                <th>{labels.actions}</th>
              </tr>
            </thead>
            <tbody>
              {members.members.map((member) => {
                const isSelf = member.userId === members.currentUserId
                const showRoles =
                  members.canAssignWorkspaceRoles &&
                  (members.currentRole === 'owner' || members.currentRole === 'admin' || !isSelf)
                const showRoleForm =
                  members.canDelete && members.canTransfer && member.role !== 'owner' && !isSelf
                const showRemoveForm =
                  members.canDelete && !isSelf && (member.role !== 'admin' || members.canTransfer)
                return (
                  <tr key={member.id}>
                    {columns.map((column) => (
                      <td key={column.key}>
                        {column.key === 'id' ? member.id
                          : column.key === 'email' ? member.email
                            : column.key === 'role' ? roleLabel(member.role)
                              : member.createdAt.slice(0, 10)}
                      </td>
                    ))}
                    <td>
                      <div className="flex flex-col gap-4">
                        {showRoles ? (
                          <p className="text-sm">
                            {labels.workspaceRoles}:{' '}
                            {member.workspaceRoles.length === 0 ? (
                              labels.assignmentNone
                            ) : (
                              <span className="flex flex-wrap gap-1">
                                {member.workspaceRoles.map((name) => (
                                  <Badge key={name} >
                                    {name}
                                  </Badge>
                                ))}
                              </span>
                            )}
                          </p>
                        ) : null}
                        {showRoleForm ? (
                          <form method="post" onSubmit={(event) => void onRoleSubmit(event, member)}
                            data-webmcp-tool="member-role-update-v1"
                            data-webmcp-id={member.shortId}>
                            <input type="hidden" name="csrf" value={csrfToken} />
                            <input type="hidden" name="action" value="role" />
                            <input type="hidden" name="member_id" value={member.id} />
                            <label htmlFor={`role-${member.id}`} className="block text-sm font-medium">
                              {labels.adminStatus}
                            </label>
                            <NativeSelect
                              id={`role-${member.id}`}
                              name="role"
                              defaultValue={member.role === 'admin' ? 'admin' : 'member'}
                              className="mt-1 min-h-11 w-full"
                            >
                              <option value="admin">{labels.admin}</option>
                              <option value="member">{labels.member}</option>
                            </NativeSelect>
                            <fieldset className="mt-3">
                              <legend className="text-sm">{labels.adminChangeConsequence}</legend>
                              <label className="mt-2 flex min-h-11 items-center gap-2 text-sm">
                                <Checkbox name="confirm_role" value="yes" required  />
                                <span>{labels.adminChangeConfirm}</span>
                              </label>
                              <Button type="submit" data-webmcp-control="" className="mt-2 min-h-11 w-full sm:w-auto">
                                {labels.changeRole}
                              </Button>
                            </fieldset>
                          </form>
                        ) : null}
                        {showRemoveForm ? (
                          <form method="post" onSubmit={(event) => void onRemoveSubmit(event, member.id, false)}
                            data-webmcp-tool="member-remove-v1"
                            data-webmcp-id={member.shortId}>
                            <input type="hidden" name="csrf" value={csrfToken} />
                            <input type="hidden" name="action" value="remove" />
                            <input type="hidden" name="member_id" value={member.id} />
                            <p id={`remove-consequence-${member.id}`} className="text-sm opacity-80">
                              {labels.removeConsequence}
                            </p>
                            <label
                              htmlFor={`confirm-remove-${member.id}`}
                              className="mt-2 flex min-h-11 items-center gap-2 text-sm"
                            >
                              <Checkbox
                                id={`confirm-remove-${member.id}`}
                                name="confirm_remove"
                                value="yes"
                                required
                                aria-describedby={`remove-consequence-${member.id}`}
                              />
                              <span>{labels.removeConfirm}</span>
                            </label>
                            <Button type="submit" data-webmcp-control="" variant="destructive" className="mt-2 min-h-11 w-full sm:w-auto">
                              {labels.remove}
                            </Button>
                          </form>
                        ) : null}
                        {members.canTransfer && member.role !== 'owner' && !isSelf ? (
                          <a
                            href={`${base}/settings/ownership?memberId=${member.id}`}
                            className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}
                            data-webmcp-tool="ownership-transfer-v1"
                            data-webmcp-id={member.shortId}
                          >
                            {labels.transfer}
                          </a>
                        ) : null}
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      {pageCount > 1 ? (
        <nav aria-label={labels.title} className="flex flex-wrap items-center gap-4">
          {page > 1 ? (
            <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={pageHref(pagePath, search, page - 1)}>
              {labels.previous}
            </a>
          ) : null}
          <span className="text-sm">
            {page} / {pageCount}
          </span>
          {page < pageCount ? (
            <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={pageHref(pagePath, search, page + 1)}>
              {labels.next}
            </a>
          ) : null}
        </nav>
      ) : null}
    </div>
  )
}
