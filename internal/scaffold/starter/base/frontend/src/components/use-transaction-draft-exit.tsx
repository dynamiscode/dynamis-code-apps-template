import { useBlocker } from '@tanstack/react-router'
import type { ShellWorkspace } from '../server/private-ui-types'
import { AlertDialog } from './ui/alert-dialog'

export function useTransactionDraftExit(unsaved: boolean, workspace: ShellWorkspace | undefined, es: boolean) {
  const blocker = useBlocker({
    disabled: !unsaved,
    shouldBlockFn: ({ current, next }) => current.pathname !== next.pathname,
    withResolver: true,
  })
  if (blocker.status !== 'blocked') return null

  function stay() {
    blocker.reset?.()
    requestAnimationFrame(() => {
      if (document.activeElement === document.body) document.getElementById('resume-transaction')?.focus()
    })
  }

  const clients = workspace?.features.includes('clients') && workspace.permissions.includes('clients:read')
    ? `/workspaces/${workspace.id}/clients` : null
  return (
    <AlertDialog
      open
      title={es ? '¿Salir de Transacciones?' : 'Leave Transactions?'}
      description={es ? 'Si sales de esta página, perderás el borrador del movimiento.' : 'Leaving this page will discard your unsaved entry.'}
      cancelLabel={es ? 'Quedarme aquí' : 'Stay here'}
      confirmLabel={es ? 'Descartar y salir' : 'Discard and leave'}
      confirmVariant="destructive"
      onOpenChange={open => { if (!open) stay() }}
      onConfirm={blocker.proceed}
    >
      {clients && blocker.action === 'PUSH' && blocker.next.pathname === clients && !Object.keys(blocker.next.search).length && (
        <a href={clients} target="_blank" rel="noopener noreferrer" onClick={stay}
          className="mt-2 inline-flex min-h-11 items-center font-medium underline underline-offset-4">
          {es ? 'Abrir Clientes en otra pestaña' : 'Open Clients in a new tab'}
        </a>
      )}
    </AlertDialog>
  )
}
