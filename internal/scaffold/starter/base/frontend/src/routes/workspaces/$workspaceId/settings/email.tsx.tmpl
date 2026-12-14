import { cardClass } from '../../../../components/ui/card'
import { alertVariants } from '../../../../components/ui/alert'
import { Select as ShadcnSelect } from '../../../../components/ui/select'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { PasswordInput } from '../../../../components/ui/password-input'
import { NumberInput } from '../../../../components/ui/number-input'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, useRouter } from '@tanstack/react-router'
import { loadWorkspaceEmailSettings, updateWorkspaceEmailSettings } from '../../../../server/workspace-email'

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
    senderName: 'Sender name', optional: 'Optional', senderAddress: 'Sender address', host: 'SMTP host', port: 'Port', increase: 'Increase', decrease: 'Decrease', username: 'Username',
    password: 'Password', passwordHelp: 'Stored encrypted and never shown again. Leave blank to keep the stored password for the same SMTP server and username. To use SMTP without authentication, clear both the username and password.',
    showPassword: 'Show password',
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
    senderName: 'Nombre del remitente', optional: 'Opcional', senderAddress: 'Dirección del remitente', host: 'Servidor SMTP', port: 'Puerto', increase: 'Aumentar', decrease: 'Reducir', username: 'Usuario',
    password: 'Contraseña', passwordHelp: 'Se guarda cifrada y no se vuelve a mostrar. Déjala en blanco para conservar la contraseña del mismo servidor SMTP y usuario. Para usar SMTP sin autenticación, borra el usuario y la contraseña.',
    showPassword: 'Mostrar contraseña',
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/email')({
  // A static import of the native handler exposes server-only dependencies to the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../server/workspace-email')).handleWorkspaceEmailForm(request, Number(params.workspaceId)) } },
  validateSearch: (search: Record<string, unknown>) => ({
    saved: search.saved === '1' || search.saved === 1 || search.saved === true,
    error: typeof search.error === 'string' ? search.error : undefined,
  }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceEmailSettings({ data: { workspaceId } })
  },
  component: WorkspaceEmailSettingsPage,
})

