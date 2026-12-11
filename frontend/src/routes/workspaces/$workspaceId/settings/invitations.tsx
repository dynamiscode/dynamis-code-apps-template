import { Alert } from '../../../../components/ui/alert'
import { Checkbox } from '../../../../components/ui/checkbox'
import { Button } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { busyFormOptions, useAppForm } from '../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect } from '@tanstack/react-router'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import {
  checkWorkspaceInvitation,
  createWorkspaceInvitation,
  workspaceInvitationsOptions,
  resendWorkspaceInvitation,
  revokeWorkspaceInvitation,
  type WorkspaceInvitationsView,
} from '../../../../server/workspace-invitations'
import type { WorkspaceInvitationItem } from '../../../../server/private-ui-types'
import { confirmedAction } from '../../../../confirmed-action'
import { clearInvitationBeforeHydration, readInvitationBeforeHydration } from '../../../../invitation-prehydration'

// TABLE-26 core-only: no sort/page/filter search params exist on this
// route, so no optional features (and no client row models beyond the
// core model) are registered. Loader data carries the full list.
const invitationTableFeatures = tableFeatures({})
type InvitationTableFeatures = typeof invitationTableFeatures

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

// ROUTER-16 pattern (audit/members): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/invitations')({
  // Keep the server-only handler out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../server/invitations-form')).handleInvitationsForm(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Invitations' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: invitations is critical page data, so await (no .catch noop);
    // signed-out redirect guard preserved exactly as before.
    const result = await context.queryClient.query(workspaceInvitationsOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    if (result.status === 'ok' && import.meta.env.DEV && result.context.invitations.length > 500) {
      console.warn(`[R210] /workspaces/$workspaceId/settings/invitations loader returned ${result.context.invitations.length} rows (>500)`)
    }
    return result
  },
  pendingComponent: RoutePending,
  component: WorkspaceInvitationsPage,
})

function formatTime(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC',
  }).format(new Date(iso)) + ' UTC'
}

function WorkspaceInvitationsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspaceInvitationsContent, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <WorkspaceInvitationsStatusView data={loaderData} />
  }
  return <WorkspaceInvitationsContent workspaceIdNum={workspaceIdNum} />
}

