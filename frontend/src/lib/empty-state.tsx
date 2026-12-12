import type { ReactNode } from 'react'

// DC-R25: empty-state blocks. `title`/`description` copy and any filter
// derivation (e.g. hasFilters) stay per-route; this only renders the markup.
// `as="p"` renders `description` directly (no nested <p>); otherwise a
// description is wrapped in <p>. `children` (action link etc.) follows.
export function EmptyState({
  title,
  description,
  children,
  className = 'flex flex-col items-center gap-4 px-4 text-center',
  as = 'div',
  role,
}: {
  title?: ReactNode
  description?: ReactNode
  children?: ReactNode
  className?: string
  as?: 'div' | 'section' | 'p'
  role?: string
}) {
  const Tag = as
  return (
    <Tag className={className} role={role}>
      {title ? <h2 className="text-xl font-semibold">{title}</h2> : null}
      {description ? (as === 'p' ? description : <p>{description}</p>) : null}
      {children}
    </Tag>
  )
}
