import type { CustomerGrant } from '../server/customer-grant'

export function CustomerGrantSection({ grant, action, csrf, locale }: { grant: CustomerGrant | null; action: string; csrf: string; locale: 'en' | 'es' }) {
  if (!grant) return null
  const es = locale === 'es'
  const statuses = es ? { none: 'Sin invitación', pending: 'Pendiente', accepted: 'Aceptado', expired: 'Vencido', revoked: 'Revocado' } : { none: 'No invitation', pending: 'Pending', accepted: 'Accepted', expired: 'Expired', revoked: 'Revoked' }
  return <section aria-labelledby="customer-grant-heading" className="rounded-lg border border-border bg-card p-6">
    <h2 id="customer-grant-heading" className="text-xl font-bold">{es ? 'Acceso del cliente' : 'Customer access'}</h2>
    <p className="mt-2">{es ? 'Estado' : 'Status'}: {statuses[grant.status]}</p>
    {grant.email ? <p className="break-words">{es ? 'Correo actual' : 'Current email'}: {grant.email}</p> : null}
    {!grant.canManage ? <p className="mt-2">{es ? 'Solo lectura.' : 'Read-only access.'}</p> : <>
      <p className="mt-2">{es ? 'Verifica la identidad fuera de este sistema antes de crear la invitación. La persona deberá iniciar sesión, verificar este correo y aceptar el acceso.' : 'Verify identity outside this system before issuing an invitation. The customer must sign in, verify this email and accept access.'}</p>
      {grant.status !== 'pending' && grant.status !== 'accepted' ? <form method="post" action={action} className="mt-4 flex flex-col items-start gap-2">
        <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="operation" value="customer-grant-issue" />
        <label htmlFor="customer-grant-evidence">{es ? 'Cómo verificaste la identidad' : 'How identity was verified'}</label>
        <input id="customer-grant-evidence" name="evidence" required maxLength={2000} className="min-h-11 w-full rounded-md border border-input bg-background px-3" />
        <button type="submit" className="min-h-11 rounded-md border border-input px-4">{es ? 'Crear invitación' : 'Issue invitation'}</button>
      </form> : <form method="post" action={action} className="mt-4">
        <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="operation" value="customer-grant-revoke" />
        <label className="flex min-h-11 items-center gap-2"><input type="checkbox" name="confirm" value="yes" required />{es ? 'Confirmo que quiero revocar el acceso.' : 'I confirm that I want to revoke access.'}</label>
        <button type="submit" className="min-h-11 rounded-md border border-input px-4">{es ? 'Revocar acceso' : 'Revoke access'}</button>
      </form>}
    </>}
  </section>
}
