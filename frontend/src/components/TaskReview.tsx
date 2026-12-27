import type { ReactNode } from 'react'
import { Button } from './ui/button'

type Detail = { label: string; value: ReactNode } | readonly [string, ReactNode]

export function ReviewDetails({ rows }: { rows: readonly Detail[] }) {
  if (!rows.length) return null
  return (
    <dl className="grid gap-3 break-words">
      {rows.map((row, index) => {
        const [label, value] = 'label' in row ? [row.label, row.value] : row
        return <div key={label + index}><dt className="font-medium">{label}</dt><dd>{value === '' || value == null ? '—' : value}</dd></div>
      })}
    </dl>
  )
}

type ReviewActionsProps = {
  busy: boolean
  confirmLabel: string
  editLabel: string
  onConfirm: () => void
  onEdit: () => void
  confirmValue?: string
  editValue?: string
}

export function ReviewActions({ busy, confirmLabel, editLabel, onConfirm, onEdit, confirmValue, editValue }: ReviewActionsProps) {
  return (
    <div className="flex flex-wrap gap-3" aria-busy={busy}>
      <Button type="button" value={confirmValue} disabled={busy} className="min-h-11 w-fit" onClick={onConfirm}>{confirmLabel}</Button>
      <Button type="button" value={editValue} disabled={busy} className="min-h-11 w-fit" variant="outline" onClick={onEdit}>{editLabel}</Button>
    </div>
  )
}
