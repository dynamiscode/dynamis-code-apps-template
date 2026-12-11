import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { Alert } from '../components/ui/alert'
import { Button } from '../components/ui/button'
import { useQueryClient } from '@tanstack/react-query'
import { busyFormOptions, useAppForm } from '../lib/app-form'
import { loadShellContext } from '../server/shell'
import {
  cancelMFAChallenge,
  loadMFAContext,
  verifyMFAPasskey,
  verifyMFARecovery,
  verifyMFATOTP,
  type MFAVerifyOutcome,
} from '../server/mfa'

const TOTP_ERROR = 'The verification code is invalid.'
const RECOVERY_ERROR = 'The recovery code is invalid.'
const PASSKEY_ERROR = 'The passkey verification failed.'
const PASSKEY_CANCELED = 'Passkey verification was canceled or timed out.'
const PASSKEY_UNAVAILABLE = 'Passkeys require JavaScript and a supported browser.'

// Same local-path defense as sign-in: Go sanitizes return targets, the
// browser rechecks before any full-page navigation.
function safeReturnTo(value: string | undefined): string {
  if (!value || value.length > 2048 || value.includes('\\')) return '/'
  for (const char of value) {
    if (char < ' ' || char === '\x7f') return '/'
  }
  let parsed: URL
  try {
    parsed = new URL(value, 'http://mfa.local')
  } catch {
    return '/'
  }
  if (parsed.origin !== 'http://mfa.local') return '/'
  if (parsed.pathname === '/login' || parsed.pathname === '/setup' || parsed.pathname === '/mfa') return '/'
  return `${parsed.pathname}${parsed.search}`
}

// catch+prefault: missing/invalid/non-string -> undefined (key always present, as manual validator, incl. enum error)
const mfaSearchSchema = z.object({
  return_to: z.string().optional().catch(undefined).prefault(undefined),
  error: z.enum(['totp', 'recovery']).optional().catch(undefined).prefault(undefined),
})

export const Route = createFileRoute('/mfa')({
  server: {
    handlers: {
      POST: async ({ request }) => {
        const form = await request.formData()
        const kind = form.get('kind')
        if (kind !== 'totp' && kind !== 'recovery') return new Response('Invalid verification method', { status: 400 })
        const value = (key: string) => {
          const entry = form.get(key)
          return typeof entry === 'string' ? entry : ''
        }
        const returnTo = safeReturnTo(value('returnTo'))
        const data = { code: value('code'), csrf: value('csrf'), returnTo }
        const result = kind === 'totp' ? await verifyMFATOTP({ data }) : await verifyMFARecovery({ data })
        if (result.outcome === 'error' && result.status === 403) {
          return new Response('Request denied.', { status: 403, headers: { 'Cache-Control': 'private, no-store' } })
        }
        const location = result.outcome === 'signed_in' ? safeReturnTo(result.returnTo)
          : result.outcome === 'challenge_ended' ? '/login?mfa=ended'
          : `/mfa?return_to=${encodeURIComponent(returnTo)}&error=${kind}`
        return new Response(null, { status: 303, headers: { Location: location, 'Cache-Control': 'private, no-store' } })
      },
    },
  },
  validateSearch: mfaSearchSchema,
  loaderDeps: ({ search }) => ({ returnTo: search.return_to, error: search.error }),
  loader: async ({ deps }) => {
    const returnTo = safeReturnTo(deps.returnTo)
    const { shell } = await loadShellContext({ data: {} })
    if (shell) throw redirect({ href: returnTo })
    const loaded = await loadMFAContext()
    if (loaded.outcome === 'challenge_ended') throw redirect({ href: '/login?mfa=ended' })
    return { ...loaded, returnTo, error: deps.error }
  },
  head: () => ({ meta: [{ title: 'Multi-factor authentication' }] }),
  component: MFAChallenge,
})

type BusyMethod = 'totp' | 'recovery' | 'passkey' | 'cancel'

function decodeBase64Url(value: string): Uint8Array<ArrayBuffer> {
  return new Uint8Array(Uint8Array.from(atob(value.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0)))
}

