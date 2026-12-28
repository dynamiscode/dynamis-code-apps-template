import type { ReactNode } from 'react'
import { focusRingClass } from './ui/class-names'

export function SectionMenu({ title, current, children }: { title: string; current?: string; children: ReactNode }) {
  return (
    <details className="rounded-md border border-border bg-background" onKeyDown={(event) => {
      if (event.key !== 'Escape' || !event.currentTarget.open) return
      event.currentTarget.open = false
      event.currentTarget.querySelector('summary')?.focus()
    }}>
      <summary className={`min-h-11 cursor-pointer rounded-md px-3 py-3 text-sm font-semibold ${focusRingClass}`}>
        {title}{current && <span className="font-normal"> / {current}</span>}
      </summary>
      <div className="max-h-[min(55dvh,28rem)] overflow-y-auto overscroll-contain border-t border-border p-2">{children}</div>
    </details>
  )
}
