import {
  columnFilteringFeature,
  globalFilteringFeature,
  rowPaginationFeature,
  rowSortingFeature,
  tableFeatures,
  useTable,
  type ColumnDef,
  type ColumnFilter,
  type PaginationState,
  type RowData,
  type SortingState,
  type Updater,
} from '@tanstack/react-table'

// Manual/server mode (TABLE-02 pilot): feature state only, no client row
// models. Go returns one page + total; these tables never sort/filter/page
// the rows they are given. Module-scope features are plain descriptors (no
// window access), so SSR import is safe. Shared by members/clients/files;
// per-list search encodings (seeders + sync-back handlers) stay per-file.
export const serverTableFeatures = tableFeatures({
  rowSortingFeature,
  rowPaginationFeature,
  columnFilteringFeature,
  globalFilteringFeature,
})
export type ServerTableFeatures = typeof serverTableFeatures

export function resolveUpdater<T>(updater: Updater<T>, previous: T): T {
  return typeof updater === 'function' ? (updater as (old: T) => T)(previous) : updater
}
export function useServerTable<TData extends RowData>(args: {
  columns: ColumnDef<ServerTableFeatures, TData>[]
  data: TData[]
  rowCount: number
  sorting: SortingState
  columnFilters: ColumnFilter[]
  globalFilter: string | undefined
  pagination: PaginationState
  onSortingChange: (next: SortingState) => void
  onColumnFiltersChange: (next: ColumnFilter[]) => void
  onGlobalFilterChange: (next: string | undefined) => void
  onPaginationChange: (next: PaginationState) => void
}) {
  return useTable({
    features: serverTableFeatures,
    columns: args.columns,
    data: args.data,
    rowCount: args.rowCount,
    manualSorting: true,
    manualFiltering: true,
    manualPagination: true,
    state: {
      sorting: args.sorting,
      columnFilters: args.columnFilters,
      globalFilter: args.globalFilter,
      pagination: args.pagination,
    },
    onSortingChange: (updater) => args.onSortingChange(resolveUpdater(updater, args.sorting)),
    onColumnFiltersChange: (updater) => args.onColumnFiltersChange(resolveUpdater(updater, args.columnFilters)),
    onGlobalFilterChange: (updater) => args.onGlobalFilterChange(resolveUpdater(updater, args.globalFilter)),
    onPaginationChange: (updater) => args.onPaginationChange(resolveUpdater(updater, args.pagination)),
  })
}
