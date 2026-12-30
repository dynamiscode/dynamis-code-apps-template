import { useEffect, useRef, useState } from 'react'
import { getRouteApi } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useLocale } from '../lib/locale'
import { loadWorkspaceMembers } from '../server/workspace-members'
import type { WorkspaceMember, WorkspaceMembersContext } from '../server/private-ui-types'
import {
  applyAssignment, inspectAssignments, previewAssignment,
  type AssignmentContext, type AssignmentRequest, type AssignmentReview,
} from '../server/role-assignments'
import { Button } from './ui/button'
import { Dialog } from './ui/dialog'
import { Input } from './ui/input'

const root = getRouteApi('__root__')
type Person = Pick<WorkspaceMember, 'id' | 'email'>
type Subject = { roleId: string } | { person: Person }
type Props = { workspaceId: number } & (
  | { role: { id: string; name: string }; count: number }
  | { member: WorkspaceMember; editable: boolean }
)

export function RoleAssignments(props: Props) {
  const es = useLocale() === 'es'
  const [subject, setSubject] = useState<Subject>()
  const trigger = useRef<HTMLButtonElement | null>(null)
  const fallback = useRef<HTMLButtonElement | null>(null)
  function open(button: HTMLButtonElement, next: Subject) {
    trigger.current = button
    setSubject(next)
  }
  function close() {
    setSubject(undefined)
    requestAnimationFrame(() => (trigger.current?.isConnected ? trigger.current : fallback.current)?.focus())
  }
  return <>
    {'role' in props ? (
      <Button type="button" variant="link" className="min-h-11 px-1 underline"
        onClick={e => open(e.currentTarget, { roleId: props.role.id })}>
        {es ? 'Miembros' : 'Members'}: {props.count}<span className="sr-only"> · {props.role.name}</span>
      </Button>
    ) : (
      <span className="flex flex-wrap items-center gap-1">
        {props.member.assignments?.map(role => (
          <Button key={role.id} type="button" variant="secondary" className="h-auto min-h-11 max-w-full whitespace-normal px-2 underline"
            onClick={e => open(e.currentTarget, { roleId: role.id })}>
            {role.name}<span className="sr-only"> · {props.member.email}</span>
          </Button>
        ))}
        {props.editable && (
          <Button type="button" ref={fallback} variant="link" className="min-h-11 px-1 underline"
            onClick={e => open(e.currentTarget, { person: props.member })}>
            {es ? 'Revisar roles' : 'Review roles'}<span className="sr-only"> · {props.member.email}</span>
          </Button>
        )}
      </span>
    )}
    {subject && <Inspector key={props.workspaceId} workspaceId={props.workspaceId} start={subject} close={close} />}
  </>
}

type Review = { change: AssignmentRequest; impact: AssignmentReview }
type View = { members: WorkspaceMembersContext; csrf: string; role?: AssignmentContext }
type Failure = 'stale' | 'unavailable' | 'unknown' | 'load'

