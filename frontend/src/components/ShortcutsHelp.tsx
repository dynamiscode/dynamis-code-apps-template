import type { ReactNode } from 'react'
import { createLabels, type Locale } from '../lib/locale'
import { cn } from '../lib/utils'
import { Dialog } from './ui/dialog'

const LABELS = createLabels({
  title: 'Keyboard shortcuts',
  close: 'Close keyboard shortcuts',
  help: 'Show keyboard shortcuts',
  search: 'Focus the first search field on this page',
  nav: 'Go to a workspace section (first five)',
  escape: 'Close the topmost dialog or menu',
  command: 'Open the command palette',
}, {
  title: 'Atajos de teclado',
  close: 'Cerrar atajos de teclado',
  help: 'Mostrar atajos de teclado',
  search: 'Enfocar el primer campo de búsqueda de esta página',
  nav: 'Ir a una sección del espacio de trabajo (las primeras cinco)',
  escape: 'Cerrar el diálogo o menú superior',
  command: 'Abrir la paleta de comandos',
})

export function Kbd({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <kbd className={cn('inline-flex min-w-6 items-center justify-center rounded border border-border bg-muted px-1.5 py-0.5 font-mono text-xs font-medium text-foreground', className)}>
      {children}
    </kbd>
  )
}

const ROW_CLASS = 'flex items-center justify-between gap-4 py-2'
const KEYS_CLASS = 'flex shrink-0 items-center gap-1'

export function ShortcutsHelp({ open, onClose, locale }: { open: boolean; onClose: () => void; locale: Locale }) {
  const labels = LABELS[locale]
  return (
    <Dialog open={open} onClose={onClose} title={labels.title} closeLabel={labels.close} size="sm">
      <dl className="divide-y divide-border text-sm">
        <div className={ROW_CLASS}>
          <dt>{labels.help}</dt>
          <dd className={KEYS_CLASS}><Kbd>?</Kbd></dd>
        </div>
        <div className={ROW_CLASS}>
          <dt>{labels.search}</dt>
          <dd className={KEYS_CLASS}><Kbd>/</Kbd></dd>
        </div>
        <div className={ROW_CLASS}>
          <dt>{labels.nav}</dt>
          <dd className={KEYS_CLASS}><Kbd>Alt</Kbd><span aria-hidden="true">+</span><Kbd>1</Kbd><span aria-hidden="true">–</span><Kbd>5</Kbd></dd>
        </div>
        <div className={ROW_CLASS}>
          <dt>{labels.escape}</dt>
          <dd className={KEYS_CLASS}><Kbd>Esc</Kbd></dd>
        </div>
        <div className={ROW_CLASS}>
          <dt>{labels.command}</dt>
          <dd className={KEYS_CLASS}><Kbd>⌘</Kbd><span aria-hidden="true">+</span><Kbd>K</Kbd></dd>
        </div>
      </dl>
    </Dialog>
  )
}
