import { cardClass } from '../../../../components/ui/card'
import { invitationFieldErrors } from '../../../../lib/invitation-errors'
import { Table } from '../../../../components/ui/table'
import { Checkbox } from '../../../../components/ui/checkbox'
import { alertVariants } from '../../../../components/ui/alert'
import { Select as ShadcnSelect } from '../../../../components/ui/select'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { NumberInput } from '../../../../components/ui/number-input'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  createWorkspaceInvitation,
  loadWorkspaceInvitations,
  resendWorkspaceInvitation,
  revokeWorkspaceInvitation,
} from '../../../../server/workspace-invitations'
import type { WorkspaceInvitationItem } from '../../../../server/private-ui-types'
import { confirmedAction } from '../../../../confirmed-action'
import { clearInvitationBeforeHydration, readInvitationBeforeHydration } from '../../../../invitation-prehydration'

type Locale = 'en' | 'es'

// Legacy invitation strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Invitations', home: 'Home',
    signedOut: 'Sign in to manage invitations.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    create: 'Create invitation', creating: 'Creating…', email: 'Email',
    membershipStatus: 'Owner or admin status', member: 'Member', admin: 'Admin', role: 'Role',
    roles: 'Workspace roles', rolesHelp: 'Select at least one role for a non-admin. An admin can have roles for use after demotion.',
    roleUnavailable: 'Role unavailable',
    replace: 'Replace a pending invitation', noReplacement: 'Do not replace an invitation',
    replaceHelp: 'To replace an invitation, select it and enter the same email. Its old link will stop working.',
    lifetime: 'Lifetime (minutes)', optional: '(optional)',
    lifetimeDecrease: 'Decrease lifetime', lifetimeIncrease: 'Increase lifetime',
    empty: 'No invitations yet.', status: 'Status', expires: 'expires', actions: 'Actions',
    pending: 'pending', accepted: 'accepted', revoked: 'revoked', expired: 'expired',
    resend: 'Resend', revoke: 'Revoke', revokeConfirm: 'Revoke this invitation?',
    tableScroll: 'Scroll horizontally, or focus the table and use the arrow keys.',
    copyLink: 'Copy this invitation link', copy: 'Copy', copied: 'Copied',
    processed: 'The request was processed. If email delivery is unavailable, an invitation reader can share the link.',
    activeExists: 'An active invitation already exists for this email. Resend or revoke the pending invitation instead.',
    stale: 'This invitation is no longer available for that action. The list has been refreshed.',
    confirmRequired: 'Confirm invitation revocation to continue.',
    failure: 'The invitation could not be processed. Review the current list and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    restored: 'Your unsent invitation was restored.', discardDraft: 'Discard changes',
  },
  es: {
    title: 'Invitaciones', home: 'Inicio',
    signedOut: 'Inicia sesión para gestionar las invitaciones.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    create: 'Crear invitación', creating: 'Creando…', email: 'Correo electrónico',
    membershipStatus: 'Condición de propietario o administrador', member: 'Miembro', admin: 'Administrador', role: 'Rol',
    roles: 'Roles del espacio de trabajo', rolesHelp: 'Selecciona al menos un rol para quien no sea administrador. Un administrador puede tener roles para usarlos después de una degradación.',
    roleUnavailable: 'Rol no disponible',
    replace: 'Reemplazar una invitación pendiente', noReplacement: 'No reemplazar una invitación',
    replaceHelp: 'Para reemplazar una invitación, selecciónala e introduce el mismo correo. Su enlace anterior dejará de funcionar.',
    lifetime: 'Duración (minutos)', optional: '(opcional)',
    lifetimeDecrease: 'Reducir duración', lifetimeIncrease: 'Aumentar duración',
    empty: 'Aún no hay invitaciones.', status: 'Estado', expires: 'vence', actions: 'Acciones',
    pending: 'pendiente', accepted: 'aceptada', revoked: 'revocada', expired: 'vencida',
    resend: 'Reenviar', revoke: 'Revocar', revokeConfirm: '¿Revocar esta invitación?',
    tableScroll: 'Desplázate horizontalmente o enfoca la tabla y usa las teclas de flecha.',
    copyLink: 'Copia este enlace de invitación', copy: 'Copiar', copied: 'Copiado',
    processed: 'La solicitud se procesó. Si no se puede enviar el correo, una persona con acceso a las invitaciones puede compartir el enlace.',
    activeExists: 'Ya existe una invitación activa para este correo. Reenvía o revoca la invitación pendiente.',
    stale: 'Esta invitación ya no está disponible para esa acción. La lista se actualizó.',
    confirmRequired: 'Confirma la revocación de la invitación para continuar.',
    failure: 'No se pudo procesar la invitación. Revisa la lista actual e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    restored: 'Se restauró tu invitación sin enviar.', discardDraft: 'Descartar cambios',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/invitations')({
  // Keep the server-only handler out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../server/invitations-form')).handleInvitationsForm(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Invitations' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceInvitations({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: WorkspaceInvitationsPage,
})

