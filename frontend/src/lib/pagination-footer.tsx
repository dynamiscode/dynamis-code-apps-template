import type { ReactNode } from 'react'
import { buttonVariants } from '../components/ui/button'

// Pagination nav shared by clients/files/actions. Per-site divergences stay
// explicit props: nav/link/disabled classNames differ per route, actions
// renders no disabled spans and no "page of" text (it pages on `hasMore`,
// not pageCount), and clients/files pass their page-size form as children.
export function PaginationFooter({
  page,
  pageCount,
  hasMore,
  hrefFor,
  labels,
  navLabel,
  navClassName = 'flex flex-wrap items-center gap-3',
  linkClassName = 'min-h-11',
  disabledClassName = 'min-h-11 pointer-events-none opacity-50',
  showDisabled = true,
  children,
}: {
  page: number
  pageCount?: number
  hasMore?: boolean
  hrefFor: (page: number) => string
  labels: { previous: string; next: string; pageOf?: string; currentPage?: string }
  navLabel: string
  navClassName?: string
  linkClassName?: string
  disabledClassName?: string
  showDisabled?: boolean
  children?: ReactNode
}) {
  const hasNext = hasMore ?? (pageCount !== undefined && page < pageCount)
  return (
    <nav className={navClassName} aria-label={navLabel}>
      {page > 1 ? (
        <a className={buttonVariants({ variant: 'outline', className: linkClassName })} href={hrefFor(page - 1)}>
          {labels.previous}
        </a>
      ) : showDisabled ? (
        <span className={buttonVariants({ variant: 'outline', className: disabledClassName })} aria-disabled="true">
          {labels.previous}
        </span>
      ) : null}
      {pageCount !== undefined && labels.pageOf !== undefined ? (
        <span role="status" className="text-sm">
          {labels.pageOf.replace('{page}', String(page)).replace('{pages}', String(pageCount))}
        </span>
      ) : labels.currentPage !== undefined ? (
        <span role="status" className="text-sm">{labels.currentPage.replace('{page}', String(page))}</span>
      ) : null}
      {hasNext ? (
        <a className={buttonVariants({ variant: 'outline', className: linkClassName })} href={hrefFor(page + 1)}>
          {labels.next}
        </a>
      ) : showDisabled ? (
        <span className={buttonVariants({ variant: 'outline', className: disabledClassName })} aria-disabled="true">
          {labels.next}
        </span>
      ) : null}
      {children}
    </nav>
  )
}
