import {
  columnFilteringFeature,
  globalFilteringFeature,
  rowPaginationFeature,
  rowSortingFeature,
  tableFeatures,
  useTable,
  type ColumnDef,
  type ColumnFilter,
  type ColumnPinningState,
  type ColumnSizingState,
  type PaginationState,
  type Row,
  type RowData,
  type RowSelectionState,
  type SortingState,
  type TableFeatures,
  type TableOptions,
  type Updater,
  type ValidateFeatureSlots,
} from '@tanstack/react-table'

// Manual/server mode (TABLE-02 pilot): feature state only, no client row
// models. Go returns one page + total; these tables never sort/filter/page
// the rows they are given. Module-scope features are plain descriptors (no
// window access), so SSR import is safe. Shared by members/clients/files;
// per-list search encodings (seeders + sync-back handlers) stay per-file.
// Routes needing extra features (row selection, pinning/sizing/resizing)
// pass their own `tableFeatures({...})` via `features`; the seeded core
// state/handlers below stay shared.
const serverTableFeatures = tableFeatures({
  rowSortingFeature,
  rowPaginationFeature,
  columnFilteringFeature,
  globalFilteringFeature,
})
export type ServerTableFeatures = typeof serverTableFeatures

export function resolveUpdater<T>(updater: Updater<T>, previous: T): T {
  return typeof updater === 'function' ? (updater as (old: T) => T)(previous) : updater
}
export function useServerTable<
  TData extends RowData,
  TFeatures extends TableFeatures = ServerTableFeatures,
>(args: {
  features?: TFeatures & ValidateFeatureSlots<TFeatures>
  columns: ColumnDef<TFeatures, TData>[]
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
  // Optional slices for routes registering the matching extra feature.
  // Omit both seed and handler to leave the slice feature-owned (e.g.
  // columnResizing, which transactions never seeds externally).
  rowSelection?: RowSelectionState
  onRowSelectionChange?: (next: RowSelectionState) => void
  columnPinning?: ColumnPinningState
  onColumnPinningChange?: (next: ColumnPinningState) => void
  columnSizing?: ColumnSizingState
  onColumnSizingChange?: (next: ColumnSizingState) => void
  getRowId?: (originalRow: TData, index: number) => string
  enableRowSelection?: boolean | ((row: Row<TFeatures, TData>) => boolean)
}) {
  // One cast at the seam: conditional extra-feature slices/handlers are
  // checked against the caller's args above, but TableState<TFeatures>
  // cannot express "only when seeded" for a generic TFeatures.
  return useTable({
    features: args.features ?? (serverTableFeatures as unknown as TFeatures & ValidateFeatureSlots<TFeatures>),
    columns: args.columns,
    data: args.data,
    rowCount: args.rowCount,
    manualSorting: true,
    manualFiltering: true,
    manualPagination: true,
    ...(args.getRowId ? { getRowId: args.getRowId } : null),
    ...(args.enableRowSelection !== undefined ? { enableRowSelection: args.enableRowSelection } : null),
    state: {
      sorting: args.sorting,
      columnFilters: args.columnFilters,
      globalFilter: args.globalFilter,
      pagination: args.pagination,
      ...(args.rowSelection !== undefined ? { rowSelection: args.rowSelection } : null),
      ...(args.columnPinning !== undefined ? { columnPinning: args.columnPinning } : null),
      ...(args.columnSizing !== undefined ? { columnSizing: args.columnSizing } : null),
    },
    onSortingChange: (updater: Updater<SortingState>) => args.onSortingChange(resolveUpdater(updater, args.sorting)),
    onColumnFiltersChange: (updater: Updater<ColumnFilter[]>) => args.onColumnFiltersChange(resolveUpdater(updater, args.columnFilters)),
    onGlobalFilterChange: (updater: Updater<string | undefined>) => args.onGlobalFilterChange(resolveUpdater(updater, args.globalFilter)),
    onPaginationChange: (updater: Updater<PaginationState>) => args.onPaginationChange(resolveUpdater(updater, args.pagination)),
    ...(args.onRowSelectionChange
      ? {
          onRowSelectionChange: (updater: Updater<RowSelectionState>) =>
            args.onRowSelectionChange!(resolveUpdater(updater, args.rowSelection ?? {})),
        }
      : null),
    ...(args.onColumnPinningChange
      ? {
          onColumnPinningChange: (updater: Updater<ColumnPinningState>) =>
            args.onColumnPinningChange!(resolveUpdater(updater, args.columnPinning ?? { start: [], end: [] })),
        }
      : null),
    ...(args.onColumnSizingChange
      ? {
          onColumnSizingChange: (updater: Updater<ColumnSizingState>) =>
            args.onColumnSizingChange!(resolveUpdater(updater, args.columnSizing ?? {})),
        }
      : null),
  } as unknown as TableOptions<TFeatures, TData>)
}
