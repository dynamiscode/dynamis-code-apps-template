import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useRouter } from '@tanstack/react-router'
import { mutateStaffCustomerGrant, type CustomerGrant } from '../server/customer-grant'

export function CustomerGrantSection({ grant, workspaceId, clientId, csrf, locale }: { grant: CustomerGrant | null; workspaceId: number; clientId: string; csrf: string; locale: 'en' | 'es' }) {
  const router = useRouter()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [invitation, setInvitation] = useState<{ code: string; expiresAt: string } | null>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  if (!grant) return null
  const es = locale === 'es'
  const statuses = es ? { none: 'Sin invitación', pending: 'Pendiente', accepted: 'Aceptado', expired: 'Vencido', revoked: 'Revocado' } : { none: 'No invitation', pending: 'Pending', accepted: 'Accepted', expired: 'Expired', revoked: 'Revoked' }
  async function submit(event: FormEvent<HTMLFormElement>, operation: 'issue' | 'revoke') {
    event.preventDefault()
    if (busy) return
    const form = new FormData(event.currentTarget)
    const formElement = event.currentTarget
    setError(null)
    setBusy(true)
    try {
      const outcome = await mutateStaffCustomerGrant({
        data: {
          workspaceId,
          clientId,
          csrf,
          operation,
          ...(operation === 'issue' ? { evidence: String(form.get('evidence') ?? '') } : { confirm: String(form.get('confirm') ?? '') }),
        },
      })
      if (outcome.status >= 200 && outcome.status < 300) {
        if (operation === 'issue' && outcome.invitation) setInvitation(outcome.invitation)
        if (operation === 'revoke') { formElement.reset(); await router.invalidate() }
        return
      }
      setError(operation === 'issue'
        ? (es ? 'No se pudo crear la invitación. Revisa la evidencia e inténtalo de nuevo.' : 'The invitation could not be issued. Review the evidence and try again.')
        : (es ? 'No se pudo revocar el acceso. Revisa el estado actual e inténtalo de nuevo.' : 'Access could not be revoked. Review the current state and try again.'))
    } catch {
      setError(es ? 'No se pudo guardar el cambio. Inténtalo de nuevo.' : 'The change could not be saved. Try again.')
    } finally { setBusy(false) }
  }
  return <section aria-labelledby="customer-grant-heading" className="rounded-lg border border-border bg-card p-6">
    <h2 id="customer-grant-heading" className="text-xl font-bold">{es ? 'Acceso del cliente' : 'Customer access'}</h2>
    <p className="mt-2">{es ? 'Estado' : 'Status'}: {statuses[grant.status]}</p>
    {grant.email ? <p className="break-words">{es ? 'Correo actual' : 'Current email'}: {grant.email}</p> : null}
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="mt-2 outline-none">{error}</p> : null}
    {invitation ? <div role="status" className="mt-3 space-y-2">
      <p>{es ? 'Comparte este código de un solo uso de forma segura con el cliente verificado. Caduca en 24 horas.' : 'Share this single-use code securely with the verified customer. It expires after 24 hours.'}</p>
      <p><strong>{es ? 'Código de invitación' : 'Invitation code'}:</strong> <code>{invitation.code}</code></p>
      <p>{es ? 'Caduca' : 'Expires'}: {invitation.expiresAt}</p>
    </div> : null}
    {!grant.canManage ? <p className="mt-2">{es ? 'Solo lectura.' : 'Read-only access.'}</p> : <>
      <p className="mt-2">{es ? 'Verifica la identidad fuera de este sistema antes de crear la invitación. La persona deberá iniciar sesión, verificar este correo y aceptar el acceso.' : 'Verify identity outside this system before issuing an invitation. The customer must sign in, verify this email and accept access.'}</p>
      {grant.status !== 'pending' && grant.status !== 'accepted' ? <form className="mt-4 flex flex-col items-start gap-2" noValidate onSubmit={(event) => void submit(event, 'issue')}>
        <label htmlFor="customer-grant-evidence">{es ? 'Cómo verificaste la identidad' : 'How identity was verified'}</label>
        <input id="customer-grant-evidence" name="evidence" required maxLength={2000} className="min-h-11 w-full rounded-md border border-input bg-background px-3" />
        <button type="submit" disabled={busy} className="min-h-11 rounded-md border border-input px-4">{busy ? (es ? 'Guardando…' : 'Saving…') : (es ? 'Crear invitación' : 'Issue invitation')}</button>
      </form> : <form className="mt-4" noValidate onSubmit={(event) => void submit(event, 'revoke')}>
        <label className="flex min-h-11 items-center gap-2"><input type="checkbox" name="confirm" value="yes" required />{es ? 'Confirmo que quiero revocar el acceso.' : 'I confirm that I want to revoke access.'}</label>
        <button type="submit" disabled={busy} className="min-h-11 rounded-md border border-input px-4">{busy ? (es ? 'Guardando…' : 'Saving…') : (es ? 'Revocar acceso' : 'Revoke access')}</button>
      </form>}
    </>}
  </section>
}
