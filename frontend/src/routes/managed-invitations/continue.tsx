import { useEffect, useRef, useState } from 'react'
import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { Alert } from '../../components/ui/alert'
import { Button, buttonVariants } from '../../components/ui/button'
import { Dialog } from '../../components/ui/dialog'
import { SelectField, useAppForm } from '../../lib/app-form'
import {
  acceptManagedInvitationContinuation,
  declineManagedInvitationContinuation,
  managedInvitationContinuationOptions,
} from '../../server/managed-invitation-continuation'
import type { ManagedContinuationOffer } from '../../server/private-ui-types'
import { RoutePending } from '../../lib/route-boundaries'
import { createLabels, useLabels, useLocale } from '../../lib/locale'
import { throwSignedOut } from '../../lib/auth-redirects'
import { CardShell } from '../../lib/state-page'
import { ContinueUnavailable, handleContinueOutcome, refusalMessage } from '../../components/continue-page'
import { headingSectionClass } from '../../lib/table-classes'

type PresetLimit = { action: string; value?: number }

// Legacy continuation strings, kept word for word in both locales.
const LABELS = createLabels({
    title: 'Workspace creation invitation',
    offeredBy: 'Invited by',
    explanation: 'The recipient owns the new workspace. Management grants do not give access to workspace data.',
    grants: 'Management grants',
    grantsNone: 'No management grants.',
    limits: 'Limits',
    features: 'Features',
    connections: 'Connections',
    exerciseYes: 'management allowed',
    exerciseNo: 'management not allowed',
    delegateYes: 'delegation allowed',
    delegateNo: 'delegation not allowed',
    presetTitle: 'Management presets',
    presetLimits: 'Limits',
    descendants: 'Managed workspaces',
    memberships: 'Memberships',
    clients: 'Clients',
    fileBytes: 'Retained file storage (bytes)',
    unchanged: 'Leave unchanged',
    reset: 'Reset my control',
    set: 'Set',
    otherUnchanged: 'Other features remain unchanged.',
    resetHelp: "Reset removes only your workspace's control. An ancestor's control can still apply.",
    featuresTitle: 'Feature restrictions',
    restrict: 'Restrict',
    connectionTitle: 'Connections',
    provider: 'Provider',
    senderAddress: 'Sender address',
    senderName: 'Sender name',
    feature_clients: 'Clients',
    feature_catalog: 'Catalog',
    feature_transactions: 'Transactions',
    feature_files: 'Files',
    singleMode: 'You cannot create a workspace in single-workspace mode. You can still decline this invitation.',
    workspaceName: 'Workspace name',
    languageFallback: 'Workspace language fallback',
    english: 'English',
    spanish: 'Español',
    create: 'Create workspace',
    decline: 'Decline',
    manager: 'the managing workspace',
    confirmDecline: 'Decline the invitation from {workspace}? You’ll need a new invitation to create this workspace.',
    cancel: 'Cancel',
    creating: 'Creating workspace…',
    declining: 'Declining invitation…',
    identityRequired:
      'Sign in with the invited account and verify its email to review this invitation. If this is the wrong account, sign out first.',
    verifyAccount: 'Verify your account email',
    unavailable: 'This invitation is unavailable. Ask the sender for a new invitation.',
    home: 'Home',
    acceptFailed: 'The workspace could not be created. Check your details or contact an administrator, then try again.',
    actionFailed: 'The invitation action could not be completed. Refresh and try again.',
    allowanceReached: 'Your workspace creation allowance has been reached. You have created {count} of {limit} allowed workspaces. Contact an instance administrator.',
    attributionUnknown: 'Workspace creator records are incomplete. Ask an instance administrator to resolve the records before retrying.',
    workspaceCapacityReached: 'Workspace capacity has been reached. Ask the managing workspace to increase capacity, then retry.',
    membershipCapacityReached: 'Membership capacity has been reached. Ask the managing workspace to increase capacity, then retry.',
    capacityUnknown: 'Capacity cannot be verified. Ask an instance administrator to investigate, then retry.',
    admissionRetry: 'Membership admission conflicted with another change. Try again.',
    authorityChanged: 'The sender no longer has authority to create this workspace. Ask the managing workspace for help.',
}, {
    title: 'Invitación para crear un espacio de trabajo',
    offeredBy: 'Invitación de',
    explanation: 'La persona destinataria será propietaria del nuevo espacio. Los permisos de gestión no dan acceso a los datos del espacio.',
    grants: 'Permisos de gestión',
    grantsNone: 'Sin permisos de gestión.',
    limits: 'Límites',
    features: 'Funciones',
    connections: 'Conexiones',
    exerciseYes: 'gestión permitida',
    exerciseNo: 'gestión no permitida',
    delegateYes: 'delegación permitida',
    delegateNo: 'delegación no permitida',
    presetTitle: 'Preajustes de administración',
    presetLimits: 'Límites',
    descendants: 'Espacios administrados',
    memberships: 'Membresías',
    clients: 'Clientes',
    fileBytes: 'Almacenamiento de archivos retenidos (bytes)',
    unchanged: 'Dejar sin cambios',
    reset: 'Restablecer mi control',
    set: 'Establecer',
    otherUnchanged: 'Las demás funciones permanecen sin cambios.',
    resetHelp: 'Restablecer solo elimina el control de tu espacio. Puede seguir aplicándose el control de un espacio superior.',
    featuresTitle: 'Restricciones de funciones',
    restrict: 'Restrict',
    connectionTitle: 'Conexiones',
    provider: 'Proveedor',
    senderAddress: 'Dirección del remitente',
    senderName: 'Nombre del remitente',
    feature_clients: 'Clientes',
    feature_catalog: 'Catálogo',
    feature_transactions: 'Transacciones',
    feature_files: 'Archivos',
    singleMode: 'No puedes crear espacios en el modo de espacio único. Aún puedes rechazar esta invitación.',
    workspaceName: 'Nombre del espacio de trabajo',
    languageFallback: 'Idioma alternativo del espacio de trabajo',
    english: 'English',
    spanish: 'Español',
    create: 'Crear espacio de trabajo',
    decline: 'Rechazar',
    manager: 'el espacio gestor',
    confirmDecline: '¿Rechazar la invitación de {workspace}? Necesitarás otra invitación para crear este espacio.',
    cancel: 'Cancelar',
    creating: 'Creando espacio…',
    declining: 'Rechazando invitación…',
    identityRequired:
      'Inicia sesión con la cuenta invitada y verifica su correo para revisar la invitación. Si es otra cuenta, cierra sesión primero.',
    verifyAccount: 'Verificar el correo de tu cuenta',
    unavailable: 'Esta invitación no está disponible. Pide una nueva a la persona remitente.',
    home: 'Inicio',
    acceptFailed: 'No se pudo crear el espacio. Revisa los datos o consulta a un administrador e inténtalo de nuevo.',
    actionFailed: 'La acción de la invitación no pudo completarse. Actualiza e inténtalo de nuevo.',
    allowanceReached: 'Has alcanzado tu límite de creación de espacios. Has creado {count} de {limit} espacios permitidos. Consulta a un administrador de la instancia.',
    attributionUnknown: 'Faltan registros de creación de espacios. Pide a un administrador que los resuelva antes de volver a intentarlo.',
    workspaceCapacityReached: 'Se alcanzó el límite de espacios. Pide al espacio gestor que aumente la capacidad y vuelve a intentarlo.',
    membershipCapacityReached: 'Se alcanzó el límite de membresías. Pide al espacio gestor que aumente la capacidad y vuelve a intentarlo.',
    capacityUnknown: 'No se puede verificar la capacidad. Pide a un administrador de la instancia que investigue y vuelve a intentarlo.',
    admissionRetry: 'La incorporación coincidió con otro cambio. Vuelve a intentarlo.',
    authorityChanged: 'La persona remitente ya no tiene autorización para crear este espacio. Pide ayuda al espacio gestor.',
  })


