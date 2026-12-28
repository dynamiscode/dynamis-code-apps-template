import { NATIVE_FIELD_CLASS } from '../lib/app-form'
import { useState } from 'react'
import { useLocale } from '../lib/locale'
import { ResponsiveRow, ResponsiveTable } from './ResponsiveTable'

export const REPORT_FILTERS = 'grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-4 2xl:grid-cols-5 [&_label]:min-w-0'

export function ReportDates({ period, start, end, error }: {
  period: string
  start: string
  end: string
  error?: string
}) {
  const locale = useLocale()
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const [custom, setCustom] = useState(period === 'custom')
  return <>
    <label>{t('Period', 'Período')} <select className={NATIVE_FIELD_CLASS} name="period" defaultValue={period} onChange={event => setCustom(event.target.value === 'custom')}><option value="day">{t('Day', 'Día')}</option><option value="seven">{t('Trailing seven days', 'Últimos siete días')}</option><option value="fifteen">{t('Trailing fifteen days', 'Últimos quince días')}</option><option value="month">{t('Month to date', 'Mes hasta la fecha')}</option><option value="custom">{t('Custom range', 'Intervalo personalizado')}</option></select></label>
    <label hidden={!custom}>{t('Start date', 'Fecha inicial')}
      <input className={NATIVE_FIELD_CLASS} type="date" name="start" disabled={!custom} required={custom} defaultValue={start} aria-describedby={error} />
    </label>
    <label>{t('End date', 'Fecha final')}
      <input className={NATIVE_FIELD_CLASS} type="date" name="end" defaultValue={end} aria-describedby={error} />
    </label>
  </>
}

export function ReportTable({ name, columns, rows }: {
  name: string
  columns: { key: string; label: string }[]
  rows: { key: string; label: string; amount: string; anchor?: string; total: boolean }[]
}) {
  const spanish = useLocale() === 'es'
  return <ResponsiveTable name={name} columns={columns}>
    {rows.map(({ key, label, amount, anchor, total }) =>
      <ResponsiveRow key={key} columns={columns} rowHeader="label" numeric={['amount']} cells={{
        label: total ? <strong>{label}</strong> : label,
        amount: <span className={total ? 'font-bold tabular-nums' : 'tabular-nums'}>{amount}</span>,
        sources: anchor
          ? <a className="inline-block px-2 py-2 underline" href={`#${anchor}`}>{spanish ? 'Ver orígenes' : 'View sources'}<span className="sr-only"> {label}</span></a>
          : (spanish ? 'Ninguno' : 'None'),
      }} />
    )}
  </ResponsiveTable>
}
