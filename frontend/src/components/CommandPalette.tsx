import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { Search, type LucideIcon } from 'lucide-react'
import { createLabels, type Locale } from '../lib/locale'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { Dialog } from './ui/dialog'
import { Input } from './ui/input'
import { Kbd } from './ShortcutsHelp'

export type CommandDestination = { label: string; href: string; icon?: LucideIcon }

const LABELS = createLabels({
  title: 'Command palette',
  placeholder: 'Go to…',
  empty: 'No destinations match.',
  close: 'Close command palette',
  open: 'Open command palette',
}, {
  title: 'Paleta de comandos',
  placeholder: 'Ir a…',
  empty: 'Ningún destino coincide.',
  close: 'Cerrar paleta de comandos',
  open: 'Abrir paleta de comandos',
})

/**
 * ⌘K palette over a static destination list (AppShell's already
 * permission-filtered workspace + account links; no server search).
 * Owns its open state + global ⌘K/Ctrl+K toggle; input autofocuses via
 * Dialog's initialFocusRef. No-JS: sidebar links remain the fallback.
 */
export function CommandPalette({ destinations, locale }: { destinations: readonly CommandDestination[]; locale: Locale }) {
  const labels = LABELS[locale]
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.repeat || event.isComposing) return
      if (!(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey) return
      if (event.key.toLowerCase() !== 'k') return
      event.preventDefault()
      setOpen((v) => !v)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    if (open) { setQuery(''); setActive(0) }
  }, [open])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return q ? destinations.filter((d) => d.label.toLowerCase().includes(q)) : [...destinations]
  }, [destinations, query])

  const close = () => setOpen(false)
  const go = (href: string) => {
    close()
    void navigate({ to: href })
  }

  const onInputKeyDown = (event: React.KeyboardEvent) => {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      if (filtered.length === 0) return
      setActive((i) => event.key === 'ArrowDown'
        ? (i + 1) % filtered.length
        : (i - 1 + filtered.length) % filtered.length)
    } else if (event.key === 'Enter') {
      event.preventDefault()
      const dest = filtered[Math.min(active, filtered.length - 1)]
      if (dest) go(dest.href)
    }
  }

  return (
    <>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="min-h-11 gap-2"
        aria-label={labels.open}
        aria-keyshortcuts="Meta+K"
        onClick={() => setOpen(true)}
      >
        <Search size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
        <span aria-hidden="true"><Kbd>⌘K</Kbd></span>
      </Button>
      <Dialog
        open={open}
        onClose={close}
        title={labels.title}
        closeLabel={labels.close}
        size="sm"
        initialFocusRef={inputRef}
      >
        <Input
          ref={inputRef}
          type="search"
          role="combobox"
          aria-expanded={open}
          aria-controls="command-palette-list"
          aria-activedescendant={filtered.length ? `command-palette-item-${Math.min(active, filtered.length - 1)}` : undefined}
          aria-label={labels.title}
          placeholder={labels.placeholder}
          value={query}
          onChange={(event) => { setQuery(event.target.value); setActive(0) }}
          onKeyDown={onInputKeyDown}
        />
        {filtered.length ? (
          <ul id="command-palette-list" role="listbox" aria-label={labels.title} className="mt-2 max-h-80 list-none overflow-y-auto p-0">
            {filtered.map((dest, i) => (
              <li key={dest.href}>
                <button
                  type="button"
                  id={`command-palette-item-${i}`}
                  role="option"
                  aria-selected={i === active}
                  className={cn('flex min-h-11 w-full items-center gap-2 rounded-md px-3 text-left hover:bg-accent hover:text-accent-foreground', i === active && 'bg-accent font-semibold text-accent-foreground')}
                  onMouseEnter={() => setActive(i)}
                  onClick={() => go(dest.href)}
                >
                  {dest.icon ? <dest.icon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" /> : null}
                  {dest.label}
                </button>
              </li>
            ))}
          </ul>
        ) : (
          <p className="mt-4 text-sm text-muted-foreground">{labels.empty}</p>
        )}
      </Dialog>
    </>
  )
}