const REFUSAL_LABELS: Record<string, string> = {
  'managed-allowance-reached': 'allowanceReached',
  'managed-attribution-unknown': 'attributionUnknown',
  'managed-workspace-capacity-reached': 'workspaceCapacityReached',
  'managed-membership-capacity-reached': 'membershipCapacityReached',
  'managed-capacity-unknown': 'capacityUnknown',
  'managed-admission-retry': 'admissionRetry',
  'managed-authority-changed': 'authorityChanged',
  'managed-single-mode': 'singleMode',
  'mfa-required': 'acceptFailed',
}

export const Route = createFileRoute('/managed-invitations/continue')({
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: async ({ context }) => {
    const result = await context.queryClient.query(managedInvitationContinuationOptions())
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo: '/managed-invitations/continue' })
    }
    return result
  },
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Workspace creation invitation' }] }),
  component: ManagedInvitationContinuationPage,
})

function ManagedInvitationContinuationPage() {
  const loaderData = Route.useLoaderData()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited). Signed-out/invalid resolved
  // values unchanged: refetch signed-out keeps loader data, as before.
  const { data: queryData } = useSuspenseQuery(managedInvitationContinuationOptions())
  const data = queryData && queryData.status !== 'signed-out' ? queryData : loaderData
  const locale = useLocale()
  const labels = useLabels(LABELS)
  const [unavailable, setUnavailable] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const cancelRef = useRef<HTMLButtonElement>(null)
  const submittingRef = useRef(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const csrfValue = data.status === 'ok' ? data.csrf : null
  const form = useAppForm({
    defaultValues: { name: '', locale },
    onSubmit: async ({ value }) => {
      if (submittingRef.current || !csrfValue || confirming || data.status !== 'ok' || !data.offer.modeEnabled) return
      submittingRef.current = true
      setSubmitting(true)
      setError(null)
      try {
        const result = await acceptManagedInvitationContinuation({
          data: { csrf: csrfValue, name: value.name, locale: value.locale === 'es' ? 'es' : 'en' },
        })
        handleContinueOutcome(result, {
          returnTo: '/managed-invitations/continue',
          onSuccess: (accepted) => {
            window.location.href = `/workspaces/${encodeURIComponent(accepted.workspaceId)}`
          },
          onUnavailable: () => setUnavailable(true),
          onRefused: (code, detail) => setError(refusalMessage(labels, code, detail, REFUSAL_LABELS)),
        })
      } catch {
        setError(labels.acceptFailed)
      } finally {
        submittingRef.current = false
        setSubmitting(false)
      }
    },
  })

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  if (data.status === 'unavailable' || unavailable) {
    return <ContinueUnavailable headingId="managed-heading" title={labels.title} text={labels.unavailable} homeLabel={labels.home} homeClassName={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11' })} />
  }

  if (data.status === 'identity-required') {
    return (
      <CardShell headingId="managed-heading" title={labels.title}>
            <p className="mt-2">{labels.identityRequired}</p>
            <p className="mt-4">
              <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/account">
                {labels.verifyAccount}
              </Link>
            </p>
      </CardShell>
    )
  }

  const { offer, csrf } = data

  async function onDecline() {
    if (submittingRef.current || !csrf || !confirming) return
    submittingRef.current = true
    setSubmitting(true)
    setError(null)
    try {
      const result = await declineManagedInvitationContinuation({ data: { csrf } })
      handleContinueOutcome(result, {
        returnTo: '/managed-invitations/continue',
        onSuccess: () => {
          window.location.href = '/'
        },
        onUnavailable: () => setUnavailable(true),
        onRefused: () => setError(labels.actionFailed),
      })
    } catch {
      setError(labels.actionFailed)
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }

  function closeDecline() {
    setError(null)
    setConfirming(false)
  }

  const failure = error ? (
    <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
      <span>{error}</span>
    </Alert>
  ) : null

  return (
    <CardShell headingId="managed-heading" title={labels.title}>
          <p className="mt-2">
            {labels.offeredBy} {offer.managingWorkspaceName || labels.manager}.
          </p>
          <p className="mt-2">{labels.explanation}</p>

          <GrantsSummary offer={offer} labels={labels} />
          {offer.controls ? <PresetSummary offer={offer} labels={labels} /> : null}
          {!offer.modeEnabled ? <p className="mt-2">{labels.singleMode}</p> : null}

          {!confirming && failure}

          {offer.modeEnabled && csrf ? (
            <form className="mt-4" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting && !confirming}><form.AppForm>
              <fieldset disabled={submitting || confirming}>
                <legend className={headingSectionClass}>{labels.create}</legend>
                <form.AppField name="name">
                  {(field) => (
                    <field.TextField
                      id="managed-name"
                      required
                      maxLength={120}
                      label={labels.workspaceName}
                      labelClassName="mt-2 block text-sm"
                      className="mt-1 w-full"
                    />
                  )}
                </form.AppField>
                <form.AppField name="locale">
                  {(field) => (
                    <SelectField disabled={submitting || confirming} id="managed-locale" label={labels.languageFallback} labelClassName="mt-4 block text-sm" className="mt-1 w-full" items={[{ value: 'en', label: labels.english }, { value: 'es', label: labels.spanish }]} />
                  )}
                </form.AppField>
                <div className="mt-4 flex flex-wrap gap-2">
                  <form.SubmitButton className="min-h-11" pendingChildren={labels.creating}>
                    {labels.create}
                  </form.SubmitButton>
                </div>
              </fieldset>
            </form.AppForm></form>
          ) : null}
          <div className="mt-4 border-t pt-4">
            <Button type="button" variant="outline" size="touch" disabled={submitting || !csrf}
              onClick={() => { setError(null); setConfirming(true) }}>
              {labels.decline}
            </Button>
            <Dialog open={confirming} onClose={closeDecline} title={labels.decline} closeLabel={labels.cancel}
              aria-describedby="decline-question" initialFocusRef={cancelRef} preventClose={submitting}>
              <p id="decline-question" className="break-words">
                {labels.confirmDecline.replace('{workspace}', () => offer.managingWorkspaceName || labels.manager)}
              </p>
              {confirming && failure}
              <div className="flex flex-wrap gap-2">
                <Button ref={cancelRef} type="button" variant="outline" size="touch" disabled={submitting} onClick={closeDecline}>
                  {labels.cancel}
                </Button>
                <Button type="button" variant="destructive" size="touch" disabled={submitting || !csrf} onClick={onDecline}>
                  {submitting ? labels.declining : labels.decline}
                </Button>
              </div>
              <span className="sr-only" role="status">{submitting ? labels.declining : ''}</span>
            </Dialog>
          </div>
          <span className="sr-only" role="status">{submitting && !confirming ? labels.creating : ''}</span>
    </CardShell>
  )
}

function GrantsSummary({ offer, labels }: { offer: ManagedContinuationOffer; labels: Record<string, string> }) {
  const grants = offer.grants
  const empty =
    !grants ||
    (!grants.limits?.exercise && !grants.limits?.delegate && !grants.features?.exercise && !grants.features?.delegate && !grants.connections?.exercise && !grants.connections?.delegate)
  return (
    <div className="mt-4">
      <h2 className={headingSectionClass}>{labels.grants}</h2>
      {empty ? (
        <p className="mt-1">{labels.grantsNone}</p>
      ) : (
        <ul className="mt-1 list-disc pl-5">
          <GrantRow title={labels.limits} right={grants?.limits} labels={labels} />
          <GrantRow title={labels.features} right={grants?.features} labels={labels} />
          <GrantRow title={labels.connections} right={grants?.connections} labels={labels} />
        </ul>
      )}
    </div>
  )
}

function GrantRow({
  title,
  right,
  labels,
}: {
  title: string
  right: { exercise?: boolean; delegate?: boolean } | undefined
  labels: Record<string, string>
}) {
  return (
    <li>
      {title}: {right?.exercise ? labels.exerciseYes : labels.exerciseNo};{' '}
      {right?.delegate ? labels.delegateYes : labels.delegateNo}
    </li>
  )
}

function PresetLimitRow({ label, limit, labels }: { label: string; limit: PresetLimit | undefined; labels: Record<string, string> }) {
  return (
    <li>
      {label}:{' '}
      {!limit || limit.action === '' || limit.action === 'unchanged'
        ? labels.unchanged
        : limit.action === 'reset'
          ? labels.reset
          : `${labels.set} ${limit.value ?? ''}`}
    </li>
  )
}

function PresetSummary({ offer, labels }: { offer: ManagedContinuationOffer; labels: Record<string, string> }) {
  const controls = offer.controls
  if (!controls) return null
  const features = Object.entries(controls.features ?? {})
  return (
    <section aria-label={labels.presetTitle} className="mt-4">
      <h2 className={headingSectionClass}>{labels.presetTitle}</h2>
      <h3 className="mt-2 font-medium">{labels.presetLimits}</h3>
      <ul className="mt-1 list-disc pl-5">
        <PresetLimitRow label={labels.descendants} limit={controls.descendants as PresetLimit | undefined} labels={labels} />
        <PresetLimitRow label={labels.memberships} limit={controls.memberships as PresetLimit | undefined} labels={labels} />
        <PresetLimitRow label={labels.clients} limit={controls.clients as PresetLimit | undefined} labels={labels} />
        <PresetLimitRow label={labels.fileBytes} limit={controls.retainedBytes as PresetLimit | undefined} labels={labels} />
      </ul>
      <h3 className="mt-3 font-medium">{labels.featuresTitle}</h3>
      <p className="mt-1">{labels.otherUnchanged}</p>
      <ul className="mt-1 list-disc pl-5">
        {features.map(([feature, action]) => (
          <li key={feature}>
            {labels[`feature_${feature}`] ?? feature}: {action === 'reset' ? labels.reset : labels.restrict}
          </li>
        ))}
      </ul>
      <h3 className="mt-3 font-medium">{labels.connectionTitle}</h3>
      <p className="mt-1">
        {controls.connection === 'set' ? labels.set : controls.connection === 'reset' ? labels.reset : labels.unchanged}
      </p>
      <p className="mt-1">{labels.resetHelp}</p>
      {offer.connection ? (
        <dl className="mt-2">
          <dt className="font-medium">{labels.provider}</dt>
          <dd>{offer.connection.provider}</dd>
          <dt className="mt-1 font-medium">{labels.senderAddress}</dt>
          <dd>{offer.connection.senderAddress}</dd>
          <dt className="mt-1 font-medium">{labels.senderName}</dt>
          <dd>{offer.connection.senderName}</dd>
        </dl>
      ) : null}
    </section>
  )
}



