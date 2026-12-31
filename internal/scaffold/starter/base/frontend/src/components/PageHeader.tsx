import type { ReactNode } from 'react'
import { eyebrowClass, headingPageClass } from '../lib/table-classes'

type PageHeaderProps = {
  title: ReactNode
  description?: ReactNode
  eyebrow?: ReactNode
  actions?: ReactNode
  toolbar?: ReactNode
  stats?: ReactNode
}

// §2.3/§2.19 page header: eyebrow micro-label, page-title, muted
// description capped at 65ch, actions right-aligned on the same row;
// the row wraps on narrow screens.
export function PageHeader({ title, description, eyebrow, actions, toolbar, stats }: PageHeaderProps) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-4">
      <div className="flex min-w-0 flex-col gap-2">
        {eyebrow ? <p className={eyebrowClass}>{eyebrow}</p> : null}
        <h1 className={`${headingPageClass} wrap-anywhere`}>{title}</h1>
        {description ? (
          <p className="max-w-[65ch] text-sm text-muted-foreground">{description}</p>
        ) : null}
      </div>
      {actions ? <div className="ml-auto flex flex-wrap items-center gap-2">{actions}</div> : null}
      {toolbar ? <div className="min-w-0 basis-full">{toolbar}</div> : null}
      {stats ? <div className="w-full basis-full">{stats}</div> : null}
    </header>
  )
}
