import { cardClass } from '../../components/ui/card'
import { alertVariants } from '../../components/ui/alert'
import { Checkbox } from '../../components/ui/checkbox'
import { Input as ShadcnInput } from '../../components/ui/input'
import { buttonVariants } from '../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, Link, redirect, useRouter } from '@tanstack/react-router'
import { attestWorkspaceCreator, handleWorkspaceAllowanceNative, loadWorkspaceAllowances, setWorkspaceAllowance } from '../../server/workspace-allowances'
import type { WorkspaceAllowanceResult, WorkspaceCreatorAccount } from '../../server/private-ui-types'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    eyebrow: 'Administration', title: 'Workspace allowances',
    description: 'Set how many workspaces each account may create. Leave an allowance blank for unlimited.',
    forbidden: 'Instance administrator access is required to view workspace allowances.',
    mfaRequired: 'Multi-factor authentication is required for this page.',
    mfaLink: 'Set up or verify multi-factor authentication',
    incomplete: 'Creator attribution is incomplete. Review counts may miss workspaces created before attribution, so check the evidence below before lowering an allowance.',
    count: 'Workspaces created', allowance: 'Allowance', unlimited: 'Unlimited',
    allowanceHint: 'Enter a non-negative whole number, or leave blank for unlimited.',
    allowanceInvalid: 'Enter a non-negative whole number or leave the allowance blank for unlimited.',
    save: 'Save', saving: 'Saving…', saved: 'Workspace allowance saved.',
    reviewTitle: 'Review required',
    reviewBody: 'This allowance is below the current count, or creator attribution is incomplete. Confirm only after reviewing the current count.',
    reviewConfirm: 'I reviewed the current count and attribution status.',
    reviewConfirmButton: 'Confirm and save',
    currentCount: 'Current count',
    unable: 'Unable to save this allowance. Please try again.',
    attestTitle: 'Attest a workspace creator',
    attestDescription: 'Record verified external evidence that an account created a workspace that is missing from the count.',
    workspaceId: 'Workspace ID', userId: 'User ID', reference: 'Evidence reference',
    attested: 'I verified this creator evidence.',
    attestInvalid: 'Check the workspace ID, user, reference and attestation.',
    attestButton: 'Record attestation', attesting: 'Recording…', attestedDone: 'Creator evidence recorded.',
    attestUnable: 'Unable to record this attestation. Please try again.',
    empty: 'No accounts are available.',
  },
  es: {
    eyebrow: 'Administración', title: 'Límites de espacios de trabajo',
    description: 'Define cuántos espacios puede crear cada cuenta. Deja el límite en blanco para ilimitado.',
    forbidden: 'Se requiere acceso de administrador de la instancia para ver los límites de espacios.',
    mfaRequired: 'Esta página requiere autenticación multifactor.',
    mfaLink: 'Configura o verifica la autenticación multifactor',
    incomplete: 'La atribución de creadores está incompleta. Los conteos pueden omitir espacios anteriores a la atribución; revisa la evidencia antes de bajar un límite.',
    count: 'Espacios creados', allowance: 'Límite', unlimited: 'Ilimitado',
    allowanceHint: 'Ingresa un número entero no negativo, o déjalo en blanco para ilimitado.',
    allowanceInvalid: 'Ingresa un número entero no negativo o deja el límite en blanco para ilimitado.',
    save: 'Guardar', saving: 'Guardando…', saved: 'Límite guardado.',
    reviewTitle: 'Revisión requerida',
    reviewBody: 'Este límite está por debajo del conteo actual o la atribución está incompleta. Confirma solo tras revisar el conteo actual.',
    reviewConfirm: 'Revisé el conteo actual y el estado de atribución.',
    reviewConfirmButton: 'Confirmar y guardar',
    currentCount: 'Conteo actual',
    unable: 'No se pudo guardar este límite. Inténtalo de nuevo.',
    attestTitle: 'Atestiguar al creador de un espacio',
    attestDescription: 'Registra evidencia externa verificada de que una cuenta creó un espacio que falta en el conteo.',
    workspaceId: 'ID del espacio', userId: 'ID de usuario', reference: 'Referencia de evidencia',
    attested: 'Verifiqué esta evidencia del creador.',
    attestInvalid: 'Revisa el ID del espacio, el usuario, la referencia y la atestación.',
    attestButton: 'Registrar atestación', attesting: 'Registrando…', attestedDone: 'Evidencia del creador registrada.',
    attestUnable: 'No se pudo registrar esta atestación. Inténtalo de nuevo.',
    empty: 'No hay cuentas disponibles.',
  },
}