function WorkspaceEmailSettingsPage() {
  const data = Route.useLoaderData()
  const search = Route.useSearch()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()

  const email = data.status === 'ok' ? data.email : null
  const initialProvider: Provider = email?.provider === 'resend' || email?.provider === 'postmark' ? email.provider : 'smtp'
  const [provider, setProvider] = useState<Provider>(initialProvider)
  const [senderName, setSenderName] = useState(email?.senderName ?? '')
  const [senderAddress, setSenderAddress] = useState(email?.senderAddress ?? '')
  const [host, setHost] = useState(initialProvider === 'smtp' ? (email?.host ?? '') : '')
  const [port, setPort] = useState(initialProvider === 'smtp' && email?.port ? String(email.port) : '587')
  const [username, setUsername] = useState(initialProvider === 'smtp' ? (email?.username ?? '') : '')
  const [smtpPassword, setSmtpPassword] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [serverToken, setServerToken] = useState('')
  const [accountToken, setAccountToken] = useState('')
  const [saved, setSaved] = useState(search.saved)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(search.error ? labels.unableSave : null)
  const [hydrated, setHydrated] = useState(false)
  const [reason, setReason] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { setHydrated(true) }, [])
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="underline underline-offset-4" href="/">{labels.home}</a>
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

  const workspaceId = email.workspaceId
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const base = `/workspaces/${workspaceId}`
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/email`)
  const roleLabel = labels[email.role] ?? email.role
  const locked = email.effective.locked
  const formDisabled = !email.canUpdate || locked


  function fieldError(key: string) {
    return fieldErrors[key] ?? null
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (saving) return
    setError(null)
    setReason(null)
    setFieldErrors({})
    setSaved(false)
    setSaving(true)
    try {
      const result = await updateWorkspaceEmailSettings({
        data: {
          workspaceId,
          provider,
          senderName,
          senderAddress,
          host: provider === 'smtp' ? host : '',
          port: provider === 'smtp' ? Number(port) || 0 : 0,
          username: provider === 'smtp' ? username : '',
          password: provider === 'smtp' ? smtpPassword : provider === 'resend' ? apiKey : serverToken,
          accountToken: provider === 'postmark' ? accountToken : '',
          csrf: csrfToken,
        },
      })
      if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
      if (result.problem) {
        const problem = result.problem as unknown as { code?: string; detail?: string; fields?: Record<string, string>; reason?: string }
        if (problem.fields) setFieldErrors(problem.fields)
        if (problem.reason) setReason(problem.reason)
        setError(
          problem.code === 'email-check-failed'
            ? (provider === 'resend' ? labels.checkResend : provider === 'postmark' ? labels.checkPostmark : labels.checkSmtp)
            : problem.code === 'email-password-required' ? labels.passwordRequired
              : problem.code === 'email-account-token-required' ? labels.accountTokenRequired
                : problem.code === 'email-settings-stale' ? labels.stale
                  : problem.code === 'email-secret-key' ? labels.secretKey
                    : problem.code === 'email-settings-denied' ? labels.deniedBody
                      : problem.code === 'email-invalid' ? (problem.fields ? labels.invalidFields : labels.invalid)
                        : (problem.detail ?? labels.unableSave),
        )
        return
      }
      setSaved(true)
      setSmtpPassword('')
      setApiKey('')
      setServerToken('')
      setAccountToken('')
      if (result.email?.canRead) {
        const next = result.email
        if (next.provider === 'smtp' || next.provider === 'resend' || next.provider === 'postmark') setProvider(next.provider)
        setSenderName(next.senderName)
        setSenderAddress(next.senderAddress)
        setHost(next.provider === 'smtp' ? next.host : '')
        setPort(next.provider === 'smtp' && next.port ? String(next.port) : '587')
        setUsername(next.provider === 'smtp' ? next.username : '')
      }
      await router.invalidate()
    } catch {
      setError(labels.unableSave)
    } finally {
      setSaving(false)
    }
  }

  const inputClass = 'mt-1 min-h-11 w-full max-w-md'
  const selectClass = 'mt-1 min-h-11 w-full max-w-md'
  const labelClass = 'mt-4 block font-medium'

  function renderFieldError(key: string, id: string) {
    const message = fieldError(key)
    if (!message) return null
    return <p id={id} className="mt-1 text-sm text-destructive">{message}</p>
  }

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}{email.workspaceName ? ` · ${email.workspaceName}` : null}{roleLabel ? ` · ${roleLabel}` : null}</p>
      </header>

      <p className="max-w-3xl">{labels.intro}</p>

      {email.canUpdate ? (
        <div>
          <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${base}/settings/authorities/intake-email`}>{labels.intakeAuthority}</a>
        </div>
      ) : null}

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>
            {error}
            {reason ? <span className="mt-1 block"><code>{reason}</code></span> : null}
          </span>
        </div>
      ) : null}

      {saved ? (
        <div role="status" className={alertVariants({ variant: 'success' })}><span>{labels.saved}</span></div>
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

      <section className={cardClass} aria-label={labels.title}>
        <div className="flex flex-col gap-2 p-5">
          {/* noValidate: pre-hydration all provider sections render, so an unselected section's native constraints (e.g. SMTP port max) would block a Resend submission before it reaches the server; the server validates provider-specific fields in both modes. */}
          <form method="post" action={`${base}/settings/email`} onSubmit={onSubmit} aria-busy={saving} noValidate>
            <input type="hidden" name="csrf" value={csrfToken} />
            <fieldset disabled={formDisabled}>
              <label htmlFor="email-provider" className={labelClass}>{labels.provider}</label>
              {/* Pre-hydration (incl. no-JS) the SDK select's named carrier is hidden, so provider cannot be changed without JS; render a real named <select> until mount, then swap to the SDK control (root number-input/checkbox precedent). */}
              {!hydrated ? (
                <select id="email-provider" name="provider" value={provider} onChange={(event) => setProvider(event.target.value as Provider)} aria-invalid={fieldError('provider') ? true : undefined} aria-describedby={fieldError('provider') ? 'email-provider-error' : undefined} className={selectClass}>
                  {PROVIDERS.map((value) => (
                    <option key={value} value={value}>{value === 'smtp' ? labels.providerSmtp : value === 'resend' ? labels.providerResend : labels.providerPostmark}</option>
                  ))}
                </select>
              ) : (
                <ShadcnSelect id="email-provider" name="provider" value={provider} onValueChange={(next) => setProvider((typeof next === 'string' ? next : '') as Provider)} aria-invalid={fieldError('provider') ? true : undefined} aria-describedby={fieldError('provider') ? 'email-provider-error' : undefined} className={selectClass} items={[...PROVIDERS.map((value) => (
                    ({ value: String(value), label: value === 'smtp' ? labels.providerSmtp : value === 'resend' ? labels.providerResend : labels.providerPostmark })
                  ))]} />
              )}
              {renderFieldError('provider', 'email-provider-error')}

              <label htmlFor="email-sender-name" className={labelClass}>{labels.senderName} ({labels.optional})</label>
              <ShadcnInput
                id="email-sender-name"
                name="sender_name"
                type="text"
                value={senderName}
                maxLength={100}
                onChange={(event) => setSenderName(event.target.value)}
                aria-invalid={fieldError('senderName') ? true : undefined}
                aria-describedby={fieldError('senderName') ? 'email-sender-name-error' : undefined}
                className={inputClass}
              />
              {renderFieldError('senderName', 'email-sender-name-error')}

              <label htmlFor="email-sender-address" className={labelClass}>{labels.senderAddress}</label>
              <ShadcnInput
                id="email-sender-address"
                name="sender_address"
                type="email"
                required
                maxLength={254}
                value={senderAddress}
                onChange={(event) => setSenderAddress(event.target.value)}
                aria-invalid={fieldError('senderAddress') ? true : undefined}
                aria-describedby={fieldError('senderAddress') ? 'email-sender-address-error' : undefined}
                className={inputClass}
              />
              {renderFieldError('senderAddress', 'email-sender-address-error')}

              {!hydrated || provider === 'smtp' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.smtpSection}</legend>
                  <p id="email-smtp-required" className="mt-1 text-sm opacity-80">{labels.smtpRequired}</p>

                  <label htmlFor="email-host" className={labelClass}>{labels.host}</label>
                  <ShadcnInput
                    id="email-host"
                    name="host"
                    type="text"
                    value={host}
                    maxLength={253}
                    onChange={(event) => setHost(event.target.value)}
                    aria-describedby={fieldError('host') ? 'email-host-error email-smtp-required' : 'email-smtp-required'}
                    aria-invalid={fieldError('host') ? true : undefined}
                    className={inputClass}
                  />
                  {renderFieldError('host', 'email-host-error')}

                  <label htmlFor="email-port" className={labelClass}>{labels.port}</label>
                  <NumberInput
                    id="email-port"
                    name="port"
                    min={1}
                    max={65535}
                    value={port === '' ? null : Number(port)}
                    onValueChange={(next) => setPort(next === null ? '' : String(next))}
                    incrementLabel={labels.increase}
                    decrementLabel={labels.decrease}
                    aria-invalid={fieldError('port') ? true : undefined}
                    aria-describedby={fieldError('port') ? 'email-port-error' : undefined}
                    className={inputClass}
                  />
                  {renderFieldError('port', 'email-port-error')}

                  <label htmlFor="email-username" className={labelClass}>{labels.username} ({labels.optional})</label>
                  <ShadcnInput
                    id="email-username"
                    name="username"
                    type="text"
                    autoComplete="off"
                    value={username}
                    maxLength={254}
                    onChange={(event) => setUsername(event.target.value)}
                    aria-invalid={fieldError('username') ? true : undefined}
                    aria-describedby={fieldError('username') ? 'email-username-error' : undefined}
                    className={inputClass}
                  />
                  {renderFieldError('username', 'email-username-error')}

                  <p id="email-password-help" className="mt-3 max-w-xl text-sm opacity-80">{labels.passwordHelp}</p>
                  <label htmlFor="email-password" className={labelClass}>{labels.password}</label>
                  <PasswordInput
                    id="email-password"
                    name="password"
                    toggleLabel={labels.showPassword}
                    autoComplete="new-password"
                    value={smtpPassword}
                    maxLength={1024}
                    onChange={(event) => setSmtpPassword(event.target.value)}
                    aria-describedby={fieldError('password') ? 'email-password-error email-password-help' : 'email-password-help'}
                    aria-invalid={fieldError('password') ? true : undefined}
                    className={inputClass}
                  />
                  {renderFieldError('password', 'email-password-error')}
                </fieldset>
              ) : null}

              {!hydrated || provider === 'resend' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.resendSection}</legend>
                  <ol className="mt-2 max-w-3xl list-decimal space-y-1 pl-5">
                    <li>{labels.resendStep1}</li>
                    <li>{labels.resendStep2}</li>
                    <li>{labels.resendStep3}</li>
                    <li>{labels.resendStep4}</li>
                  </ol>
                  <p id="email-api-key-help" className="mt-3 max-w-xl text-sm opacity-80">{labels.apiKeyHelp}</p>
                  <label htmlFor="email-api-key" className={labelClass}>{labels.apiKey}</label>
                  <PasswordInput
                    id="email-api-key"
                    name="api_key"
                    toggleLabel={labels.showPassword}
                    autoComplete="new-password"
                    value={apiKey}
                    maxLength={1024}
                    onChange={(event) => setApiKey(event.target.value)}
                    aria-describedby={fieldError('password') ? 'email-api-key-error email-api-key-help' : 'email-api-key-help'}
                    aria-invalid={fieldError('password') ? true : undefined}
                    className={inputClass}
                  />
                  {renderFieldError('password', 'email-api-key-error')}
                </fieldset>
              ) : null}

              {!hydrated || provider === 'postmark' ? (
                <fieldset className="mt-6">
                  <legend className="font-semibold">{labels.postmarkSection}</legend>
                  <ol className="mt-2 max-w-3xl list-decimal space-y-1 pl-5">
                    <li>{labels.postmarkStep1}</li>
                    <li>{labels.postmarkStep2}</li>
                    <li>{labels.postmarkStep3}</li>
                    <li>{labels.postmarkStep4}</li>
                  </ol>
                  <p id="email-server-token-help" className="mt-3 max-w-xl text-sm opacity-80">{labels.serverTokenHelp}</p>
                  <label htmlFor="email-server-token" className={labelClass}>{labels.serverToken}</label>
                  <PasswordInput
                    id="email-server-token"
                    name="server_token"
                    toggleLabel={labels.showPassword}
                    autoComplete="new-password"
                    value={serverToken}
                    maxLength={1024}
                    onChange={(event) => setServerToken(event.target.value)}
                    aria-describedby={fieldError('password') ? 'email-server-token-error email-server-token-help' : 'email-server-token-help'}
                    aria-invalid={fieldError('password') ? true : undefined}
                    className={inputClass}
                  />
                  {renderFieldError('password', 'email-server-token-error')}

                  <p id="email-account-token-help" className="mt-3 max-w-xl text-sm opacity-80">{labels.accountTokenHelp}</p>
                  {email.accountTokenSet ? <p className="mt-1 max-w-xl text-sm">{labels.accountTokenSet}</p> : null}
                  <label htmlFor="email-account-token" className={labelClass}>{labels.accountToken}</label>
                  <PasswordInput
                    id="email-account-token"
                    name="account_token"
                    toggleLabel={labels.showPassword}
                    autoComplete="new-password"
                    value={accountToken}
                    maxLength={1024}
                    onChange={(event) => setAccountToken(event.target.value)}
                    aria-describedby={fieldError('accountToken') ? 'email-account-token-error email-account-token-help' : 'email-account-token-help'}
                    aria-invalid={fieldError('accountToken') ? true : undefined}
                    className={inputClass}
                  />
                  {renderFieldError('accountToken', 'email-account-token-error')}
                </fieldset>
              ) : null}
            </fieldset>

            {email.canUpdate && !locked ? (
              <button type="submit" disabled={saving} className={buttonVariants({ variant: 'default', className: 'mt-6 min-h-11 w-full sm:w-auto' })}>
                {saving ? labels.saving : labels.save}
              </button>
            ) : null}
          </form>
        </div>
      </section>
    </div>
  )
}
