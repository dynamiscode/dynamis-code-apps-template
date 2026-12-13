import { useEffect, useRef } from 'react'
import { BookOpen, CircleHelp, Keyboard, Sparkles } from 'lucide-react'
import { createLabels, type Locale } from '../lib/locale'
import { navMenuLinkClass } from '../lib/table-classes'
import { cn } from '../lib/utils'
import { Kbd } from './ShortcutsHelp'
import { buttonVariants } from './ui/button'

// No external documentation URL constant exists in the app, so the
// Documentation entry links to the in-app account/security help surface.
const DOCS_HREF = '/account/security'

const LABELS = createLabels({
  help: 'Help',
  shortcuts: 'Keyboard shortcuts',
  documentation: 'Documentation',
  documentationHint: 'Account and security',
  whatsNew: "What's new",
  whatsNewDate: 'December 2026',
  filterPanelTitle: 'Filter panels',
  filterPanelBody: 'Narrow list results from the filter panel on list pages.',
  commandTitle: 'Command palette',
  commandBody: 'Jump to any workspace section from anywhere with ⌘K.',
  brandThemeTitle: 'Brand theme',
  brandThemeBody: 'A refreshed look. Pick Light, Dark or System from the top bar.',
}, {
  help: 'Ayuda',
  shortcuts: 'Atajos de teclado',
  documentation: 'Documentación',
  documentationHint: 'Cuenta y seguridad',
  whatsNew: 'Novedades',
  whatsNewDate: 'Diciembre de 2026',
  filterPanelTitle: 'Paneles de filtros',
  filterPanelBody: 'Acota los resultados desde el panel de filtros en las páginas de listas.',
  commandTitle: 'Paleta de comandos',
  commandBody: 'Ve a cualquier sección del espacio de trabajo desde cualquier lugar con ⌘K.',
  brandThemeTitle: 'Tema de marca',
  brandThemeBody: 'Un aspecto renovado. Elige Claro, Oscuro o Sistema desde la barra superior.',
})

const WHATS_NEW_KEYS = ['filterPanel', 'command', 'brandTheme'] as const

/**
 * Help & what's-new panel (P4). Native `<details>` toggle: the panel and
 * its plain links work without JS; JS only adds Esc/outside-click close
 * (FilterPanel pattern) and wires the shortcuts entry to the P14 dialog.
 * Without JS the shortcuts button is inert (the dialog is JS state); the
 * Documentation link and What's new list stay fully readable.
 */
export function HelpMenu({ locale, onOpenShortcuts }: { locale: Locale; onOpenShortcuts: () => void }) {
  const labels = LABELS[locale]
  const detailsRef = useRef<HTMLDetailsElement>(null)
  const summaryRef = useRef<HTMLElement>(null)

  useEffect(() => {
    if (typeof document === 'undefined') return
    const onKeyDown = (event: KeyboardEvent) => {
      const details = detailsRef.current
      if (event.key === 'Escape' && details?.open) {
        details.open = false
        summaryRef.current?.focus()
      }
    }
    const onPointerDown = (event: PointerEvent) => {
      const details = detailsRef.current
      if (details?.open && event.target instanceof Node && !details.contains(event.target)) {
        details.open = false
      }
    }
    document.addEventListener('keydown', onKeyDown)
    document.addEventListener('pointerdown', onPointerDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.removeEventListener('pointerdown', onPointerDown)
    }
  }, [])

  const openShortcuts = () => {
    if (detailsRef.current) detailsRef.current.open = false
    onOpenShortcuts()
  }

  return (
    <details ref={detailsRef} className="relative">
      <summary
        ref={summaryRef}
        className={buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11 cursor-pointer list-none [&::-webkit-details-marker]:hidden' })}
      >
        <CircleHelp size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
        <span className="sr-only sm:not-sr-only">{labels.help}</span>
      </summary>
      <div
        aria-label={labels.help}
        className="filter-panel-enter absolute right-0 top-full z-40 mt-2 max-h-96 w-80 overflow-y-auto rounded-lg border border-border bg-surface-raised p-2 shadow-pop"
      >
        <ul className="list-none p-0">
          <li>
            <button type="button" onClick={openShortcuts} aria-keyshortcuts="?" className={cn(navMenuLinkClass, 'w-full gap-2 text-left')}>
              <Keyboard size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
              <span className="flex-1">{labels.shortcuts}</span>
              <span aria-hidden="true"><Kbd>?</Kbd></span>
            </button>
          </li>
          <li>
            <a href={DOCS_HREF} className={cn(navMenuLinkClass, 'gap-2')}>
              <BookOpen size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
              <span className="flex-1">
                {labels.documentation}
                <span className="block text-xs text-muted-foreground">{labels.documentationHint}</span>
              </span>
            </a>
          </li>
        </ul>
        <section aria-label={labels.whatsNew} className="mt-2 border-t border-border pt-2">
          <h2 className="flex items-center gap-2 px-3 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
            <Sparkles size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
            {labels.whatsNew}
          </h2>
          <p className="px-3 pb-1 pt-1 text-xs text-muted-foreground">
            <time dateTime="2026-12">{labels.whatsNewDate}</time>
          </p>
          <ul className="list-none p-0">
            {WHATS_NEW_KEYS.map((key) => (
              <li key={key} className="px-3 py-2">
                <p className="text-sm font-medium">{labels[`${key}Title`]}</p>
                <p className="text-sm text-muted-foreground">{labels[`${key}Body`]}</p>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </details>
  )
}
