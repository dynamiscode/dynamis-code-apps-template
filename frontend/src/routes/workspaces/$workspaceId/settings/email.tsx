import { Alert } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { useAppForm } from '../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { z } from 'zod'
import { useQueryClient, useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { updateWorkspaceEmailSettings, workspaceEmailSettingsOptions, type WorkspaceEmailSettingsView } from '../../../../server/workspace-email'

type Locale = 'en' | 'es'
type Provider = 'smtp' | 'resend' | 'postmark'

const PROVIDERS: Provider[] = ['smtp', 'resend', 'postmark']

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Email delivery', subtitle: 'Workspace setup',
    signedOut: 'Sign in to view email settings.', denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    home: 'Home', saved: 'Email settings saved.', save: 'Check and save', saving: 'Saving…',
    unable: 'Unable to load workspace email settings.', unableSave: 'The email settings could not be saved.',
    intro: 'Invitations for this workspace are sent through the provider you choose here. Settings are checked before they are saved, and nothing is saved if the check fails. Account email, such as verification and password reset, always uses the instance settings.',
    effectiveTitle: 'Effective connection', provider: 'Provider', providerSmtp: 'SMTP', providerResend: 'Resend', providerPostmark: 'Postmark',
    senderName: 'Sender name', optional: 'Optional', senderAddress: 'Sender address', host: 'SMTP host', port: 'Port', username: 'Username',
    password: 'Password', passwordHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored password for the same SMTP server and username. To use SMTP without authentication, clear both the username and password.',
    smtpSection: 'SMTP settings', smtpRequired: 'Required for SMTP.',
    resendSection: 'Resend settings', apiKey: 'API key', apiKeyHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored Resend key.',
    resendStep1: 'Sign in to resend.com, open Domains, and add your sender domain. Add the DNS records Resend shows.',
    resendStep2: 'Wait until the domain shows Verified. The sender address must use that domain.',
    resendStep3: 'Open API Keys and create a key with Full access. Full access lets the save check read your domains.',
    resendStep4: 'Paste the key below and save. The check only reads domains. Nothing is sent.',
    postmarkSection: 'Postmark settings', serverToken: 'Server API token', serverTokenHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored Server API token.',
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
  },
  es: {
    title: 'Entrega de correo', subtitle: 'Configuración del espacio de trabajo',
    signedOut: 'Inicia sesión para ver la configuración de correo.', denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    home: 'Inicio', saved: 'Configuración de correo guardada.', save: 'Comprobar y guardar', saving: 'Guardando…',
    unable: 'No se pudo cargar la configuración de correo del espacio de trabajo.', unableSave: 'No se pudo guardar la configuración de correo.',
    intro: 'Las invitaciones de este espacio se envían con el proveedor que elijas aquí. La configuración se comprueba antes de guardarla y no se guarda nada si la comprobación falla. El correo de la cuenta, como la verificación y el restablecimiento de contraseña, siempre usa la configuración de la instancia.',
    effectiveTitle: 'Conexión activa', provider: 'Proveedor', providerSmtp: 'SMTP', providerResend: 'Resend', providerPostmark: 'Postmark',
    senderName: 'Nombre del remitente', optional: 'Opcional', senderAddress: 'Dirección del remitente', host: 'Servidor SMTP', port: 'Puerto', username: 'Usuario',
    password: 'Contraseña', passwordHelp: 'Se guarda cifrada y no se vuelve a mostrar. Déjala en blanco para conservar la contraseña del mismo servidor SMTP y usuario. Para usar SMTP sin autenticación, borra el usuario y la contraseña.',
    smtpSection: 'Configuración SMTP', smtpRequired: 'Obligatorio para SMTP.',
    resendSection: 'Configuración de Resend', apiKey: 'Clave de API', apiKeyHelp: 'Se guarda cifrada y no se vuelve a mostrar. Déjala en blanco para conservar la clave de Resend guardada.',
    resendStep1: 'Inicia sesión en resend.com, abre Domains y añade tu dominio remitente. Agrega los registros DNS que muestra Resend.',
    resendStep2: 'Espera a que el dominio muestre Verified. La dirección remitente debe usar ese dominio.',
    resendStep3: 'Abre API Keys y crea una clave con Full access. Full access permite que la comprobación lea tus dominios.',
    resendStep4: 'Pega la clave abajo y guarda. La comprobación solo lee dominios. No se envía nada.',
    postmarkSection: 'Configuración de Postmark', serverToken: 'Server API token', serverTokenHelp: 'Se guarda cifrado y no se vuelve a mostrar. Déjalo en blanco para conservar el Server API token guardado.',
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

// saved: '1' | 1 | true -> true, else false; catch+prefault keeps keys always present, as manual validator.
const emailSettingsSearchSchema = z.object({
  saved: z.union([z.literal('1'), z.literal(1), z.literal(true), z.undefined()]).transform((value) => value === '1' || value === 1 || value === true).catch(false).prefault(undefined),
  error: z.string().optional().catch(undefined).prefault(undefined),
})

export const Route = createFileRoute('/workspaces/$workspaceId/settings/email')({
  // A static import of the native handler exposes server-only dependencies to the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../server/workspace-email')).handleWorkspaceEmailForm(request, Number(params.workspaceId)) } },
  validateSearch: emailSettingsSearchSchema,
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    return context.queryClient.query(workspaceEmailSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: WorkspaceEmailSettingsPage,
})

function WorkspaceEmailSettingsPage() {
  const loaderData = Route.useLoaderData()
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspaceEmailSettingsContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspaceEmailSettingsStatusView data={loaderData} />
  }
  return <WorkspaceEmailSettingsContent routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceEmailSettingsStatusView({ data }: { data: WorkspaceEmailSettingsView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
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

function WorkspaceEmailSettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary as the
  // loader await.
  const { data } = useSuspenseQuery(workspaceEmailSettingsOptions({ workspaceId: routeWorkspaceId }))
  const search = Route.useSearch()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()

  const email = data.status === 'ok' ? data.email : null
  const initialProvider: Provider = email?.provider === 'resend' || email?.provider === 'postmark' ? email.provider : 'smtp'
  const workspaceId = email?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/email`)
  const [saved, setSaved] = useState(search.saved)
  const [error, setError] = useState<string | null>(search.error ? labels.unableSave : null)
  const [hydrated, setHydrated] = useState(false)
  const [reason, setReason] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const errorRef = useRef<HTMLDivElement>(null)
  const form = useAppForm({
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
    },
    onSubmit: async ({ value }) => {
      const provider = value.provider
      setError(null); setReason(null); setFieldErrors({}); setSaved(false)
      try {
        const result = await updateWorkspaceEmailSettings({ data: { workspaceId, provider, senderName: value.senderName, senderAddress: value.senderAddress, host: provider === 'smtp' ? value.host : '', port: provider === 'smtp' ? Number(value.port) || 0 : 0, username: provider === 'smtp' ? value.username : '', password: provider === 'smtp' ? value.smtpPassword : provider === 'resend' ? value.apiKey : value.serverToken, accountToken: provider === 'postmark' ? value.accountToken : '', csrf: csrfToken } })
        if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
        if (result.problem) {
          const problem = result.problem as unknown as { code?: string; detail?: string; fields?: Record<string, string>; reason?: string }
          if (problem.fields) setFieldErrors(problem.fields)
          if (problem.reason) setReason(problem.reason)
          setError(problem.code === 'email-check-failed' ? (provider === 'resend' ? labels.checkResend : provider === 'postmark' ? labels.checkPostmark : labels.checkSmtp) : problem.code === 'email-password-required' ? labels.passwordRequired : problem.code === 'email-account-token-required' ? labels.accountTokenRequired : problem.code === 'email-settings-stale' ? labels.stale : problem.code === 'email-secret-key' ? labels.secretKey : problem.code === 'email-settings-denied' ? labels.deniedBody : problem.code === 'email-invalid' ? (problem.fields ? labels.invalidFields : labels.invalid) : (problem.detail ?? labels.unableSave))
          return
        }
        setSaved(true)
        form.setFieldValue('smtpPassword', ''); form.setFieldValue('apiKey', ''); form.setFieldValue('serverToken', ''); form.setFieldValue('accountToken', '')
        if (result.email?.canRead) {
          const next = result.email
          if (next.provider === 'smtp' || next.provider === 'resend' || next.provider === 'postmark') form.setFieldValue('provider', next.provider)
          form.setFieldValue('senderName', next.senderName); form.setFieldValue('senderAddress', next.senderAddress)
          form.setFieldValue('host', next.provider === 'smtp' ? next.host : '')
          form.setFieldValue('port', next.provider === 'smtp' && next.port ? String(next.port) : '587')
          form.setFieldValue('username', next.provider === 'smtp' ? next.username : '')
        }
        await queryClient.invalidateQueries({ queryKey: ['workspace-email-settings', { workspaceId: routeWorkspaceId }] })
      } catch { setError(labels.unableSave) }
    },
  })
  const saving = useSelector(form.store, (state) => state.isSubmitting)
  const provider = useSelector(form.store, (state) => state.values.provider)
  useEffect(() => { setHydrated(true) }, [])
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || !email) {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const base = `/workspaces/${workspaceId}`
  const roleLabel = labels[email.role] ?? email.role
  const locked = email.effective.locked
  const formDisabled = !email.canUpdate || locked
  const fieldError = (key: string) => fieldErrors[key] ?? null
  const inputClass = 'mt-1 min-h-11 w-full max-w-md'
  const selectClass = 'mt-1 min-h-11 w-full max-w-md'


  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}{email.workspaceName ? ` · ${email.workspaceName}` : null}{roleLabel ? ` · ${roleLabel}` : null}</p>
      </header>

      <p className="max-w-3xl">{labels.intro}</p>

      {email.canUpdate ? (
        <div>
          <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/authorities/intake-email" params={{ workspaceId: String(workspaceId) }}>{labels.intakeAuthority}</Link>
        </div>
      ) : null}

      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>
            {error}
            {reason ? <span className="mt-1 block"><code>{reason}</code></span> : null}
          </span>
        </Alert>
      ) : null}

      {saved ? (
        <Alert variant="success" role="status" ><span>{labels.saved}</span></Alert>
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

      <p className="max-w-3xl text-sm opacity-80">{labels.rotationWarning}</p>

      {email.canRead ? (
        <p>{email.configured ? labels.localConfigured : labels.localNotConfigured}</p>
      ) : null}

      {email.canRead && (email.provider === 'resend' || email.provider === 'postmark') ? (
        <p>{labels.domainStatus}: <code>{email.senderDomainStatus || labels.domainStatusNone}</code></p>
      ) : null}

      <section className="flex flex-col rounded-2xl bg-background shadow-xl" aria-label={labels.title}>
        <div className="flex flex-col gap-2 p-5">
          <form method="post" action={`${base}/settings/email`} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={saving}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <fieldset disabled={formDisabled}>
              <form.AppField name="provider">
                {(field) => (
                  <field.NativeSelectField id="email-provider" name="provider" label={labels.provider} error={fieldError('provider')} className={selectClass}>
                    {PROVIDERS.map((value) => (
                      <option key={value} value={value}>{value === 'smtp' ? labels.providerSmtp : value === 'resend' ? labels.providerResend : labels.providerPostmark}</option>
                    ))}
                  </field.NativeSelectField>
                )}
              </form.AppField>
              <form.AppField name="senderName">
                {(field) => <field.TextField id="email-sender-name" name="sender_name" label={`${labels.senderName} (${labels.optional})`} type="text" maxLength={100} error={fieldError('senderName')} className={inputClass} />}
              </form.AppField>
              <form.AppField name="senderAddress">
                {(field) => <field.TextField id="email-sender-address" name="sender_address" label={labels.senderAddress} type="email" required maxLength={254} error={fieldError('senderAddress')} className={inputClass} />}
              </form.AppField>
              {!hydrated || provider === 'smtp' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.smtpSection}</legend>
                  <form.AppField name="host">
                    {(field) => <field.TextField id="email-host" name="host" label={labels.host} type="text" maxLength={253} help={labels.smtpRequired} helpId="email-smtp-required" helpBeforeLabel helpClassName="mt-1 text-sm opacity-80" error={fieldError('host')} className={inputClass} />}
                  </form.AppField>
                  <form.AppField name="port">
                    {(field) => <field.TextField id="email-port" name="port" label={labels.port} type={hydrated ? 'number' : 'text'} inputMode="numeric" min={hydrated ? 1 : undefined} max={hydrated ? 65535 : undefined} error={fieldError('port')} className={inputClass} />}
                  </form.AppField>
                  <form.AppField name="username">
                    {(field) => <field.TextField id="email-username" name="username" label={`${labels.username} (${labels.optional})`} type="text" autoComplete="off" maxLength={254} error={fieldError('username')} className={inputClass} />}
                  </form.AppField>
                  <form.AppField name="smtpPassword">
                    {(field) => <field.TextField id="email-password" name="password" label={labels.password} type="password" autoComplete="new-password" maxLength={1024} help={labels.passwordHelp} helpId="email-password-help" helpBeforeLabel error={fieldError('password')} className={inputClass} />}
                  </form.AppField>
                </fieldset>
              ) : null}
              {!hydrated || provider === 'resend' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.resendSection}</legend>
                  <ol className="mt-2 max-w-3xl list-decimal space-y-1 pl-5">
                    <li>{labels.resendStep1}</li><li>{labels.resendStep2}</li><li>{labels.resendStep3}</li><li>{labels.resendStep4}</li>
                  </ol>
                  <form.AppField name="apiKey">
                    {(field) => <field.TextField id="email-api-key" name="api_key" label={labels.apiKey} type="password" autoComplete="new-password" maxLength={1024} help={labels.apiKeyHelp} helpId="email-api-key-help" helpBeforeLabel error={fieldError('password')} className={inputClass} />}
                  </form.AppField>
                </fieldset>
              ) : null}
              {!hydrated || provider === 'postmark' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.postmarkSection}</legend>
                  <ol className="mt-2 max-w-3xl list-decimal space-y-1 pl-5">
                    <li>{labels.postmarkStep1}</li><li>{labels.postmarkStep2}</li><li>{labels.postmarkStep3}</li><li>{labels.postmarkStep4}</li>
                  </ol>
                  <form.AppField name="serverToken">
                    {(field) => <field.TextField id="email-server-token" name="server_token" label={labels.serverToken} type="password" autoComplete="new-password" maxLength={1024} help={labels.serverTokenHelp} helpId="email-server-token-help" helpBeforeLabel error={fieldError('password')} className={inputClass} />}
                  </form.AppField>
                  {email.accountTokenSet ? <p className="mt-1 max-w-xl text-sm">{labels.accountTokenSet}</p> : null}
                  <form.AppField name="accountToken">
                    {(field) => <field.TextField id="email-account-token" name="account_token" label={labels.accountToken} type="password" autoComplete="new-password" maxLength={1024} help={labels.accountTokenHelp} helpId="email-account-token-help" helpBeforeLabel error={fieldError('accountToken')} className={inputClass} />}
                  </form.AppField>
                </fieldset>
              ) : null}
            </fieldset>
            {email.canUpdate && !locked ? (
              <form.SubmitButton className="mt-6 min-h-11 w-full sm:w-auto" pendingChildren={labels.saving}>{labels.save}</form.SubmitButton>
            ) : null}
          </form>
        </div>
      </section>
    </div>
  )
}
