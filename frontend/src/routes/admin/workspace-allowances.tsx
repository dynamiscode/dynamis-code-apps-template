import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { useMutation, useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import { useServerFn } from '@tanstack/react-start'
import { attestWorkspaceCreator, handleWorkspaceAllowanceNative, setWorkspaceAllowance, workspaceAllowancesOptions } from '../../server/workspace-allowances'
import type { AttestWorkspaceCreatorRequest, SetWorkspaceAllowanceRequest, WorkspaceAllowanceResult, WorkspaceCreatorAccount } from '../../server/private-ui-types'
import { Button } from '../../components/ui/button'
import { Alert } from '../../components/ui/alert'
import { Checkbox } from '../../components/ui/checkbox'
import { useSelector } from '@tanstack/react-form'
import { useAppForm } from '../../lib/app-form'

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

// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/admin/workspace-allowances')({
  head: () => ({ meta: [{ title: 'Workspace allowances' }] }),
  server: { handlers: { POST: ({ request }) => handleWorkspaceAllowanceNative(request) } },
  loader: async ({ context }) => {
    // QUERY-17: allowances is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // Loader takes no input — resource identity is the complete key.
    const result = await context.queryClient.query(workspaceAllowancesOptions())
    if (result.status === 'signed-out') throw redirect({ href: LOGIN_RETURN })
    return result
  },
  pendingComponent: RoutePending,
  component: WorkspaceAllowancesPage,
})