const LOGIN_RETURN = '/login?return_to=%2Fadmin%2Fworkspace-allowances'
const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/admin/workspace-allowances')({
  head: () => ({ meta: [{ title: 'Workspace allowances' }] }),
  server: { handlers: { POST: ({ request }) => handleWorkspaceAllowanceNative(request) } },
  loader: async () => {
    const result = await loadWorkspaceAllowances()
    if (result.status === 'signed-out') throw redirect({ href: LOGIN_RETURN })
    return result
  },
  component: WorkspaceAllowancesPage,
})

function WorkspaceAllowancesPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()

  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const [attestError, setAttestError] = useState<string | null>(null)
  const [attestDone, setAttestDone] = useState(false)
  const [savingID, setSavingID] = useState<number | null>(null)
  const [attesting, setAttesting] = useState(false)
  const [drafts, setDrafts] = useState<Record<number, string>>({})
  const [review, setReview] = useState<(WorkspaceAllowanceResult & { requestedLimit: number | null }) | null>(null)
  const [reviewConfirm, setReviewConfirm] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const reviewRef = useRef<HTMLDivElement>(null)
  const deniedRef = useRef<HTMLDivElement>(null)

  const accounts: WorkspaceCreatorAccount[] = data.status === 'ok' ? data.allowances.accounts : []
  const incomplete = data.status === 'ok' ? data.allowances.incomplete : false
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (attestError) errorRef.current?.focus() }, [attestError])
  useEffect(() => { if (saved || attestDone) successRef.current?.focus() }, [saved, attestDone])
  useEffect(() => { if (review) reviewRef.current?.focus() }, [review])
  useEffect(() => { if (data.status === 'denied') deniedRef.current?.focus() }, [data.status])

  async function applyResult(result: WorkspaceAllowanceResult, account: WorkspaceCreatorAccount, requestedLimit: number | null) {
    if (result.status === 'review-required') {
      setReview({ ...result, requestedLimit })
      setReviewConfirm(false)
      return
    }
    setReview(null)
    setSaved(true)
    setDrafts((d) => ({ ...d, [account.userId]: account.limit === null ? '' : String(account.limit) }))
    await router.invalidate()
  }

  async function submitAllowance(event: FormEvent<HTMLFormElement>, account: WorkspaceCreatorAccount, confirmed: boolean) {
    event.preventDefault()
    if (savingID !== null) return
    setError(null)
    setSaved(false)
    setAttestDone(false)
    const raw = confirmed && review ? (review.requestedLimit === null ? '' : String(review.requestedLimit)) : (drafts[account.userId] ?? (account.limit === null ? '' : String(account.limit)))
    const trimmed = raw.trim()
    let limit: number | null
    if (trimmed === '') {
      limit = null
    } else if (/^\d+$/.test(trimmed)) {
      limit = Number(trimmed)
      if (!Number.isSafeInteger(limit)) {
        setError(labels.allowanceInvalid)
        return
      }
    } else {
      setError(labels.allowanceInvalid)
      return
    }
    if (confirmed && !reviewConfirm) {
      setError(labels.reviewConfirm)
      return
    }
    setSavingID(account.userId)
    try {
      const res = await setWorkspaceAllowance({
        data: {
          userId: account.userId,
          csrf,
          body: confirmed && review
            ? { limit, confirm: true, reviewCount: review.account.count, reviewIncomplete: review.incomplete }
            : { limit },
        },
      })
      if (res.status === 401) { window.location.href = LOGIN_RETURN; return }
      if (res.result) {
        await applyResult(res.result, res.result.account, limit)
        return
      }
      if (res.status === 403) { await router.invalidate(); return }
      setError(res.problem?.code === 'allowance-invalid' ? labels.allowanceInvalid : (res.problem?.detail ?? labels.unable))
    } catch {
      setError(labels.unable)
    } finally {
      setSavingID(null)
    }
  }

  async function submitAttest(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (attesting) return
    setAttestError(null)
    setAttestDone(false)
    setSaved(false)
    const fields = new FormData(event.currentTarget)
    const workspaceId = Number(String(fields.get('workspaceId') ?? '').trim())
    const userId = Number(String(fields.get('userId') ?? '').trim())
    const reference = String(fields.get('reference') ?? '').trim()
    const attested = fields.get('attested') === 'yes'
    if (!Number.isSafeInteger(workspaceId) || workspaceId <= 0 || !Number.isSafeInteger(userId) || userId <= 0 || reference === '' || !attested) {
      setAttestError(labels.attestInvalid)
      return
    }
    setAttesting(true)
    try {
      const res = await attestWorkspaceCreator({ data: { body: { workspaceId, userId, reference, attested }, csrf } })
      if (res.status === 401) { window.location.href = LOGIN_RETURN; return }
      if (res.recorded) {
        setAttestDone(true)
        event.currentTarget.reset()
        await router.invalidate()
        return
      }
      if (res.status === 403) { await router.invalidate(); return }
      setAttestError(res.problem?.code === 'creator-evidence-invalid' ? labels.attestInvalid : (res.problem?.detail ?? labels.attestUnable))
    } catch {
      setAttestError(labels.attestUnable)
    } finally {
      setAttesting(false)
    }
  }

  if (data.status === 'denied') {
    return (
      <div className="flex flex-col gap-8">
        <header>
          <p className="text-sm font-semibold tracking-wide uppercase opacity-70">{labels.eyebrow}</p>
          <h1 className="text-2xl font-bold">{labels.title}</h1>
        </header>
        <div ref={deniedRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>
            {data.reason === 'mfa-required' ? labels.mfaRequired : labels.forbidden}{' '}
            {data.reason === 'mfa-required' ? <Link className="underline underline-offset-4" to="/account/security">{labels.mfaLink}</Link> : null}
          </span>
        </div>
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-8">
      <header>
        <p className="text-sm font-semibold tracking-wide uppercase opacity-70">{labels.eyebrow}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1">{labels.description}</p>
      </header>

      {error || attestError ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error ?? attestError}</span>
        </div>
      ) : null}
      {saved || attestDone ? (
        <div ref={successRef} tabIndex={-1} role="status" className={alertVariants({ variant: 'success', className: 'outline-none' })}>
          <span>{attestDone && !saved ? labels.attestedDone : saved ? labels.saved : labels.attestedDone}</span>
        </div>
      ) : null}

      {incomplete ? (
        <div role="status" className={alertVariants({ variant: 'warning' })}>
          <span>{labels.incomplete}</span>
        </div>
      ) : null}

      {review ? (
        <div ref={reviewRef} tabIndex={-1} role="alert" className={`${cardClass} outline-none`}>
          <div className="flex flex-col gap-2 p-5 sm:p-6">
            <h2 className="text-lg font-semibold">{labels.reviewTitle}</h2>
            <p className="mt-1">{labels.reviewBody}</p>
            <p className="mt-2">{labels.currentCount}: {review.account.count} · {labels.allowance}: {review.account.limit === null ? labels.unlimited : review.account.limit}</p>
            <form method="post" action="/admin/workspace-allowances" onSubmit={(e) => void submitAllowance(e, review.account, true)}>
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <input type="hidden" name="operation" value="allowance-confirm" />
              <input type="hidden" name="userId" value={review.account.userId} />
              <input type="hidden" name="limit" value={review.requestedLimit === null ? '' : review.requestedLimit} />
              <input type="hidden" name="reviewCount" value={review.account.count} />
              <input type="hidden" name="reviewIncomplete" value={review.incomplete ? 'true' : 'false'} />
              <label className="mt-3 flex min-h-11 items-center gap-2" htmlFor="allowance-review-confirm">
                <Checkbox id="allowance-review-confirm" name="confirm" value="yes" checked={reviewConfirm} onChange={(e) => setReviewConfirm(e.target.checked)} disabled={savingID !== null} />
                <span>{labels.reviewConfirm}</span>
              </label>
              <button type="submit" className={buttonVariants({ variant: 'default', className: 'mt-3 min-h-11' })} disabled={savingID !== null}>
                {labels.reviewConfirmButton}
              </button>
            </form>
          </div>
        </div>
      ) : null}

      {accounts.length === 0 ? (
        <p>{labels.empty}</p>
      ) : (
        <ul className="flex flex-col gap-4">
          {accounts.map((raw) => {
            const account = review && review.account.userId === raw.userId ? review.account : raw
            const inputID = `allowance-${account.userId}`
            const hintID = `${inputID}-hint`
            const value = drafts[account.userId] ?? (account.limit === null ? '' : String(account.limit))
            return (
              <li key={account.userId} className={`${cardClass} min-w-0 p-5`}>
                <div className="flex flex-wrap items-center gap-2">
                  <strong className="min-w-0 break-all">{account.email}</strong>
                  <span className="opacity-70">#{account.userId}</span>
                </div>
                <p className="mt-2">{labels.count}: {account.count} · {labels.allowance}: {account.limit === null ? labels.unlimited : account.limit}</p>
                <form className="mt-4" method="post" action="/admin/workspace-allowances" onSubmit={(e) => void submitAllowance(e, account, false)} aria-busy={savingID === account.userId}>
                  <input type="hidden" name="csrf" value={csrf} />
                  <input type="hidden" name="locale" value={locale} />
                  <input type="hidden" name="operation" value="allowance" />
                  <input type="hidden" name="userId" value={account.userId} />
                  <label className="flex flex-col w-full" htmlFor={inputID}>
                    <span className="text-sm pb-1 font-semibold">{labels.allowance}</span>
                    <ShadcnInput
                      id={inputID}
                      name="limit"
                      type="text"
                      inputMode="numeric"
                      autoComplete="off"
                      aria-describedby={hintID}
                      disabled={savingID !== null}
                      className="min-h-11 w-full"
                      value={value}
                      onChange={(e) => setDrafts((d) => ({ ...d, [account.userId]: e.target.value }))}
                    />
                  </label>
                  <p id={hintID} className="mt-1 text-sm opacity-70">{labels.allowanceHint}</p>
                  <button type="submit" className={buttonVariants({ variant: 'default', className: 'mt-3 min-h-11' })} disabled={savingID !== null} aria-label={`${labels.save}: ${account.email}`}>
                    {savingID === account.userId ? labels.saving : labels.save}
                  </button>
                </form>
              </li>
            )
          })}
        </ul>
      )}

      <section aria-labelledby="attest-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-5 sm:p-6">
          <h2 id="attest-heading" className="text-xl font-semibold">{labels.attestTitle}</h2>
          <p className="mt-1">{labels.attestDescription}</p>
          <form className="mt-4 flex flex-col gap-3" method="post" action="/admin/workspace-allowances" onSubmit={(e) => void submitAttest(e)} aria-busy={attesting}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="attest" />
            <label className="flex flex-col w-full" htmlFor="attest-workspace-id">
              <span className="text-sm pb-1 font-semibold">{labels.workspaceId}</span>
              <ShadcnInput id="attest-workspace-id" name="workspaceId" type="text" inputMode="numeric" autoComplete="off" disabled={attesting} className="min-h-11 w-full" />
            </label>
            <label className="flex flex-col w-full" htmlFor="attest-user-id">
              <span className="text-sm pb-1 font-semibold">{labels.userId}</span>
              <ShadcnInput id="attest-user-id" name="userId" type="text" inputMode="numeric" autoComplete="off" disabled={attesting} className="min-h-11 w-full" />
            </label>
            <label className="flex flex-col w-full" htmlFor="attest-reference">
              <span className="text-sm pb-1 font-semibold">{labels.reference}</span>
              <ShadcnInput id="attest-reference" name="reference" type="text" autoComplete="off" disabled={attesting} className="min-h-11 w-full" />
            </label>
            <label className="flex min-h-11 items-center gap-2" htmlFor="attest-confirmed">
              <Checkbox id="attest-confirmed" name="attested" value="yes" disabled={attesting} />
              <span>{labels.attested}</span>
            </label>
            <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11 self-start' })} disabled={attesting}>
              {attesting ? labels.attesting : labels.attestButton}
            </button>
          </form>
        </div>
      </section>
    </div>
  )
}
