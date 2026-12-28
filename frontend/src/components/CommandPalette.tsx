import { useEffect, useRef, useState, type Ref } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { Search, type LucideIcon } from 'lucide-react'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandGroupLabel,
  CommandInput,
  CommandItem,
  CommandItemIcon,
  CommandList,
} from '@ui-sdk/react/command'
import { createLabels, type Locale } from '../lib/locale'
import { Button } from './ui/button'
import { controlClass, disabledClass, focusRingClass } from './ui/class-names'
import { Dialog } from './ui/dialog'
import { Kbd } from './ShortcutsHelp'

export type CommandDestination = { label: string; href: string; icon?: LucideIcon; keywords?: string[]; category?: string }

const LABELS = createLabels({
  title: 'Command palette',
  placeholder: 'Find a page, task or setting',
  search: 'Search',
  empty: 'No destinations match.',
  close: 'Close command palette',
  open: 'Open command palette',
}, {
  title: 'Paleta de comandos',
  placeholder: 'Buscar página, tarea o ajuste',
  search: 'Buscar',
  empty: 'Ningún destino coincide.',
  close: 'Cerrar paleta de comandos',
  open: 'Abrir paleta de comandos',
})

/**
 * ⌘K searches permitted destinations and records already loaded for this view.
 * Owns its open state + global ⌘K/Ctrl+K toggle; the SDK Command inside
 * the transformed Dialog owns filtering, highlight and arrow keys, and
 * Dialog's initialFocusRef focuses its input. The sidebar links
 * provide the same destinations.
 *
 * SDK-029 evaluation: the ⌘K listener below is kept hand-rolled. A
 * page-level useShortcut('mod+k') pauses while this Dialog (a blocking
 * SDK layer) is open, so it could open but never toggle-close; the
 * layered alternative (layer: inputRef inside the wrapper Dialog) rests
 * on unverified layer resolution with no mounted harness route. The
 * listener already matches SDK guard semantics: repeat and composing
 * ignored, Meta/Ctrl only, Alt/Shift rejected, runs from text fields.
 */
export function CommandPalette({ destinations, locale, triggerRef }: { destinations: readonly CommandDestination[]; locale: Locale; triggerRef?: Ref<HTMLButtonElement> }) {
  const labels = LABELS[locale]
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const groups = new Map<string, CommandDestination[]>()
  for (const item of destinations) {
    const group = item.category ?? (locale === 'es' ? 'Destinos' : 'Destinations')
    if (!groups.has(group)) groups.set(group, [])
    groups.get(group)!.push(item)
  }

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
    if (open) setQuery('')
  }, [open])

  const close = () => setOpen(false)

  return (
    <>
      <Button
        ref={triggerRef}
        type="button"
        variant="ghost"
        size="sm"
        className="min-h-11 gap-2"
        aria-label={`${labels.search} · ${labels.open}`}
        aria-keyshortcuts="Meta+K Control+K"
        onClick={() => setOpen(true)}
      >
        <Search size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
        <span className="hidden lg:inline">{labels.search}</span>
        <span className="hidden xl:inline" aria-hidden="true"><Kbd>⌘K</Kbd></span>
      </Button>
      <Dialog
        open={open}
        onClose={close}
        title={labels.title}
        closeLabel={labels.close}
        size="sm"
        initialFocusRef={inputRef}
      >
        <Command
          query={query}
          onQueryChange={(next) => setQuery(next)}
          onAction={(value) => {
            const dest = destinations.find((d) => d.href + ' ' + d.label === value)
            if (!dest) return
            close()
            void navigate({ href: dest.href })
          }}
        >
          <CommandInput
            ref={(el) => { inputRef.current = el }}
            aria-label={labels.title}
            placeholder={labels.placeholder}
            className={`min-h-10 w-full min-w-0 pointer-coarse:min-h-11 ${controlClass} placeholder:text-muted-foreground ${focusRingClass} ${disabledClass} md:text-sm`}
          />
          <CommandEmpty className="mt-4 text-sm text-muted-foreground">{labels.empty}</CommandEmpty>
          <CommandList className="mt-2 max-h-80 overflow-y-auto">
            {Array.from(groups, ([category, items]) => (
              <CommandGroup key={category}>
                <CommandGroupLabel className="mt-2 px-3 text-sm font-semibold">{category}</CommandGroupLabel>
                {items.map((dest) => (
                  <CommandItem
                    key={dest.href + dest.label}
                    value={dest.href + ' ' + dest.label}
                    label={dest.label}
                    keywords={dest.keywords}
                    className="flex min-h-11 w-full items-center gap-2 rounded-md px-3 text-left hover:bg-accent hover:text-accent-foreground data-[highlighted]:bg-accent data-[highlighted]:font-semibold data-[highlighted]:text-accent-foreground"
                  >
                    {dest.icon ? (
                      <CommandItemIcon>
                        <dest.icon size={16} strokeWidth={2} aria-hidden="true" className="shrink-0" />
                      </CommandItemIcon>
                    ) : null}
                    {dest.label}
                  </CommandItem>
                ))}
              </CommandGroup>
            ))}
          </CommandList>
        </Command>
      </Dialog>
    </>
  )
}