function WorkspaceAllowancesPage() {
  const loaderData = Route.useLoaderData()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe: SSR
  // dehydrated entry / client-nav loader await resolve synchronously at
  // commit; any cold suspend is covered by pendingComponent inside the
  // shell. 'signed-out' cannot arrive from the loader (it redirects), so
  // a refetch returning it keeps the loader-provided view, as before.
  // Local drafts stay untouched (QUERY-24 candidate, not wired here).
  const { data: queryData } = useSuspenseQuery(workspaceAllowancesOptions())
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()

  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const [attestError, setAttestError] = useState<string | null>(null)
  const [attestDone, setAttestDone] = useState(false)
  const [drafts, setDrafts] = useState<Record<number, string>>({})
  const [review, setReview] = useState<(WorkspaceAllowanceResult & { requestedLimit: number | null }) | null>(null)
  const [reviewConfirm, setReviewConfirm] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const successRef = useRef<HTMLDivElement>(null)
  const reviewRef = useRef<HTMLDivElement>(null)
  const deniedRef = useRef<HTMLDivElement>(null)

  const accounts: WorkspaceCreatorAccount[] = data.status === 'ok' ? data.accounts : []
  const incomplete = data.status === 'ok' ? data.incomplete : false
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  // QUERY-21: JS-enhancement mutations over the existing server fns via
  // useServerFn (same {data} call shape as the direct calls they replace);
  // forms keep native method/action so no-JS submit is unchanged. Busy
  // derives from mutation state. Outcome branching (401/review/403) stays
  // in the handlers below; refresh is QUERY-19 invalidateQueries on the
  // query-owned allowances key.
  const setAllowanceFn = useServerFn(setWorkspaceAllowance)
  const allowanceMutation = useMutation({
    mutationFn: (vars: { userId: number; body: SetWorkspaceAllowanceRequest }) =>
      setAllowanceFn({ data: { userId: vars.userId, csrf, body: vars.body } }),
  })
  const attestFn = useServerFn(attestWorkspaceCreator)
  const attestMutation = useMutation({
    mutationFn: (body: AttestWorkspaceCreatorRequest) => attestFn({ data: { body, csrf } }),
  })
  const savingID = allowanceMutation.isPending ? (allowanceMutation.variables?.userId ?? null) : null
  const attesting = attestMutation.isPending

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
    await queryClient.invalidateQueries({ queryKey: ['workspace-allowances'] })
  }

  async function runSave(account: WorkspaceCreatorAccount, raw: string, confirmed: boolean) {
    if (allowanceMutation.isPending) return
    setError(null)
    setSaved(false)
    setAttestDone(false)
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
    try {
      const res = await allowanceMutation.mutateAsync({
        userId: account.userId,
        body: confirmed && review
          ? { limit, confirm: true, reviewCount: review.account.count, reviewIncomplete: review.incomplete }
          : { limit },
      })
      if (res.status === 401) { window.location.href = LOGIN_RETURN; return }
      if (res.result) {
        await applyResult(res.result, res.result.account, limit)
        return
      }
      if (res.status === 403) { await queryClient.invalidateQueries({ queryKey: ['workspace-allowances'] }); return }
      setError(res.problem?.code === 'allowance-invalid' ? labels.allowanceInvalid : (res.problem?.detail ?? labels.unable))
    } catch {
      setError(labels.unable)
    }
  }

  async function submitAllowance(event: FormEvent<HTMLFormElement>, account: WorkspaceCreatorAccount, confirmed: boolean) {
    event.preventDefault()
    const raw = confirmed && review ? (review.requestedLimit === null ? '' : String(review.requestedLimit)) : (drafts[account.userId] ?? (account.limit === null ? '' : String(account.limit)))
    await runSave(account, raw, confirmed)
  }

  async function submitLimit(raw: string, account: WorkspaceCreatorAccount) {
    await runSave(account, raw, false)
  }

  const attestForm = useAppForm({
    defaultValues: { workspaceId: '', userId: '', reference: '', attested: false },
    onSubmit: async ({ value }) => {
      if (attestMutation.isPending) return
      setAttestError(null)
      setAttestDone(false)
      setSaved(false)
      const workspaceId = Number(value.workspaceId.trim())
      const userId = Number(value.userId.trim())
      const reference = value.reference.trim()
      const attested = value.attested
      if (!Number.isSafeInteger(workspaceId) || workspaceId <= 0 || !Number.isSafeInteger(userId) || userId <= 0 || reference === '' || !attested) {
        setAttestError(labels.attestInvalid)
        return
      }
      try {
        const res = await attestMutation.mutateAsync({ workspaceId, userId, reference, attested })
        if (res.status === 401) { window.location.href = LOGIN_RETURN; return }
        if (res.recorded) {
          setAttestDone(true)
          attestForm.reset()
          await queryClient.invalidateQueries({ queryKey: ['workspace-allowances'] })
          return
        }
        if (res.status === 403) { await queryClient.invalidateQueries({ queryKey: ['workspace-allowances'] }); return }
        setAttestError(res.problem?.code === 'creator-evidence-invalid' ? labels.attestInvalid : (res.problem?.detail ?? labels.attestUnable))
      } catch {
        setAttestError(labels.attestUnable)
      }
    },
  })

  if (data.status === 'denied') {
    return (
      <div className="flex flex-col gap-8">
        <header>
          <p className="text-sm font-semibold tracking-wide uppercase opacity-70">{labels.eyebrow}</p>
          <h1 className="text-2xl font-bold">{labels.title}</h1>
        </header>
        <Alert ref={deniedRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>
            {data.reason === 'mfa-required' ? labels.mfaRequired : labels.forbidden}{' '}
            {data.reason === 'mfa-required' ? <Link className="underline underline-offset-2" to="/account/security">{labels.mfaLink}</Link> : null}
          </span>
        </Alert>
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
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error ?? attestError}</span>
        </Alert>
      ) : null}
      {saved || attestDone ? (
        <Alert ref={successRef} tabIndex={-1} role="status" variant="success" className="outline-none">
          <span>{attestDone && !saved ? labels.attestedDone : saved ? labels.saved : labels.attestedDone}</span>
        </Alert>
      ) : null}

      {incomplete ? (
        <Alert role="status" variant="warning">
          <span>{labels.incomplete}</span>
        </Alert>
      ) : null}

      {review ? (
        <div ref={reviewRef} tabIndex={-1} role="alert" className="rounded-lg border bg-card text-card-foreground shadow-sm outline-none">
          <div className="flex flex-col p-5 sm:p-6">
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
              <Button type="submit" className="mt-3 min-h-11" disabled={savingID !== null}>
                {labels.reviewConfirmButton}
              </Button>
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
            return (
              <li key={account.userId} className="flex min-w-0 flex-col rounded-lg border bg-card p-5 text-card-foreground shadow-sm">
                <div className="flex flex-wrap items-center gap-2">
                  <strong className="min-w-0 break-all">{account.email}</strong>
                  <span className="opacity-70">#{account.userId}</span>
                </div>
                <p className="mt-2">{labels.count}: {account.count} · {labels.allowance}: {account.limit === null ? labels.unlimited : account.limit}</p>
                <AllowanceLimitForm
                  account={account}
                  labels={labels}
                  locale={locale}
                  csrf={csrf}
                  draft={drafts[account.userId]}
                  savingAll={savingID !== null}
                  savingThis={savingID === account.userId}
                  onDraft={(userId, next) => setDrafts((d) => (d[userId] === next ? d : { ...d, [userId]: next }))}
                  onSubmitLimit={submitLimit}
                />
              </li>
            )
          })}
        </ul>
      )}

      <section aria-labelledby="attest-heading" className="rounded-lg border bg-card text-card-foreground shadow-sm">
        <div className="flex flex-col p-5 sm:p-6">
          <h2 id="attest-heading" className="text-xl font-semibold">{labels.attestTitle}</h2>
          <p className="mt-1">{labels.attestDescription}</p>
          <form className="mt-4 flex flex-col gap-3" method="post" action="/admin/workspace-allowances" onSubmit={(event) => { event.preventDefault(); void attestForm.handleSubmit() }} aria-busy={attesting}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="attest" />
            <attestForm.AppField name="workspaceId">
              {(field) => <field.TextField id="attest-workspace-id" label={<span className="pb-1 font-semibold">{labels.workspaceId}</span>} labelClassName="flex w-full flex-col" type="text" inputMode="numeric" autoComplete="off" disabled={attesting} className="min-h-11 w-full" />}
            </attestForm.AppField>
            <attestForm.AppField name="userId">
              {(field) => <field.TextField id="attest-user-id" label={<span className="pb-1 font-semibold">{labels.userId}</span>} labelClassName="flex w-full flex-col" type="text" inputMode="numeric" autoComplete="off" disabled={attesting} className="min-h-11 w-full" />}
            </attestForm.AppField>
            <attestForm.AppField name="reference">
              {(field) => <field.TextField id="attest-reference" label={<span className="pb-1 font-semibold">{labels.reference}</span>} labelClassName="flex w-full flex-col" type="text" autoComplete="off" disabled={attesting} className="min-h-11 w-full" />}
            </attestForm.AppField>
            <attestForm.AppField name="attested">
              {(field) => <field.CheckboxField id="attest-confirmed" value="yes" label={labels.attested} disabled={attesting} />}
            </attestForm.AppField>
            <Button type="submit" className="min-h-11 self-start" disabled={attesting}>
              {attesting ? labels.attesting : labels.attestButton}
            </Button>
          </form>
        </div>
      </section>
    </div>
  )
}