function encodeBase64Url(value: ArrayBuffer | null): string | null {
  if (value === null) return null
  let binary = ''
  new Uint8Array(value).forEach((byte) => {
    binary += String.fromCharCode(byte)
  })
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

type PasskeyRequestJSON = {
  challenge: string
  rpId?: string
  timeout?: number
  allowCredentials?: { id: string; type: string }[]
  userVerification?: string
}

function passkeyRequestJSON(value: unknown): PasskeyRequestJSON | null {
  if (!value || typeof value !== 'object') return null
  const record = value as Record<string, unknown>
  const inner = record.publicKey && typeof record.publicKey === 'object' ? record.publicKey : record
  if (typeof (inner as PasskeyRequestJSON).challenge !== 'string') return null
  return inner as PasskeyRequestJSON
}

function MFAChallenge() {
  const { context, csrf, returnTo, error: initialError } = Route.useLoaderData()
  const [error, setError] = useState<string | null>(initialError === 'totp' ? TOTP_ERROR : initialError === 'recovery' ? RECOVERY_ERROR : null)
  const [busy, setBusy] = useState<BusyMethod | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const busyRef = useRef(false)
  const queryClient = useQueryClient()

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  const methods = context.methods ?? []
  const hasTotp = methods.includes('totp')
  const hasRecovery = methods.includes('recovery')
  const hasPasskey = methods.includes('passkey') && context.passkeyOptions !== undefined

  function handleOutcome(result: MFAVerifyOutcome, fallback: string) {
    if (result.outcome === 'signed_in') {
      // Drop any prior-account cache before the full-page navigation.
      queryClient.clear()
      window.location.href = safeReturnTo(result.returnTo)
      return
    }
    if (result.outcome === 'challenge_ended') {
      window.location.href = '/login?mfa=ended'
      return
    }
    setError(result.problem?.detail || fallback)
  }

  async function runBusy(method: BusyMethod, action: () => Promise<void>) {
    if (busyRef.current) return
    busyRef.current = true
    setBusy(method)
    setError(null)
    try {
      await action()
    } catch {
      setError('Unable to complete verification. Please try again.')
    } finally {
      busyRef.current = false
      setBusy(null)
    }
  }

  // Code passes verbatim (no trim/strip/case change): normalization lives
  // server-side in Go, exactly as the old FormData read delivered it.
  async function submitCode(kind: 'totp' | 'recovery', code: string) {
    await runBusy(kind, async () => {
      const input = { code, returnTo, csrf }
      const result = kind === 'totp' ? await verifyMFATOTP({ data: input }) : await verifyMFARecovery({ data: input })
      handleOutcome(result, kind === 'totp' ? TOTP_ERROR : RECOVERY_ERROR)
    })
  }

  // busyFormOptions set/clear goes through this so a blocked concurrent
  // submit cannot overwrite or clear the in-flight action's busy key.
  const setBusyKey = (key: string | null) => { if (!busyRef.current) setBusy(key as BusyMethod | null) }

  const totpForm = useAppForm(busyFormOptions({
    busyKey: 'totp', setBusy: setBusyKey,
    defaultValues: { code: '' },
    onSubmit: async (value) => {
      await submitCode('totp', value.code)
    },
  }))
  const recoveryForm = useAppForm(busyFormOptions({
    busyKey: 'recovery', setBusy: setBusyKey,
    defaultValues: { code: '' },
    onSubmit: async (value) => {
      await submitCode('recovery', value.code)
    },
  }))

  async function onPasskey() {
    await runBusy('passkey', async () => {
      if (!window.PublicKeyCredential || !navigator.credentials?.get) {
        setError(PASSKEY_UNAVAILABLE)
        return
      }
      const request = passkeyRequestJSON(context.passkeyOptions ? JSON.parse(context.passkeyOptions) : undefined)
      if (!request) {
        setError(PASSKEY_ERROR)
        return
      }
      let credential: PublicKeyCredential
      try {
        credential = (await navigator.credentials.get({
          publicKey: {
            challenge: decodeBase64Url(request.challenge),
            rpId: request.rpId,
            timeout: request.timeout,
            allowCredentials: request.allowCredentials?.map((item) => ({
              type: 'public-key',
              id: decodeBase64Url(item.id),
            })),
            userVerification: request.userVerification as UserVerificationRequirement | undefined,
          },
        })) as PublicKeyCredential
      } catch (caught) {
        setError(
          caught instanceof DOMException && (caught.name === 'NotAllowedError' || caught.name === 'AbortError')
            ? PASSKEY_CANCELED
            : PASSKEY_ERROR,
        )
        return
      }
      const response = credential.response as AuthenticatorAssertionResponse
      const result = await verifyMFAPasskey({
        data: {
          assertion: {
            id: credential.id,
            rawId: encodeBase64Url(credential.rawId),
            type: credential.type,
            response: {
              clientDataJSON: encodeBase64Url(response.clientDataJSON),
              authenticatorData: encodeBase64Url(response.authenticatorData),
              signature: encodeBase64Url(response.signature),
              userHandle: encodeBase64Url(response.userHandle),
            },
          },
          returnTo,
          csrf,
        },
      })
      handleOutcome(result, PASSKEY_ERROR)
    })
  }

  async function onCancel() {
    await runBusy('cancel', async () => {
      const result = await cancelMFAChallenge({ data: { csrf } })
      if (result.outcome === 'canceled') {
        window.location.href = '/login'
      } else if (result.outcome === 'challenge_ended') {
        window.location.href = '/login?mfa=ended'
      } else {
        setError(result.problem?.detail || 'Unable to complete verification. Please try again.')
      }
    })
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="mfa-heading" className="rounded-lg border border-input bg-background shadow-xl">
        <div className="p-6 sm:p-8">
          <h1 id="mfa-heading" className="text-2xl font-bold">
            Multi-factor authentication
          </h1>
          <p className="mt-1">Verify your identity with a passkey, authenticator code, or recovery code.</p>

          {error ? (
            <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{error}</span>
            </Alert>
          ) : null}

          {methods.length === 0 ? (
            <div className="mt-4">
              <p>
                The verification attempt ended. It may have expired or had too many failed attempts.
              </p>
              <p className="mt-2">
                <Link className="underline underline-offset-4" to="/login" search={{ mfa: 'ended' }}>
                  Sign in again to retry
                </Link>
              </p>
            </div>
          ) : null}

          {hasPasskey ? (
            <section className="mt-6" aria-labelledby="passkey-heading">
              <h2 id="passkey-heading" className="font-semibold">
                Use passkey
              </h2>
              <Button
                type="button"
                className="mt-3 min-h-11 w-full"
                disabled={busy !== null}
                onClick={() => void onPasskey()}
              >
                {busy === 'passkey' ? 'Verifying…' : 'Use passkey'}
              </Button>
            </section>
          ) : null}

          {hasTotp ? (
            <section className="mt-6" aria-labelledby="totp-heading">
              <h2 id="totp-heading" className="font-semibold">
                Authenticator app
              </h2>
              <p className="mt-1">Enter the current code from your authenticator app.</p>
              <form
                method="post"
                action="/mfa"
                className="mt-2"
                onSubmit={(event) => {
                  event.preventDefault()
                  void totpForm.handleSubmit()
                }}
                aria-busy={busy === 'totp'}
              >
                <input type="hidden" name="kind" value="totp" />
                <input type="hidden" name="csrf" value={csrf} />
                <input type="hidden" name="returnTo" value={returnTo} />
                <totpForm.AppForm>
                  <totpForm.AppField name="code">
                    {(field) => (
                      <field.TextField
                        id="totp-code"
                        label="Authenticator code"
                        labelClassName="mt-2 block pb-1 font-semibold"
                        type="text"
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        required
                        minLength={6}
                        maxLength={9}
                        autoFocus={!hasPasskey}
                        disabled={busy !== null}
                        className="min-h-11 w-full"
                      />
                    )}
                  </totpForm.AppField>
                  <totpForm.SubmitButton disabled={busy !== null} className="mt-4 min-h-11 w-full" pendingChildren="Verifying…">
                    Verify code
                  </totpForm.SubmitButton>
                </totpForm.AppForm>
              </form>
            </section>
          ) : null}

          {hasRecovery ? (
            <section className="mt-6" aria-labelledby="recovery-heading">
              <h2 id="recovery-heading" className="font-semibold">
                Use a recovery code
              </h2>
              <p className="mt-1">Each recovery code works once. Use one if you cannot access your other method.</p>
              <form
                method="post"
                action="/mfa"
                className="mt-2"
                onSubmit={(event) => {
                  event.preventDefault()
                  void recoveryForm.handleSubmit()
                }}
                aria-busy={busy === 'recovery'}
              >
                <input type="hidden" name="kind" value="recovery" />
                <input type="hidden" name="csrf" value={csrf} />
                <input type="hidden" name="returnTo" value={returnTo} />
                <recoveryForm.AppForm>
                  <recoveryForm.AppField name="code">
                    {(field) => (
                      <field.TextField
                        id="recovery-code"
                        label="Recovery code"
                        labelClassName="mt-2 block pb-1 font-semibold"
                        type="text"
                        autoComplete="one-time-code"
                        autoCapitalize="characters"
                        spellCheck={false}
                        required
                        disabled={busy !== null}
                        className="min-h-11 w-full"
                      />
                    )}
                  </recoveryForm.AppField>
                  <recoveryForm.SubmitButton disabled={busy !== null} className="mt-4 min-h-11 w-full" pendingChildren="Verifying…">
                    Use recovery code
                  </recoveryForm.SubmitButton>
                </recoveryForm.AppForm>
              </form>
            </section>
          ) : null}

          <div className="mt-6">
            <Button
              type="button"
              variant="outline"
              className="min-h-11 w-full"
              disabled={busy !== null}
              onClick={() => void onCancel()}
            >
              {busy === 'cancel' ? 'Canceling…' : 'Cancel'}
            </Button>
          </div>
        </div>
      </section>
    </div>
  )
}
