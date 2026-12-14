import { useEffect, useId, useRef, type ReactNode } from 'react'
import { Pagination as PaginationPrimitive, PaginationItem, PaginationLink, PaginationList, PaginationNext, PaginationPrevious } from '@ui-sdk/react/pagination'
import { Button, Input, Label } from './atoms'
import { Select } from './select'
import { AlertDialog } from './alert-dialog'
import { buttonVariants } from './button'
import { Menu } from './menu'
import { toaster } from './toast'

type FieldGroupProps = {
  legend: string
  description?: string
  children: ReactNode
}

export function FieldGroup({ legend, description, children }: FieldGroupProps) {
  const descriptionId = useId()
  return <fieldset className="composed-field-group" aria-describedby={description ? descriptionId : undefined}>
    <legend className="composed-field-group__legend">{legend}</legend>
    {description && <p id={descriptionId} className="composed-field-group__description">{description}</p>}
    <div className="composed-field-group__fields">{children}</div>
  </fieldset>
}

type PageHeadingProps = {
  title: string
  description?: string
  actions?: ReactNode
}

export function PageHeading({ title, description, actions }: PageHeadingProps) {
  return <div className="composed-page-heading">
    <div><h1>{title}</h1>{description && <p>{description}</p>}</div>
    {actions && <div className="composed-page-heading__actions">{actions}</div>}
  </div>
}

type SearchFilterOption = { value: string; label: string }

type SearchFilterBarProps = {
  query: string
  searchLabel: string
  onQueryChange: (query: string) => void
  filterLabel: string
  filterValue: string
  filterOptions: SearchFilterOption[]
  onFilterChange: (value: string) => void
}

export function SearchFilterBar({ query, searchLabel, onQueryChange, filterLabel, filterValue, filterOptions, onFilterChange }: SearchFilterBarProps) {
  const id = useId()
  return <div className="composed-search-filter" role="search">
    <div className="atom-field">
      <Label htmlFor={`pattern-search-${id}`}>{searchLabel}</Label>
      <Input id={`pattern-search-${id}`} type="search" value={query} onChange={event => onQueryChange(event.currentTarget.value)} />
    </div>
    <div className="atom-field">
      <Label htmlFor={`pattern-filter-${id}`}>{filterLabel}</Label>
      <Select id={`pattern-filter-${id}`} value={filterValue} onValueChange={next => onFilterChange(typeof next === 'string' ? next : '')} items={filterOptions} />
    </div>
  </div>
}

type ConfirmationDialogProps = {
  open: boolean
  title: string
  description: string
  confirmLabel: string
  cancelLabel?: string
  onConfirm: () => void
  onOpenChange: (open: boolean) => void
}

export function ConfirmationDialog({ open, title, description, confirmLabel, cancelLabel = 'Cancel', onConfirm, onOpenChange }: ConfirmationDialogProps) {
  return <AlertDialog open={open} title={title} description={description} confirmLabel={confirmLabel} cancelLabel={cancelLabel} onConfirm={onConfirm} onOpenChange={onOpenChange} />
}

type ActionMenuItem = { label: string; onSelect: () => void }

export function ActionMenu({ label = 'Actions', items }: { label?: string; items: ActionMenuItem[] }) {
  // SDK-009 transform: same {label, items} API onto ui/menu.tsx (Menu, not
  // TriggerMenu). value reuses item.label, the old <li> key — labels stay
  // the unique key. SDK Menu owns arrow/typeahead/Esc/outside dismissal and
  // focus return to the trigger; the old manual details close is gone.
  // The outline trigger styling (was <summary>) passes through menu's
  // triggerClassName, merged last after its ghost/sm default.
  return <Menu
    trigger={label}
    triggerClassName={buttonVariants({ variant: 'outline', className: 'atom-button atom-button--secondary' })}
    items={items.map(item => ({ value: item.label, label: item.label, onSelect: item.onSelect }))}
  />
}

// Fires into ui/toast.tsx's toaster on mount (ToastHost renders it in the
// root); unmount dismisses it. onDismiss forwards every close reason.
export function Toast({ message, onDismiss }: { message: string; onDismiss: () => void }) {
  const dismissRef = useRef(onDismiss)
  useEffect(() => {
    dismissRef.current = onDismiss
  })
  const toastId = useId().replaceAll(':', '')
  useEffect(() => {
    let unmounted = false
    const id = toaster({
      id: toastId,
      title: message,
      cancel: { label: 'Dismiss' },
      onDismiss: () => {
        if (!unmounted) dismissRef.current()
      },
    })
    return () => {
      unmounted = true
      toaster.dismiss(id)
    }
    // Mount-only, like the old presentational contract's lifetime.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [toastId])
  return null
}

export function EmptyState({ title, description, action }: { title: string; description: string; action?: ReactNode }) {
  return <div className="composed-empty-state" role="status">
    <h3>{title}</h3>
    <p>{description}</p>
    {action}
  </div>
}

type DataColumn<T> = { key: string; header: string; render: (row: T) => ReactNode }

type ResponsiveDataViewProps<T> = {
  caption: string
  rows: T[]
  columns: DataColumn<T>[]
  rowKey: (row: T) => string
  cardTitle: (row: T) => ReactNode
  cardDetails: (row: T) => ReactNode
}

export function ResponsiveDataView<T>({ caption, rows, columns, rowKey, cardTitle, cardDetails }: ResponsiveDataViewProps<T>) {
  return <>
    <div className="composed-data-table">
      <table className="w-full text-left text-sm [&_td]:border-t [&_td]:border-border [&_td]:p-3 [&_th]:p-3">
        <caption>{caption}</caption>
        <thead><tr>{columns.map(column => <th key={column.key} scope="col">{column.header}</th>)}</tr></thead>
        <tbody>{rows.map(row => <tr key={rowKey(row)}>{columns.map(column => <td key={column.key}>{column.render(row)}</td>)}</tr>)}</tbody>
      </table>
    </div>
    <ul className="composed-data-cards" aria-label={`${caption}, card view`}>
      {rows.map(row => <li className="composed-data-card" key={rowKey(row)}>
        <h3>{cardTitle(row)}</h3>
        <dl>{cardDetails(row)}</dl>
      </li>)}
    </ul>
  </>
}

export function Pagination({ page, pageCount, onPageChange }: { page: number; pageCount: number; onPageChange: (page: number) => void }) {
  const stepClass = (disabled = false) =>
    buttonVariants({ variant: 'secondary', className: `atom-button atom-button--secondary${disabled ? ' cursor-not-allowed opacity-50 saturate-50' : ''}` })
  return <PaginationPrimitive aria-label="Example record pages" className="composed-pagination" page={page} pageCount={pageCount} onPageChange={nextPage => onPageChange(nextPage)}>
    <span>Page {page} of {pageCount}</span>
    <div className="composed-pagination__controls flex gap-1" aria-label="Pagination controls">
      <PaginationList className="m-0 flex gap-1 p-0">
        <PaginationItem>
          <PaginationPrevious aria-label="Previous page" className={state => stepClass(state.disabled)}>Previous</PaginationPrevious>
        </PaginationItem>
        <PaginationItem>
          <PaginationLink page={page} className={stepClass()} />
        </PaginationItem>
        <PaginationItem>
          <PaginationNext aria-label="Next page" className={state => stepClass(state.disabled)}>Next</PaginationNext>
        </PaginationItem>
      </PaginationList>
    </div>
  </PaginationPrimitive>
}

export function FormActionBar({ children }: { children: ReactNode }) {
  return <div className="composed-form-action-bar">{children}</div>
}
