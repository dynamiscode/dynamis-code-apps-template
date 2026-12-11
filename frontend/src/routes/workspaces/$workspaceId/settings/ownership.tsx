import { Alert } from '../../../../components/ui/alert'
import { Button } from '../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { useSelector } from '@tanstack/react-form'
import { useAppForm } from '../../../../lib/app-form'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import {
  acceptOwnership,
  beginOwnershipOIDC,
  cancelOwnership,
  leaveWorkspace,
  workspaceOwnershipOptions,
  proposeOwnership,
  type WorkspaceOwnershipView,
} from '../../../../server/ownership'
import type { WorkspaceOwnershipContext } from '../../../../server/private-ui-types'
import { z } from 'zod'

type Locale = 'en' | 'es'

// Legacy ownership strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Ownership and membership', back: 'Back to workspaces',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    unavailable: "This transfer is no longer available. Contact the current owner to confirm the workspace's ownership.",
    notificationFailed: 'The change completed, but a notification could not be delivered.',
    proposeExplanation: 'Offer ownership to {{.email}}. Ownership changes only after they reauthenticate and accept. You will become an admin.',
    proposeConfirm: 'I understand this starts an ownership offer.',
    propose: 'Offer ownership',
    pendingOwner: 'The ownership offer to {{.email}} is pending. You remain the owner until they accept.',
    expires: 'Expires: {{.time}}',
    cancel: 'Cancel offer', cancelConfirm: 'Cancel this ownership offer?',
    cancelled: 'The ownership offer was canceled. Ownership did not change.',
    acceptExplanation: 'Accepting makes you the owner and makes the current owner an admin. Your assigned roles remain unchanged.',
    acceptConfirm: 'I understand I will become the owner.',
    accept: 'Accept ownership',
    leaveExplanation: 'Leaving removes your workspace access and revokes your workspace tokens. Workspace records and audit history remain.',
    leaveConfirm: 'I understand that leaving revokes my workspace access and tokens.',
    leave: 'Leave workspace',
    oidcReauth: 'Reauthenticate with your identity provider before continuing.',
    oidcVerified: 'Reauthentication completed. Review and confirm the action below.',
    reauthenticate: 'Reauthenticate',
    password: 'Current password', member: 'Workspace member',
    confirmRequired: 'Confirm that you understand the consequences to continue.',
    reauthFailed: 'Reauthentication failed. Check your credentials and try again.',
    failed: 'This request could not be completed. Check the current owner before trying again.',
    leaveFailed: 'You could not leave the workspace. Check your access and try again.',
    mfaRequired: 'Multi-factor authentication is required before this action. Complete it and try again.',
    working: 'Working…',
  },
  es: {
    title: 'Propiedad y membresía', back: 'Volver a espacios de trabajo',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    unavailable: 'Esta transferencia ya no está disponible. Contacta al propietario actual para confirmar la propiedad del espacio de trabajo.',
    notificationFailed: 'El cambio se completó, pero no se pudo enviar una notificación.',
    proposeExplanation: 'Ofrece la propiedad a {{.email}}. La propiedad cambia solo después de que esta persona vuelva a autenticarse y acepte. Tú pasarás a ser administrador.',
    proposeConfirm: 'Entiendo que esto inicia una oferta de propiedad.',
    propose: 'Ofrecer propiedad',
    pendingOwner: 'La oferta de propiedad a {{.email}} está pendiente. Sigues siendo propietario hasta que acepte.',
    expires: 'Caduca: {{.time}}',
    cancel: 'Cancelar oferta', cancelConfirm: '¿Cancelar esta oferta de propiedad?',
    cancelled: 'Se canceló la oferta de propiedad. La propiedad no cambió.',
    acceptExplanation: 'Al aceptar serás propietario y el propietario actual pasará a ser administrador. Tus roles asignados no cambiarán.',
    acceptConfirm: 'Entiendo que pasaré a ser propietario.',
    accept: 'Aceptar propiedad',
    leaveExplanation: 'Al salir pierdes el acceso al espacio de trabajo y se revocan tus tokens. Se conservan los registros y el historial de auditoría.',
    leaveConfirm: 'Entiendo que al salir se revocarán mi acceso y mis tokens del espacio de trabajo.',
    leave: 'Salir del espacio de trabajo',
    oidcReauth: 'Vuelve a autenticarte con tu proveedor de identidad antes de continuar.',
    oidcVerified: 'Autenticación completada. Revisa y confirma la acción a continuación.',
    reauthenticate: 'Volver a autenticarme',
    password: 'Contraseña actual', member: 'Miembro del espacio de trabajo',
    confirmRequired: 'Confirma que entiendes las consecuencias para continuar.',
    reauthFailed: 'Falló la autenticación. Comprueba tus credenciales e inténtalo de nuevo.',
    failed: 'No se pudo completar esta solicitud. Comprueba quién es el propietario actual antes de intentarlo de nuevo.',
    leaveFailed: 'No pudiste salir del espacio de trabajo. Comprueba tu acceso e inténtalo de nuevo.',
    mfaRequired: 'La autenticación multifactor es necesaria antes de esta acción. Complétala e inténtalo de nuevo.',
    working: 'Procesando…',
  },
}

