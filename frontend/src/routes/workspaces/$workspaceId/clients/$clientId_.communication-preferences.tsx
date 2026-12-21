import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, notFound, useNavigate, useRouter } from '@tanstack/react-router'
import { z } from 'zod'
import { buttonVariants } from '../../../../components/ui/button'
import { loadCommunicationPreferences, recordCommunicationPreference } from '../../../../server/communication-preferences'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import { useLocale } from '../../../../lib/locale'

const searchSchema = z.object({
  purpose: z.enum(['operational', 'promotional']).optional(),
  decision: z.enum(['granted', 'withdrawn']).optional(),
  view: z.enum(['history']).optional(),
  page: z.coerce.number().int().min(1).max(1000000).catch(1),
})

export const Route = createFileRoute('/workspaces/$workspaceId/clients/$clientId_/communication-preferences')({
  validateSearch: searchSchema,
  loaderDeps: ({ search }) => ({ page: search.page }),
  loader: async ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    const result = await loadCommunicationPreferences({ data: { workspaceId, clientId: params.clientId, page: deps.page } })
    if (result.status === 'signed-out') throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(params.clientId)}` })
    if (result.status !== 'ok') throw notFound()
    return result
  },
  component: CommunicationPreferencesPage,
})

function CommunicationPreferencesPage() {
  const { preferences, csrf } = Route.useLoaderData()
  const params = Route.useParams()
  const search = Route.useSearch()
  const spanish = useLocale() === 'es'
  const navigate = useNavigate()
  const router = useRouter()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  const labels = spanish ? {
    back: 'Volver a', title: 'Preferencias de comunicación',
    note: 'Son declaraciones del personal, no pruebas de identidad ni de verificación del correo. Los mensajes operativos también requieren una base jurídica aprobada.',
    grant: 'Registrar permiso', withdraw: 'Registrar retirada', current: 'Decisión guardada', unset: 'Sin registrar', granted: 'Permiso registrado', withdrawn: 'Retirado',
    withdrawalNote: 'Registra la retirada. No se puede recuperar un mensaje ya aceptado por el proveedor.',
    grantNote: 'Registra el texto exacto presentado. Esto no verifica la dirección ni envía un mensaje.',
    source: 'Fuente', policy: 'Versión de la política', wording: 'Texto exacto presentado', cancel: 'Cancelar',
    history: 'Historial de preferencias', none: 'No hay decisiones registradas.', address: 'Dirección al registrar', recordedBy: 'Registrado por',
    previous: 'Página anterior', next: 'Página siguiente', currentDecisions: 'Decisiones actuales', operational: 'Correo operativo', promotional: 'Correo promocional', viewHistory: 'Ver historial de preferencias', saving: 'Guardando…', conflict: 'La preferencia cambió. Revisa la decisión guardada antes de reintentar.', invalid: 'No se guardó la preferencia. Revisa los campos e inténtalo de nuevo.', forbidden: 'No se pudo guardar el cambio.',
  } : {
    back: 'Back to', title: 'Communication preferences',
    note: 'These are staff attestations, not proof of customer identity or email address verification. Operational email also requires an approved lawful basis.',
    grant: 'Record permission', withdraw: 'Record withdrawal', current: 'Current saved decision', unset: 'Not recorded', granted: 'Permission recorded', withdrawn: 'Withdrawn',
    withdrawalNote: 'Record the withdrawal. A message already accepted by a provider cannot be recalled.',
    grantNote: 'Record the exact wording presented. This does not verify the address or send a message.',
    source: 'Source', policy: 'Policy version', wording: 'Exact wording presented', cancel: 'Cancel',
    history: 'Preference history', none: 'No decisions recorded.', address: 'Address at recording', recordedBy: 'Recorded by',
    previous: 'Previous page', next: 'Next page', currentDecisions: 'Current decisions', operational: 'Operational email', promotional: 'Promotional email', viewHistory: 'View preference history', saving: 'Saving…', conflict: 'The preference changed. Review the current saved decision before retrying.', invalid: 'The preference was not saved. Check all fields and try again.', forbidden: 'The change could not be saved.',
  }
  const clientPath = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/${encodeURIComponent(params.clientId)}`
  const pagePath = `${clientPath}/communication-preferences`
  const current = search.purpose ? preferences.current[search.purpose] : undefined
  const action = search.purpose && search.decision && preferences.canRecord
  const csrfValue = csrf ?? ''
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !search.purpose || !search.decision) return
    const form = new FormData(event.currentTarget)
    const value = (key: string) => String(form.get(key) ?? '')
    setError(null)
    setBusy(true)
    try {
      const outcome = await recordCommunicationPreference({ data: { workspaceId: Number(params.workspaceId), clientId: params.clientId, csrf: csrfValue, body: { purpose: search.purpose, decision: search.decision, source: value('source'), policyVersion: value('policyVersion'), wording: value('wording'), expectedVersion: current?.version ?? 0 } } })
      if (outcome.status >= 200 && outcome.status < 300) { void navigate({ to: '/workspaces/$workspaceId/clients/$clientId', params: { workspaceId: params.workspaceId, clientId: params.clientId } }); return }
      if (outcome.status === 412) { setError(labels.conflict); await router.invalidate(); return }
      setError(outcome.status === 422 ? labels.invalid : outcome.status === 403 ? labels.forbidden : labels.invalid)
    } catch { setError(labels.invalid) } finally { setBusy(false) }
  }
  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6 p-4 sm:p-6">
      <p><a className="underline underline-offset-2" href={clientPath}>{labels.back} {preferences.client.displayName}</a></p>
      <h1 className="text-2xl font-semibold">{labels.title}</h1>
      <p>{labels.note}</p>
      {action ? (
        <section className="flex flex-col gap-4" aria-labelledby="preference-action">
          <h2 id="preference-action" className="text-xl font-semibold">{search.decision === 'granted' ? labels.grant : labels.withdraw}: {search.purpose === 'operational' ? labels.operational : labels.promotional}</h2>
          <p>{labels.current}: {current ? `${current.decision === 'granted' ? labels.granted : labels.withdrawn} — ${current.createdAt} — ${current.source}` : labels.unset}</p>
          <p>{search.decision === 'withdrawn' ? labels.withdrawalNote : labels.grantNote}</p>
          <form className="flex flex-col gap-4" noValidate onSubmit={(event) => void submit(event)}>
            {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
            <label className="flex flex-col gap-1" htmlFor="preference-source">{labels.source}<input className="rounded border px-3 py-2" id="preference-source" name="source" required maxLength={2000} /></label>
            <label className="flex flex-col gap-1" htmlFor="preference-policy">{labels.policy}<input className="rounded border px-3 py-2" id="preference-policy" name="policyVersion" required maxLength={2000} /></label>
            <label className="flex flex-col gap-1" htmlFor="preference-wording">{labels.wording}<textarea className="rounded border px-3 py-2" id="preference-wording" name="wording" required maxLength={2000} rows={5} /></label>
            <div className="flex flex-wrap gap-3"><button className={buttonVariants()} type="submit" disabled={busy}>{busy ? labels.saving : (search.decision === 'granted' ? labels.grant : labels.withdraw)}</button><a className={buttonVariants({ variant: 'outline' })} href={clientPath}>{labels.cancel}</a></div>
          </form>
        </section>
      ) : search.view === 'history' ? (
        <section className="flex flex-col gap-4" aria-labelledby="preference-history">
          <h2 id="preference-history" className="text-xl font-semibold">{labels.history}</h2>
          {preferences.history.length === 0 ? <p>{labels.none}</p> : <ol className="flex flex-col gap-4">{preferences.history.map((event) => <li key={event.version} className="border-b pb-4"><p className="font-medium">{event.purpose === 'operational' ? labels.operational : labels.promotional}: {event.decision === 'granted' ? labels.granted : labels.withdrawn}</p><p>{event.createdAt} — {event.source}{event.actorId ? ` — ${labels.recordedBy} ${event.actorId}` : ''}</p><p>{labels.address}: {event.address || labels.unset}</p><p>{labels.policy}: {event.policyVersion}</p><p className="whitespace-pre-wrap">{event.wording}</p></li>)}</ol>}
          <nav aria-label={labels.history} className="flex gap-4">{preferences.page > 1 ? <a className="underline" href={`${pagePath}?view=history&page=${preferences.page - 1}`}>{labels.previous}</a> : null}{preferences.hasMore ? <a className="underline" href={`${pagePath}?view=history&page=${preferences.page + 1}`}>{labels.next}</a> : null}</nav>
        </section>
      ) : (
        <section className="flex flex-col gap-4" aria-labelledby="preference-current">
          <h2 id="preference-current" className="text-xl font-semibold">{labels.currentDecisions}</h2>
          {(['operational', 'promotional'] as const).map((purpose) => { const event = preferences.current[purpose]; return <div key={purpose} className="border-b pb-4"><h3 className="font-semibold">{purpose === 'operational' ? labels.operational : labels.promotional}</h3><p>{event ? `${event.decision === 'granted' ? labels.granted : labels.withdrawn} — ${event.createdAt} — ${event.source}` : labels.unset}</p>{preferences.canRecord ? <p className="mt-2 flex flex-wrap gap-4"><a className="underline" href={`${pagePath}?purpose=${purpose}&decision=granted`}>{labels.grant}</a><a className="underline" href={`${pagePath}?purpose=${purpose}&decision=withdrawn`}>{labels.withdraw}</a></p> : null}</div> })}
          <p><a className="underline" href={`${pagePath}?view=history`}>{labels.viewHistory}</a></p>
        </section>
      )}
    </div>
  )
}
