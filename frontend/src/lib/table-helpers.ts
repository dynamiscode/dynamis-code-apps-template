import type { SortingState } from '@tanstack/react-table'
import { useEffect } from 'react'

export type SortingSearch = {
  sort?: string | undefined
  order?: string | undefined
  direction?: string | undefined
}

export type SortingFromSearchOptions = {
  /** Search param carrying asc/desc. Default 'order' (clients/transactions);
   *  engagements uses 'direction'. */
  orderKey?: 'order' | 'direction'
  /** Transactions: Go order "asc" = ASC, anything else (incl. absent) = DESC. */
  descUnlessAsc?: boolean
  /** Files: sort value itself carries the '-' desc prefix. */
  prefixed?: boolean
  /** Prefixed mode fallback when `sort` is absent (files: '-created_at'). */
  defaultSort?: string
  /** Prefixed mode: id seeded (desc) when the parsed id is not in keys. */
  fallbackId?: string
}

export function sortingFromSearch(
  search: SortingSearch,
  keys?: readonly string[],
  options: SortingFromSearchOptions = {},
): SortingState {
  if (options.prefixed) {
    const raw = search.sort ?? options.defaultSort
    if (raw === undefined) return []
    const desc = raw.startsWith('-')
    const id = desc ? raw.slice(1) : raw
    if (!keys || keys.includes(id)) return [{ id, desc }]
    return options.fallbackId ? [{ id: options.fallbackId, desc: true }] : []
  }
  // No sort param = Go default order, which is no sort field — never a fake
  // column. Unknown sort also seeds empty.
  if (!search.sort || (keys && !keys.includes(search.sort))) return []
  const order = search[options.orderKey ?? 'order']
  const desc = options.descUnlessAsc ? order !== 'asc' : order === 'desc'
  return [{ id: search.sort, desc }]
}

export function pageCount(total: number, limit: number): number {
  return limit > 0 ? Math.max(1, Math.ceil(total / limit)) : 1
}

export function pageRecoveryHref(path: string, search: string, page: number | undefined, total: number, limit: number): string | undefined {
  const lastPage = pageCount(total, limit)
  if ((page ?? 1) <= lastPage) return undefined
  const params = new URLSearchParams(search)
  if (lastPage === 1) params.delete('page')
  else params.set('page', String(lastPage))
  const query = params.toString()
  return query ? `${path}?${query}` : path
}

export function usePageRecovery(page: number | undefined, total: number | undefined, limit: number | undefined): void {
  useEffect(() => {
    if (total === undefined || limit === undefined) return
    const href = pageRecoveryHref(window.location.pathname, window.location.search, page, total, limit)
    if (href) window.location.replace(`${href}${window.location.hash}`)
  }, [page, total, limit])
}
