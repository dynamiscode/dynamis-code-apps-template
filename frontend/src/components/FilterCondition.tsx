import type { ReactNode } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Select } from './ui/select'

type FilterOption<K extends string = string> = { value: K; label: string; disabled?: boolean }
type FilterValue = {
  name: string
} & (
  | { kind: 'input'; type?: 'text' | 'number' | 'date'; min?: number; step?: number; value: string; onChange: (value: string) => void }
  | { kind: 'input'; type?: 'text' | 'number' | 'date'; min?: number; step?: number; defaultValue: string; value?: never; onChange?: never }
  | { kind: 'select'; value: string; onChange: (value: string) => void; options: readonly FilterOption[] }
)

export function FilterConditionEditor<K extends string>({ field, fields, onFieldChange, operator, value, labels, onRemove }: {
  field: K
  fields: readonly FilterOption<K>[]
  onFieldChange: (field: K) => void
  operator: string
  value: FilterValue
  labels: { field: string; operator: string; value: string; remove: string }
  onRemove: () => void
}) {
  const fieldLabel = fields.find((option) => option.value === field)?.label ?? field
  return (
    <FilterCondition
      field={<div className="flex min-w-0 flex-col gap-1 text-sm">{labels.field}
        <Select aria-label={labels.field} className="min-h-11 w-full" value={field} items={[...fields]} onValueChange={(selected) => {
          const next = fields.find((option) => option.value === selected && !option.disabled)
          if (next) onFieldChange(next.value)
        }} />
      </div>}
      operator={<span className="min-h-11 content-center text-sm" aria-label={labels.operator}>{operator}</span>}
      value={<div className="flex min-w-0 flex-col gap-1 text-sm">{labels.value}
        {value.kind === 'select' ? (
          <Select aria-label={`${fieldLabel}: ${labels.value}`} name={value.name} className="min-h-11 w-full" value={value.value} items={[...value.options]} onValueChange={(selected) => value.onChange(selected ?? '')} />
        ) : (
          <Input aria-label={`${fieldLabel}: ${labels.value}`} name={value.name} type={value.type ?? 'text'} min={value.min} step={value.step} value={value.value} defaultValue={'defaultValue' in value ? value.defaultValue : undefined} onChange={value.onChange ? (event) => value.onChange?.(event.target.value) : undefined} className="min-h-11 w-full" />
        )}
      </div>}
      onRemove={onRemove}
      removeLabel={labels.remove}
    />
  )
}

export function FilterCondition({ field, operator, value, onRemove, removeLabel }: {
  field: ReactNode
  operator: ReactNode
  value: ReactNode
  onRemove?: () => void
  removeLabel?: string
}) {
  return (
    <div className="grid min-w-0 gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,0.8fr)_minmax(0,1fr)_auto] sm:items-end">
      <div className="min-w-0">{field}</div>
      <div className="min-w-0">{operator}</div>
      <div className="min-w-0">{value}</div>
      {onRemove ? <Button type="button" variant="outline" className="min-h-11" onClick={onRemove} aria-label={removeLabel}><Trash2 size={16} aria-hidden="true" /></Button> : null}
    </div>
  )
}

export function FilterAddCondition({ label, onClick }: { label: string; onClick: () => void }) {
  return <Button type="button" variant="outline" className="min-h-11 w-fit" onClick={onClick}><Plus size={16} aria-hidden="true" />{label}</Button>
}

export function FilterActions({ applyLabel, cancelLabel, onCancel, clearLabel, onClear }: {
  applyLabel: string
  cancelLabel: string
  onCancel: () => void
  clearLabel?: string
  onClear?: () => void
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-4">
      {onClear ? <Button type="button" variant="outline" className="min-h-11" onClick={onClear}>{clearLabel}</Button> : <span />}
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" className="min-h-11" onClick={onCancel}>{cancelLabel}</Button>
        <Button type="submit" className="min-h-11">{applyLabel}</Button>
      </div>
    </div>
  )
}
