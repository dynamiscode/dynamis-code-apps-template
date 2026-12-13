import { cn } from '../lib/utils'

/**
 * Brand logomark (R1, §10.1): geometric flow mark on a 24px grid — three
 * ledger lines (entries) feeding a flow arc that forms the bowl of a "D".
 * Stroke-only so it renders at any size via `className` (e.g. `h-6 w-6`,
 * `h-4 w-4` favicon-like) in `currentColor`; 1-color and on-dark variants
 * need no separate assets. Not an icon-set glyph: brand asset, lives here
 * (lint exception to "no inline svg outside icons" is intentional).
 */
export function BrandMarkIcon({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
      className={cn('h-6 w-6 shrink-0', className)}
    >
      <path d="M3 7h7" />
      <path d="M3 12h4.5" />
      <path d="M3 17h7" />
      <path d="M12 4h1.5a8 8 0 0 1 0 16H12" />
    </svg>
  )
}

/** Logomark + wordmark lockup. Wordmark uses the font-serif role (Geist Serif under brand theme). */
export function BrandMark({ className }: { className?: string }) {
  return (
    <span className="inline-flex min-w-0 items-center gap-2">
      <BrandMarkIcon className={className} />
      <span className="truncate font-serif text-base font-semibold tracking-tight">Dynamis Code</span>
    </span>
  )
}
