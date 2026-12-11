import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { Alert } from '../../components/ui/alert'
import { Button, buttonVariants } from '../../components/ui/button'
import { acceptInvitationContinuation, invitationContinuationOptions } from '../../server/invitation-continuation'

type Locale = 'en' | 'es'

// Legacy continuation strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Workspace invitation',
    invitedAs: 'You are invited as',
    toWorkspace: 'to workspace',
    email: 'Invitation email',
    accountMatchHelp:
      'Only the invited email address can accept this invitation. If you are signed in with another account, sign out and reopen this link.',
    accept: 'Accept invitation',
    verifyExisting: 'Verify your account email',
    unavailable: 'This invitation link is unavailable.',
    unavailableHelp:
      "It may have expired, been revoked, or already been used. The inviter's authority or the offered roles may also have changed. Ask the inviter to review the access and send a new invitation.",
    home: 'Home',
    joined: 'You joined the workspace',
    notificationFailed:
      'Your access is active, but a membership notification could not be delivered. Tell the workspace owner.',
    openWorkspace: 'Open workspace',
    acceptFailed:
      'This invitation cannot be accepted. Verify that your account email matches and is verified. The invitation may have expired, been revoked, or lost authorization, or its roles may have changed. Ask the inviter to review the access and send a new invitation.',
    capacityReached: 'Membership capacity has been reached. Ask the managing workspace to increase capacity, then retry.',
    capacityUnknown: 'Capacity cannot be verified. Ask an instance administrator to investigate, then retry.',
    admissionRetry: 'Membership admission conflicted with another change. Try again.',
    owner: 'Owner',
    admin: 'Admin',
    member: 'Member',
    viewer: 'Viewer',
  },
  es: {
    title: 'Invitación al espacio de trabajo',
    invitedAs: 'Has sido invitado como',
    toWorkspace: 'al espacio de trabajo',
    email: 'Correo de invitación',
    accountMatchHelp:
      'Solo la dirección de correo invitada puede aceptar esta invitación. Si iniciaste sesión con otra cuenta, cierra sesión y vuelve a abrir este enlace.',
    accept: 'Aceptar invitación',
    verifyExisting: 'Verificar el correo de tu cuenta',
    unavailable: 'Este enlace de invitación no está disponible.',
    unavailableHelp:
      'Puede haber vencido, haberse revocado o haberse usado. La autorización de quien te invitó o los roles ofrecidos también pueden haber cambiado. Pídele que revise el acceso y envíe una invitación nueva.',
    home: 'Inicio',
    joined: 'Te uniste al espacio de trabajo',
    notificationFailed:
      'Tu acceso está activo, pero no se pudo entregar una notificación de membresía. Avisa al propietario del espacio de trabajo.',
    openWorkspace: 'Abrir espacio de trabajo',
    acceptFailed:
      'No se puede aceptar esta invitación. Comprueba que el correo de tu cuenta coincida y esté verificado. La invitación puede haber vencido, haberse revocado o perdido autorización, o sus roles pueden haber cambiado. Pide a quien te invitó que revise el acceso y envíe una invitación nueva.',
    capacityReached:
      'Se alcanzó el límite de membresías. Pide al espacio gestor que aumente la capacidad y vuelve a intentarlo.',
    capacityUnknown:
      'No se puede verificar la capacidad. Pide a un administrador de la instancia que investigue y vuelve a intentarlo.',
    admissionRetry: 'La incorporación coincidió con otro cambio. Vuelve a intentarlo.',
    owner: 'Propietario',
    admin: 'Administrador',
    member: 'Miembro',
    viewer: 'Lector',
  },
}

const rootApi = getRouteApi('__root__')

// QUERY-10/ROUTER-16 pattern (audit): outlet-local skeleton; root chrome
// stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/invitations/continue')({
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: async ({ context }) => {
    const result = await context.queryClient.query(invitationContinuationOptions())
    if (result.status === 'signed-out') {
      throw redirect({ href: '/login?return_to=%2Finvitations%2Fcontinue' })
    }
    return result
  },
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Workspace invitation' }] }),
  component: InvitationContinuationPage,
})