function AllowanceLimitForm({ account, labels, locale, csrf, draft, savingAll, savingThis, onDraft, onSubmitLimit }: {
  account: WorkspaceCreatorAccount
  labels: (typeof LABELS)[Locale]
  locale: Locale
  csrf: string
  draft: string | undefined
  savingAll: boolean
  savingThis: boolean
  onDraft: (userId: number, value: string) => void
  onSubmitLimit: (raw: string, account: WorkspaceCreatorAccount) => Promise<void>
}) {
  const inputID = `allowance-${account.userId}`
  const hintID = `${inputID}-hint`
  const effective = draft ?? (account.limit === null ? '' : String(account.limit))
  // Drafts stay authoritative in the parent: typing syncs up only after it
  // diverges from the last externally supplied value, and an external change
  // (saved limit / refreshed account) syncs back down. Untouched rows keep
  // following the server limit, typed rows keep their draft.
  const baselineRef = useRef(effective)
  const form = useAppForm({
    defaultValues: { limit: effective },
    onSubmit: async ({ value }) => { await onSubmitLimit(value.limit, account) },
  })
  const limitValue = useSelector(form.store, (state) => state.values.limit)
  useEffect(() => {
    if (limitValue !== baselineRef.current) onDraft(account.userId, limitValue)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [limitValue])
  useEffect(() => {
    baselineRef.current = effective
    if (limitValue !== effective) form.setFieldValue('limit', effective)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [effective])
  return (
    <form className="mt-4" method="post" action="/admin/workspace-allowances" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={savingThis}>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="operation" value="allowance" />
      <input type="hidden" name="userId" value={account.userId} />
      <form.AppField name="limit">
        {(field) => (
          <field.TextField
            id={inputID}
            label={<span className="pb-1 font-semibold">{labels.allowance}</span>}
            labelClassName="flex w-full flex-col"
            type="text"
            inputMode="numeric"
            autoComplete="off"
            help={labels.allowanceHint}
            helpId={hintID}
            helpClassName="mt-1 text-sm opacity-70"
            disabled={savingAll}
            className="min-h-11 w-full"
          />
        )}
      </form.AppField>
      <Button type="submit" className="mt-3 min-h-11" disabled={savingAll} aria-label={`${labels.save}: ${account.email}`}>
        {savingThis ? labels.saving : labels.save}
      </Button>
    </form>
  )
}
