import { cardClass } from '../../components/ui/card'
import { alertVariants } from '../../components/ui/alert'
import { Checkbox } from '../../components/ui/checkbox'
import { Input as ShadcnInput } from '../../components/ui/input'
import { PasswordInput } from '../../components/ui/password-input'
import { buttonVariants } from '../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  completePasskeyEnrollment,
  completeTOTPEnrollment,
  loadSecurity,
  removePasskey,
  removeTOTP,
  startPasskeyEnrollment,
  startTOTPEnrollment,
  type CompletePasskeyResult,
  type CompleteTOTPResult,
} from '../../server/security'
import type { Problem, TOTPEnrollment } from '../../server/private-ui-types'
import { handleSecurityForm } from '../../server/security-form'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    account: 'Account',
    security: 'Security',
    description: 'Protect sign-in with passkeys, an authenticator, and linked identity providers.',
    mfaTitle: 'Multi-factor authentication',
    mfaDescription: 'Add or remove a sign-in factor. Recovery codes are shown only once.',
    unavailable: 'Multi-factor authentication is unavailable.',
    passkeys: 'Passkeys',
    authenticator: 'Authenticator app',
    enabled: 'enabled',
    notEnabled: 'not enabled',
    recoveryRemaining: 'Recovery codes remaining',
    passwordOptional: 'Current password (if needed)',
    showPassword: 'Show password',
    addPasskey: 'Add passkey',
    setupAuthenticator: 'Set up authenticator app',
    confirmRemoveAuthenticator: 'I confirm removal of this authenticator app.',
    confirmRemovePasskey: 'I confirm removal of this passkey.',
    confirmationRequired: 'Confirm the removal before continuing.',
    passkeyUnavailable: 'Passkeys require JavaScript and a supported browser.',
    setupRetry: 'Authenticator setup could not be completed. Start authenticator setup again.',
    removeAuthenticator: 'Remove authenticator app',
    removePasskey: 'Remove passkey',
    setupValue: 'Scan or enter this one-time authenticator setup value',
    setupLink: 'Authenticator setup link',
    authenticatorCode: 'Authenticator code',
    confirmAuthenticator: 'Confirm authenticator',
    cancel: 'Cancel',
    recoveryCodes: 'Recovery codes — show once',
    storeRecovery: 'Store these codes securely.',
    eachRecoveryOnce: 'Each works once.',
    reauthenticationFailed: 'Reauthentication failed.',
    lastFactor: 'Add another sign-in factor before removing this one.',
    passkeyCanceled: 'Passkey registration was canceled or timed out.',
    passkeyFailed: 'Passkey registration failed.',
    genericError: 'Unable to complete the request. Please try again.',
    added: 'Added',
  },
  es: {
    account: 'Cuenta',
    security: 'Seguridad',
    description: 'Protege el inicio de sesión con llaves de acceso, una aplicación autenticadora y proveedores vinculados.',
    mfaTitle: 'Autenticación multifactor',
    mfaDescription: 'Añade o elimina un método de inicio de sesión. Los códigos de recuperación se muestran una sola vez.',
    unavailable: 'La autenticación multifactor no está disponible.',
    passkeys: 'Llaves de acceso',
    authenticator: 'Aplicación autenticadora',
    enabled: 'activada',
    notEnabled: 'no activada',
    recoveryRemaining: 'Códigos de recuperación restantes',
    passwordOptional: 'Contraseña actual (si es necesario)',
    showPassword: 'Mostrar contraseña',
    addPasskey: 'Añadir llave de acceso',
    setupAuthenticator: 'Configurar aplicación autenticadora',
    confirmRemoveAuthenticator: 'Confirmo que quiero eliminar esta aplicación autenticadora.',
    confirmRemovePasskey: 'Confirmo que quiero eliminar esta llave de acceso.',
    confirmationRequired: 'Confirma la eliminación antes de continuar.',
    passkeyUnavailable: 'Las llaves de acceso requieren JavaScript y un navegador compatible.',
    setupRetry: 'No se pudo completar la configuración de la aplicación autenticadora. Inicia la configuración de nuevo.',
    removeAuthenticator: 'Eliminar aplicación autenticadora',
    removePasskey: 'Eliminar llave de acceso',
    setupValue: 'Escanea o ingresa este valor único de configuración de la aplicación autenticadora',
    setupLink: 'Enlace de configuración de la aplicación autenticadora',
    authenticatorCode: 'Código de la aplicación autenticadora',
    confirmAuthenticator: 'Confirmar aplicación autenticadora',
    cancel: 'Cancelar',
    recoveryCodes: 'Códigos de recuperación — mostrar una vez',
    storeRecovery: 'Guarda estos códigos de forma segura.',
    eachRecoveryOnce: 'Cada uno funciona una sola vez.',
    reauthenticationFailed: 'La verificación de identidad falló.',
    lastFactor: 'Añade otro método de inicio de sesión antes de eliminar este.',
    passkeyCanceled: 'El registro de la llave de acceso se canceló o expiró.',
    passkeyFailed: 'El registro de la llave de acceso falló.',
    genericError: 'No se pudo completar la solicitud. Inténtalo de nuevo.',
    added: 'Añadida',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/account/security')({
  server: { handlers: { POST: ({ request }) => handleSecurityForm(request) } },
  head: () => ({ meta: [{ title: 'Security' }] }),
  loader: async () => {
    const result = await loadSecurity()
    if (result.status === 'signed-out') throw redirect({ href: '/login?return_to=%2Faccount%2Fsecurity' })
    return result
  },
  component: SecurityPage,
})

