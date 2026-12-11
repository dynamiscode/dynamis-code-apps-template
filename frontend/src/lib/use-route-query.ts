import { useSuspenseQuery, type QueryKey, type UseSuspenseQueryOptions } from '@tanstack/react-query'

// DC-A3/A4: route read over the same options the loader prefetched via
// queryClient.query (mandatory, awaited). Hydration-safe: the SSR
// dehydrated entry / client-nav loader await resolve at commit; any cold
// suspend is covered by pendingComponent inside the shell. A nullish
// query result or a refetch returning 'signed-out' keeps the
// loader-provided view (the loader itself redirects signed-out, so it
// cannot arrive from it); every other status passes through unchanged.
// The return type excludes 'signed-out' for the same reason: adopting
// loaders throw on it, so their loader view never carries it.
export function useRouteQuery<TQueryFnData, TError, TData, TQueryKey extends QueryKey>(
  options: UseSuspenseQueryOptions<TQueryFnData, TError, TData, TQueryKey>,
  loaderData: TData,
): Exclude<TData, { status: 'signed-out' }> {
  const { data: queryData } = useSuspenseQuery(options)
  const fallback =
    !queryData ||
    (typeof queryData === 'object' && 'status' in queryData && queryData.status === 'signed-out')
  return (fallback ? loaderData : queryData) as Exclude<TData, { status: 'signed-out' }>
}