function Inspector({ workspaceId, start, close }: { workspaceId: number; start: Subject; close: () => void }) {
  const es = useLocale() === 'es'
  const workspace = root.useLoaderData()?.shell?.workspaces.find(item => item.id === workspaceId)
  const queryClient = useQueryClient()
  const [subject, setSubject] = useState(start)
  const [page, setPage] = useState(1)
  const [email, setEmail] = useState('')
  const [view, setView] = useState<View>()
  const [review, setReview] = useState<Review>()
  const [failure, setFailure] = useState<Failure>()
  const [saved, setSaved] = useState('')
  const [pending, setPending] = useState(false)
  const [revision, setRevision] = useState(0)
  const heading = useRef<HTMLHeadingElement>(null)
  const returnTo = useRef<AssignmentRequest | null>(null)
  const actionButton = useRef<HTMLButtonElement | null>(null)
  const roleId = 'roleId' in subject ? subject.roleId : undefined
  const person = 'person' in subject ? subject.person : undefined
  const messages = {
    stale: es ? 'El acceso cambió. Comprueba los roles y vuelve a revisar.' : 'Access changed. Check the roles and review again.',
    unavailable: es ? 'No tienes acceso a esta acción.' : 'This action is unavailable with your current access.',
    unknown: es ? 'No pudimos confirmar el cambio. Comprueba los roles actuales antes de continuar.' : 'Change unconfirmed. Check current roles before continuing.',
    load: es ? 'No pudimos cargar los roles.' : 'Could not load roles.',
  }

  useEffect(() => {
    let current = true
    setView(undefined)
    setFailure(undefined)
    async function read() {
      const [list, inspection] = await Promise.all([
        loadWorkspaceMembers({ data: person
          ? { workspaceId, email: person.email }
          : { workspaceId, email, role: 'member', page, limit: 20 } }),
        roleId ? inspectAssignments({ data: { workspaceId, roleId } }) : undefined,
      ])
      if (!current) return
      if (list.status !== 'ok' || !list.csrf || list.members.blind || !list.members.canAssignWorkspaceRoles ||
        (inspection && inspection.status !== 'ok')) {
        setFailure('unavailable')
        return
      }
      if (person && !list.members.members.some(m => m.id === person.id && m.role === 'member' && m.userId !== list.members.currentUserId)) {
        setFailure('stale')
        return
      }
      setView({ members: list.members, csrf: list.csrf, role: inspection?.view })
    }
    void read().catch(() => { if (current) setFailure('load') })
    return () => { current = false }
  }, [workspaceId, roleId, person, email, page, revision])

  useEffect(() => {
    if (returnTo.current && actionButton.current) {
      actionButton.current.focus()
      returnTo.current = null
    } else heading.current?.focus()
  }, [view, review, failure])

  function pivot(next: Subject) {
    setView(undefined)
    setSaved('')
    setSubject(next)
    setPage(1)
    setEmail('')
  }

  async function refreshLists() {
    await Promise.all(['workspace-members', 'workspace-roles', 'role-detail'].map(root =>
      queryClient.invalidateQueries({ queryKey: [root, { workspaceId }] })))
  }

  async function request(change: AssignmentRequest) {
    if (!view || pending) return
    setSaved('')
    setPending(true)
    try {
      const { status, result } = await previewAssignment({ data: { ...change, workspaceId, csrf: view.csrf } })
      if (status === 200 && result?.previewToken && result.id === change.memberId) setReview({ change, impact: result })
      else setFailure(status === 409 ? 'stale' : status === 401 || status === 403 ? 'unavailable' : 'load')
    } catch {
      setFailure('load')
    } finally {
      setPending(false)
    }
  }

  async function confirm() {
    if (!review || !view || pending) return
    const { impact, change } = review
    setPending(true)
    try {
      const result = await applyAssignment({ data: { ...change, workspaceId, csrf: view.csrf, previewToken: impact.previewToken, confirm: true } })
      if (result.saved) {
        setSaved((change.action === 'add' ? (es ? 'Rol agregado' : 'Role added') : (es ? 'Rol quitado' : 'Role removed')) +
          ' · ' + impact.roleName + ' · ' + impact.email)
        setRevision(n => n + 1)
      } else {
        setFailure(result.status === 409 ? 'stale' : result.status === 401 || result.status === 403 ? 'unavailable' : 'unknown')
      }
    } catch {
      setFailure('unknown')
    } finally {
      setReview(undefined)
      setView(undefined)
      setPending(false)
      void refreshLists().catch(() => setFailure('load'))
    }
  }

  function action(id: number, role: string, assigned: boolean, name: string) {
    return <Button type="button" variant="outline" disabled={pending}
      ref={returnTo.current?.memberId === id && returnTo.current.roleId === role ? actionButton : undefined}
      onClick={() => void request({ memberId: id, roleId: role, action: assigned ? 'remove' : 'add' })}>
      {assigned ? (es ? 'Quitar rol' : 'Remove role') : (es ? 'Agregar rol' : 'Add role')}
      <span className="sr-only"> · {name}</span>
    </Button>
  }

  const role = view?.role
  const target = view?.members.members.find(m => m.id === person?.id)
  const impact = review?.impact
  const adding = review?.change.action === 'add'
  const title = es ? 'Acceso por rol' : 'Role access'
  return (
    <Dialog open surface="panel" title={title} closeLabel={es ? 'Cerrar' : 'Close'} onClose={close} preventClose={pending}>
      <div className="grid min-w-0 gap-4 [overflow-wrap:anywhere]">
        <p>{workspace?.name || (es ? 'Espacio de trabajo' : 'Workspace')} (#{workspaceId})</p>
        <h3 tabIndex={-1} ref={heading} className="font-semibold">
          {failure ? messages[failure] : impact ? (es ? 'Revisar cambio' : 'Review change') : role?.name ?? target?.email ?? (es ? 'Cargando…' : 'Loading…')}
        </h3>
        {saved && <p role="status">{saved}</p>}
        {pending && <p role="status">{es ? 'Procesando…' : 'Working…'}</p>}
        {failure ? (
          <Button type="button" variant="outline" onClick={() => { setRevision(n => n + 1); void refreshLists().catch(() => setFailure('load')) }}>
            {es ? 'Comprobar roles actuales' : 'Check current roles'}
          </Button>
        ) : impact ? (
          <>
            <p>{impact.email} · {es ? 'Miembro' : 'Member'}</p>
            <p><strong>{adding ? (es ? 'Agregar' : 'Add') : (es ? 'Quitar' : 'Remove')} · {impact.roleName}</strong></p>
            <p>{es ? 'Conserva' : 'Keeps'} · {impact.retained.join(', ') || (es ? 'Ningún otro rol' : 'No other roles')}</p>
            {impact.gains.length > 0 && <p>{es ? 'Obtiene' : 'Gains'} · {impact.gains.map(p => permission(p, es)).join(', ')}</p>}
            {impact.losses.length > 0 && <p>{es ? 'Pierde' : 'Loses'} · {impact.losses.map(p => permission(p, es)).join(', ')}</p>}
            {impact.uncertain && <>
              <p role="alert">{es ? 'El acceso depende de las condiciones de cada registro.' : 'Access depends on record conditions.'}</p>
              <div><h4 className="font-semibold">{es ? 'Ahora' : 'Current access'}</h4><Grants grants={impact.before} es={es} /></div>
              <div><h4 className="font-semibold">{es ? 'Después del cambio' : 'After this change'}</h4><Grants grants={impact.after} es={es} /></div>
            </>}
            {impact.becomesRoleless && <p role="alert">{es ? 'Es su último rol.' : 'This is their last role.'}</p>}
            {impact.becomesPermissionless && <p role="alert">{es ? 'Perderá todos los permisos del espacio.' : 'They will lose all workspace permissions.'}</p>}
            <div className="flex flex-wrap gap-2">
              <Button type="button" disabled={pending} onClick={() => void confirm()}>
                {adding ? (es ? 'Confirmar asignación' : 'Confirm addition') : (es ? 'Confirmar retiro' : 'Confirm removal')}
              </Button>
              <Button type="button" variant="outline" disabled={pending} onClick={() => {
                returnTo.current = review.change
                setReview(undefined)
              }}>{es ? 'Cancelar' : 'Cancel'}</Button>
            </div>
          </>
        ) : view && role ? (
          <>
            <div>
              <h4 className="font-semibold">{es ? 'Permisos, incluidos los heredados' : 'Permissions including inherited access'}</h4>
              <Grants grants={role.grants} es={es} />
            </div>
            <h4 className="font-semibold">{es ? 'Asignaciones directas' : 'Direct assignments'} · {role.members.length}</h4>
            {role.members.map(m => <div key={m.id} className="flex flex-wrap items-center justify-between gap-2">
              {m.canRemove ? <>
                <Button type="button" variant="link" className="h-auto max-w-full whitespace-normal px-0 underline" disabled={pending}
                  onClick={() => pivot({ person: m })}>{m.email}</Button>
                {action(m.id, role.id, true, m.email)}
              </> : <span>{m.email} · {m.status}</span>}
            </div>)}
            <form className="flex flex-wrap items-end gap-2" onSubmit={e => {
              e.preventDefault()
              setEmail(String(new FormData(e.currentTarget).get('email') ?? '').trim())
              setPage(1)
            }}>
              <label className="min-w-0 flex-1">{es ? 'Buscar por correo' : 'Find by email'}
                <Input type="search" name="email" defaultValue={email} disabled={pending} />
              </label>
              <Button type="submit" variant="outline" disabled={pending}>{es ? 'Buscar' : 'Search'}</Button>
            </form>
            {view.members.members.length === 0 && <p>{es ? 'No hay coincidencias.' : 'No matching members.'}</p>}
            {view.members.members.filter(m => m.userId !== view.members.currentUserId && !role.members.some(h => h.id === m.id)).map(m =>
              <div key={m.id} className="flex flex-wrap items-center justify-between gap-2">
                <span>{m.email}</span>{action(m.id, role.id, false, m.email)}
              </div>)}
            <div className="flex flex-wrap gap-2">
              {page > 1 && <Button type="button" variant="outline" disabled={pending} onClick={() => setPage(page - 1)}>{es ? 'Anterior' : 'Previous'}</Button>}
              {page * view.members.limit < view.members.total && <Button type="button" variant="outline" disabled={pending} onClick={() => setPage(page + 1)}>{es ? 'Siguiente' : 'Next'}</Button>}
            </div>
          </>
        ) : view && target ? (
          <>
            {!view.members.availableRoles?.length && <p>{es ? 'No hay roles disponibles.' : 'No roles available.'}</p>}
            {view.members.availableRoles?.map(r => {
              const assigned = target.assignments?.some(a => a.id === r.id) ?? false
              return <div key={r.id} className="flex flex-wrap items-center justify-between gap-2">
                <Button type="button" variant="link" disabled={pending} className="h-auto max-w-full whitespace-normal px-0 underline"
                  onClick={() => pivot({ roleId: r.id })}>{r.name}</Button>
                {action(target.id, r.id, assigned, r.name)}
              </div>
            })}
          </>
        ) : null}
      </div>
    </Dialog>
  )
}

function Grants({ grants, es }: { grants: AssignmentContext['grants']; es: boolean }) {
  if (!grants.length) return <p>{es ? 'Sin permisos' : 'No permissions'}</p>
  function condition(value: string) {
    if (value === 'created_by_current_member') return es ? 'registros que creó' : 'records they created'
    if (value === 'assigned_to_current_member') return es ? 'registros que tiene asignados' : 'records assigned to them'
    return value
  }
  return <>{grants.map((grant, i) => <p key={i}>{permission(grant.permission, es)}
    {grant.conditions.length > 0 && ' · ' + grant.conditions.map(condition).join(es ? ' y ' : ' and ')}</p>)}</>
}

function permission(value: string, es: boolean) {
  switch (value) {
    case 'clients:read': return es ? 'Ver clientes' : 'View clients'
    case 'members:read': return es ? 'Ver miembros' : 'View members'
    case 'members:delete': return es ? 'Eliminar miembros' : 'Remove members'
    case 'workspace:read': return es ? 'Ver espacio de trabajo' : 'View workspace'
    default: return value
  }
}
