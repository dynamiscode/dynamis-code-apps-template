// Shared search-href core: merge overrides onto search, then serialize.
// Per-route serialization divergences (param order, elided defaults such as
// `page <= 1` or `match=all`, repeatable params) stay explicit: each route
// passes its own serializer, which receives the merged search and fills the
// params in its exact original order.

export type SearchParamsSerializer<S extends object> = (merged: S, params: URLSearchParams) => void

function defaultSerialize<S extends object>(merged: S, params: URLSearchParams): void {
  for (const [key, value] of Object.entries(merged)) {
    if (value === undefined || value === null || value === '') continue
    if (Array.isArray(value)) {
      for (const item of value) params.append(key, String(item))
    } else {
      params.set(key, String(value))
    }
  }
}

export function buildParams<S extends object>(
  search: S,
  overrides: Partial<S>,
  serialize?: SearchParamsSerializer<S>,
): URLSearchParams {
  const merged = { ...search, ...overrides }
  const params = new URLSearchParams()
  ;(serialize ?? defaultSerialize)(merged, params)
  return params
}

// Bare list URLs reapply the saved default view.
export function clearedListHref(path: string, params: URLSearchParams): string {
  return `${path}?${params.toString() || 'all=1'}`
}

export function buildHref<S extends object>(
  path: string,
  search: S,
  overrides: Partial<S>,
  serialize?: SearchParamsSerializer<S>,
): string {
  const query = buildParams(search, overrides, serialize).toString()
  return query ? `${path}?${query}` : path
}