function formatTime(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC',
  }).format(new Date(iso)) + ' UTC'
}

function WorkspaceInvitationsPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)
  const linkRef = useRef<HTMLInputElement>(null)

  const [preHydration, setPreHydration] = useState(readInvitationBeforeHydration)
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<'member' | 'admin'>('member')
  const [roleIds, setRoleIds] = useState<string[]>([])
  const [replaceId, setReplaceId] = useState('')
  const [lifetime, setLifetime] = useState('10080')
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [link, setLink] = useState('')
  const [deliveryWarning, setDeliveryWarning] = useState('')
  const [processed, setProcessed] = useState(false)
  const [copied, setCopied] = useState(false)
  const [revokeConfirmed, setRevokeConfirmed] = useState<Record<string, boolean>>({})
  const [draftReady, setDraftReady] = useState<string | null>(null)
  const [restored, setRestored] = useState(false)
  const draftContext = data.status === 'ok' && data.context.canCreate ? data.context : null
  const draftKey = draftContext && rootData?.shell?.user.id
    ? `invitation-draft:${rootData.shell.user.id}:${draftContext.workspaceId}` : null
  const dirty = email !== '' || role !== 'member' || roleIds.length > 0 || replaceId !== '' || lifetime !== '10080'

  useLayoutEffect(() => {
    if (!draftKey || !draftContext) {
      clearInvitationBeforeHydration()
      return
    }
    if (preHydration) {
      setEmail(preHydration.email)
      setRole(preHydration.role === 'admin' && draftContext.canAdmin ? 'admin' : 'member')
      setRoleIds(preHydration.roleIds.filter((id) => draftContext.roles.some((entry) => entry.id === id)))
      setReplaceId(draftContext.canRead && draftContext.canDelete && draftContext.invitations.some((item) => item.id === preHydration.replaceId && item.status === 'pending') ? preHydration.replaceId : '')
      setLifetime(preHydration.lifetime)
      setRestored(false)
      clearInvitationBeforeHydration()
      setPreHydration(null)
      setDraftReady(draftKey)
      return
    }
    setEmail(''); setRole('member'); setRoleIds([]); setReplaceId(''); setLifetime('10080')
    setRestored(false)
    try {
      const raw = sessionStorage.getItem(draftKey)
      const value: unknown = raw ? JSON.parse(raw) : null
      if (value && typeof value === 'object' && 'email' in value && typeof value.email === 'string'
        && 'role' in value && (value.role === 'member' || value.role === 'admin')
        && 'roleIds' in value && Array.isArray(value.roleIds) && value.roleIds.every((id) => typeof id === 'string')
        && 'replaceId' in value && typeof value.replaceId === 'string'
        && 'lifetime' in value && typeof value.lifetime === 'string') {
        setEmail(value.email)
        setRole(value.role === 'admin' && draftContext.canAdmin ? 'admin' : 'member')
        setRoleIds(value.roleIds.filter((id) => draftContext.roles.some((entry) => entry.id === id)))
        const replacement = value.replaceId
        setReplaceId(draftContext.canRead && draftContext.canDelete && draftContext.invitations.some((item) => item.id === replacement && item.status === 'pending') ? replacement : '')
        setLifetime(value.lifetime)
        setRestored(true)
      }
    } catch {
      // Storage may be unavailable or contain an invalid draft.
    }
    setDraftReady(draftKey)
  }, [draftKey])

  useEffect(() => {
    if (!draftKey || draftReady !== draftKey || !draftContext) return
    try {
      if (dirty) sessionStorage.setItem(draftKey, JSON.stringify({ email, role, roleIds, replaceId, lifetime }))
      else sessionStorage.removeItem(draftKey)
    } catch {
      // The form remains usable when storage is unavailable.
    }
  }, [draftKey, draftReady, dirty, email, role, roleIds, replaceId, lifetime, Boolean(draftContext)])

  useEffect(() => {
    if (!dirty || !draftContext || busy === 'create') return
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty, Boolean(draftContext), busy])


  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const roleName = (id: string) => context?.roles.find((entry) => entry.id === id)?.name ?? labels.roleUnavailable
  const roleLabel = (value: string) => value === 'admin' ? labels.admin : value === 'member' ? labels.member : value

  async function applyOutcome(
    outcome: Promise<{ status: number; result: { link?: string; deliveryWarning?: string } | null; problem: { code?: string; fields?: Record<string, string> } | null }>,
    onSuccess: (result: { link?: string; deliveryWarning?: string }) => Promise<void> | void,
  ) {
    try {
      const result = await outcome
      if (result.status === 401) {
        const returnTo = `/workspaces/${workspaceId}/settings/invitations`
        window.location.href = `/login?return_to=${encodeURIComponent(returnTo)}`
        return
      }
      if (result.status === 200 && result.result) {
        setError(null)
        setFields({})
        await onSuccess(result.result)
        return
      }
      const code = result.problem?.code
      setProcessed(false)
      const resultFields = invitationFieldErrors(result.problem, locale)
      setFields(resultFields)
      if (Object.keys(resultFields).length > 0) setError(labels.checkFields)
      else if (code === 'invitation-active') setError(labels.activeExists)
      else if (code === 'invitation-conflict' || code === 'invitation-not-found') setError(labels.stale)
      else if (code === 'confirmation-required') setError(labels.confirmRequired)
      else setError(labels.failure)
      await router.invalidate()
    } catch {
      setProcessed(false)
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  function showResult(result: { link?: string; deliveryWarning?: string }) {
    setCopied(false)
    if (result.link) {
      setLink(result.link)
      setDeliveryWarning(result.deliveryWarning ?? '')
      setProcessed(false)
    } else {
      setLink('')
      setDeliveryWarning('')
      setProcessed(true)
    }
  }

  async function onCreate() {
    if (busy !== null || !context) return
    setBusy('create')
    const body: { email: string; role: string; roleIds: string[]; lifetimeMinutes?: number; replaceInvitationId?: string } = {
      email: email.trim(), role, roleIds,
    }
    if (lifetime.trim() !== '') body.lifetimeMinutes = Number(lifetime)
    if (replaceId !== '') body.replaceInvitationId = replaceId
    await applyOutcome(createWorkspaceInvitation({ data: { workspaceId, body, csrf } }), async (result) => {
      showResult(result)
      if (draftKey) {
        try { sessionStorage.removeItem(draftKey) } catch { /* Storage may be unavailable. */ }
      }
      setRestored(false)
      setRole('member')
      setEmail('')
      setRoleIds([])
      setReplaceId('')
      setLifetime('10080')
      await router.invalidate()
    })
  }

  async function onResend(invitation: WorkspaceInvitationItem) {
    if (busy !== null) return
    setBusy(`resend:${invitation.id}`)
    await applyOutcome(resendWorkspaceInvitation({ data: { workspaceId, invitationId: invitation.id, csrf } }), async (result) => {
      showResult(result)
      await router.invalidate()
    })
  }

  async function onRevoke(invitation: WorkspaceInvitationItem) {
    await confirmedAction(busy === null && revokeConfirmed[invitation.id] === true, async () => {
      setBusy(`revoke:${invitation.id}`)
      await applyOutcome(
        revokeWorkspaceInvitation({ data: { workspaceId, invitationId: invitation.id, confirm: true, csrf } }),
        async () => {
          setRevokeConfirmed((current) => ({ ...current, [invitation.id]: false }))
          await router.invalidate()
        },
      )
    })
  }

  async function copyLink() {
    if (link === '') return
    try {
      await navigator.clipboard.writeText(link)
      setCopied(true)
    } catch {
      linkRef.current?.select()
    }
  }

  const pendingInvitations = (context?.invitations ?? []).filter((item) => item.status === 'pending')

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-2xl font-bold">{labels.title}</h1>
      {context ? <p className="text-sm opacity-80">{context.workspaceName}</p> : null}

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}
      {deliveryWarning ? (
        <div role="alert" className={alertVariants({ variant: 'warning', className: 'outline-none' })}>
          <span>{deliveryWarning}</span>
        </div>
      ) : null}
      {processed ? (
        <p role="status" className={alertVariants({ variant: 'success', className: 'outline-none' })}><span>{labels.processed}</span></p>
      ) : null}
      {link ? (
        <div className="flex flex-col gap-2">
          <label htmlFor="invitation-link" role="status">{labels.copyLink}</label>
          <div className="flex flex-wrap gap-2">
            <ShadcnInput
              id="invitation-link" ref={linkRef} type="text" readOnly value={link}
              aria-label={labels.copyLink} className="min-h-11 w-full max-w-xl"
            />
            <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} onClick={() => void copyLink()}>
              {copied ? labels.copied : labels.copy}
            </button>
          </div>
        </div>
      ) : null}

      {context?.canCreate ? (
        <section aria-labelledby="invitation-create-title" className={`${cardClass} min-w-0`}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="invitation-create-title" className="text-lg font-semibold">{labels.create}</h2>
            {restored ? <p role="status">{labels.restored}</p> : null}
            <form
              className="mt-4 flex min-w-0 flex-col gap-4"
              method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`}
              onSubmit={(event) => { event.preventDefault(); void onCreate() }}
            >
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="action" value="create" />
              <fieldset disabled={busy === 'create'} className="flex min-w-0 flex-col gap-4">
              <div>
                <label htmlFor="invite-email" className="mt-1 block font-medium">{labels.email}</label>
                <ShadcnInput
                  id="invite-email" name="email" type="email" required maxLength={320} autoComplete="off"
                  value={email} onChange={(event) => setEmail(event.target.value)}
                  aria-invalid={fields.email ? true : undefined}
                  aria-describedby={fields.email ? 'invite-email-error' : undefined}
                  className="mt-1 min-h-11 w-full max-w-md"
                />
                {fields.email ? <p id="invite-email-error" className="text-destructive mt-1 text-sm">{fields.email}</p> : null}
              </div>
              <div>
                <label htmlFor="invite-role" className="mt-1 block font-medium">{labels.membershipStatus}</label>
                <ShadcnSelect id="invite-role" name="role" value={role} onValueChange={(next) => setRole((typeof next === 'string' ? next : '') === 'admin' ? 'admin' : 'member')} aria-invalid={fields.role ? true : undefined} aria-describedby={fields.role ? 'invite-role-error' : undefined} className="mt-1 min-h-11 w-full max-w-md" items={[{ value: 'member', label: labels.member }, ...(context.canAdmin ? [{ value: 'admin', label: labels.admin }] : [])]} />
                {fields.role ? <p id="invite-role-error" className="text-destructive mt-1 text-sm">{fields.role}</p> : null}
              </div>
              <fieldset aria-describedby="invitation-roles-help" className="min-w-0">
                <legend className="font-medium">{labels.roles}</legend>
                <p id="invitation-roles-help" className="mt-1 text-sm opacity-80">{labels.rolesHelp}</p>
                <div className="mt-2 flex flex-col gap-2">
                  {context.roles.map((entry) => (
                    <label key={entry.id} className="flex min-h-11 items-center gap-2">
                      <Checkbox name="role_ids" value={entry.id}
                        checked={roleIds.includes(entry.id)}
                        aria-invalid={fields.roleIds ? true : undefined}
                        aria-describedby={fields.roleIds ? 'invite-roles-error' : undefined}
                        onChange={(event) => setRoleIds((current) =>
                          event.target.checked ? [...current, entry.id] : current.filter((id) => id !== entry.id),
                        )}
                      />
                      <span>{entry.name}</span>
                    </label>
                  ))}
                </div>
                {fields.roleIds ? <p id="invite-roles-error" className="text-destructive mt-1 text-sm">{fields.roleIds}</p> : null}
              </fieldset>
              {context.canRead && context.canDelete ? (
                <div>
                  <label htmlFor="replace-invitation" className="mt-1 block font-medium">{labels.replace}</label>
                  <ShadcnSelect id="replace-invitation" name="replace_invitation_id" value={replaceId} onValueChange={(next) => setReplaceId((typeof next === 'string' ? next : ''))} aria-describedby="replace-invitation-help" className="mt-1 min-h-11 w-full max-w-md" items={[{ value: '', label: labels.noReplacement }, ...pendingInvitations.map((item) => (
                      ({ value: String(item.id), label: item.email })
                    ))]} />
                  <p id="replace-invitation-help" className="mt-1 text-sm opacity-80">{labels.replaceHelp}</p>
                </div>
              ) : null}
              <div>
                <label htmlFor="invite-life" className="mt-1 block font-medium">
                  {labels.lifetime} {labels.optional}
                </label>
                <NumberInput
                  id="invite-life" name="lifetime" min={1} max={43200} step={1}
                  value={lifetime === '' || !Number.isFinite(Number(lifetime)) ? null : Number(lifetime)}
                  onValueChange={(next) => setLifetime(next === null ? '' : String(next))}
                  decrementLabel={labels.lifetimeDecrease} incrementLabel={labels.lifetimeIncrease}
                  aria-invalid={fields.lifetime ? true : undefined}
                  aria-describedby={fields.lifetime ? 'invite-life-error' : undefined}
                  className="mt-1 min-h-11 w-full max-w-md"
                />
                {fields.lifetime ? <p id="invite-life-error" className="text-destructive mt-1 text-sm">{fields.lifetime}</p> : null}
              </div>
              <div>
                <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
                  {busy === 'create' ? labels.creating : labels.create}
                </button>
              </div>
              {dirty ? (
                <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} onClick={() => {
                  setEmail(''); setRole('member'); setRoleIds([]); setReplaceId(''); setLifetime('10080')
                  setRestored(false)
                }}>{labels.discardDraft}</button>
              ) : null}
              </fieldset>
            </form>
          </div>
        </section>
      ) : null}

      {context?.canRead ? (
        <section aria-labelledby="invitation-list-title" className={`${cardClass} min-w-0`}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="invitation-list-title" className="text-lg font-semibold">{labels.title}</h2>
            {context.invitations.length === 0 ? (
              <p className="mt-4">{labels.empty}</p>
            ) : (
              <>
                <p id="invitation-table-scroll-help" className="mt-2 text-sm opacity-80">{labels.tableScroll}</p>
                <div
                  className="table-wrap mt-4 overflow-x-auto"
                  tabIndex={0} role="region" aria-labelledby="invitation-list-title"
                  aria-describedby="invitation-table-scroll-help"
                >
                  <Table>
                    <caption className="sr-only">{labels.title}</caption>
                    <thead>
                      <tr>
                        <th scope="col">{labels.email}</th>
                        <th scope="col">{labels.role}</th>
                        <th scope="col">{labels.status}</th>
                        <th scope="col">{labels.expires}</th>
                        <th scope="col">{labels.actions}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {context.invitations.map((invitation) => (
                        <tr key={invitation.id}>
                          <th scope="row">{invitation.email}</th>
                          <td>
                            {roleLabel(invitation.role)}
                            {invitation.roleIds.length > 0 ? (
                              <ul className="mt-1 list-inside list-disc">
                                {invitation.roleIds.map((id) => <li key={id}>{roleName(id)}</li>)}
                              </ul>
                            ) : null}
                          </td>
                          <td>{labels[invitation.status] ?? invitation.status}</td>
                          <td>{formatTime(locale, invitation.expiresAt)}</td>
                          <td>
                            <div className="flex flex-wrap items-center gap-2"
                              data-webmcp-tool={context.canDelete && invitation.status === 'pending' ? 'invitation-revoke-v1' : undefined}
                              data-webmcp-id={context.canDelete && invitation.status === 'pending' ? invitation.id : undefined}>
                              {context.canResend && (invitation.status === 'pending' || invitation.status === 'expired') ? (
                                <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`} onSubmit={(event) => { event.preventDefault(); void onResend(invitation) }}>
                                  <input type="hidden" name="csrf" value={csrf} />
                                  <input type="hidden" name="action" value="resend" />
                                  <input type="hidden" name="invitation_id" value={invitation.id} />
                                <button
                                  type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                                  disabled={busy !== null}
                                  aria-label={`${labels.resend}: ${invitation.email}`}
                                >
                                  {labels.resend}
                                </button>
                                </form>
                              ) : null}
                              {context.canDelete && invitation.status === 'pending' ? (
                                <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`} onSubmit={(event) => { event.preventDefault(); void onRevoke(invitation) }}>
                                  <input type="hidden" name="csrf" value={csrf} />
                                  <input type="hidden" name="action" value="revoke" />
                                  <input type="hidden" name="invitation_id" value={invitation.id} />
                                  <label className="flex min-h-11 items-center gap-2">
                                    {/* Native checkbox: SDK checkbox renders a button, so prepareWebMCP would focus it instead of the revoke button (member-role NativeSelectField precedent). */}
                                    <input
                                      type="checkbox"
                                      data-webmcp-control=""
                                      name="confirm" value="yes" required
                                      checked={revokeConfirmed[invitation.id] === true}
                                      aria-label={`${labels.revokeConfirm} ${invitation.email}`}
                                      onChange={(event) => setRevokeConfirmed((current) => ({ ...current, [invitation.id]: event.target.checked }))}
                                      className="size-4 shrink-0 accent-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50"
                                    />
                                    <span>{labels.revokeConfirm}</span>
                                  </label>
                                  <button
                                    data-webmcp-control=""
                                    data-webmcp-focus-disabled=""
                                    type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                                    disabled={busy !== null}
                                    aria-disabled={busy !== null || revokeConfirmed[invitation.id] !== true}
                                    aria-label={`${labels.revoke}: ${invitation.email}`}
                                  >
                                    {labels.revoke}
                                  </button>
                                </form>
                              ) : null}
                            </div>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                </div>
              </>
            )}
          </div>
        </section>
      ) : null}
    </div>
  )
}
