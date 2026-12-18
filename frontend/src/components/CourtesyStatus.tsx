export type CourtesyEligibility = {
  status: 'available' | 'reserved' | 'used'
  bookingId?: string
}

export function CourtesyStatus({ courtesy, workspace, locale }: { courtesy: CourtesyEligibility; workspace: string; locale: 'en' | 'es' }) {
  const es = locale === 'es'
  const states = es ? { available: 'Disponible', reserved: 'Reservada', used: 'Utilizada' } : { available: 'Available', reserved: 'Reserved', used: 'Used' }
  return <section aria-labelledby="courtesy-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-6">
    <h2 id="courtesy-heading" className="text-xl font-bold">{es ? 'Sesión de cortesía' : 'Complimentary session'}</h2>
    <p>{states[courtesy.status]}</p>
    {courtesy.bookingId ? <a className="text-primary underline" href={`/workspaces/${encodeURIComponent(workspace)}/scheduling?groupSession=${encodeURIComponent(courtesy.bookingId)}`}>{es ? 'Ver sesión' : 'View session'}</a> : null}
  </section>
}
