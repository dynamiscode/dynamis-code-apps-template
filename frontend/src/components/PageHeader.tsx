import type { ReactNode } from 'react'
import { headingPageClass } from '../lib/table-classes'

type PageHeaderProps = {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  toolbar?: ReactNode
  stats?: ReactNode
}

// §2.3/§2.19 page header: page-title, muted
// description capped at 65ch, actions right-aligned on the same row;
// the row wraps on narrow screens.
export function PageHeader({ title, description, actions, toolbar, stats }: PageHeaderProps) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
      <div className="flex min-w-0 flex-col gap-2">
        <h1 className={`${headingPageClass} wrap-anywhere`}>{title}</h1>
        {description ? (
          <p className="max-w-(--max-width-content) text-sm text-muted-foreground">{description}</p>
        ) : null}
      </div>
      {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
      {toolbar ? <div className="min-w-0 basis-full">{toolbar}</div> : null}
      {stats ? <div className="w-full basis-full">{stats}</div> : null}
    </header>
  )
}