function decodeBase64Url(value: string): Uint8Array<ArrayBuffer> {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/')
  return new Uint8Array(Array.from(atob(padded), (char) => char.charCodeAt(0)))
}

function encodeBase64Url(value: ArrayBuffer | null): string | null {
  if (value === null) return null
  let binary = ''
  new Uint8Array(value).forEach((byte) => {
    binary += String.fromCharCode(byte)
  })
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

type BusyAction = 'totp-start' | 'totp-complete' | 'totp-remove' | 'passkey-start' | 'passkey-remove'

function SecurityPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const csrf = data.csrf ?? ''
  const status = data.security.status
  const passkeys = data.security.passkeys ?? []

  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<BusyAction | null>(null)
  const [enrollment, setEnrollment] = useState<TOTPEnrollment | null>(null)
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([])
  const [passkeySupported, setPasskeySupported] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const busyRef = useRef(false)

  useEffect(() => {
    setPasskeySupported(
      typeof window !== 'undefined' && !!window.PublicKeyCredential && !!navigator.credentials?.create,
    )
  }, [])
  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  function problemText(problem: Problem | null | undefined, fallback: string): string {
    switch (problem?.code) {
      case 'reauthentication-failed':
        return labels.reauthenticationFailed!
      case 'mfa-code-invalid':
      case 'mfa-challenge-invalid':
        return labels.setupRetry!
      case 'mfa-last-factor':
        return labels.lastFactor!
      case 'confirmation-required':
        return labels.confirmationRequired!
      case 'session-required':
      case 'session-invalid':
        window.location.href = '/login?return_to=%2Faccount%2Fsecurity'
        return labels.genericError!
      default:
        return problem?.detail || fallback
    }
  }

  async function runBusy(action: BusyAction, run: () => Promise<void>) {
    if (busyRef.current) return
    busyRef.current = true
    setBusy(action)
    setError(null)
    try {
      await run()
    } catch {
      setError(labels.genericError!)
    } finally {
      busyRef.current = false
      setBusy(null)
    }
  }

  function formPassword(event: FormEvent<HTMLFormElement>): string {
    const value = new FormData(event.currentTarget).get('password')
    return typeof value === 'string' ? value : ''
  }

  function handleComplete(result: CompleteTOTPResult | CompletePasskeyResult) {
    if (result.problem || !result.data) {
      setError(problemText(result.problem, labels.genericError!))
      if (result.problem?.code === 'mfa-challenge-invalid') setEnrollment(null)
      return
    }
    if (result.data.recoveryCodes.length > 0) setRecoveryCodes(result.data.recoveryCodes)
    void router.invalidate()
  }

  function onTOTPStart(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const password = formPassword(event)
    void runBusy('totp-start', async () => {
      const result = await startTOTPEnrollment({ data: { password, csrf } })
      if (result.problem || !result.data) {
        setError(problemText(result.problem, labels.reauthenticationFailed!))
        return
      }
      // The secret lives only in this transient enrollment state.
      setEnrollment(result.data)
      setRecoveryCodes([])
    })
  }

  function onTOTPComplete(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!enrollment) return
    const codeValue = new FormData(event.currentTarget).get('code')
    const code = typeof codeValue === 'string' ? codeValue : ''
    void runBusy('totp-complete', async () => {
      const result = await completeTOTPEnrollment({
        data: { challenge: enrollment.challenge, code, csrf },
      })
      if (!result.problem) setEnrollment(null)
      handleComplete(result)
    })
  }

  function onRemove(kind: 'totp' | 'passkey', passkeyId?: string) {
    return (event: FormEvent<HTMLFormElement>) => {
      event.preventDefault()
      const form = new FormData(event.currentTarget)
      if (form.get('confirm') !== 'yes') {
        setError(labels.confirmationRequired!)
        return
      }
      const passwordValue = form.get('password')
      const password = typeof passwordValue === 'string' ? passwordValue : ''
      void runBusy(kind === 'totp' ? 'totp-remove' : 'passkey-remove', async () => {
        const result =
          kind === 'totp'
            ? await removeTOTP({ data: { password, confirm: true, csrf } })
            : await removePasskey({ data: { passkeyId: passkeyId!, password, confirm: true, csrf } })
        if (result.problem) {
          setError(problemText(result.problem, labels.genericError!))
          return
        }
        // Go revokes every session when a factor is removed, including
        // this one; the next honest state is sign-in again.
        window.location.href = '/login'
      })
    }
  }

  async function onPasskeyAdd(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const password = formPassword(event)
    void runBusy('passkey-start', async () => {
      const started = await startPasskeyEnrollment({ data: { password, csrf } })
      if (started.problem || !started.data) {
        setError(problemText(started.problem, labels.reauthenticationFailed!))
        return
      }
      let credential: PublicKeyCredential
      try {
        const options = JSON.parse(started.data.options) as {
          publicKey?: Record<string, unknown> & {
            challenge: string
            user: { id: string }
            excludeCredentials?: { id: string; type: string }[]
          }
        } & Record<string, unknown>
        const publicKey = (options.publicKey ?? options) as typeof options.publicKey
        if (!publicKey?.challenge || !publicKey.user?.id) throw new Error('invalid options')
        const transformed = {
          ...publicKey,
          challenge: decodeBase64Url(publicKey.challenge),
          user: { ...publicKey.user, id: decodeBase64Url(publicKey.user.id) },
          excludeCredentials: (publicKey.excludeCredentials ?? []).map((item) => ({
            type: item.type,
            id: decodeBase64Url(item.id),
          })),
        }
        credential = (await navigator.credentials.create({
          publicKey: transformed as unknown as PublicKeyCredentialCreationOptions,
        })) as PublicKeyCredential
      } catch (caught) {
        setError(
          caught instanceof DOMException &&
            (caught.name === 'NotAllowedError' || caught.name === 'AbortError')
            ? labels.passkeyCanceled!
            : labels.passkeyFailed!,
        )
        return
      }
      const response = credential.response as AuthenticatorAttestationResponse
      const result = await completePasskeyEnrollment({
        data: {
          challenge: started.data.challenge,
          name: 'Passkey',
          attestation: {
            id: credential.id,
            rawId: encodeBase64Url(credential.rawId),
            type: credential.type,
            response: {
              clientDataJSON: encodeBase64Url(response.clientDataJSON),
              attestationObject: encodeBase64Url(response.attestationObject),
              transports: response.getTransports ? response.getTransports() : [],
            },
          },
          csrf,
        },
      })
      handleComplete(result)
    })
  }

  const passwordField = (id: string) => (
    <label className="flex flex-col mt-2 w-full" htmlFor={id}>
      <span className="text-sm pb-1 font-semibold">{labels.passwordOptional}</span>
      <PasswordInput
        id={id}
        name="password"
        autoComplete="current-password"
        disabled={busy !== null}
        toggleLabel={labels.showPassword}
        className="min-h-11 w-full"
      />
    </label>
  )

  const confirmField = (id: string, text: string) => (
    <label className="mt-3 flex min-h-11 items-center gap-2" htmlFor={id}>
      <Checkbox id={id} name="confirm" value="yes" disabled={busy !== null} />
      <span>{text}</span>
    </label>
  )

  return (
    <div className="mx-auto flex w-full max-w-2xl flex-col gap-6 px-4 py-6 sm:py-10">
      <header>
        <p className="text-sm font-semibold tracking-wide uppercase opacity-60">{labels.account}</p>
        <h1 className="mt-1 text-2xl font-bold">{labels.security}</h1>
        <p className="mt-1">{labels.description}</p>
      </header>

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      <section aria-labelledby="security-mfa-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-5 sm:p-6">
          <h2 id="security-mfa-heading" className="text-xl font-semibold">
            {labels.mfaTitle}
          </h2>
          <p className="mt-1">{labels.mfaDescription}</p>

          {!status.enabled ? (
            <p className="mt-4">{labels.unavailable}</p>
          ) : (
            <>
              <p className="mt-4">
                {labels.passkeys}: {status.passkeyCount} · {labels.authenticator}:{' '}
                {status.totpEnabled ? labels.enabled : labels.notEnabled} · {labels.recoveryRemaining}:{' '}
                {status.recoveryCodesRemaining}
              </p>

              <form method="post" action="/account/security" className="mt-6" onSubmit={onPasskeyAdd} aria-busy={busy === 'passkey-start'}>
                <input type="hidden" name="action" value="passkey-start" />
                <input type="hidden" name="csrf" value={csrf} />
                <h3 className="font-semibold">{labels.addPasskey}</h3>
                {!passkeySupported ? <p className="mt-1">{labels.passkeyUnavailable}</p> : null}
                {passwordField('passkey-password')}
                <button
                  type="submit"
                  disabled={busy !== null || !passkeySupported}
                  className={buttonVariants({ variant: 'default', className: 'mt-3 min-h-11' })}
                >
                  {labels.addPasskey}
                </button>
              </form>

              {!status.totpEnabled && !enrollment ? (
                <form method="post" action="/account/security" className="mt-6" onSubmit={onTOTPStart} aria-busy={busy === 'totp-start'}>
                  <input type="hidden" name="action" value="totp-start" />
                  <input type="hidden" name="csrf" value={csrf} />
                  {passwordField('totp-password')}
                  <button type="submit" disabled={busy !== null} className={buttonVariants({ variant: 'default', className: 'mt-3 min-h-11' })}>
                    {labels.setupAuthenticator}
                  </button>
                </form>
              ) : null}

              {enrollment ? (
                <div className="mt-6">
                  <p>
                    {labels.setupValue}: <code className="break-all">{enrollment.secret}</code>
                  </p>
                  <p className="mt-2 break-all">
                    {labels.setupLink}: <code className="break-all">{enrollment.otpauthUrl}</code>
                  </p>
                  <form method="post" action="/account/security" className="mt-3" onSubmit={onTOTPComplete} aria-busy={busy === 'totp-complete'}>
                    <input type="hidden" name="action" value="totp-complete" />
                    <input type="hidden" name="csrf" value={csrf} />
                    <input type="hidden" name="challenge" value={enrollment.challenge} />
                    <label className="flex flex-col w-full" htmlFor="totp-enrollment-code">
                      <span className="text-sm pb-1 font-semibold">{labels.authenticatorCode}</span>
                      <ShadcnInput
                        id="totp-enrollment-code"
                        name="code"
                        type="text"
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        required
                        minLength={6}
                        maxLength={9}
                        disabled={busy !== null}
                        className="min-h-11 w-full"
                      />
                    </label>
                    <div className="mt-3 flex flex-wrap gap-2">
                      <button type="submit" disabled={busy !== null} className={buttonVariants({ variant: 'default', className: 'min-h-11' })}>
                        {labels.confirmAuthenticator}
                      </button>
                      <button
                        type="button"
                        disabled={busy !== null}
                        className={buttonVariants({ variant: 'ghost', className: 'min-h-11' })}
                        onClick={() => setEnrollment(null)}
                      >
                        {labels.cancel}
                      </button>
                    </div>
                  </form>
                </div>
              ) : null}

              {status.totpEnabled ? (
                <form method="post" action="/account/security" className="mt-6" onSubmit={onRemove('totp')} aria-busy={busy === 'totp-remove'}>
                  <input type="hidden" name="action" value="totp-remove" />
                  <input type="hidden" name="csrf" value={csrf} />
                  {passwordField('remove-totp-password')}
                  {confirmField('confirm-remove-totp', labels.confirmRemoveAuthenticator!)}
                  <button type="submit" disabled={busy !== null} className={buttonVariants({ variant: 'outline', className: 'mt-2 min-h-11' })}>
                    {labels.removeAuthenticator}
                  </button>
                </form>
              ) : null}

              {passkeys.map((passkey) => (
                <form
                  key={passkey.id}
                  method="post"
                  action="/account/security"
                  className="mt-6 border-t border-border pt-4"
                  onSubmit={onRemove('passkey', passkey.id)}
                  aria-busy={busy === 'passkey-remove'}
                >
                  <input type="hidden" name="action" value="passkey-remove" />
                  <input type="hidden" name="csrf" value={csrf} />
                  <input type="hidden" name="passkeyId" value={passkey.id} />
                  <p className="font-semibold break-all">{passkey.name}</p>
                  <p className="mt-1 text-sm opacity-70">
                    {labels.added} {new Date(passkey.createdAt).toLocaleDateString(locale === 'es' ? 'es' : 'en')}
                  </p>
                  {passwordField(`remove-${passkey.id}`)}
                  {confirmField(`confirm-remove-${passkey.id}`, `${labels.confirmRemovePasskey} — ${passkey.name}`)}
                  <button
                    type="submit"
                    disabled={busy !== null}
                    className={buttonVariants({ variant: 'outline', className: 'mt-2 min-h-11' })}
                    aria-label={`${labels.removePasskey} — ${passkey.name}`}
                  >
                    {labels.removePasskey}
                  </button>
                </form>
              ))}

              {recoveryCodes.length > 0 ? (
                <div className="mt-6" role="group" aria-label={labels.recoveryCodes}>
                  <h3 className="font-semibold">{labels.recoveryCodes}</h3>
                  <p className="mt-1">
                    {labels.storeRecovery} {labels.eachRecoveryOnce}
                  </p>
                  <ul className="mt-3 grid gap-2">
                    {recoveryCodes.map((code) => (
                      <li key={code}>
                        <code className="block rounded bg-muted px-3 py-2 break-all">{code}</code>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}
            </>
          )}
        </div>
      </section>
    </div>
  )
}
