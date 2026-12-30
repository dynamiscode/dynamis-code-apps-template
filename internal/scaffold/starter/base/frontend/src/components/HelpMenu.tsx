import { CircleHelp, Keyboard, Shield } from 'lucide-react'
import { createLabels, type Locale } from '../lib/locale'
import { Menu } from './ui/menu'

// No external documentation URL constant exists in the app, so the
// Documentation entry links to the in-app account/security help surface.
const DOCS_HREF = '/account/security'

const LABELS = createLabels({
  help: 'Help',
  shortcuts: 'Keyboard shortcuts',
  security: 'Account security',
  whatsNew: "What's new",
  whatsNewDate: 'December 2026',
  filterPanel: 'Open Filters to narrow a list.',
  command: 'Press Ctrl+K or ⌘K to search.',
  brandTheme: 'Choose Light, Dark or System under Theme.',
}, {
  help: 'Ayuda',
  shortcuts: 'Atajos de teclado',
  security: 'Seguridad de la cuenta',
  whatsNew: 'Novedades',
  whatsNewDate: 'Diciembre de 2026',
  filterPanel: 'Abre Filtros para acotar la lista.',
  command: 'Pulsa Ctrl+K o ⌘K para buscar.',
  brandTheme: 'En Tema, elige Claro, Oscuro o Sistema.',
})

const WHATS_NEW_KEYS = ['filterPanel', 'command', 'brandTheme'] as const

type HelpLabels = (typeof LABELS)[Locale]

function WhatsNewSection({ labels }: { labels: HelpLabels }) {
  return (
    <section aria-label={labels.whatsNew} className="mt-2 border-t border-border pt-2">
      <div className="flex flex-wrap items-baseline justify-between gap-2 px-3">
        <h2 className="text-sm font-medium">{labels.whatsNew}</h2>
        <time className="text-xs text-muted-foreground" dateTime="2026-12">{labels.whatsNewDate}</time>
      </div>
      <ul className="space-y-2 px-3 py-2 text-sm text-muted-foreground">
        {WHATS_NEW_KEYS.map((key) => (
          <li key={key}>{labels[key]}</li>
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
            label: labels.security,
            icon: <Shield size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />,
            href: DOCS_HREF,
          },
        ]}
      >
        <WhatsNewSection labels={labels} />
      </Menu>
    </span>
  )
}