function useLabels() {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  return LABELS[locale]
}

function InvitationContinuationPage() {
  const loaderData = Route.useLoaderData()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited). Signed-out/invalid resolved
  // values unchanged: refetch signed-out keeps loader data, as before.
  const { data: queryData } = useSuspenseQuery(invitationContinuationOptions())
  const data = queryData && queryData.status !== 'signed-out' ? queryData : loaderData
  const labels = useLabels()
  const [unavailable, setUnavailable] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const submittingRef = useRef(false)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  if (data.status === 'unavailable' || unavailable) {
    return <Unavailable labels={labels} />
  }

  if (notice) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="invitation-heading" className="rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h1 id="invitation-heading" className="text-2xl font-bold">
              {labels.joined}
            </h1>
            <p className="mt-2">{labels.notificationFailed}</p>
            <p className="mt-4">
              <Link className={buttonVariants()} to="/workspaces/$workspaceId" params={{ workspaceId: String(notice) }}>
                {labels.openWorkspace}
              </Link>
            </p>
          </div>
        </section>
      </div>
    )
  }

  const { offer, csrf } = data
  const roleLabel = labels[offer.role] ?? offer.role

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submittingRef.current || !csrf) return
    submittingRef.current = true
    setSubmitting(true)
    setError(null)
    try {
      const result = await acceptInvitationContinuation({ data: { csrf } })
      switch (result.outcome) {
        case 'accepted':
          if (result.notificationFailed) {
            setNotice(String(result.workspaceId))
            return
          }
          window.location.href = `/workspaces/${encodeURIComponent(result.workspaceId)}`
          return
        case 'unavailable':
          setUnavailable(true)
          return
        case 'signed-out':
          window.location.href = '/login?return_to=%2Finvitations%2Fcontinue'
          return
        case 'refused':
          setError(refusalMessage(labels, result.code))
          return
      }
    } catch {
      setError(labels.acceptFailed)
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="invitation-heading" className="rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="invitation-heading" className="text-2xl font-bold">
            {labels.title}
          </h1>
          <p className="mt-2">
            {labels.invitedAs} {roleLabel} {labels.toWorkspace} {offer.workspaceName}.
          </p>
          <p className="mt-2">
            {labels.email}: {offer.email}
          </p>
          <p className="status-line mt-2">{labels.accountMatchHelp}</p>

          {error ? (
            <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{error}</span>
            </Alert>
          ) : null}

          <form className="mt-4" method="post" onSubmit={onSubmit} aria-busy={submitting}>
            <Button type="submit" disabled={submitting || !csrf} className="min-h-11 w-full">
              {submitting ? '…' : labels.accept}
            </Button>
          </form>

          <p className="mt-4">
            <Link className={buttonVariants({ variant: 'outline' })} to="/account">
              {labels.verifyExisting}
            </Link>
          </p>
        </div>
      </section>
    </div>
  )
}

function refusalMessage(labels: Record<string, string>, code: string): string {
  switch (code) {
    case 'invitation-capacity-reached':
      return labels.capacityReached
    case 'invitation-capacity-unknown':
      return labels.capacityUnknown
    case 'invitation-admission-retry':
      return labels.admissionRetry
    default:
      return labels.acceptFailed
  }
}

function Unavailable({ labels }: { labels: Record<string, string> }) {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="invitation-heading" className="rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="invitation-heading" className="text-2xl font-bold">
            {labels.unavailable}
          </h1>
          <p className="mt-2">{labels.unavailableHelp}</p>
          <p className="mt-4">
            <Link className={buttonVariants({ variant: 'outline', size: 'sm' })} to="/">
              {labels.home}
            </Link>
          </p>
        </div>
      </section>
    </div>
  )
}
