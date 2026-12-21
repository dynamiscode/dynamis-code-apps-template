import { useState, type FormEvent } from 'react'
import { buttonVariants } from './ui/button'
import type { OnboardingState } from '../server/private-ui-types'

type Props = {
  state: OnboardingState
  canUpdate: boolean
  transactions: boolean
  workspacePath: string
  locale: 'en' | 'es'
  engagements: { id: string; name: string }[]
  onSubmit: (body: OnboardingRequest) => Promise<boolean>
  busy?: boolean
}

const text = {
  en: {
    title: 'Onboarding', summary: 'Staff attestations record evidence reviewed; they do not verify a signature or bank settlement.',
    agreement: 'Agreement evidence', payment: 'Payment evidence', activate: 'Activate onboarding', orientation: 'Orientation', welcome: 'Welcome materials',
    done: 'Recorded', pending: 'Not recorded', required: 'Required before activation', review: 'Needs review', ready: 'Ready to activate', active: 'Active', complete: 'Completed',
    blocked: 'Record both agreement and payment attestations before activation.', blockedReview: 'A prerequisite is unavailable, changed, or revoked. Review the evidence before continuing.',
    external: 'External evidence reference', agreementSource: 'Engagement agreement', transactionSource: 'Transaction ID', choose: 'Choose an engagement', attest: 'Record attestation', revoke: 'Revoke attestation',
    confirm: 'I confirm the prerequisites and want to activate onboarding.', save: 'Record as reviewed', history: 'History', source: 'Evidence', unknownActor: 'Unavailable user',
    none: 'No actions recorded.', transactionHelp: 'Use an incoming transaction for this client. This does not change the transaction.',
    sourceUnavailable: 'Source unavailable or not permitted',
    events: { agreement: 'Agreement attested', payment: 'Payment attested', revoke_agreement: 'Agreement attestation revoked', revoke_payment: 'Payment attestation revoked', activate: 'Activated', orientation: 'Orientation recorded', welcome: 'Welcome materials reviewed' },
  },
  es: {
    title: 'Incorporación', summary: 'Las declaraciones registran la evidencia revisada; no verifican una firma ni una liquidación bancaria.',
    agreement: 'Evidencia del acuerdo', payment: 'Evidencia del pago', activate: 'Activar incorporación', orientation: 'Orientación', welcome: 'Materiales de bienvenida',
    done: 'Registrado', pending: 'Sin registrar', required: 'Necesario antes de activar', review: 'Necesita revisión', ready: 'Lista para activar', active: 'Activa', complete: 'Completada',
    blocked: 'Registra las declaraciones del acuerdo y del pago antes de activar.', blockedReview: 'Un requisito no está disponible, cambió o fue revocado. Revisa la evidencia antes de continuar.',
    external: 'Referencia de evidencia externa', agreementSource: 'Acuerdo de gestión', transactionSource: 'ID de transacción', choose: 'Elige una gestión', attest: 'Registrar declaración', revoke: 'Revocar declaración',
    confirm: 'Confirmo los requisitos y quiero activar la incorporación.', save: 'Registrar revisión', history: 'Historial', source: 'Evidencia', unknownActor: 'Usuario no disponible',
    none: 'No hay acciones registradas.', transactionHelp: 'Usa una transacción de ingreso de este cliente. Esto no modifica la transacción.',
    sourceUnavailable: 'Fuente no disponible o sin permiso',
    events: { agreement: 'Acuerdo declarado', payment: 'Pago declarado', revoke_agreement: 'Declaración del acuerdo revocada', revoke_payment: 'Declaración del pago revocada', activate: 'Activada', orientation: 'Orientación registrada', welcome: 'Materiales de bienvenida revisados' },
  },
}

export type OnboardingRequest = {
  action: 'agreement' | 'payment' | 'revoke_agreement' | 'revoke_payment' | 'activate' | 'orientation' | 'welcome'
  evidenceType: string
  evidenceReference: string
  engagementId: string
  confirm: boolean
}

