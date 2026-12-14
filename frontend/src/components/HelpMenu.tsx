import { BookOpen, CircleHelp, Keyboard, Sparkles } from 'lucide-react'
import { createLabels, type Locale } from '../lib/locale'
import { Menu } from './ui/menu'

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
  filterPanelBody: 'Narrow results using the filter panel.',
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
  filterPanelBody: 'Acota los resultados desde el panel de filtros.',
  commandTitle: 'Paleta de comandos',
  commandBody: 'Ve a cualquier sección del espacio de trabajo desde cualquier lugar con ⌘K.',
  brandThemeTitle: 'Tema de marca',
  brandThemeBody: 'Un aspecto renovado. Elige Claro, Oscuro o Sistema desde la barra superior.',
})

const WHATS_NEW_KEYS = ['filterPanel', 'command', 'brandTheme'] as const

type HelpLabels = (typeof LABELS)[Locale]

function WhatsNewSection({ labels }: { labels: HelpLabels }) {
  return (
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
  )
}

/**
 * Help & what's-new panel (P4), on the shared SDK `Menu` wrapper (SDK-009
 * decision: Menu, not TriggerMenu/Popover). The SDK owns Esc/outside-press
 * dismissal, arrow-key navigation and focus return; the shortcuts item
 * routes to the SDK dialog via `onOpenShortcuts`. The what's-new section
 * is static `children` content after the items (SDK-009), so it carries
 * no focusable controls.
 */
export function HelpMenu({ locale, onOpenShortcuts }: { locale: Locale; onOpenShortcuts: () => void }) {
  const labels = LABELS[locale]

  return (
    <span data-verify="help-menu" className="contents">
      <Menu
        trigger={(
          <>
            <CircleHelp size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
            <span className="sr-only sm:not-sr-only">{labels.help}</span>
          </>
        )}
        align="end"
        contentClassName="max-h-96 w-80 overflow-y-auto p-2"
        items={[
          {
            value: 'shortcuts',
            label: labels.shortcuts,
            icon: <Keyboard size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />,
            shortcut: '?',
            onSelect: onOpenShortcuts,
          },
          {
            value: 'documentation',
            label: labels.documentation,
            hint: labels.documentationHint,
            icon: <BookOpen size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />,
            href: DOCS_HREF,
          },
        ]}
      >
        <WhatsNewSection labels={labels} />
      </Menu>
    </span>
  )
}
