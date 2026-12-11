import { useId, type ReactNode } from 'react'
import { Dialog, DialogBackdrop, DialogContent, DialogDescription, DialogTitle } from '@ui-sdk/react/dialog'
import { Button, Input, Label, Select } from './atoms'
import { buttonVariants } from './button'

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
      <Select id={`pattern-filter-${id}`} value={filterValue} onChange={event => onFilterChange(event.currentTarget.value)}>
        {filterOptions.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
      </Select>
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
  return <Dialog open={open} onOpenChange={onOpenChange} closeOnOutsidePress={false}>
    <DialogBackdrop className="fixed inset-0 z-40 bg-black/45" />
    <DialogContent className="composed-dialog__box fixed left-1/2 top-1/2 z-50 -translate-x-1/2 -translate-y-1/2 p-6">
      <DialogTitle>{title}</DialogTitle>
      <DialogDescription>{description}</DialogDescription>
      <div className="mt-6 flex justify-end gap-3">
        <Button variant="secondary" autoFocus onClick={() => onOpenChange(false)}>{cancelLabel}</Button>
        <Button onClick={() => { onConfirm(); onOpenChange(false) }}>{confirmLabel}</Button>
      </div>
    </DialogContent>
  </Dialog>
}

type ActionMenuItem = { label: string; onSelect: () => void }

export function ActionMenu({ label = 'Actions', items }: { label?: string; items: ActionMenuItem[] }) {
  return <details className="composed-menu">
    <summary className={buttonVariants({ variant: 'outline', className: 'atom-button atom-button--secondary' })}>{label}</summary>
    <ul className="composed-menu__items m-0 list-none">
      {items.map(item => <li key={item.label}><button type="button" onClick={event => {
        const details = event.currentTarget.closest('details')
        details?.removeAttribute('open')
        details?.querySelector('summary')?.focus()
        item.onSelect()
      }}>{item.label}</button></li>)}
    </ul>
  </details>
}

export function Toast({ message, onDismiss }: { message: string; onDismiss: () => void }) {
  return <div className="composed-toast" role="status" aria-live="polite" aria-atomic="true">
    <div className="composed-toast__alert flex items-center gap-2 rounded-sm p-3">
      <span>{message}</span>
      <Button variant="quiet" aria-label="Dismiss notification" onClick={onDismiss}>Dismiss</Button>
    </div>
  </div>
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
  return <nav className="composed-pagination" aria-label="Example record pages">
    <span>Page {page} of {pageCount}</span>
    <div className="composed-pagination__controls flex gap-1" aria-label="Pagination controls">
      <Button variant="secondary" aria-label="Previous page" disabled={page <= 1} onClick={() => onPageChange(page - 1)}>Previous</Button>
      <Button variant="secondary" aria-current="page">{page}</Button>
      <Button variant="secondary" aria-label="Next page" disabled={page >= pageCount} onClick={() => onPageChange(page + 1)}>Next</Button>
    </div>
  </nav>
}

export function FormActionBar({ children }: { children: ReactNode }) {
  return <div className="composed-form-action-bar">{children}</div>
}