// catch+prefault: missing/invalid -> undefined/false (keys always present, as manual validator).
// memberId falls back to member_id only when memberId is not string/number (''/0/NaN still win),
// so resolve precedence after parsing both; z.custom<number> keeps NaN/Infinity via String().
const ownershipIdParam = z
  .union([z.string(), z.custom<number>((value) => typeof value === 'number')])
  .transform((value) => String(value))
  .optional()
  .catch(undefined)
  .prefault(undefined)
const ownershipOneParam = z
  .union([z.literal('1'), z.literal(1)])
  .transform(() => '1' as const)
  .optional()
  .catch(undefined)
  .prefault(undefined)
const ownershipSearchSchema = z
  .object({
    memberId: ownershipIdParam,
    member_id: ownershipIdParam,
    leave: ownershipOneParam,
    cancelled: ownershipOneParam,
    reauth: z.string().optional().catch(undefined).prefault(undefined),
    error: z.string().optional().catch(undefined).prefault(undefined),
    notificationFailed: z
      .union([z.literal('1'), z.literal(1), z.literal(true), z.undefined()])
      .transform((value) => value === '1' || value === 1 || value === true)
      .catch(false)
      .prefault(undefined),
  })
  .transform(({ member_id, memberId, ...rest }) => ({
    memberId: memberId !== undefined ? memberId : member_id,
    ...rest,
  }))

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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/ownership')({
  // A static import of the native handler exposes server-only dependencies to the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../server/ownership')).handleOwnershipForm(request, Number(params.workspaceId)) } },
  head: () => ({ meta: [{ title: 'Ownership and membership' }] }),
  validateSearch: ownershipSearchSchema,
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/ownership`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: ownership is critical page data, so await (no .catch noop);
    // signed-out redirect guard preserved exactly as before.
    const result = await context.queryClient.query(workspaceOwnershipOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: OwnershipPage,
})

function formatTime(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC',
  }).format(new Date(iso)) + ' UTC'
}

type Busy = 'propose' | 'accept' | 'cancel' | 'leave' | 'reauth' | null

function OwnershipPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via OwnershipContent, whose options the loader already
  // prefetched through queryClient.query (awaited, mandatory above), so
  // the suspense read resolves synchronously on SSR and on client
  // navigation alike; any cold suspend is covered by pendingComponent.
  // The loader's signed-out redirect is unchanged, as is search's role
  // (form/error display only, never query identity).
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <OwnershipStatusView data={loaderData} />
  }
  return <OwnershipContent routeWorkspaceId={routeWorkspaceId} />
}

function OwnershipStatusView({ data }: { data: WorkspaceOwnershipView }) {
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

function OwnershipContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). The loader already
  // redirected signed-out before render, so a signed-out query result
  // never replaces the loader's ok/denied data (as before, when
  // signed-out could not reach this component at all); denied arrives as
  // a resolved value and renders unchanged below.
  const { data: queryData } = useSuspenseQuery(workspaceOwnershipOptions({ workspaceId: routeWorkspaceId }))
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const headingRef = useRef<HTMLHeadingElement>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  const initialMemberId = (() => {
    const fromSearch = Number(search.memberId ?? '')
    return Number.isInteger(fromSearch) && fromSearch > 0 ? fromSearch : 0
  })()
  const contextForForm = data.status === 'denied' ? null : data.context
  const pendingForForm = contextForForm?.pending
  let formMode: 'propose' | 'pending' | 'accept' | 'leave' | 'unavailable'
  if (pendingForForm?.viewerRole === 'target') formMode = 'accept'
  else if (pendingForForm?.viewerRole === 'owner') formMode = 'pending'
  else if (search.leave === '1' && contextForForm?.role !== 'owner') formMode = 'leave'
  else if (contextForForm?.role === 'owner' && contextForForm.members.length > 0) formMode = 'propose'
  else formMode = 'unavailable'
  const form = useAppForm({
    defaultValues: { memberId: String(initialMemberId), password: '', confirm: false },
    onSubmit: async ({ value }) => {
      if (formMode === 'propose') await onPropose(value)
      else if (formMode === 'accept') await onAccept(value)
      else if (formMode === 'pending') await onCancelOffer(value)
      else if (formMode === 'leave') await onLeave(value)
    },
  })
  const formMemberId = useSelector(form.store, (state) => state.values.memberId)
  const [busy, setBusy] = useState<Busy>(null)
  const [error, setError] = useState<string | null>(search.reauth === 'failed' || search.error === 'reauthentication-failed' ? labels.reauthFailed : search.error === 'confirmation-required' ? labels.confirmRequired : search.error === 'mfa-required' ? labels.mfaRequired : search.error ? labels.failed : null)
  const [notificationFailed, setNotificationFailed] = useState(search.notificationFailed)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const context: WorkspaceOwnershipContext = data.context
  const workspaceId = context.workspaceId
  const csrf = data.csrf ?? ''
  const pending = context.pending
  const selectedMember =
    context.members.find((member) => member.memberId === Number(formMemberId)) ?? context.members[0]

  let mode: 'propose' | 'pending' | 'accept' | 'leave' | 'unavailable'
  if (pending?.viewerRole === 'target') mode = 'accept'
  else if (pending?.viewerRole === 'owner') mode = 'pending'
  else if (search.leave === '1' && context.role !== 'owner') mode = 'leave'
  else if (context.role === 'owner' && context.members.length > 0) mode = 'propose'
  else mode = 'unavailable'

  function failWith(code: string | undefined) {
    setNotificationFailed(false)
    if (code === 'confirmation-required') setError(labels.confirmRequired)
    else if (code === 'reauthentication-failed') setError(labels.reauthFailed)
    else if (code === 'mfa-required') setError(labels.mfaRequired)
    else if (mode === 'leave') setError(labels.leaveFailed)
    else setError(labels.failed)
    form.setFieldValue('confirm', false)
    form.setFieldValue('password', '')
  }

  async function applyOutcome(
    outcome: Promise<{ status: number; result: { notificationFailed: boolean } | null; problem: { code?: string } | null }>,
    onSuccess: (notificationFailed: boolean) => Promise<void> | void,
  ) {
    try {
      const result = await outcome
      if (result.status === 401) {
        const returnTo = `/workspaces/${workspaceId}/settings/ownership`
        window.location.href = `/login?return_to=${encodeURIComponent(returnTo)}`
        return
      }
      if (result.status === 200 && result.result) {
        setError(null)
        await onSuccess(result.result.notificationFailed)
        return
      }
      failWith(result.problem?.code)
      await queryClient.invalidateQueries({ queryKey: ['workspace-ownership', { workspaceId: routeWorkspaceId }] })
    } catch {
      failWith(undefined)
    } finally {
      setBusy(null)
    }
  }

  async function onPropose(value: { memberId: string; password: string; confirm: boolean }) {
    if (busy !== null || !selectedMember) return
    setBusy('propose')
    setNotificationFailed(false)
    await applyOutcome(
      proposeOwnership({ data: { workspaceId, memberId: selectedMember.memberId, confirm: value.confirm, password: value.password, csrf } }),
      async (failed) => {
        setNotificationFailed(failed)
        form.setFieldValue('password', '')
        form.setFieldValue('confirm', false)
        await queryClient.invalidateQueries({ queryKey: ['workspace-ownership', { workspaceId: routeWorkspaceId }] })
      },
    )
  }

  async function onAccept(value: { memberId: string; password: string; confirm: boolean }) {
    if (busy !== null) return
    setBusy('accept')
    setNotificationFailed(false)
    await applyOutcome(
      acceptOwnership({ data: { workspaceId, confirm: value.confirm, password: value.password, csrf } }),
      () => { window.location.href = '/?ownership=accepted' },
    )
  }

  async function onCancelOffer(value: { memberId: string; password: string; confirm: boolean }) {
    if (busy !== null) return
    setBusy('cancel')
    setNotificationFailed(false)
    await applyOutcome(
      cancelOwnership({ data: { workspaceId, confirm: value.confirm, csrf } }),
      () => { window.location.href = `/workspaces/${workspaceId}/settings/ownership?cancelled=1` },
    )
  }

  async function onLeave(value: { memberId: string; password: string; confirm: boolean }) {
    if (busy !== null) return
    setBusy('leave')
    setNotificationFailed(false)
    await applyOutcome(
      leaveWorkspace({ data: { workspaceId, confirm: value.confirm, csrf } }),
      () => { window.location.href = '/?membership=left' },
    )
  }

  async function onReauthenticate(operation: 'propose' | 'accept') {
    if (busy !== null) return
    setBusy('reauth')
    setError(null)
    try {
      const outcome = await beginOwnershipOIDC({
        data: { workspaceId, operation, memberId: selectedMember?.memberId, csrf },
      })
      if (outcome.outcome === 'redirect') {
        window.location.href = outcome.authorizeUrl
        return
      }
      setError(labels.reauthFailed)
    } catch {
      setError(labels.reauthFailed)
    } finally {
      setBusy(null)
    }
  }

  function freshAuth(operation: 'propose' | 'accept') {
    if (context.authMethod === 'oidc') {
      if (!context.proofReady) {
        return (
          <div className="flex flex-col gap-2">
            <p>{labels.oidcReauth}</p>
            <Button
              type="submit"
              name="reauth"
              value={operation}
              formNoValidate
              className="min-h-11 self-start"
              disabled={busy !== null}
              onClick={(event) => { event.preventDefault(); void onReauthenticate(operation) }}
            >
              {busy === 'reauth' ? labels.working : labels.reauthenticate}
            </Button>
          </div>
        )
      }
      return <p>{labels.oidcVerified}</p>
    }
    return (
      <form.AppField name="password">
        {(field) => (
          <div className="flex flex-col gap-1">
            <field.TextField
              id="ownership-password"
              name="password"
              type="password"
              autoComplete="current-password"
              required
              label={labels.password}
              labelClassName="font-medium"
              className="max-w-full"
            />
          </div>
        )}
      </form.AppField>
    )
  }

  const oidcBlocked = context.authMethod === 'oidc' && !context.proofReady

  function confirmField(id: string, text: string) {
    return (
      <form.AppField name="confirm">
        {(field) => (
          <field.CheckboxField
            id={id}
            name="confirm"
            value="yes"
            className="mt-0.5 shrink-0"
            required
            label={<span className="min-w-0 break-words">{text}</span>}
            wrapperClassName="flex min-w-0 items-start gap-2"
          />
        )}
      </form.AppField>
    )
  }

  return (
    <main className="min-w-0">
      <h1 ref={headingRef} tabIndex={-1} className="text-2xl font-bold outline-none">{labels.title}</h1>
      <p className="mt-1">{context.workspaceName}</p>
      <p className="mt-2">
        <Link to="/" search={{ workspaces: '1' }}>{labels.back}</Link>
      </p>
      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="mt-4 outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}
      {notificationFailed ? (
        <p role="status" className="mt-4">{labels.notificationFailed}</p>
      ) : null}
      {search.cancelled === '1' && mode === 'propose' ? (
        <p role="status" className="mt-4">{labels.cancelled}</p>
      ) : null}

      {mode === 'propose' && selectedMember ? (
        <section className="flex flex-col rounded-2xl mt-4 min-w-0 bg-background p-5 shadow-sm" aria-label={labels.propose}>
          <p>{labels.proposeExplanation.replace('{{.email}}', selectedMember.email)}</p>
          <form
            method="post"
            action={`/workspaces/${workspaceId}/settings/ownership`}
            className="mt-4 flex flex-col gap-4"
            onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
          >
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="action" value="propose" />
            <form.AppForm>
            <div className="flex flex-col gap-1">
              <form.AppField name="memberId">
                {(field) => (
                  <field.NativeSelectField
                    id="ownership-member"
                    name="memberId"
                    label={labels.member}
                    labelClassName="font-medium"
                    className="max-w-full"
                  >
                    {context.members.map((member) => (
                      <option key={member.memberId} value={member.memberId}>{member.email}</option>
                    ))}
                  </field.NativeSelectField>
                )}
              </form.AppField>
            </div>
            {freshAuth('propose')}
            {confirmField('confirm-ownership-propose', labels.proposeConfirm)}
            <Button type="submit" className="min-h-11 self-start" disabled={busy !== null || oidcBlocked}>
              {busy === 'propose' ? labels.working : labels.propose}
            </Button>
            </form.AppForm>
          </form>
        </section>
      ) : null}

      {mode === 'pending' && pending ? (
        <section className="flex flex-col rounded-2xl mt-4 min-w-0 bg-background p-5 shadow-sm" aria-label={labels.cancel}>
          {pending.targetEmail === '' ? (
            <p>{labels.unavailable}</p>
          ) : (
            <p>{labels.pendingOwner.replace('{{.email}}', pending.targetEmail)}</p>
          )}
          <p className="mt-2">
            {labels.expires.replace('{{.time}}', formatTime(locale, pending.expiresAt))}
          </p>
          <form
            method="post"
            action={`/workspaces/${workspaceId}/settings/ownership`}
            className="mt-4 flex flex-col gap-4"
            onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
          >
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="action" value="cancel" />
            <form.AppForm>
            {confirmField('confirm-cancel-transfer', labels.cancelConfirm)}
            <Button type="submit" variant="outline" className="min-h-11 self-start" disabled={busy !== null}>
              {busy === 'cancel' ? labels.working : labels.cancel}
            </Button>
            </form.AppForm>
          </form>
        </section>
      ) : null}

      {mode === 'accept' && pending ? (
        <section className="flex flex-col rounded-2xl mt-4 min-w-0 bg-background p-5 shadow-sm" aria-label={labels.accept}>
          <p>{labels.acceptExplanation}</p>
          <p className="mt-2">
            {labels.expires.replace('{{.time}}', formatTime(locale, pending.expiresAt))}
          </p>
          <form
            method="post"
            action={`/workspaces/${workspaceId}/settings/ownership`}
            className="mt-4 flex flex-col gap-4"
            onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
          >
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="action" value="accept" />
            <form.AppForm>
            {freshAuth('accept')}
            {confirmField('confirm-ownership-accept', labels.acceptConfirm)}
            <Button type="submit" className="min-h-11 self-start" disabled={busy !== null || oidcBlocked}>
              {busy === 'accept' ? labels.working : labels.accept}
            </Button>
            </form.AppForm>
          </form>
        </section>
      ) : null}

      {mode === 'leave' ? (
        <section className="flex flex-col rounded-2xl mt-4 min-w-0 bg-background p-5 shadow-sm" aria-label={labels.leave}>
          <p>{labels.leaveExplanation}</p>
          <form
            method="post"
            action={`/workspaces/${workspaceId}/settings/ownership`}
            className="mt-4 flex flex-col gap-4"
            onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
          >
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="action" value="leave" />
            <form.AppForm>
            {confirmField('confirm-leave-workspace', labels.leaveConfirm)}
            <Button type="submit" variant="destructive" className="min-h-11 self-start" disabled={busy !== null}>
              {busy === 'leave' ? labels.working : labels.leave}
            </Button>
            </form.AppForm>
          </form>
        </section>
      ) : null}

      {mode === 'unavailable' ? <p className="mt-4">{labels.unavailable}</p> : null}
    </main>
  )
}
