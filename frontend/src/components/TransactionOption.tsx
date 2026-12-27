import { useState } from 'react'
import { createExpenseCategory } from '../server/expense-categories'
import { saveWorkspacePaymentMethod } from '../server/payment-methods'
import { uncertainWrite } from '../lib/transaction-flow'
import { Input } from './ui/input'
import { buttonVariants } from './ui/button'

export function TransactionOption({ category, workspaceId, csrf, es, refresh, close, busy, setBusy }: {
  category: boolean
  workspaceId: number
  csrf: string
  es: boolean
  refresh: (id: string) => Promise<boolean>
  close: (id?: string) => void
  busy: boolean
  setBusy: (value: boolean) => void
}) {
  const [error, setError] = useState('')
  const [created, setCreated] = useState<{ id: string; name: string }>()
  const [blocked, setBlocked] = useState(false)
  const title = category ? (es ? 'Crear categoría' : 'Create category') : (es ? 'Añadir método de pago' : 'Add payment method')
  return (
    <form className="grid gap-3" onSubmit={async event => {
      event.preventDefault()
      if (busy || blocked || created) return
      const name = String(new FormData(event.currentTarget).get('name')).trim()
      setBusy(true)
      setError('')
      try {
        const outcome = category
          ? await createExpenseCategory({ data: { workspaceId, csrf, name } })
          : await saveWorkspacePaymentMethod({ data: { workspaceId, csrf, body: { name, enabled: true } } })
        if (uncertainWrite(outcome.status)) throw new Error()
        if (!outcome.result || outcome.problem) {
          setError(outcome.status === 403 ? (es ? 'Sin permiso' : 'Access denied')
            : (es ? 'Comprueba el nombre y si ya existe.' : 'Check the name and whether it already exists.'))
          return
        }
        const option = 'method' in outcome.result ? outcome.result.method : outcome.result.category
        setBlocked(true)
        if (option && await refresh(option.id)) setCreated(option)
        else setError(es ? 'Guardado. Actualiza las opciones para comprobarlo.' : 'Saved. Refresh the options to check.')
      } catch {
        setBlocked(true)
        setError(es ? 'Verifica las opciones antes de volver a crearla.' : 'Check the options before creating again.')
      } finally {
        setBusy(false)
      }
    }}>
      {created ? <button type="button" className={buttonVariants()} onClick={() => close(created.id)}>
        {es ? 'Usar' : 'Use'} {created.name}
      </button> : <>
        <label>{title}<Input name="name" required autoFocus disabled={busy || blocked} /></label>
        <button type="submit" disabled={busy || blocked} className={buttonVariants()}>{title}</button>
      </>}
      {error && <p role="alert">{error}</p>}
      <button type="button" disabled={busy} className={buttonVariants({ variant: 'outline' })} onClick={() => close()}>
        {es ? 'Volver al movimiento' : 'Back to entry'}
      </button>
    </form>
  )
}
