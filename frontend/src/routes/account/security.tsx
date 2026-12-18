import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import {
  completePasskeyEnrollment,
  completeTOTPEnrollment,
  securityOptions,
  removePasskey,
  removeTOTP,
  startPasskeyEnrollment,
  startTOTPEnrollment,
  type CompletePasskeyResult,
  type CompleteTOTPResult,
} from '../../server/security'
import type { Problem, SecurityPasskey, TOTPEnrollment } from '../../server/private-ui-types'
import { handleSecurityForm } from '../../server/security-form'
import { Button } from '../../components/ui/button'
import { PageHeader } from '../../components/PageHeader'
import { FocusAlert } from '../../lib/focus-alert'
import { busyFormOptions, PasswordField, useAppForm } from '../../lib/app-form'
import { useQueryClient } from '@tanstack/react-query'
import { useRouteQuery } from '../../lib/use-route-query'
import { RoutePending } from '../../lib/route-boundaries'
import { createLabels, useLocale, type Locale } from '../../lib/locale'
import { loginReturnTo, throwSignedOut } from '../../lib/auth-redirects'


const LABELS = createLabels({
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
}, {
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
  })


export const Route = createFileRoute('/account/security')({
  server: { handlers: { POST: ({ request }) => handleSecurityForm(request) } },
  head: () => ({ meta: [{ title: 'Security' }] }),
  pendingComponent: RoutePending,
  loader: async ({ context }) => {
    // QUERY-17: security is critical page data, so await (no .catch noop);
    // a failed load propagates to the error boundary as before. Key
    // ['account-security']: loadSecurity takes no input (no workspaceId).
    const result = await context.queryClient.query(securityOptions())
    if (result.status === 'signed-out') throwSignedOut({ returnTo: '/account/security' })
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
  const loaderData = Route.useLoaderData()
  const data = useRouteQuery(securityOptions(), loaderData)
  const locale = useLocale()
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const csrf = data.csrf ?? ''
  const status = data.security.status
  const passkeys = data.security.passkeys ?? []

  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<BusyAction | null>(null)
  const [enrollment, setEnrollment] = useState<TOTPEnrollment | null>(null)
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([])
  const [passkeySupported, setPasskeySupported] = useState(false)
  const busyRef = useRef(false)

  useEffect(() => {
    setPasskeySupported(
      typeof window !== 'undefined' && !!window.PublicKeyCredential && !!navigator.credentials?.create,
    )
  }, [])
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
        window.location.href = loginReturnTo('/account/security')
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

  // busyFormOptions set/clear goes through this so a blocked concurrent
  // submit cannot overwrite or clear the in-flight action's busy key;
  // runBusy inside each form still owns the ref guard, error clearing,
  // and generic-error catch.
  const setBusyKey = (key: string | null) => { if (!busyRef.current) setBusy(key as BusyAction | null) }

  const passkeyForm = useAppForm(busyFormOptions({
    busyKey: 'passkey-start', setBusy: setBusyKey,
    defaultValues: { password: '' },
    onSubmit: async (value) => {
      if (busyRef.current) return
      await runBusy('passkey-start', async () => {
        const started = await startPasskeyEnrollment({ data: { password: value.password, csrf } })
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
        if (!result.problem) passkeyForm.setFieldValue('password', '')
      })
    },
  }))

  function handleComplete(result: CompleteTOTPResult | CompletePasskeyResult) {
    if (result.problem || !result.data) {
      setError(problemText(result.problem, labels.genericError!))
      if (result.problem?.code === 'mfa-challenge-invalid') setEnrollment(null)
      return
    }
    if (result.data.recoveryCodes.length > 0) setRecoveryCodes(result.data.recoveryCodes)
    void queryClient.invalidateQueries({ queryKey: ['account-security'] })
  }

  const totpStartForm = useAppForm(busyFormOptions({
    busyKey: 'totp-start', setBusy: setBusyKey,
    defaultValues: { password: '' },
    onSubmit: async (value) => {
      if (busyRef.current) return
      await runBusy('totp-start', async () => {
        const result = await startTOTPEnrollment({ data: { password: value.password, csrf } })
        if (result.problem || !result.data) {
          setError(problemText(result.problem, labels.reauthenticationFailed!))
          return
        }
        // The secret lives only in this transient enrollment state.
        setEnrollment(result.data)
        setRecoveryCodes([])
        totpStartForm.setFieldValue('password', '')
      })
    },
  }))

  const totpCompleteForm = useAppForm(busyFormOptions({
    busyKey: 'totp-complete', setBusy: setBusyKey,
    defaultValues: { code: '' },
    onSubmit: async (value) => {
      if (busyRef.current || !enrollment) return
      await runBusy('totp-complete', async () => {
        const result = await completeTOTPEnrollment({
          data: { challenge: enrollment.challenge, code: value.code, csrf },
        })
        if (!result.problem) setEnrollment(null)
        handleComplete(result)
        if (!result.problem || result.problem.code === 'mfa-challenge-invalid') {
          totpCompleteForm.setFieldValue('code', '')
        }
      })
    },
  }))

  const totpRemoveForm = useAppForm(busyFormOptions({
    busyKey: 'totp-remove', setBusy: setBusyKey,
    defaultValues: { password: '', confirm: false },
    onSubmit: async (value) => {
      if (busyRef.current) return
      if (!value.confirm) {
        setError(labels.confirmationRequired!)
        return
      }
      await runBusy('totp-remove', async () => {
        const result = await removeTOTP({ data: { password: value.password, confirm: true, csrf } })
        if (result.problem) {
          setError(problemText(result.problem, labels.genericError!))
          return
        }
        // Go revokes every session when a factor is removed, including
        // this one; the next honest state is sign-in again.
        window.location.href = '/login'
      })
    },
  }))

  function onRemovePasskey(passkeyId: string, password: string, confirm: boolean) {
    if (busyRef.current) return
    if (!confirm) {
      setError(labels.confirmationRequired!)
      return
    }
    void runBusy('passkey-remove', async () => {
      const result = await removePasskey({ data: { passkeyId, password, confirm: true, csrf } })
      if (result.problem) {
        setError(problemText(result.problem, labels.genericError!))
        return
      }
      // Go revokes every session when a factor is removed, including
      // this one; the next honest state is sign-in again.
      window.location.href = '/login'
    })
  }

  return (
    <div className="mx-auto flex w-full max-w-2xl flex-col gap-6 px-4 py-6 sm:py-10">
      <PageHeader eyebrow={labels.account} title={labels.security} description={labels.description} />

      {error ? (
        <FocusAlert signal={error} role="alert" variant="destructive">
          <span>{error}</span>
        </FocusAlert>
      ) : null}

      {status.enabled ? (
        <>
          <p>{labels.mfaDescription}</p>
          <p>
            {labels.passkeys}: {status.passkeyCount} · {labels.authenticator}:{' '}
            {status.totpEnabled ? labels.enabled : labels.notEnabled} · {labels.recoveryRemaining}:{' '}
            {status.recoveryCodesRemaining}
          </p>
          <nav aria-label={labels.mfaTitle}>
            <ul className="flex flex-wrap gap-1">
              <li>
                <a href="#security-passkeys" className="flex min-h-11 items-center rounded-md px-3 font-semibold hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
                  {labels.passkeys}
                </a>
              </li>
              <li>
                <a href="#security-authenticator" className="flex min-h-11 items-center rounded-md px-3 font-semibold hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
                  {labels.authenticator}
                </a>
              </li>
              {recoveryCodes.length > 0 ? (
                <li>
                  <a href="#security-recovery-codes" className="flex min-h-11 items-center rounded-md px-3 font-semibold hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
                    {labels.recoveryCodes}
                  </a>
                </li>
              ) : null}
            </ul>
          </nav>
        </>
      ) : null}

      {!status.enabled ? (
        <section aria-labelledby="security-mfa-heading" className="rounded-lg border bg-card text-card-foreground shadow-sm">
          <div className="flex flex-col p-5 sm:p-6">
            <h2 id="security-mfa-heading" className="text-xl font-semibold">
              {labels.mfaTitle}
            </h2>
            <p className="mt-1">{labels.mfaDescription}</p>
            <p className="mt-4">{labels.unavailable}</p>
          </div>
        </section>
      ) : (
        <>
          <section id="security-passkeys" aria-labelledby="security-passkeys-heading" className="scroll-mt-24 rounded-lg border bg-card text-card-foreground shadow-sm">
            <div className="flex flex-col p-5 sm:p-6">
              <h2 id="security-passkeys-heading" className="text-xl font-semibold">
                {labels.passkeys}
              </h2>

              <form method="post" action="/account/security" className="mt-6" onSubmit={(event) => { event.preventDefault(); void passkeyForm.handleSubmit() }} aria-busy={busy === 'passkey-start'}>
                <input type="hidden" name="action" value="passkey-start" />
                <input type="hidden" name="csrf" value={csrf} />
                <h3 className="font-semibold">{labels.addPasskey}</h3>
                {!passkeySupported ? <p className="mt-1">{labels.passkeyUnavailable}</p> : null}
                <passkeyForm.AppForm>
                  <passkeyForm.AppField name="password">
                    {(field) => (
                      <PasswordField
                        id="passkey-password"
                        autoComplete="current-password"
                        required={false}
                        toggleLabel={labels.showPassword}
                        disabled={busy !== null}
                        label={labels.passwordOptional}
                        labelClassName="mt-2 block pb-1 font-semibold"
                        className="min-h-11 w-full"
                      />
                    )}
                  </passkeyForm.AppField>
                  <passkeyForm.SubmitButton disabled={busy !== null || !passkeySupported} className="mt-3 min-h-11">
                    {labels.addPasskey}
                  </passkeyForm.SubmitButton>
                </passkeyForm.AppForm>
              </form>

              {passkeys.map((passkey) => (
                <PasskeyRemoveForm
                  key={passkey.id}
                  passkey={passkey}
                  csrf={csrf}
                  labels={labels}
                  busy={busy}
                  locale={locale}
                  onRemove={(password, confirm) => onRemovePasskey(passkey.id, password, confirm)}
                />
              ))}
            </div>
          </section>

          <section id="security-authenticator" aria-labelledby="security-authenticator-heading" className="scroll-mt-24 rounded-lg border bg-card text-card-foreground shadow-sm">
            <div className="flex flex-col p-5 sm:p-6">
              <h2 id="security-authenticator-heading" className="text-xl font-semibold">
                {labels.authenticator}
              </h2>

              {!status.totpEnabled && !enrollment ? (
                <form method="post" action="/account/security" className="mt-6" onSubmit={(event) => { event.preventDefault(); void totpStartForm.handleSubmit() }} aria-busy={busy === 'totp-start'}>
                  <input type="hidden" name="action" value="totp-start" />
                  <input type="hidden" name="csrf" value={csrf} />
                  <totpStartForm.AppForm>
                    <totpStartForm.AppField name="password">
                      {(field) => (
                        <PasswordField
                          id="totp-password"
                          autoComplete="current-password"
                          required={false}
                          toggleLabel={labels.showPassword}
                          disabled={busy !== null}
                          label={labels.passwordOptional}
                          labelClassName="mt-2 block pb-1 font-semibold"
                          className="min-h-11 w-full"
                        />
                      )}
                    </totpStartForm.AppField>
                    <totpStartForm.SubmitButton disabled={busy !== null} className="mt-3 min-h-11">
                      {labels.setupAuthenticator}
                    </totpStartForm.SubmitButton>
                  </totpStartForm.AppForm>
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
                  <form method="post" action="/account/security" className="mt-3" onSubmit={(event) => { event.preventDefault(); void totpCompleteForm.handleSubmit() }} aria-busy={busy === 'totp-complete'}>
                    <input type="hidden" name="action" value="totp-complete" />
                    <input type="hidden" name="csrf" value={csrf} />
                    <input type="hidden" name="challenge" value={enrollment.challenge} />
                    <totpCompleteForm.AppForm>
                      <totpCompleteForm.AppField name="code">
                        {(field) => (
                          <field.TextField
                            id="totp-enrollment-code"
                            type="text"
                            inputMode="numeric"
                            autoComplete="one-time-code"
                            required
                            minLength={6}
                            maxLength={9}
                            disabled={busy !== null}
                            label={labels.authenticatorCode}
                            labelClassName="block pb-1 font-semibold"
                            className="min-h-11 w-full"
                          />
                        )}
                      </totpCompleteForm.AppField>
                      <div className="mt-3 flex flex-wrap gap-2">
                        <totpCompleteForm.SubmitButton disabled={busy !== null} className="min-h-11">
                          {labels.confirmAuthenticator}
                        </totpCompleteForm.SubmitButton>
                        <Button
                          type="button"
                          disabled={busy !== null}
                          variant="ghost"
                          className="min-h-11"
                          onClick={() => { setEnrollment(null); totpCompleteForm.setFieldValue('code', '') }}
                        >
                          {labels.cancel}
                        </Button>
                      </div>
                    </totpCompleteForm.AppForm>
                  </form>
                </div>
              ) : null}

              {status.totpEnabled ? (
                <form method="post" action="/account/security" className="mt-6" onSubmit={(event) => { event.preventDefault(); void totpRemoveForm.handleSubmit() }} aria-busy={busy === 'totp-remove'}>
                  <input type="hidden" name="action" value="totp-remove" />
                  <input type="hidden" name="csrf" value={csrf} />
                  <totpRemoveForm.AppForm>
                    <totpRemoveForm.AppField name="password">
                      {(field) => (
                        <PasswordField
                          id="remove-totp-password"
                          autoComplete="current-password"
                          required={false}
                          toggleLabel={labels.showPassword}
                          disabled={busy !== null}
                          label={labels.passwordOptional}
                          labelClassName="mt-2 block pb-1 font-semibold"
                          className="min-h-11 w-full"
                        />
                      )}
                    </totpRemoveForm.AppField>
                    <totpRemoveForm.AppField name="confirm">
                      {(field) => (
                        <field.CheckboxField
                          id="confirm-remove-totp"
                          name="confirm"
                          value="yes"
                          disabled={busy !== null}
                          label={<span>{labels.confirmRemoveAuthenticator}</span>}
                          wrapperClassName="mt-3 flex min-h-11 items-center gap-2"
                        />
                      )}
                    </totpRemoveForm.AppField>
                    <totpRemoveForm.SubmitButton disabled={busy !== null} variant="outline" className="mt-2 min-h-11">
                      {labels.removeAuthenticator}
                    </totpRemoveForm.SubmitButton>
                  </totpRemoveForm.AppForm>
                </form>
              ) : null}

            </div>
          </section>

              {recoveryCodes.length > 0 ? (
                <section id="security-recovery-codes" aria-labelledby="security-recovery-codes-heading" className="scroll-mt-24 rounded-lg border bg-card text-card-foreground shadow-sm">
                  <div className="flex flex-col p-5 sm:p-6">
                    <h2 id="security-recovery-codes-heading" className="text-xl font-semibold">{labels.recoveryCodes}</h2>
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
                </section>
              ) : null}
        </>
      )}
    </div>
  )
}

// One form instance per passkey: hooks cannot run inside the parent's map.
function PasskeyRemoveForm({ passkey, csrf, labels, busy, locale, onRemove }: {
  passkey: SecurityPasskey
  csrf: string
  labels: Record<string, string>
  busy: BusyAction | null
  locale: Locale
  onRemove: (password: string, confirm: boolean) => void
}) {
  const form = useAppForm({
    defaultValues: { password: '', confirm: false },
    onSubmit: async ({ value }) => {
      onRemove(value.password, value.confirm)
    },
  })
  return (
    <form
      method="post"
      action="/account/security"
      className="mt-6 border-t border-border pt-4"
      onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
      aria-busy={busy === 'passkey-remove'}
    >
      <input type="hidden" name="action" value="passkey-remove" />
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="passkeyId" value={passkey.id} />
      <p className="font-semibold break-all">{passkey.name}</p>
      <p className="mt-1 text-sm text-muted-foreground">
        {labels.added} {new Date(passkey.createdAt).toLocaleDateString(locale === 'es' ? 'es' : 'en')}
      </p>
      <form.AppForm>
        <form.AppField name="password">
          {(field) => (
            <PasswordField
              id={`remove-${passkey.id}`}
              autoComplete="current-password"
              required={false}
              toggleLabel={labels.showPassword}
              disabled={busy !== null}
              label={labels.passwordOptional}
              labelClassName="mt-2 block pb-1 font-semibold"
              className="min-h-11 w-full"
            />
          )}
        </form.AppField>
        <form.AppField name="confirm">
          {(field) => (
            <field.CheckboxField
              id={`confirm-remove-${passkey.id}`}
              name="confirm"
              value="yes"
              disabled={busy !== null}
              label={<span>{labels.confirmRemovePasskey} — {passkey.name}</span>}
              wrapperClassName="mt-3 flex min-h-11 items-center gap-2"
            />
          )}
        </form.AppField>
        <form.SubmitButton
          disabled={busy !== null}
          variant="outline"
          className="mt-2 min-h-11"
          aria-label={`${labels.removePasskey} — ${passkey.name}`}
        >
          {labels.removePasskey}
        </form.SubmitButton>
      </form.AppForm>
    </form>
  )
}