function WorkspaceInvitationsStatusView({ data }: { data: WorkspaceInvitationsView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  return null
}

function WorkspaceInvitationsContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Form draft state below is
  // untouched: it is seeded once from this data and never reset by a
  // query refetch. Any cold suspend is covered by the route
  // pendingComponent inside the shell.
  const routeWorkspaceId = workspaceIdNum
  const { data } = useSuspenseQuery(workspaceInvitationsOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)
  const linkRef = useRef<HTMLInputElement>(null)

  const [preHydration, setPreHydration] = useState(readInvitationBeforeHydration)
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
  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const createForm = useAppForm(busyFormOptions({
    busyKey: 'create', setBusy,
    defaultValues: { email: '', role: 'member' as 'member' | 'admin', roleIds: [] as string[], replaceId: '', lifetime: '10080' },
    onSubmit: async (value) => {
      if (!context) return
      const body: { email: string; role: string; roleIds: string[]; lifetimeMinutes?: number; replaceInvitationId?: string } = {
        email: value.email.trim(), role: value.role, roleIds: value.roleIds,
      }
      if (value.lifetime.trim() !== '') body.lifetimeMinutes = Number(value.lifetime)
      if (value.replaceId !== '') body.replaceInvitationId = value.replaceId
      await applyOutcome(createWorkspaceInvitation({ data: { workspaceId, body, csrf } }), async (result) => {
        showResult(result)
        if (draftKey) {
          try { sessionStorage.removeItem(draftKey) } catch { /* Storage may be unavailable. */ }
        }
        setRestored(false)
        createForm.setFieldValue('role', 'member')
        createForm.setFieldValue('email', '')
        createForm.setFieldValue('roleIds', [])
        createForm.setFieldValue('replaceId', '')
        createForm.setFieldValue('lifetime', '10080')
        await queryClient.invalidateQueries({ queryKey: ['workspace-invitations', { workspaceId: routeWorkspaceId }] })
      })
    },
  }))
  // FORM-08: availability peek shared by onChangeAsync/onBlurAsync. Any
  // failure resolves undefined — submit-time validation stays authoritative.
  const peekEmail = async ({ value, signal }: { value: string; signal: AbortSignal }): Promise<string | undefined> => {
    const email = value.trim()
    if (!email || !csrf || signal.aborted) return undefined
    try {
      const replaceId = createForm.getFieldValue('replaceId')
      const result = await checkWorkspaceInvitation({
        data: { workspaceId, email, ...(replaceId ? { replaceInvitationId: replaceId } : {}), csrf },
      })
      if (signal.aborted) return undefined
      return result.available === false ? labels.activeExists : undefined
    } catch {
      return undefined
    }
  }
  const values = useSelector(createForm.store, (state) => state.values)
  const dirty = values.email !== '' || values.role !== 'member' || values.roleIds.length > 0 || values.replaceId !== '' || values.lifetime !== '10080'

  useLayoutEffect(() => {
    if (!draftKey || !draftContext) {
      clearInvitationBeforeHydration()
      return
    }
    if (preHydration) {
      createForm.setFieldValue('email', preHydration.email)
      createForm.setFieldValue('role', preHydration.role === 'admin' && draftContext.canAdmin ? 'admin' : 'member')
      createForm.setFieldValue('roleIds', preHydration.roleIds.filter((id) => draftContext.roles.some((entry) => entry.id === id)))
      createForm.setFieldValue('replaceId', draftContext.canRead && draftContext.canDelete && draftContext.invitations.some((item) => item.id === preHydration.replaceId && item.status === 'pending') ? preHydration.replaceId : '')
      createForm.setFieldValue('lifetime', preHydration.lifetime)
      setRestored(false)
      clearInvitationBeforeHydration()
      setPreHydration(null)
      setDraftReady(draftKey)
      return
    }
    createForm.setFieldValue('email', ''); createForm.setFieldValue('role', 'member'); createForm.setFieldValue('roleIds', []); createForm.setFieldValue('replaceId', ''); createForm.setFieldValue('lifetime', '10080')
    setRestored(false)
    try {
      const raw = sessionStorage.getItem(draftKey)
      const value: unknown = raw ? JSON.parse(raw) : null
      if (value && typeof value === 'object' && 'email' in value && typeof value.email === 'string'
        && 'role' in value && (value.role === 'member' || value.role === 'admin')
        && 'roleIds' in value && Array.isArray(value.roleIds) && value.roleIds.every((id) => typeof id === 'string')
        && 'replaceId' in value && typeof value.replaceId === 'string'
        && 'lifetime' in value && typeof value.lifetime === 'string') {
        createForm.setFieldValue('email', value.email)
        createForm.setFieldValue('role', value.role === 'admin' && draftContext.canAdmin ? 'admin' : 'member')
        createForm.setFieldValue('roleIds', value.roleIds.filter((id) => draftContext.roles.some((entry) => entry.id === id)))
        const replacement = value.replaceId
        createForm.setFieldValue('replaceId', draftContext.canRead && draftContext.canDelete && draftContext.invitations.some((item) => item.id === replacement && item.status === 'pending') ? replacement : '')
        createForm.setFieldValue('lifetime', value.lifetime)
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
      if (dirty) sessionStorage.setItem(draftKey, JSON.stringify({ email: values.email, role: values.role, roleIds: values.roleIds, replaceId: values.replaceId, lifetime: values.lifetime }))
      else sessionStorage.removeItem(draftKey)
    } catch {
      // The form remains usable when storage is unavailable.
    }
  }, [draftKey, draftReady, dirty, values, Boolean(draftContext)])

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

  const roleName = (id: string) => context?.roles.find((entry) => entry.id === id)?.name ?? labels.roleUnavailable
  const roleLabel = (value: string) => value === 'admin' ? labels.admin : value === 'member' ? labels.member : value

  const invitationColumns: ColumnDef<InvitationTableFeatures, WorkspaceInvitationItem>[] = [
    {
      id: 'email',
      header: labels.email,
      accessorFn: (invitation) => invitation.email,
      cell: ({ row }) => row.original.email,
    },
    {
      id: 'role',
      header: labels.role,
      accessorFn: (invitation) => invitation.role,
      cell: ({ row }) => (
        <>
          {roleLabel(row.original.role)}
          {row.original.roleIds.length > 0 ? (
            <ul className="mt-1 list-inside list-disc">
              {row.original.roleIds.map((id) => <li key={id}>{roleName(id)}</li>)}
            </ul>
          ) : null}
        </>
      ),
    },
    {
      id: 'status',
      header: labels.status,
      accessorFn: (invitation) => invitation.status,
      cell: ({ row }) => labels[row.original.status] ?? row.original.status,
    },
    {
      id: 'expires',
      header: labels.expires,
      accessorFn: (invitation) => invitation.expiresAt,
      cell: ({ row }) => formatTime(locale, row.original.expiresAt),
    },
    {
      id: 'actions',
      header: labels.actions,
      accessorFn: (invitation) => invitation.id,
      cell: ({ row }) => {
        const invitation = row.original
        return (
          <div className="flex flex-wrap items-center gap-2"
            data-webmcp-tool={context?.canDelete && invitation.status === 'pending' ? 'invitation-revoke-v1' : undefined}
            data-webmcp-id={context?.canDelete && invitation.status === 'pending' ? invitation.id : undefined}>
            {context?.canResend && (invitation.status === 'pending' || invitation.status === 'expired') ? (
              <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`} onSubmit={(event) => { event.preventDefault(); void onResend(invitation) }}>
                <input type="hidden" name="csrf" value={csrf} />
                <input type="hidden" name="action" value="resend" />
                <input type="hidden" name="invitation_id" value={invitation.id} />
              <Button
                type="submit" variant="outline" className="min-h-11"
                disabled={busy !== null}
                aria-label={`${labels.resend}: ${invitation.email}`}
              >
                {labels.resend}
              </Button>
              </form>
            ) : null}
            {context?.canDelete && invitation.status === 'pending' ? (
              <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`} onSubmit={(event) => { event.preventDefault(); void onRevoke(invitation) }}>
                <input type="hidden" name="csrf" value={csrf} />
                <input type="hidden" name="action" value="revoke" />
                <input type="hidden" name="invitation_id" value={invitation.id} />
                <label className="flex min-h-11 items-center gap-2">
                  <Checkbox
                    data-webmcp-control=""
                    name="confirm" value="yes" required
                    checked={revokeConfirmed[invitation.id] === true}
                    aria-label={`${labels.revokeConfirm} ${invitation.email}`}
                    onChange={(event) => setRevokeConfirmed((current) => ({ ...current, [invitation.id]: event.target.checked }))}
                  />
                  <span>{labels.revokeConfirm}</span>
                </label>
                <Button
                  data-webmcp-control=""
                  data-webmcp-focus-disabled=""
                  type="submit" variant="outline" className="min-h-11"
                  disabled={busy !== null}
                  aria-disabled={busy !== null || revokeConfirmed[invitation.id] !== true}
                  aria-label={`${labels.revoke}: ${invitation.email}`}
                >
                  {labels.revoke}
                </Button>
              </form>
            ) : null}
          </div>
        )
      },
    },
  ]

  const table = useTable({ features: invitationTableFeatures, columns: invitationColumns, data: data.status === 'ok' ? data.invitations : [] })

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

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
      const resultFields = result.problem?.fields ?? {}
      setFields(resultFields)
      if (Object.keys(resultFields).length > 0) setError(labels.checkFields)
      else if (code === 'invitation-active') setError(labels.activeExists)
      else if (code === 'invitation-conflict' || code === 'invitation-not-found') setError(labels.stale)
      else if (code === 'confirmation-required') setError(labels.confirmRequired)
      else setError(labels.failure)
      await queryClient.invalidateQueries({ queryKey: ['workspace-invitations', { workspaceId: routeWorkspaceId }] })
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

  async function onResend(invitation: WorkspaceInvitationItem) {
    if (busy !== null) return
    setBusy(`resend:${invitation.id}`)
    await applyOutcome(resendWorkspaceInvitation({ data: { workspaceId, invitationId: invitation.id, csrf } }), async (result) => {
      showResult(result)
      await queryClient.invalidateQueries({ queryKey: ['workspace-invitations', { workspaceId: routeWorkspaceId }] })
    })
  }

  async function onRevoke(invitation: WorkspaceInvitationItem) {
    await confirmedAction(busy === null && revokeConfirmed[invitation.id] === true, async () => {
      setBusy(`revoke:${invitation.id}`)
      await applyOutcome(
        revokeWorkspaceInvitation({ data: { workspaceId, invitationId: invitation.id, confirm: true, csrf } }),
        async () => {
          setRevokeConfirmed((current) => ({ ...current, [invitation.id]: false }))
          await queryClient.invalidateQueries({ queryKey: ['workspace-invitations', { workspaceId: routeWorkspaceId }] })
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

  const pendingInvitations = (data.status === 'ok' ? data.invitations : []).filter((item) => item.status === 'pending')

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-2xl font-bold">{labels.title}</h1>
      {context ? <p className="text-sm opacity-80">{context.workspaceName}</p> : null}

      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {deliveryWarning ? (
        <Alert variant="warning" role="alert" className="outline-none">
          <span>{deliveryWarning}</span>
        </Alert>
      ) : null}
      {processed ? (
        <Alert variant="success" role="status" className="outline-none"><span>{labels.processed}</span></Alert>
      ) : null}
      {link ? (
        <div className="flex flex-col gap-2">
          <label htmlFor="invitation-link" role="status">{labels.copyLink}</label>
          <div className="flex flex-wrap gap-2">
            <Input
              id="invitation-link" ref={linkRef} type="text" readOnly value={link}
              aria-label={labels.copyLink} className="min-h-11 w-full max-w-xl"
            />
            <Button type="button" variant="outline" className="min-h-11" onClick={() => void copyLink()}>
              {copied ? labels.copied : labels.copy}
            </Button>
          </div>
        </div>
      ) : null}

      {context?.canCreate ? (
        <section aria-labelledby="invitation-create-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="invitation-create-title" className="text-lg font-semibold">{labels.create}</h2>
            {restored ? <p role="status">{labels.restored}</p> : null}
            <form
              className="mt-4 flex flex-col gap-4"
              method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`}
              onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}
            >
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="action" value="create" />
              <fieldset disabled={busy === 'create'} className="flex flex-col gap-4">
              <div>
                <createForm.AppField
                  name="email"
                  validators={{
                    // FORM-08: native form-core async debounce (verified in
                    // installed @tanstack/form 1.33.6); re-runs when the
                    // replacement target changes, since that makes its
                    // email available.
                    onChangeAsyncDebounceMs: 400,
                    onChangeListenTo: ['replaceId'],
                    onChangeAsync: peekEmail,
                    onBlurAsync: peekEmail,
                  }}
                >
                  {(field) => (
                    <field.TextField
                      id="invite-email" name="email" type="email" required maxLength={320} autoComplete="off"
                      label={labels.email} labelClassName="mt-1 block font-medium"
                      error={fields.email ?? null} className="mt-1 min-h-11 w-full max-w-md"
                    />
                  )}
                </createForm.AppField>
              </div>
              <div>
                <createForm.AppField name="role">
                  {(field) => (
                    <field.NativeSelectField
                      id="invite-role" name="role"
                      label={labels.membershipStatus} labelClassName="mt-1 block font-medium"
                      error={fields.role ?? null} className="mt-1 min-h-11 w-full max-w-md"
                    >
                      <option value="member">{labels.member}</option>
                      {context.canAdmin ? <option value="admin">{labels.admin}</option> : null}
                    </field.NativeSelectField>
                  )}
                </createForm.AppField>
              </div>
              <fieldset aria-describedby="invitation-roles-help">
                <legend className="font-medium">{labels.roles}</legend>
                <p id="invitation-roles-help" className="mt-1 text-sm opacity-80">{labels.rolesHelp}</p>
                <div className="mt-2 flex flex-col gap-2">
                  <createForm.AppField name="roleIds">
                    {(field) => context.roles.map((entry) => (
                      <field.CheckboxField
                        key={entry.id} id={`invite-role-${entry.id}`} name="role_ids" value={entry.id}
                        label={entry.name}
                        aria-invalid={fields.roleIds ? true : undefined}
                        aria-describedby={fields.roleIds ? 'invite-roles-error' : undefined}
                      />
                    ))}
                  </createForm.AppField>
                </div>
                {fields.roleIds ? <p id="invite-roles-error" className="text-destructive mt-1 text-sm">{fields.roleIds}</p> : null}
              </fieldset>
              {context.canRead && context.canDelete ? (
                <div>
                  <createForm.AppField name="replaceId">
                    {(field) => (
                      <field.NativeSelectField
                        id="replace-invitation" name="replace_invitation_id"
                        label={labels.replace} labelClassName="mt-1 block font-medium"
                        help={labels.replaceHelp} helpId="replace-invitation-help" helpClassName="mt-1 text-sm opacity-80"
                        className="mt-1 min-h-11 w-full max-w-md"
                      >
                        <option value="">{labels.noReplacement}</option>
                        {pendingInvitations.map((item) => (
                          <option key={item.id} value={item.id}>{item.email}</option>
                        ))}
                      </field.NativeSelectField>
                    )}
                  </createForm.AppField>
                </div>
              ) : null}
              <div>
                <createForm.AppField name="lifetime">
                  {(field) => (
                    <field.TextField
                      id="invite-life" name="lifetime" type="number" min={1} max={43200}
                      label={`${labels.lifetime} ${labels.optional}`} labelClassName="mt-1 block font-medium"
                      error={fields.lifetime ?? null} className="mt-1 min-h-11 w-full max-w-md"
                    />
                  )}
                </createForm.AppField>
              </div>
              <div>
                <createForm.SubmitButton className="min-h-11" disabled={busy !== null} pendingChildren={labels.creating}>
                  {labels.create}
                </createForm.SubmitButton>
              </div>
              {dirty ? (
                <Button type="button" variant="outline" className="min-h-11" onClick={() => {
                  createForm.setFieldValue('email', ''); createForm.setFieldValue('role', 'member'); createForm.setFieldValue('roleIds', []); createForm.setFieldValue('replaceId', ''); createForm.setFieldValue('lifetime', '10080')
                  setRestored(false)
                }}>{labels.discardDraft}</Button>
              ) : null}
              </fieldset>
            </form>
          </div>
        </section>
      ) : null}

      {context?.canRead ? (
        <section aria-labelledby="invitation-list-title" className="flex flex-col rounded-2xl min-w-0 bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="invitation-list-title" className="text-lg font-semibold">{labels.title}</h2>
            {context.invitations.length === 0 ? (
              <p className="mt-4">{labels.empty}</p>
            ) : (
              <>
                <p id="invitation-table-scroll-help" className="mt-2 text-sm opacity-80">{labels.tableScroll}</p>
                <div
                  className="mt-4 max-w-full overflow-x-auto"
                  tabIndex={0} role="region" aria-labelledby="invitation-list-title"
                  aria-describedby="invitation-table-scroll-help"
                >
                  <table className="w-full text-left text-sm [&_th]:p-3 [&_td]:p-3 [&_tr:not(:last-child)]:border-b [&_tr]:border-border">
                    <caption className="sr-only">{labels.title}</caption>
                    <thead>
                      <tr>
                        {table.getHeaderGroups()[0]?.headers.map((header) => (
                          <th key={header.id} scope="col">
                            <table.FlexRender header={header} />
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {table.getRowModel().rows.map((row) => {
                        const invitation = row.original
                        return (
                          <tr key={invitation.id}>
                            {row.getAllCells().map((cell) => cell.column.id === 'email' ? (
                              <th key={cell.id} scope="row">
                                <table.FlexRender cell={cell} />
                              </th>
                            ) : (
                              <td key={cell.id}>
                                <table.FlexRender cell={cell} />
                              </td>
                            ))}
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              </>
            )}
          </div>
        </section>
      ) : null}
    </div>
  )
}