export function ClientOnboardingChecklist({ state, canUpdate, transactions, workspacePath, locale, engagements, onSubmit, busy }: Props) {
  const [submitting, setSubmitting] = useState(false)
  const t = locale === 'es' ? text.es : text.en
  const eventLabels: Record<string, string> = t.events
  const attestations = { agreement: false, payment: false }
  for (const event of state.history) {
    if (event.type === 'agreement') attestations.agreement = true
    if (event.type === 'revoke_agreement') attestations.agreement = false
    if (event.type === 'payment') attestations.payment = true
    if (event.type === 'revoke_payment') attestations.payment = false
  }
  const status = state.status === 'needs_review' ? t.review : state.status === 'ready' ? t.ready : state.status === 'active' ? t.active : state.status === 'completed' ? t.complete : t.pending
  const disabled = Boolean(busy || submitting)
  async function submit(event: FormEvent<HTMLFormElement>, body: OnboardingRequest) {
    event.preventDefault()
    if (disabled) return
    setSubmitting(true)
    try { await onSubmit(body) } finally { setSubmitting(false) }
  }
  const simpleButton = (action: OnboardingRequest['action'], label: string) => <form noValidate onSubmit={(event) => void submit(event, { action, evidenceType: '', evidenceReference: '', engagementId: '', confirm: false })}><button type="submit" disabled={disabled} className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{label}</button></form>
  const evidence = (kind: 'agreement' | 'payment', saved: boolean) => (
    <li className="flex flex-col gap-2 border-t border-border py-4">
      <div><strong>{kind === 'agreement' ? t.agreement : t.payment}</strong><p>{saved ? t.done : t.required}</p></div>
      {canUpdate && !saved ? <details><summary className="cursor-pointer underline underline-offset-2">{t.attest}</summary>
        <div className="mt-3 flex flex-col gap-4">
          <form noValidate onSubmit={(event) => {
            const form = new FormData(event.currentTarget)
            void submit(event, { action: kind, evidenceType: 'external', evidenceReference: String(form.get('evidenceReference') ?? ''), engagementId: '', confirm: false })
          }} className="flex flex-col items-start gap-2"><label htmlFor={`onboarding-${kind}-external`}>{t.external}</label><input id={`onboarding-${kind}-external`} name="evidenceReference" required maxLength={500} className="min-h-11 w-full rounded-md border border-input bg-background px-3" /><button disabled={disabled} className={buttonVariants({ className: 'min-h-11' })}>{t.attest}</button></form>
          {kind === 'agreement' && engagements.length > 0 ? <form noValidate onSubmit={(event) => {
            const form = new FormData(event.currentTarget)
            void submit(event, { action: kind, evidenceType: 'engagement', evidenceReference: '', engagementId: String(form.get('engagementId') ?? ''), confirm: false })
          }} className="flex flex-col items-start gap-2"><label htmlFor="onboarding-engagement">{t.agreementSource}</label><select id="onboarding-engagement" name="engagementId" required defaultValue="" className="min-h-11 w-full rounded-md border border-input bg-background px-3"><option value="" disabled>{t.choose}</option>{engagements.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select><button disabled={disabled} className={buttonVariants({ className: 'min-h-11' })}>{t.attest}</button></form> : null}
          {kind === 'payment' && transactions ? <form noValidate onSubmit={(event) => {
            const form = new FormData(event.currentTarget)
            void submit(event, { action: kind, evidenceType: 'transaction', evidenceReference: String(form.get('evidenceReference') ?? ''), engagementId: '', confirm: false })
          }} className="flex flex-col items-start gap-2"><label htmlFor="onboarding-transaction">{t.transactionSource}</label><p id="onboarding-transaction-help">{t.transactionHelp}</p><input id="onboarding-transaction" name="evidenceReference" aria-describedby="onboarding-transaction-help" required maxLength={64} className="min-h-11 w-full rounded-md border border-input bg-background px-3" /><button disabled={disabled} className={buttonVariants({ className: 'min-h-11' })}>{t.attest}</button></form> : null}
        </div>
      </details> : null}
      {canUpdate && attestations[kind] ? simpleButton(`revoke_${kind}`, t.revoke) : null}
    </li>
  )
  return <section aria-labelledby="onboarding-heading" className="rounded-lg border border-border bg-card p-6">
    <h2 id="onboarding-heading" className="text-xl font-bold">{t.title}</h2><p className="mt-2">{t.summary}</p><p className="mt-2 font-semibold" role="status">{status}</p>
    {state.status === 'needs_review' ? <p>{t.blockedReview}</p> : !state.activated && (!state.agreement || !state.payment) ? <p>{t.blocked}</p> : null}
    <ul className="mt-3">{evidence('agreement', state.agreement)}{evidence('payment', state.payment)}
      <li className="border-t border-border py-4"><strong>{t.activate}</strong><p>{state.activated ? t.done : t.pending}</p>{canUpdate && !state.activated && state.agreement && state.payment ? <form noValidate className="mt-2 flex flex-col items-start gap-2" onSubmit={(event) => {
        const form = event.currentTarget
        if (!form.reportValidity()) { event.preventDefault(); return }
        const data = new FormData(form)
        void submit(event, { action: 'activate', evidenceType: '', evidenceReference: '', engagementId: '', confirm: data.get('confirm') === 'yes' })
      }}><label><input type="checkbox" name="confirm" value="yes" required /> {t.confirm}</label><button disabled={disabled} className={buttonVariants({ className: 'min-h-11' })}>{t.activate}</button></form> : null}</li>
      {([['orientation', t.orientation, state.orientation], ['welcome', t.welcome, state.welcome]] as const).map(([step, label, done]) => <li key={step} className="border-t border-border py-4"><strong>{label}</strong><p>{done ? t.done : t.pending}</p>{canUpdate && state.activated && state.status !== 'needs_review' && !done ? simpleButton(step, t.save) : null}</li>)}
    </ul>
    <details open={state.history.length > 0} className="border-t border-border pt-4"><summary className="cursor-pointer underline underline-offset-2">{t.history}</summary>{state.history.length === 0 ? <p>{t.none}</p> : <ol className="mt-3 flex flex-col gap-3">{state.history.map((event, index) => <li key={`${event.createdAt}-${index}`}><strong>{eventLabels[event.type] || event.type}</strong><p>{event.actorName || event.actorId || t.unknownActor} · <time dateTime={event.createdAt}>{event.createdAt}</time></p>{event.engagementId ? <a className="underline" href={`${workspacePath}/engagements/${encodeURIComponent(event.engagementId)}`}>{t.agreementSource}</a> : event.evidenceType === 'transaction' && event.evidenceReference ? <a className="underline" href={`${workspacePath}/transactions`}>{t.source}: {event.evidenceReference}</a> : event.evidenceReference ? <span>{t.source}: {event.evidenceReference}</span> : null}</li>)}</ol>}</details>
  </section>
}
