import type { ReactNode } from 'react'
import {
  Pagination,
  PaginationItem,
  PaginationList,
  PaginationNext,
  PaginationPrevious,
} from '@ui-sdk/react/pagination'
import { buttonVariants } from '../components/ui/button'

// Pagination nav shared by clients/files/actions. Per-site divergences stay
// explicit props: nav/link/disabled classNames differ per route, actions
// renders no disabled steps and no "page of" text (it pages on `hasMore`,
// not pageCount), and clients/files pass their page-size form as children.
// SDK Pagination sits behind this API: `getHref={hrefFor}` keeps plain
// anchors (no-JS safe), and `hasMore` mode maps to a synthetic pageCount
// (page + 1 when more exists, else page) so Next enables/disables exactly
// as before. The list is `contents` so prev/status/next/carried children
// stay direct flex items of the nav, as the hand-rolled markup had them.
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
  const sdkPageCount = hasMore !== undefined ? (hasMore ? page + 1 : page) : (pageCount ?? page)
  const stepClass = (disabled: boolean) =>
    buttonVariants({ variant: 'outline', className: disabled ? disabledClassName : linkClassName })
  return (
    <Pagination
      aria-label={navLabel}
      className={navClassName}
      page={page}
      pageCount={sdkPageCount}
      getHref={hrefFor}
    >
      <PaginationList className="contents">
        {page > 1 || showDisabled ? (
          <PaginationItem>
            <PaginationPrevious className={(state) => stepClass(state.disabled)}>
              {labels.previous}
            </PaginationPrevious>
          </PaginationItem>
        ) : null}
        {pageCount !== undefined && labels.pageOf !== undefined ? (
          <PaginationItem>
            <span role="status" className="text-sm">
              {labels.pageOf.replace('{page}', String(page)).replace('{pages}', String(pageCount))}
            </span>
          </PaginationItem>
        ) : labels.currentPage !== undefined ? (
          <PaginationItem>
            <span role="status" className="text-sm">{labels.currentPage.replace('{page}', String(page))}</span>
          </PaginationItem>
        ) : null}
        {hasNext || showDisabled ? (
          <PaginationItem>
            <PaginationNext className={(state) => stepClass(state.disabled)}>
              {labels.next}
            </PaginationNext>
          </PaginationItem>
        ) : null}
      </PaginationList>
      {children}
    </Pagination>
  )
}
