import { defineSettingsPage } from '../../../../settings/types'
import { Alert } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { SelectField, NativeSelectField, busyFormOptions, PasswordField, NumberField, submitMutation, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { withCommonLabels, useLabels } from '../../../../lib/locale'
import { z } from 'zod'
import { useQueryClient, useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { updateWorkspaceEmailOperationalApproval, updateWorkspaceEmailSettings, workspaceEmailSettingsOptions } from '../../../../server/workspace-email'
import { PageHeader } from '../../../../components/PageHeader'
import { panelVariants } from '../../../../components/ui/panel'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../../lib/table-classes'
import { HubTabs, communicationsTabs } from '../../../../components/HubTabs'

type Provider = 'smtp' | 'resend' | 'postmark'

const PROVIDERS: Provider[] = ['smtp', 'resend', 'postmark']

const LABELS = withCommonLabels({
    title: 'Email delivery', subtitle: 'Workspace setup',
    signedOut: 'Sign in to view email settings.',saved: 'Email settings saved.', save: 'Check and save', saving: 'Saving…',
    unable: 'Unable to load workspace email settings.', unableSave: 'The email settings could not be saved.',
    intro: 'Invitations for this workspace are sent through the provider you choose here. Settings are checked before they are saved, and nothing is saved if the check fails. Account email, such as verification and password reset, always uses the instance settings.',
    effectiveTitle: 'Effective connection', provider: 'Provider', providerSmtp: 'SMTP', providerResend: 'Resend', providerPostmark: 'Postmark',
    senderName: 'Sender name', optional: 'Optional', senderAddress: 'Sender address', host: 'SMTP host', port: 'Port', increase: 'Increase', decrease: 'Decrease', username: 'Username',
    password: 'Password', passwordSet: 'An SMTP password is stored. Leave blank to keep it.', showPassword: 'Show password', passwordHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored password for the same SMTP server and username. To use SMTP without authentication, clear both the username and password.',
    smtpSection: 'SMTP settings', smtpRequired: 'Required for SMTP.',
    resendSection: 'Resend settings', apiKey: 'API key', apiKeySet: 'A Resend API key is stored. Leave blank to keep it.', apiKeyHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored Resend key.',
    resendWebhookURL: 'Webhook URL', resendWebhookURLHelp: 'Save Resend settings to create this workspace\'s webhook URL. Then add it in Resend with email.sent, email.delivered, email.bounced, and email.failed events and paste the signing secret below.',
    resendWebhookSecret: 'Webhook signing secret', resendWebhookSecretHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored Resend webhook signing secret.',
    resendWebhookSecretSet: 'A webhook signing secret is stored. Leave blank to keep it.',
    resendStep1: 'Sign in to resend.com, open Domains, and add your sender domain. Add the DNS records Resend shows.',
    resendStep2: 'Wait until the domain shows Verified. The sender address must use that domain.',
    resendStep3: 'Open API Keys and create a key with Full access. Full access lets the save check read your domains.',
    resendStep4: 'Paste the key below and save. The check only reads domains. Nothing is sent.',
    postmarkSection: 'Postmark settings', serverToken: 'Server API token', serverTokenSet: 'A Postmark Server API token is stored. Leave blank to keep it.', serverTokenHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored Server API token.',
    accountToken: 'Account API token', accountTokenHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored Account API token.',
    accountTokenSet: 'An Account API token is stored. Leave blank to keep it.',
    postmarkStep1: 'Sign in to postmarkapp.com, open your server, and add your sender domain. Add the DNS records Postmark shows.',
    postmarkStep2: 'Wait until the domain shows DKIM and Return-Path as verified. The sender address must use that domain.',
    postmarkStep3: "Open the server's API Tokens and copy the Server API token. Postmark uses it to send mail.",
    postmarkStep4: 'Open the account\'s API Tokens and copy the Account API token. The save check reads domains with it. Paste both below and save. Nothing is sent.',
    domainStatus: 'Sender domain status as of the last save', domainStatusNone: 'not checked',
    localConfigured: 'A local connection is saved.',
    localNotConfigured: 'No workspace email provider is set. Invitations use the instance email settings, if configured and no managed connection applies.',
    managedLocked: 'This connection is managed and locked. Your local configuration is preserved and may become active when management ends.',
    rotationWarning: 'Changing credentials does not update managed snapshots. Reapply the connection to each target after rotation.',
    connectionUnconfigured: 'No connection is configured.', connectionInstance: 'Instance default', connectionManager: 'Managed by', connectionLocked: 'Locked', connectionLocal: 'Local connection',
    intakeAuthority: 'Intake email authority',
    invalid: 'The email settings are invalid.', invalidFields: 'Check the highlighted fields, then try again.',
    checkSmtp: 'SMTP login test failed. Check the host, port, username, and password. Nothing was saved.',
    checkResend: 'Resend check failed. Check the API key, then save again. Nothing was saved.',
    checkPostmark: 'Postmark check failed. Check the server and account tokens, then save again. Nothing was saved.',
    passwordRequired: 'Enter the password or API key again when the provider, server, port, or username changes.',
    accountTokenRequired: 'Enter the Postmark account token on the first save. Nothing was saved.',
    stale: 'Email settings changed while you were saving. Review the current settings and try again.',
    secretKey: 'Secret encryption is not configured. Set ENCRYPTION_KEY and restart the server.',
    owner: 'Owner', admin: 'Admin', member: 'Member', viewer: 'Viewer',
    operationalTitle: 'Operational email approval', operationalIntro: 'Booking reminders, group reservation reminders and staff-reviewed operational client messages require an owner or administrator approved lawful basis. Operational email is suppressed until that approval is current.',
    operationalNotApproved: 'Not approved — operational email is suppressed.', operationalApproved: 'Approved — operational email is enabled under the recorded lawful basis.',
    operationalMissing: 'No operational email lawful basis is recorded.', operationalWithdrawn: 'The operational email approval was withdrawn.', operationalChanged: 'The approved policy version or covered categories changed. Review and approve again.',
    operationalBasis: 'Approved operational lawful basis', operationalBasisHelp: 'Record the deployment-approved lawful basis for operational email. Legal review and production enablement remain separate gates.',
    operationalPolicy: 'Policy version', operationalCategories: 'Covered categories', operationalApprovedBy: 'Approved by', operationalApprovedAt: 'Approved at', operationalWithdrawnBy: 'Withdrawn by', operationalWithdrawnAt: 'Withdrawn at',
    operationalCategoryBooking: 'Booking reminders', operationalCategoryGroup: 'Group reservation reminders', operationalCategoryOutbound: 'Operational client messages',
    operationalApprove: 'Approve operational email', operationalWithdraw: 'Withdraw approval', operationalSaving: 'Saving approval…',
    operationalSavedApproved: 'Operational email lawful basis approved.', operationalSavedWithdrawn: 'Operational email approval withdrawn; operational email is suppressed.',
    operationalReadOnly: 'Read-only access: only a workspace owner or administrator can approve or withdraw operational email.', operationalInvalid: 'Enter the approved operational lawful basis.',
    operationalStale: 'Operational email approval changed while you were saving. Review the current approval and try again.',
    communicationsNav: 'Communications', tabEmail: 'Email', tabIntakeEmail: 'Intake email', tabReminders: 'Reminders',
}, {
    communicationsNav: 'Comunicaciones', tabEmail: 'Correo electrónico', tabIntakeEmail: 'Correo de admisión', tabReminders: 'Recordatorios',
    title: 'Entrega de correo', subtitle: 'Configuración del espacio de trabajo',
    signedOut: 'Inicia sesión para ver la configuración de correo.',saved: 'Configuración de correo guardada.', save: 'Comprobar y guardar', saving: 'Guardando…',
    unable: 'No se pudo cargar la configuración de correo del espacio de trabajo.', unableSave: 'No se pudo guardar la configuración de correo.',
    intro: 'Las invitaciones de este espacio se envían con el proveedor que elijas aquí. La configuración se comprueba antes de guardarla y no se guarda nada si la comprobación falla. El correo de la cuenta, como la verificación y el restablecimiento de contraseña, siempre usa la configuración de la instancia.',
    effectiveTitle: 'Conexión activa', provider: 'Proveedor', providerSmtp: 'SMTP', providerResend: 'Resend', providerPostmark: 'Postmark',
    senderName: 'Nombre del remitente', optional: 'Opcional', senderAddress: 'Dirección del remitente', host: 'Servidor SMTP', port: 'Puerto', increase: 'Aumentar', decrease: 'Reducir', username: 'Usuario',
    password: 'Contraseña', passwordSet: 'Hay una contraseña SMTP guardada. Déjala en blanco para conservarla.', showPassword: 'Mostrar contraseña', passwordHelp: 'Se guarda cifrada y no se vuelve a mostrar. Déjala en blanco para conservar la contraseña del mismo servidor SMTP y usuario. Para usar SMTP sin autenticación, borra el usuario y la contraseña.',
    smtpSection: 'Configuración SMTP', smtpRequired: 'Obligatorio para SMTP.',
    resendSection: 'Configuración de Resend', apiKey: 'Clave de API', apiKeySet: 'Hay una clave de API de Resend guardada. Déjala en blanco para conservarla.', apiKeyHelp: 'Se guarda cifrada y no se vuelve a mostrar. Déjala en blanco para conservar la clave de Resend guardada.',
    resendWebhookURL: 'URL del webhook', resendWebhookURLHelp: 'Guarda la configuración de Resend para crear la URL del webhook de este espacio. Añádela en Resend con los eventos email.sent, email.delivered, email.bounced y email.failed y pega el secreto de firma abajo.',
    resendWebhookSecret: 'Secreto de firma del webhook', resendWebhookSecretHelp: 'Se guarda cifrado y no se vuelve a mostrar. Déjalo en blanco para conservar el secreto de firma del webhook de Resend guardado.',
    resendWebhookSecretSet: 'Hay un secreto de firma del webhook guardado. Déjalo en blanco para conservarlo.',
    resendStep1: 'Inicia sesión en resend.com, abre Domains y añade tu dominio remitente. Agrega los registros DNS que muestra Resend.',
    resendStep2: 'Espera a que el dominio muestre Verified. La dirección remitente debe usar ese dominio.',
    resendStep3: 'Abre API Keys y crea una clave con Full access. Full access permite que la comprobación lea tus dominios.',
    resendStep4: 'Pega la clave abajo y guarda. La comprobación solo lee dominios. No se envía nada.',
    postmarkSection: 'Configuración de Postmark', serverToken: 'Server API token', serverTokenSet: 'Hay un Server API token de Postmark guardado. Déjalo en blanco para conservarlo.', serverTokenHelp: 'Se guarda cifrado y no se vuelve a mostrar. Déjalo en blanco para conservar el Server API token guardado.',
    accountToken: 'Account API token', accountTokenHelp: 'Se guarda cifrado y no se vuelve a mostrar. Déjalo en blanco para conservar el Account API token guardado.',
    accountTokenSet: 'Hay un Account API token guardado. Déjalo en blanco para conservarlo.',
    postmarkStep1: 'Inicia sesión en postmarkapp.com, abre tu servidor y añade tu dominio remitente. Agrega los registros DNS que muestra Postmark.',
    postmarkStep2: 'Espera a que el dominio muestre DKIM y Return-Path como verificados. La dirección remitente debe usar ese dominio.',
    postmarkStep3: 'Abre API Tokens del servidor y copia el Server API token. Postmark lo usa para enviar correos.',
    postmarkStep4: 'Abre API Tokens de la cuenta y copia el Account API token. La comprobación lee dominios con él. Pega ambos abajo y guarda. No se envía nada.',
    domainStatus: 'Estado del dominio remitente al último guardado', domainStatusNone: 'sin comprobar',
    localConfigured: 'Hay una conexión local guardada.',
    localNotConfigured: 'No hay un proveedor de correo para este espacio. Se usa la configuración de la instancia si existe y no hay una conexión gestionada.',
    managedLocked: 'Esta conexión está gestionada y bloqueada. Tu configuración local se conserva y puede activarse cuando termine la gestión.',
    rotationWarning: 'Cambiar las credenciales no actualiza las copias gestionadas. Vuelve a aplicar la conexión a cada destino tras la rotación.',
    connectionUnconfigured: 'No hay ninguna conexión configurada.', connectionInstance: 'Valor de la instancia', connectionManager: 'Gestionada por', connectionLocked: 'Bloqueada', connectionLocal: 'Conexión local',
    intakeAuthority: 'Autoridad del correo de intake',
    invalid: 'La configuración de correo no es válida.', invalidFields: 'Revisa los campos marcados y vuelve a intentarlo.',
    checkSmtp: 'La prueba de acceso SMTP falló. Revisa el servidor, el puerto, el usuario y la contraseña. No se guardó nada.',
    checkResend: 'La comprobación de Resend falló. Revisa la clave de API y vuelve a guardar. No se guardó nada.',
    checkPostmark: 'La comprobación de Postmark falló. Revisa los tokens del servidor y de la cuenta y vuelve a guardar. No se guardó nada.',
    passwordRequired: 'Vuelve a escribir la contraseña o la clave de API cuando cambien el proveedor, el servidor, el puerto o el usuario.',
    accountTokenRequired: 'Escribe el Account API token de Postmark en el primer guardado. No se guardó nada.',
    stale: 'La configuración de correo cambió mientras guardabas. Revisa la configuración actual y vuelve a intentarlo.',
    secretKey: 'La clave de cifrado de secretos no está configurada. Define ENCRYPTION_KEY y reinicia el servidor.',
    owner: 'Propietario', admin: 'Administrador', member: 'Miembro', viewer: 'Visualizador',
    operationalTitle: 'Aprobación de correo operativo', operationalIntro: 'Los recordatorios de reserva, los recordatorios de sesiones grupales y los mensajes operativos revisados por personal requieren una base legal aprobada por un propietario o administrador. El correo operativo se suprime hasta que esa aprobación esté vigente.',
    operationalNotApproved: 'No aprobado — el correo operativo está suprimido.', operationalApproved: 'Aprobado — el correo operativo está habilitado bajo la base legal registrada.',
    operationalMissing: 'No hay una base legal operativa registrada.', operationalWithdrawn: 'La aprobación de correo operativo fue retirada.', operationalChanged: 'La versión de política aprobada o las categorías cubiertas cambiaron. Revisa y aprueba de nuevo.',
    operationalBasis: 'Base legal operativa aprobada', operationalBasisHelp: 'Registra la base legal aprobada para el correo operativo. La revisión legal y la habilitación en producción siguen siendo controles separados.',
    operationalPolicy: 'Versión de política', operationalCategories: 'Categorías cubiertas', operationalApprovedBy: 'Aprobado por', operationalApprovedAt: 'Aprobado en', operationalWithdrawnBy: 'Retirado por', operationalWithdrawnAt: 'Retirado en',
    operationalCategoryBooking: 'Recordatorios de reserva', operationalCategoryGroup: 'Recordatorios de sesiones grupales', operationalCategoryOutbound: 'Mensajes operativos a clientes',
    operationalApprove: 'Aprobar correo operativo', operationalWithdraw: 'Retirar aprobación', operationalSaving: 'Guardando aprobación…',
    operationalSavedApproved: 'Base legal de correo operativo aprobada.', operationalSavedWithdrawn: 'Aprobación de correo operativo retirada; el correo operativo está suprimido.',
    operationalReadOnly: 'Acceso de solo lectura: solo un propietario o administrador del espacio de trabajo puede aprobar o retirar el correo operativo.', operationalInvalid: 'Escribe la base legal operativa aprobada.',
    operationalStale: 'La aprobación de correo operativo cambió mientras guardabas. Revisa la aprobación actual y vuelve a intentarlo.',
  })



// saved: '1' | 1 | true -> true, else false; catch+prefault keeps keys always present, as manual validator.
const emailSettingsSearchSchema = z.object({
  saved: z.union([z.literal('1'), z.literal(1), z.literal(true), z.undefined()]).transform((value) => value === '1' || value === 1 || value === true).catch(false).prefault(undefined),
  error: z.string().optional().catch(undefined).prefault(undefined),
})

export const settings = defineSettingsPage({ id: 'email', scope: 'communications', path: '/workspaces/$workspaceId/settings/email', label: { en: 'Email', es: 'Correo electrónico' }, order: 801, icon: 'email', gate: { anyPermissions: ['workspace_email:read', 'workspace_email:update'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/email')({
  validateSearch: emailSettingsSearchSchema,
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceEmailSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceEmailSettingsPage,
})

function WorkspaceEmailSettingsPage() {
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via WorkspaceEmailSettingsContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspaceEmailSettingsContent routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceEmailSettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary as the
  // loader await.
  const { data } = useSuspenseQuery(workspaceEmailSettingsOptions({ workspaceId: routeWorkspaceId }))
  const search = Route.useSearch()
  const labels = useLabels(LABELS)
  const queryClient = useQueryClient()

  const email = data.status === 'ok' ? data.email : null
  const initialProvider: Provider = email?.provider === 'resend' || email?.provider === 'postmark' ? email.provider : 'smtp'
  const workspaceId = email?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const [saved, setSaved] = useState(search.saved)
  const [error, setError] = useState<string | null>(search.error ? labels.unableSave : null)
  const [hydrated, setHydrated] = useState(false)
  const [reason, setReason] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const errorRef = useRef<HTMLDivElement>(null)
  const [approvalBasis, setApprovalBasis] = useState(email?.operationalApproval?.lawfulBasis ?? '')
  const [approvalBusy, setApprovalBusy] = useState(false)
  const [approvalNotice, setApprovalNotice] = useState<string | null>(null)
  const [approvalError, setApprovalError] = useState<string | null>(null)
  const [approvalFieldError, setApprovalFieldError] = useState<string | null>(null)
  const approvalErrorRef = useRef<HTMLDivElement>(null)
  const [submitBusy, setSubmitBusy] = useState<string | null>(null)
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setSubmitBusy,
    defaultValues: {
      provider: initialProvider,
      senderName: email?.senderName ?? '',
      senderAddress: email?.senderAddress ?? '',
      host: initialProvider === 'smtp' ? (email?.host ?? '') : '',
      port: initialProvider === 'smtp' && email?.port ? String(email.port) : '587',
      username: initialProvider === 'smtp' ? (email?.username ?? '') : '',
      smtpPassword: '',
      apiKey: '',
      serverToken: '',
      accountToken: '',
      resendWebhookSecret: '',
    },
    onSubmit: async (value) => {
      const provider = value.provider
      setError(null); setReason(null); setFieldErrors({}); setSaved(false)
      await submitMutation({
        fn: async () => {
          const result = await updateWorkspaceEmailSettings({ data: { workspaceId, provider, senderName: value.senderName, senderAddress: value.senderAddress, host: provider === 'smtp' ? value.host : '', port: provider === 'smtp' ? Number(value.port) || 0 : 0, username: provider === 'smtp' ? value.username : '', password: provider === 'smtp' ? value.smtpPassword : provider === 'resend' ? value.apiKey : value.serverToken, accountToken: provider === 'postmark' ? value.accountToken : '', resendWebhookSecret: provider === 'resend' ? value.resendWebhookSecret : '', csrf: csrfToken } })
          return { status: result.status, result: result.email, problem: result.problem }
        },
        setError,
        problemText: (problem) => {
          const p = problem as unknown as { code?: string; detail?: string; fields?: Record<string, string>; reason?: string } | null
          if (p?.fields) setFieldErrors(p.fields)
          if (p?.reason) setReason(p.reason)
          return p?.code === 'email-check-failed' ? (provider === 'resend' ? labels.checkResend : provider === 'postmark' ? labels.checkPostmark : labels.checkSmtp) : p?.code === 'email-password-required' ? labels.passwordRequired : p?.code === 'email-account-token-required' ? labels.accountTokenRequired : p?.code === 'email-settings-stale' ? labels.stale : p?.code === 'email-secret-key' ? labels.secretKey : p?.code === 'email-settings-denied' ? labels.deniedBody : p?.code === 'email-invalid' ? (p.fields ? labels.invalidFields : labels.invalid) : (p?.detail ?? labels.unableSave)
        },
        failureText: labels.unableSave,
        onThrow: () => {
          setSaved(false)
          form.setFieldValue('smtpPassword', value.smtpPassword); form.setFieldValue('apiKey', value.apiKey); form.setFieldValue('serverToken', value.serverToken); form.setFieldValue('accountToken', value.accountToken); form.setFieldValue('resendWebhookSecret', value.resendWebhookSecret)
        },
        loginReturnTo: `/workspaces/${workspaceId}/settings/email`,
        onSuccess: async (result) => {
          setSaved(true)
          form.setFieldValue('smtpPassword', ''); form.setFieldValue('apiKey', ''); form.setFieldValue('serverToken', ''); form.setFieldValue('accountToken', ''); form.setFieldValue('resendWebhookSecret', '')
          if (result?.canRead) {
            const next = result
            if (next.provider === 'smtp' || next.provider === 'resend' || next.provider === 'postmark') form.setFieldValue('provider', next.provider)
            form.setFieldValue('senderName', next.senderName); form.setFieldValue('senderAddress', next.senderAddress)
            form.setFieldValue('host', next.provider === 'smtp' ? next.host : '')
            form.setFieldValue('port', next.provider === 'smtp' && next.port ? String(next.port) : '587')
            form.setFieldValue('username', next.provider === 'smtp' ? next.username : '')
          }
          await queryClient.invalidateQueries({ queryKey: ['workspace-email-settings', { workspaceId: routeWorkspaceId }] })
        },
      })
    },
  }))
  const saving = submitBusy !== null
  const provider = useSelector(form.store, (state) => state.values.provider)
  useEffect(() => { setHydrated(true) }, [])
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (approvalError) approvalErrorRef.current?.focus() }, [approvalError])
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || !email) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const base = `/workspaces/${workspaceId}`
  const roleLabel = labels[email.role] ?? email.role
  const locked = email.effective.locked
  const formDisabled = !email.canUpdate || locked
  const fieldError = (key: string) => fieldErrors[key] ?? null
  const operationalApproval = email.operationalApproval
  const operationalReason = operationalApproval.reason === 'operational-basis-withdrawn' ? labels.operationalWithdrawn
    : operationalApproval.reason === 'operational-basis-changed' ? labels.operationalChanged
      : labels.operationalMissing
  const operationalCategoryLabel = (category: string) => category === 'booking-reminder' ? labels.operationalCategoryBooking
    : category === 'group-reservation-reminder' ? labels.operationalCategoryGroup
      : category === 'client-outbound-message-operational' ? labels.operationalCategoryOutbound
        : category
  const displayTime = (value: string | null | undefined) => value ? value.replace('T', ' ').replace(/\.\d+(Z|[+-]\d{2}:\d{2})$/, ' $1') : ''

  async function submitOperationalApproval(action: 'approve' | 'withdraw') {
    if (approvalBusy) return
    setApprovalError(null)
    setApprovalNotice(null)
    setApprovalFieldError(null)
    if (action === 'approve' && (!approvalBasis.trim() || approvalBasis.length > 2000)) {
      setApprovalFieldError(labels.operationalInvalid)
      return
    }
    if (!csrfToken) {
      setApprovalError(labels.unableSave)
      return
    }
    setApprovalBusy(true)
    try {
      const result = await updateWorkspaceEmailOperationalApproval({
        data: { workspaceId, csrf: csrfToken, action, lawfulBasis: action === 'approve' ? approvalBasis : '', expectedRevision: operationalApproval.revision },
      })
      if (result.status === 401) {
        window.location.assign(`/login?return_to=${encodeURIComponent(`/workspaces/${workspaceId}/settings/email`)}`)
        return
      }
      if (result.status >= 200 && result.status < 300 && result.email) {
        setApprovalBasis(result.email.operationalApproval?.lawfulBasis ?? '')
        setApprovalNotice(action === 'approve' ? labels.operationalSavedApproved : labels.operationalSavedWithdrawn)
        await queryClient.invalidateQueries({ queryKey: ['workspace-email-settings', { workspaceId: routeWorkspaceId }] })
        return
      }
      if (result.problem?.code === 'email-operational-stale') setApprovalError(labels.operationalStale)
      else if (result.problem?.code === 'email-operational-invalid') setApprovalFieldError(labels.operationalInvalid)
      else if (result.status === 403) setApprovalError(labels.deniedBody)
      else setApprovalError(result.problem?.detail ?? labels.unableSave)
    } catch {
      setApprovalError(labels.unableSave)
    } finally {
      setApprovalBusy(false)
    }
  }

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} description={<>{labels.subtitle}{email.workspaceName ? ` · ${email.workspaceName}` : null}{roleLabel ? ` · ${roleLabel}` : null}</>} />

      <HubTabs workspaceId={String(workspaceId)} navLabel={labels.communicationsNav} tabs={communicationsTabs(labels, '/workspaces/$workspaceId/settings/email')} />

      <p className="max-w-3xl">{labels.intro}</p>

      {email.canRead ? (
        <section aria-labelledby="operational-approval-title" className={panelVariants({ className: 'p-5' })}>
          <h2 id="operational-approval-title" className="text-xl font-semibold">{labels.operationalTitle}</h2>
          <p className="mt-2 max-w-3xl text-sm text-muted-foreground">{labels.operationalIntro}</p>
          <p role="status" className="mt-3 font-medium">
            {operationalApproval.effective ? labels.operationalApproved : `${labels.operationalNotApproved} ${operationalReason}`}
          </p>
          {!operationalApproval.canManage ? <p className="mt-2 text-sm">{labels.operationalReadOnly}</p> : null}
          <dl className="mt-3 grid grid-cols-1 gap-2 text-sm sm:grid-cols-2">
            <div><dt className="font-medium">{labels.operationalBasis}</dt><dd className="break-words">{operationalApproval.lawfulBasis || '—'}</dd></div>
            <div><dt className="font-medium">{labels.operationalPolicy}</dt><dd className="break-words">{operationalApproval.policyVersion || '—'} {operationalApproval.requiredPolicyVersion && operationalApproval.policyVersion !== operationalApproval.requiredPolicyVersion ? `(${operationalApproval.requiredPolicyVersion})` : null}</dd></div>
            <div><dt className="font-medium">{labels.operationalCategories}</dt><dd className="break-words">{operationalApproval.requiredCategories.map(operationalCategoryLabel).join(', ')}</dd></div>
            {operationalApproval.approvedByUserId ? <div><dt className="font-medium">{labels.operationalApprovedBy}</dt><dd className="break-words">{operationalApproval.approvedByUserId}</dd></div> : null}
            {operationalApproval.approvedAt ? <div><dt className="font-medium">{labels.operationalApprovedAt}</dt><dd className="break-words">{displayTime(operationalApproval.approvedAt)}</dd></div> : null}
            {operationalApproval.withdrawnByUserId ? <div><dt className="font-medium">{labels.operationalWithdrawnBy}</dt><dd className="break-words">{operationalApproval.withdrawnByUserId}</dd></div> : null}
            {operationalApproval.withdrawnAt ? <div><dt className="font-medium">{labels.operationalWithdrawnAt}</dt><dd className="break-words">{displayTime(operationalApproval.withdrawnAt)}</dd></div> : null}
          </dl>
          {approvalNotice ? <Alert variant="success" role="status" className="mt-3"><span>{approvalNotice}</span></Alert> : null}
          {approvalError ? (
            <Alert variant="destructive" ref={approvalErrorRef} tabIndex={-1} role="alert" className="mt-3 outline-none"><span>{approvalError}</span></Alert>
          ) : null}
          {operationalApproval.canManage ? (
            <div className="mt-4 flex max-w-3xl flex-col gap-3">
              <label htmlFor="operational-lawful-basis" className="block font-medium">{labels.operationalBasis}</label>
              <textarea
                id="operational-lawful-basis"
                name="operationalLawfulBasis"
                rows={3}
                maxLength={2000}
                value={approvalBasis}
                disabled={approvalBusy}
                aria-invalid={Boolean(approvalFieldError) || undefined}
                aria-describedby={approvalFieldError ? 'operational-lawful-basis-error operational-lawful-basis-help' : 'operational-lawful-basis-help'}
                onChange={(event) => { setApprovalBasis(event.target.value); setApprovalFieldError(null) }}
                className="min-h-11 w-full rounded-md border border-input bg-background px-3 py-2"
              />
              {approvalFieldError ? <p id="operational-lawful-basis-error" role="alert" className="text-sm text-destructive">{approvalFieldError}</p> : null}
              <p id="operational-lawful-basis-help" className="text-sm text-muted-foreground">{labels.operationalBasisHelp}</p>
              <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
                <button
                  type="button"
                  disabled={approvalBusy}
                  className={buttonVariants({ className: 'min-h-11 w-full sm:w-auto' })}
                  onClick={() => { void submitOperationalApproval('approve') }}
                >
                  {approvalBusy ? labels.operationalSaving : labels.operationalApprove}
                </button>
                {operationalApproval.status === 'approved' ? (
                  <button
                    type="button"
                    disabled={approvalBusy}
                    className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}
                    onClick={() => { void submitOperationalApproval('withdraw') }}
                  >
                    {labels.operationalWithdraw}
                  </button>
                ) : null}
              </div>
            </div>
          ) : null}
        </section>
      ) : null}

      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>
            {error}
            {reason ? <span className="mt-1 block"><code>{reason}</code></span> : null}
          </span>
        </Alert>
      ) : null}

      {email.canRead ? (
        <section aria-labelledby="email-effective-title">
          <h2 id="email-effective-title" className="text-xl font-semibold">{labels.effectiveTitle}</h2>
          {email.effective.configured ? (
            <dl className="mt-3 grid max-w-xl gap-2">
              <div className="flex flex-wrap gap-2"><dt className="font-medium">{labels.provider}</dt><dd>{email.effective.provider}</dd></div>
              <div className="flex flex-wrap gap-2"><dt className="font-medium">{labels.senderName}</dt><dd>{email.effective.senderName}</dd></div>
              <div className="flex flex-wrap gap-2"><dt className="font-medium">{labels.senderAddress}</dt><dd>{email.effective.senderAddress}</dd></div>
            </dl>
          ) : (
            <p className="mt-2">{labels.connectionUnconfigured}</p>
          )}
          {email.effective.configured ? (
            <p className="mt-2">
              {email.effective.instanceDefault ? labels.connectionInstance
                : email.effective.managerName ? `${labels.connectionManager} ${email.effective.managerName}`
                  : labels.connectionLocal}
              {email.effective.locked ? ` · ${labels.connectionLocked}` : null}
            </p>
          ) : null}
          {email.effective.locked ? <p className="mt-2">{labels.managedLocked}</p> : null}
        </section>
      ) : null}

      <p className="max-w-3xl text-sm text-muted-foreground">{labels.rotationWarning}</p>

      {email.canRead ? (
        <p>{email.configured ? labels.localConfigured : labels.localNotConfigured}</p>
      ) : null}

      {email.canRead && (email.provider === 'resend' || email.provider === 'postmark') ? (
        <p>{labels.domainStatus}: <code>{email.senderDomainStatus || labels.domainStatusNone}</code></p>
      ) : null}

      <section className={panelVariants({ className: 'p-0' })} aria-label={labels.title}>
        <div className="flex flex-col gap-2 p-5">
          {/* noValidate: pre-hydration all provider sections render, so an
              unselected section's native constraints (e.g. SMTP port max)
              would block a Resend submission before it reaches the server;
              the server validates provider-specific fields in both modes. */}
          <form method="post" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={saving} noValidate><form.AppForm>
            <fieldset disabled={formDisabled}>
              <form.AppField name="provider">
                {(field) => (
                  // Pre-hydration the SDK select's named carrier is hidden;
                  // render a real named <select> until mount, then swap to
                  // the SDK control (number-input/checkbox precedent).
                  !hydrated ? (
                    <NativeSelectField id="email-provider" name="provider" label={labels.provider} error={fieldError('provider')} className={FIELD_CLASS}>
                      {PROVIDERS.map((value) => (
                        <option key={value} value={value}>{value === 'smtp' ? labels.providerSmtp : value === 'resend' ? labels.providerResend : labels.providerPostmark}</option>
                      ))}
                    </NativeSelectField>
                  ) : (
                    <SelectField id="email-provider" name="provider" label={labels.provider} error={fieldError('provider')} className={FIELD_CLASS} items={[...PROVIDERS.map((value) => (
                        ({ value: String(value), label: value === 'smtp' ? labels.providerSmtp : value === 'resend' ? labels.providerResend : labels.providerPostmark })
                      ))]} />
                  )
                )}
              </form.AppField>
              <form.AppField name="senderName">
                {(field) => <field.TextField id="email-sender-name" name="sender_name" label={`${labels.senderName} (${labels.optional})`} type="text" maxLength={100} error={fieldError('senderName')} className={FIELD_CLASS} />}
              </form.AppField>
              <form.AppField name="senderAddress">
                {(field) => <field.TextField id="email-sender-address" name="sender_address" label={labels.senderAddress} type="email" required maxLength={254} error={fieldError('senderAddress')} className={FIELD_CLASS} />}
              </form.AppField>
              {!hydrated || provider === 'smtp' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.smtpSection}</legend>
                  <form.AppField name="host">
                    {(field) => <field.TextField id="email-host" name="host" label={labels.host} type="text" maxLength={253} help={labels.smtpRequired} helpId="email-smtp-required" helpBeforeLabel helpClassName="mt-1 text-sm text-muted-foreground" error={fieldError('host')} className={FIELD_CLASS} />}
                  </form.AppField>
                  <form.AppField name="port">
                    {() => <NumberField id="email-port" name="port" label={labels.port} incrementLabel={labels.increase} decrementLabel={labels.decrease} min={1} max={65535} error={fieldError('port')} className={FIELD_CLASS} />}
                  </form.AppField>
                  <form.AppField name="username">
                    {(field) => <field.TextField id="email-username" name="username" label={`${labels.username} (${labels.optional})`} type="text" autoComplete="off" maxLength={254} error={fieldError('username')} className={FIELD_CLASS} />}
                  </form.AppField>
                  {email.provider === 'smtp' && email.passwordSet ? <p className="mt-4 max-w-xl text-sm">{labels.passwordSet}</p> : null}
                  <form.AppField name="smtpPassword">
                    {(field) => <PasswordField id="email-password" name="password" label={labels.password} required={false} toggleLabel={labels.showPassword} maxLength={1024} help={labels.passwordHelp} helpId="email-password-help" helpBeforeLabel error={fieldError('password')} className={FIELD_CLASS} />}
                  </form.AppField>
                </fieldset>
              ) : null}
              {!hydrated || provider === 'resend' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.resendSection}</legend>
                  <ol className="mt-2 max-w-3xl list-decimal space-y-1 pl-5">
                    <li>{labels.resendStep1}</li><li>{labels.resendStep2}</li><li>{labels.resendStep3}</li><li>{labels.resendStep4}</li>
                  </ol>
                  {email.provider === 'resend' && email.passwordSet ? <p className="mt-4 max-w-xl text-sm">{labels.apiKeySet}</p> : null}
                  <form.AppField name="apiKey">
                    {(field) => <PasswordField id="email-api-key" name="api_key" label={labels.apiKey} required={false} toggleLabel={labels.showPassword} maxLength={1024} help={labels.apiKeyHelp} helpId="email-api-key-help" helpBeforeLabel error={fieldError('password')} className={FIELD_CLASS} />}
                  </form.AppField>
                  <div className="mt-4 max-w-xl">
                    <p className="font-medium">{labels.resendWebhookURL}</p>
                    {email.resendWebhookURL ? <p className="break-all"><code>{email.resendWebhookURL}</code></p> : null}
                    <p className="mt-1 text-sm text-muted-foreground">{labels.resendWebhookURLHelp}</p>
                  </div>
                  {email.resendWebhookURL ? (
                    <>
                      {email.resendWebhookSecretSet ? <p className="mt-1 max-w-xl text-sm">{labels.resendWebhookSecretSet}</p> : null}
                      <form.AppField name="resendWebhookSecret">
                        {(field) => <PasswordField id="email-resend-webhook-secret" name="resend_webhook_secret" label={labels.resendWebhookSecret} required={false} toggleLabel={labels.showPassword} maxLength={512} help={labels.resendWebhookSecretHelp} helpId="email-resend-webhook-secret-help" helpBeforeLabel error={fieldError('resendWebhookSecret')} className={FIELD_CLASS} />}
                      </form.AppField>
                    </>
                  ) : null}
                </fieldset>
              ) : null}
              {!hydrated || provider === 'postmark' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.postmarkSection}</legend>
                  <ol className="mt-2 max-w-3xl list-decimal space-y-1 pl-5">
                    <li>{labels.postmarkStep1}</li><li>{labels.postmarkStep2}</li><li>{labels.postmarkStep3}</li><li>{labels.postmarkStep4}</li>
                  </ol>
                  {email.provider === 'postmark' && email.passwordSet ? <p className="mt-4 max-w-xl text-sm">{labels.serverTokenSet}</p> : null}
                  <form.AppField name="serverToken">
                    {(field) => <PasswordField id="email-server-token" name="server_token" label={labels.serverToken} required={false} toggleLabel={labels.showPassword} maxLength={1024} help={labels.serverTokenHelp} helpId="email-server-token-help" helpBeforeLabel error={fieldError('password')} className={FIELD_CLASS} />}
                  </form.AppField>
                  {email.accountTokenSet ? <p className="mt-1 max-w-xl text-sm">{labels.accountTokenSet}</p> : null}
                  <form.AppField name="accountToken">
                    {(field) => <PasswordField id="email-account-token" name="account_token" label={labels.accountToken} required={false} toggleLabel={labels.showPassword} maxLength={1024} help={labels.accountTokenHelp} helpId="email-account-token-help" helpBeforeLabel error={fieldError('accountToken')} className={FIELD_CLASS} />}
                  </form.AppField>
                </fieldset>
              ) : null}
            </fieldset>
            {email.canUpdate && !locked ? (
              <form.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</form.SubmitButton>
            ) : null}
            {saved ? (
              <Alert variant="success" role="status" className="mt-3 max-w-xl"><span>{labels.saved}</span></Alert>
            ) : null}
          </form.AppForm></form>
        </div>
      </section>
    </div>
  )
}
