import { defineSettingsPage } from '../../../../settings/types'
import { Alert } from '../../../../components/ui/alert'
import { disabledClass, focusRingClass } from '../../../../components/ui/class-names'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { InviteSharePanel } from '../../../../components/InviteSharePanel'
import { SelectField, busyFormOptions, showProblem, submitMutation, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { invitationFieldErrors } from '../../../../lib/invitation-errors'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { DeniedScreen } from '../../../../lib/status-screen'
import { RoutePending, TableRouteError, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { withCommonLabels, formatTime, useLocale, useLabels } from '../../../../lib/locale'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { tableFeatures, useTable, type ColumnDef } from '@tanstack/react-table'
import { checkWorkspaceInvitation, createWorkspaceInvitation, workspaceInvitationsOptions, resendWorkspaceInvitation, revokeWorkspaceInvitation } from '../../../../server/workspace-invitations'
import {headingSectionClass, MUTED_TEXT, pageStackClass, invitationTableClass, stackedLabelClass, stickyTableHeadClass, tableDensityCellsClass, tableDensityClass, useTableDensity} from '../../../../lib/table-classes'
import { PageHeader } from '../../../../components/PageHeader'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from '../../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../../server/list-views'
import { panelVariants } from '../../../../components/ui/panel'
import type { WorkspaceInvitationItem } from '../../../../server/private-ui-types'
import { confirmedAction } from '../../../../confirmed-action'
import { clearInvitationBeforeHydration, readInvitationBeforeHydration } from '../../../../invitation-prehydration'

// TABLE-26 core-only: no sort/page/filter search params exist on this
// route, so no optional features (and no client row models beyond the
// core model) are registered. Loader data carries the full list.
const invitationTableFeatures = tableFeatures({})
type InvitationTableFeatures = typeof invitationTableFeatures


const LABELS = withCommonLabels({
    title: 'Invitations',    signedOut: 'Sign in to manage invitations.',
    noAccess: 'Invitations unavailable', noAccessBody: 'You don’t have permission to view invitations in this workspace.',
    returnToWorkspace: 'Back to workspace',
    create: 'Create invitation', creating: 'Creating…', email: 'Email',
    membershipStatus: 'Access level', member: 'Member', admin: 'Admin', role: 'Role',
    roles: 'Workspace roles', rolesHelp: 'Select at least one role to set a member’s permissions. Admins can manage this workspace without a role. Any roles you select apply if the admin becomes a member.',
    roleUnavailable: 'Role unavailable',
    replace: 'Replace a pending invitation', noReplacement: 'Do not replace an invitation',
    replaceHelp: 'To replace an invitation, select it and enter the same email. Its old link will stop working.',
    lifetime: 'Lifetime (minutes)', optional: '(optional)',
    expiry: 'Invitation expires in', week: '7 days', custom: 'Custom duration (minutes)',
    invalidLifetime: 'Enter a whole number from 1 to 43,200 minutes or leave it blank.',
    empty: 'No invitations yet.', status: 'Status', expires: 'Expires', actions: 'Actions',
    pending: 'pending', accepted: 'accepted', revoked: 'revoked', expired: 'expired',
    resend: 'Resend', revoke: 'Revoke', revokeConfirm: 'This invitation link will stop working for',
    copyLink: 'Copy this invitation link', copy: 'Copy', copied: 'Copied',
    processed: 'The request was processed. If email delivery is unavailable, an invitation reader can share the link.',
    activeExists: 'An active invitation already exists for this email. Resend or revoke the pending invitation instead.',
    stale: 'This invitation is no longer available for that action. Invitations have been refreshed.',
    confirmRequired: 'Confirm invitation revocation to continue.',
    failure: 'The invitation could not be processed. Review the current invitations and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    restored: 'Your unsent invitation was restored.', discardDraft: 'Discard changes',
}, {
    title: 'Invitaciones',    signedOut: 'Inicia sesión para gestionar las invitaciones.',
    noAccess: 'Invitaciones no disponibles', noAccessBody: 'No tienes permiso para ver las invitaciones de este espacio de trabajo.',
    returnToWorkspace: 'Volver al espacio de trabajo',
    create: 'Crear invitación', creating: 'Creando…', email: 'Correo electrónico',
    membershipStatus: 'Nivel de acceso', member: 'Miembro', admin: 'Administrador', role: 'Rol',
    roles: 'Roles del espacio de trabajo', rolesHelp: 'Selecciona al menos un rol para definir los permisos de un miembro. Los administradores pueden gestionar este espacio sin un rol. Los roles que selecciones se aplicarán si el administrador pasa a ser miembro.',
    roleUnavailable: 'Rol no disponible',
    replace: 'Reemplazar una invitación pendiente', noReplacement: 'No reemplazar una invitación',
    replaceHelp: 'Para reemplazar una invitación, selecciónala e introduce el mismo correo. Su enlace anterior dejará de funcionar.',
    lifetime: 'Duración (minutos)', optional: '(opcional)',
    expiry: 'La invitación vence en', week: '7 días', custom: 'Duración personalizada (minutos)',
    invalidLifetime: 'Introduce un número entero de 1 a 43 200 minutos o deja el campo vacío.',
    empty: 'Aún no hay invitaciones.', status: 'Estado', expires: 'Vence', actions: 'Acciones',
    pending: 'pendiente', accepted: 'aceptada', revoked: 'revocada', expired: 'vencida',
    resend: 'Reenviar', revoke: 'Revocar', revokeConfirm: 'El enlace de invitación dejará de funcionar para',
    copyLink: 'Copia este enlace de invitación', copy: 'Copiar', copied: 'Copiado',
    processed: 'La solicitud se procesó. Si no se puede enviar el correo, una persona con acceso a las invitaciones puede compartir el enlace.',
    activeExists: 'Ya existe una invitación activa para este correo. Reenvía o revoca la invitación pendiente.',
    stale: 'Esta invitación ya no está disponible para esa acción. Las invitaciones se actualizaron.',
    confirmRequired: 'Confirma la revocación de la invitación para continuar.',
    failure: 'No se pudo procesar la invitación. Revisa las invitaciones actuales e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    restored: 'Se restauró tu invitación sin enviar.', discardDraft: 'Descartar cambios',
  })

const rootApi = getRouteApi('__root__')


export const settings = defineSettingsPage({ id: 'invitations', scope: 'people', path: '/workspaces/$workspaceId/settings/invitations', label: { en: 'Invitations', es: 'Invitaciones' }, order: 702, icon: 'invitations', gate: { anyPermissions: ['invitations:read', 'invitations:create', 'invitations:resend', 'invitations:delete'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/invitations')({
  head: () => ({ meta: [{ title: 'Invitations' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/invitations`
    if (workspaceId === null) return { status: 'denied' as const, columns: null }
    // QUERY-17: invitations is critical page data, so await (no .catch noop);
    // signed-out redirect guard preserved exactly as before.
    const [result, columnsResult] = await Promise.all([
      context.queryClient.query(workspaceInvitationsOptions({ workspaceId })),
      loadWorkspaceListColumns({ data: { workspaceId, list: 'settings.invitations' } }),
    ])
    if (result.status === 'signed-out' || columnsResult.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    if (result.status === 'ok' && columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
    if (result.status === 'ok' && import.meta.env.DEV && result.context.invitations.length > 500) {
      console.warn(`[R210] /workspaces/$workspaceId/settings/invitations loader returned ${result.context.invitations.length} rows (>500)`)
    }
    return { ...result, columns: columnsResult.status === 'ok' ? columnsResult.columns : null }
  },
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  component: WorkspaceInvitationsPage,
})


function WorkspaceInvitationsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via WorkspaceInvitationsContent, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspaceInvitationsContent workspaceIdNum={workspaceIdNum} initialColumns={loaderData.columns} />
}

function WorkspaceInvitationsContent({ workspaceIdNum, initialColumns }: { workspaceIdNum: number; initialColumns: ListColumnsState | null }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Form draft state below is
  // untouched: it is seeded once from this data and never reset by a
  // query refetch. Any cold suspend is covered by the route
  // pendingComponent inside the shell.
  const routeWorkspaceId = workspaceIdNum
  const { data } = useSuspenseQuery(workspaceInvitationsOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale = useLocale()
  const labels = LABELS[locale]
  const density = useTableDensity()
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)

  const [preHydration, setPreHydration] = useState(readInvitationBeforeHydration)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [link, setLink] = useState('')
  const [deliveryWarning, setDeliveryWarning] = useState('')
  const [processed, setProcessed] = useState(false)
  const [review, setReview] = useState<{ id: string; confirmed: boolean } | null>(null)

  function dismissReview() {
    if (!review || busy !== null) return
    document.getElementById(`revoke-${review.id}`)?.focus()
    setReview(null)
  }
  const [columns, setColumns] = useState<ListColumnsState | null>(initialColumns)
  useEffect(() => { setColumns(initialColumns) }, [routeWorkspaceId, initialColumns])
  const [draftReady, setDraftReady] = useState<string | null>(null)
  const [restored, setRestored] = useState(false)
  const draftContext = data.status === 'ok' && data.context.canCreate ? data.context : null
  const draftKey = draftContext && rootData?.shell?.user.id
    ? `invitation-draft:${rootData.shell.user.id}:${draftContext.workspaceId}` : null
  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const createOptions = busyFormOptions({
    busyKey: 'create', setBusy,
    defaultValues: { email: '', role: 'member' as 'member' | 'admin', roleIds: [] as string[], replaceId: '', lifetime: '10080', expiry: 'week' },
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
        createForm.setFieldValue('expiry', 'week')
        await queryClient.invalidateQueries({ queryKey: ['workspace-invitations', { workspaceId: routeWorkspaceId }] })
      })
    },
  })
  // Revalidate the chosen recipient on submit even when the email lookup is pending.
  const createForm = useAppForm({ ...createOptions, canSubmitWhenInvalid: true })
  const submitting = useSelector(createForm.store, (state) => state.isSubmitting)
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
    createForm.setFieldValue('expiry', 'week')
    if (!draftKey || !draftContext) {
      clearInvitationBeforeHydration()
      return
    }
    if (preHydration) {
      createForm.setFieldValue('email', preHydration.email)
      createForm.setFieldValue('role', preHydration.role === 'admin' && draftContext.canAdmin ? 'admin' : 'member')
      createForm.setFieldValue('roleIds', preHydration.roleIds.filter((id) => draftContext.roles.some((entry) => entry.id === id)))
      createForm.setFieldValue('replaceId', draftContext.canRead && draftContext.canDelete && draftContext.invitations.some((item) => item.id === preHydration.replaceId && item.status === 'pending') ? preHydration.replaceId : '')
      if (preHydration.lifetime !== '10080') createForm.setFieldValue('expiry', 'custom')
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
        if (value.lifetime !== '10080') createForm.setFieldValue('expiry', 'custom')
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

  const invitationColumnsByKey: Record<string, ColumnDef<InvitationTableFeatures, WorkspaceInvitationItem>> = {
    email: {
      id: 'email',
      header: labels.email,
      accessorFn: (invitation) => invitation.email,
      cell: ({ row }) => row.original.email,
    },
    role: {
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
    status: {
      id: 'status',
      header: labels.status,
      accessorFn: (invitation) => invitation.status,
      cell: ({ row }) => labels[row.original.status] ?? row.original.status,
    },
    expires: {
      id: 'expires',
      header: labels.expires,
      accessorFn: (invitation) => invitation.expiresAt,
      cell: ({ row }) => formatTime(locale, row.original.expiresAt),
    },
  }
  const invitationActionColumn: ColumnDef<InvitationTableFeatures, WorkspaceInvitationItem> = {
    id: 'actions',
    header: () => <span className="sr-only">{labels.actions}</span>,
    accessorFn: (invitation) => invitation.id,
  }

  function invitationActions(invitation: WorkspaceInvitationItem) {
    return (
      <div className="flex flex-wrap items-center gap-2">
        {context?.canResend && (invitation.status === 'pending' || invitation.status === 'expired') ? (
          <form onSubmit={(event) => { event.preventDefault(); void onResend(invitation) }}>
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
          <>
            <Button
              type="button" variant="outline" className="min-h-11"
              disabled={busy !== null}
              data-webmcp-tool={busy === null ? 'invitation-revoke-v1' : undefined}
              data-webmcp-id={invitation.id}
              id={`revoke-${invitation.id}`}
              aria-label={`${labels.revoke}: ${invitation.email}`}
              aria-expanded={review?.id === invitation.id}
              onKeyDown={(event) => {
                if (event.key === 'Escape' && review?.id === invitation.id) dismissReview()
              }}
              onClick={() => setReview(review?.id === invitation.id ? null : { id: invitation.id, confirmed: false })}
            >
              {labels.revoke}
            </Button>
            {review?.id === invitation.id ? (
              <form
                className="flex min-w-0 basis-full flex-wrap items-center gap-2"
                onSubmit={(event) => { event.preventDefault(); void onRevoke(invitation) }}
                onKeyDown={(event) => {
                  if (event.key === 'Escape') dismissReview()
                }}
              >
                <label className="flex min-h-11 min-w-0 basis-full items-center gap-2">
                  <input
                    type="checkbox" name="confirm" value="yes" required
                    disabled={busy !== null}
                    checked={review.confirmed}
                    onChange={(event) => setReview({ id: invitation.id, confirmed: event.target.checked })}
                    className={`size-4.5 shrink-0 rounded-xs border border-input accent-primary ${focusRingClass} ${disabledClass}`}
                  />
                  <span>{labels.revokeConfirm} <strong>{invitation.email}</strong> · {context.workspaceName}</span>
                </label>
                <Button type="button" variant="outline" className="min-h-11" disabled={busy !== null} onClick={dismissReview}>
                  {locale === 'es' ? 'Cancelar' : 'Cancel'}
                </Button>
                <Button type="submit" variant="destructive" className="min-h-11" disabled={busy !== null || !review.confirmed}>
                  {locale === 'es' ? 'Confirmar revocación' : 'Confirm revocation'}
                </Button>
              </form>
            ) : null}
          </>
        ) : null}
      </div>
    )
  }
  const invitationColumnOptions = [
    { key: 'email', label: labels.email },
    { key: 'role', label: labels.role },
    { key: 'status', label: labels.status },
    { key: 'expires', label: labels.expires },
  ]
  const invitationColumns = [
    ...visibleColumnPrefs(invitationColumnOptions, columns, columns?.fixed ?? ['email'])
      .map((option) => invitationColumnsByKey[option.key])
      .filter((column): column is ColumnDef<InvitationTableFeatures, WorkspaceInvitationItem> => Boolean(column)),
    invitationActionColumn,
  ]

  const table = useTable({ features: invitationTableFeatures, columns: invitationColumns, data: data.status === 'ok' ? data.invitations : [] })

  if (data.status === 'denied') {
    return (
      <DeniedScreen title={labels.noAccess} body={labels.noAccessBody}>
        <Link className={buttonVariants({ className: 'mt-4' })} to="/workspaces/$workspaceId" params={params}>
          {labels.returnToWorkspace}
        </Link>
      </DeniedScreen>
    )
  }

  async function applyOutcome(
    outcome: Promise<{ status: number; result: { link?: string; deliveryWarning?: string } | null; problem: { code?: string; fields?: Record<string, string> } | null }>,
    onSuccess: (result: { link?: string; deliveryWarning?: string }) => Promise<void> | void,
  ) {
    await submitMutation({
      fn: async () => {
        try {
          return await outcome
        } catch (error) {
          setProcessed(false)
          throw error
        }
      },
      setBusy,
      setError,
      problemText: (problem) => {
        setProcessed(false)
        const resultFields = invitationFieldErrors(problem, locale)
        setFields(resultFields)
        if (Object.keys(resultFields).length > 0) return labels.checkFields
        return showProblem(problem, {
          'invitation-active': labels.activeExists,
          'invitation-conflict': labels.stale,
          'invitation-not-found': labels.stale,
          'confirmation-required': labels.confirmRequired,
        }, labels.failure)
      },
      failureText: labels.failure,
      onThrow: () => setProcessed(false),
      loginReturnTo: `/workspaces/${workspaceId}/settings/invitations`,
      isSuccess: (result) => result.status === 200 && result.result !== null,
      onSuccess: async (result) => {
        setError(null)
        setFields({})
        await onSuccess(result as { link?: string; deliveryWarning?: string })
      },
      onProblem: async () => {
        await queryClient.invalidateQueries({ queryKey: ['workspace-invitations', { workspaceId: routeWorkspaceId }] })
      },
    })
  }

  function showResult(result: { link?: string; deliveryWarning?: string }) {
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
    setReview(null)
    await applyOutcome(resendWorkspaceInvitation({ data: { workspaceId, invitationId: invitation.id, csrf } }), async (result) => {
      showResult(result)
      await queryClient.invalidateQueries({ queryKey: ['workspace-invitations', { workspaceId: routeWorkspaceId }] })
    })
  }

  async function onRevoke(invitation: WorkspaceInvitationItem) {
    await confirmedAction(busy === null && review?.id === invitation.id && review.confirmed, async () => {
      setBusy(`revoke:${invitation.id}`)
      setReview(null)
      await applyOutcome(
        revokeWorkspaceInvitation({ data: { workspaceId, invitationId: invitation.id, confirm: true, csrf } }),
        async () => {
          setLink('')
          setProcessed(false)
          document.getElementById('invitation-list-title')?.focus()
          await queryClient.invalidateQueries({ queryKey: ['workspace-invitations', { workspaceId: routeWorkspaceId }] })
        },
      )
    })
  }

  const pendingInvitations = (data.status === 'ok' ? data.invitations : []).filter((item) => item.status === 'pending')

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} />
      {context ? <p className={MUTED_TEXT}><span className="[overflow-wrap:anywhere]">{context.workspaceName}</span></p> : null}
      {context?.canCreate && context.canRead && context.invitations.length > 0 ? (
        <a href="#invitation-list-title" className="min-h-11 content-center underline underline-offset-4">{locale === 'es' ? 'Ver invitaciones' : 'View invitations'} ({context.invitations.length})</a>
      ) : null}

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
        <InviteSharePanel
          link={link}
          inputId="invitation-link"
          linkLabel={labels.copyLink}
          copyLabel={labels.copy}
          copiedLabel={labels.copied}
        />
      ) : null}

      {context?.canCreate ? (
        <section aria-labelledby="invitation-create-title" className={panelVariants({ className: 'p-0 min-w-0' })}>
          <div className="flex flex-col gap-2 p-3 sm:p-6 [overflow-wrap:anywhere]">
            <h2 id="invitation-create-title" className={headingSectionClass}>{labels.create}</h2>
            {restored ? <p role="status">{labels.restored}</p> : null}
            <form
              className="mt-4 flex min-w-0 flex-col gap-4"
              aria-busy={submitting}
              onSubmit={(event) => {
                event.preventDefault()
                if (busy !== null || createForm.state.isSubmitting) return
                void createForm.handleSubmit()
              }}
            >
            <createForm.AppForm>
              <fieldset disabled={submitting || busy === 'create'} className="flex min-w-0 flex-col gap-4">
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
                      error={fields.email ?? null} className={FIELD_CLASS}
                    />
                  )}
                </createForm.AppField>
              </div>
              <div>
                <createForm.AppField name="role">
                  {(field) => (
                    <SelectField id="invite-role" name="role" label={labels.membershipStatus} labelClassName="mt-1 block font-medium" error={fields.role ?? null} className={FIELD_CLASS} items={[{ value: 'member', label: labels.member }, ...(context.canAdmin ? [{ value: 'admin', label: labels.admin }] : [])]} />
                  )}
                </createForm.AppField>
              </div>
              <fieldset aria-describedby="invitation-roles-help" className="min-w-0">
                <legend className="font-medium">{labels.roles}</legend>
                <p id="invitation-roles-help" className="mt-1 text-sm text-muted-foreground">{labels.rolesHelp}</p>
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
              {context.canRead && context.canDelete && (pendingInvitations.length > 0 || values.replaceId !== '') ? (
                <div>
                  <createForm.AppField name="replaceId">
                    {(field) => (
                      <SelectField id="replace-invitation" name="replace_invitation_id" label={labels.replace} labelClassName="mt-1 block font-medium" help={labels.replaceHelp} helpId="replace-invitation-help" helpClassName="mt-1 text-sm text-muted-foreground" className={FIELD_CLASS} items={[{ value: '', label: labels.noReplacement }, ...pendingInvitations.map((item) => (
                          ({ value: String(item.id), label: item.email })
                        ))]} />
                    )}
                  </createForm.AppField>
                </div>
              ) : null}
              <div>
                <createForm.AppField name="expiry" listeners={{
                  onChange: ({ value }) => createForm.setFieldValue('lifetime', value === 'week' ? '10080' : ''),
                }}>
                  {() => (
                    <SelectField id="invite-expiry" label={labels.expiry} labelClassName="mt-1 block font-medium"
                      className={FIELD_CLASS} items={[{ value: 'week', label: labels.week }, { value: 'custom', label: labels.custom }]} />
                  )}
                </createForm.AppField>
                {values.expiry === 'custom' ? (
                  <createForm.AppField name="lifetime" validators={{
                    onChange: ({ value }) => value === '' || (/^\d+$/.test(value) && Number(value) >= 1 && Number(value) <= 43200) ? undefined : labels.invalidLifetime,
                  }}>
                    {(field) => (
                      <field.TextField
                        id="invite-life" name="lifetime" inputMode="numeric"
                        label={`${labels.lifetime} ${labels.optional}`} labelClassName="mt-1 block font-medium"
                        error={fields.lifetime ?? null} className={FIELD_CLASS}
                      />
                    )}
                  </createForm.AppField>
                ) : null}
              </div>
              <div>
                <createForm.SubmitButton className="min-h-11" disabled={busy !== null} pendingChildren={labels.creating}>
                  {labels.create}
                </createForm.SubmitButton>
              </div>
              {dirty ? (
                <Button type="button" variant="outline" className="min-h-11" onClick={() => {
                  createForm.setFieldValue('email', ''); createForm.setFieldValue('role', 'member'); createForm.setFieldValue('roleIds', []); createForm.setFieldValue('replaceId', ''); createForm.setFieldValue('lifetime', '10080')
                  createForm.setFieldValue('expiry', 'week')
                  setRestored(false)
                }}>{labels.discardDraft}</Button>
              ) : null}
              </fieldset>
            </createForm.AppForm>
            </form>
          </div>
        </section>
      ) : null}

      {context?.canRead ? (
        <section aria-labelledby="invitation-list-title" className={panelVariants({ className: 'p-0 min-w-0' })}>
          <div className="flex flex-col gap-2 p-3 sm:p-6 [overflow-wrap:anywhere]">
            <h2 tabIndex={-1} id="invitation-list-title" className={headingSectionClass}>{labels.title}</h2>
            {context.invitations.length === 0 ? (
              <p className="mt-4">{labels.empty}</p>
            ) : (
              <>
                {columns ? <div className="mt-4 flex flex-wrap items-center gap-2">
                  <ServerColumnSelector
                    workspaceId={context.workspaceId}
                    listKey="settings.invitations"
                    csrf={data.status === 'ok' ? data.csrf : null}
                    columns={columns}
                    options={invitationColumnOptions}
                    fixedKeys={['email']}
                    locale={locale}
                    panelId="invitations-columns"
                    onColumnsChange={setColumns}
                  />
                </div> : null}
                <div
                  className="mt-2 max-w-full @container"
                  role="region" aria-labelledby="invitation-list-title"
                >
                  <table className={`w-full text-left text-sm [&_tr:not(:last-child)]:border-b [&_tr]:border-border ${tableDensityCellsClass} ${tableDensityClass(density)} ${stickyTableHeadClass} ${invitationTableClass} [&_thead_th:last-child]:w-1/3`}>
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
                                {cell.column.id !== 'actions' && <span aria-hidden="true" className={stackedLabelClass}>{cell.column.columnDef.header as string}: </span>}
                                {cell.column.id === 'actions' ? invitationActions(invitation) : <table.FlexRender cell={cell} />}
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
