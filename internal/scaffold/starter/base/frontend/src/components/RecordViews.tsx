import { useState, type ReactNode } from 'react'

type RecordSummary = {
  href: string
  name: string
  context: string | string[]
  value: string
  voided?: boolean
  onClick?: React.MouseEventHandler<HTMLAnchorElement>
  selection?: ReactNode
  actions?: ReactNode
}

function RecordContext({ context }: Pick<RecordSummary, 'context'>) {
  const text = Array.isArray(context) ? context.filter(Boolean).join(' · ') : context
  return text ? <span className="block text-sm text-muted-foreground">{text}</span> : null
}

export function RecordViews({ locale, records, children }: {
  locale: string
  records: RecordSummary[]
  children: ReactNode
}) {
  const [expanded, setExpanded] = useState(false)
  const es = locale === 'es'
  return (
    <>
      <div className="md:hidden">
        <button type="button" aria-pressed={expanded} onClick={() => setExpanded(!expanded)}
          className="min-h-11 text-sm font-medium underline underline-offset-4">
          {expanded ? (es ? 'Volver a lista compacta' : 'Back to compact list')
            : (es ? 'Tabla completa' : 'Full table')}
        </button>
        {!expanded && <ul className="divide-y divide-border border-y border-border">
          {records.map(record => (
            <li key={record.href} className="flex items-start odd:bg-muted">
              {record.selection && <label className="flex min-h-11 min-w-11 cursor-pointer items-center justify-center">{record.selection}</label>}
              <a href={record.href} onClick={record.onClick} className="flex min-w-0 flex-1 flex-wrap items-baseline justify-between gap-x-3 gap-y-1 px-2 py-3 hover:bg-accent">
                <span className="min-w-0 flex-auto basis-32 wrap-anywhere">
                  <strong className="block font-semibold">{record.name}</strong>
                  <RecordContext context={record.context} />
                </span>
                <span className={'ml-auto max-w-full wrap-anywhere text-right text-sm font-semibold tabular-nums ' + (record.voided ? 'line-through' : '')}>{record.value}</span>
              </a>
              {record.actions}
            </li>
          ))}
        </ul>}
      </div>
      <div className={expanded ? 'min-w-0' : 'hidden min-w-0 md:block'}>{children}</div>
    </>
  )
}
