import { useState, type ReactNode } from 'react'
import { useLocale } from '../lib/locale'
import './responsive-table.css'

type Columns = readonly { key: string; label: string }[]

export function ResponsiveTable({ name, columns, children, footer }: {
  name: string
  columns: Columns
  children: ReactNode
  footer?: ReactNode
}) {
  const [compare, setCompare] = useState(false)
  const spanish = useLocale() === 'es'
  const label = spanish ? 'Comparar en tabla' : 'Compare in table'
  return <div className="responsive-table">
    <button type="button" aria-pressed={compare} aria-label={`${label}: ${name}`}
      className="min-h-11 text-sm underline underline-offset-4 aria-pressed:decoration-2 aria-pressed:text-primary" onClick={() => setCompare(!compare)}>
      {label}
    </button>
    <div className="overflow-x-auto" tabIndex={compare ? 0 : undefined}>
      <table role="table" aria-label={name} className="w-full text-left" data-stack={!compare}>
        <thead role="rowgroup"><tr role="row">{columns.map(column =>
          <th role="columnheader" scope="col" key={column.key}>{column.label}</th>)}</tr></thead>
        <tbody role="rowgroup">{children}</tbody>
        {footer}
      </table>
    </div>
  </div>
}

export function ResponsiveRow({ id, columns, cells, rowHeader, numeric = [] }: {
  id?: string
  columns: Columns
  cells: Record<string, ReactNode>
  rowHeader: string
  numeric?: string[]
}) {
  return <tr id={id} role="row">{columns.map(({ key, label }) => key === rowHeader
    ? <th role="rowheader" scope="row" key={key}>{cells[key]}</th>
    : <td role="cell" key={key} className={numeric.includes(key) ? 'text-right tabular-nums' : undefined}>
        <span aria-hidden="true" className="hidden text-left text-sm">{label}</span>
        <div>{cells[key]}</div>
      </td>)}</tr>
}
