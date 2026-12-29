import type { ReactNode } from 'react'
import type { LucideIcon } from 'lucide-react'

// P1 chart primitives: dependency-free inline SVG, token colors only.
// Series are never color-alone: every bar/point carries a visible text
// label + value, and the SVG is aria-hidden with an sr-only text summary.
export type ChartTone = 'primary' | 'success' | 'warning' | 'muted'

// `success-content`/`warning-content` are the darkened series variants of
// the success/warning tokens (the raw fills are ~76-82% lightness and
// fail 3:1 as graphics on card); `primary` and `muted-foreground` pass
// 3:1 against card in every theme.
const toneFill: Record<ChartTone, string> = {
  primary: 'fill-primary',
  success: 'fill-success-content',
  warning: 'fill-warning-content',
  muted: 'fill-muted-foreground',
}
const toneStroke: Record<ChartTone, string> = {
  primary: 'stroke-primary',
  success: 'stroke-success-content',
  warning: 'stroke-warning-content',
  muted: 'stroke-muted-foreground',
}
const toneText: Record<ChartTone, string> = {
  primary: 'text-primary',
  success: 'text-success-content',
  warning: 'text-warning-content',
  muted: 'text-muted-foreground',
}
const toneSwatch: Record<ChartTone, string> = {
  primary: 'bg-primary',
  success: 'bg-success-content',
  warning: 'bg-warning-content',
  muted: 'bg-muted-foreground',
}


type StatCardProps = {
  inline?: boolean
  label: ReactNode
  /** null/undefined renders the empty state instead of a value. */
  value?: ReactNode
  detail?: ReactNode
  icon?: LucideIcon
  tone?: ChartTone
  /** Optional trend line; empty/all-zero handled by Sparkline. */
  sparkline?: readonly number[]
  sparklineLabel?: string
  emptyLabel?: ReactNode
  className?: string
}

// Big-number stat (§2.19): muted label, tabular value, muted detail.
// No-data shows "—" + emptyLabel, never a fabricated 0.
export function StatCard({
  inline, label, value, detail, icon: Icon, tone = 'primary', sparkline, sparklineLabel, emptyLabel, className = '',
}: StatCardProps) {
  const empty = value === null || value === undefined || value === ''
  if (inline && !empty && !detail && !sparkline) {
    return <p className="inline-flex items-baseline gap-2 text-sm text-muted-foreground">
      {label}<strong className="font-semibold tabular-nums text-foreground">{value}</strong>
    </p>
  }
  return (
    <div className={`min-w-0 py-1 wrap-anywhere ${toneText[tone]} ${className}`}>
      <p className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
        {Icon ? <Icon size={18} aria-hidden className="shrink-0" /> : null}
        {label}
      </p>
      {empty ? (
        <>
          <p aria-hidden className="mt-1 text-xl leading-tight font-semibold tracking-tight text-foreground tabular-nums">—</p>
          {emptyLabel ? <p className="mt-1 text-sm text-muted-foreground">{emptyLabel}</p> : null}
        </>
      ) : (
        <>
          <p className="mt-1 text-xl leading-tight font-semibold tracking-tight text-foreground tabular-nums">{value}</p>
          {detail ? <p className="mt-1 text-sm text-muted-foreground">{detail}</p> : null}
        </>
      )}
      {sparkline ? (
        <Sparkline data={sparkline} label={sparklineLabel ?? (typeof label === 'string' ? label : '')} tone={tone} emptyLabel={emptyLabel} formatValue={(v) => String(v)} />
      ) : null}
    </div>
  )
}

type SparklineProps = {
  data: readonly number[]
  /** Accessible name, e.g. "Entries per month". Read with the values by AT. */
  label: string
  tone?: ChartTone
  width?: number
  height?: number
  emptyLabel?: ReactNode
  formatValue?: (value: number) => string
}

// Keep gaps at missing readings so the line only connects consecutive samples.
export function Sparkline({ data, label, tone = 'primary', width = 120, height = 32, emptyLabel, formatValue = String }: SparklineProps) {
  const values = data.filter(Number.isFinite)
  if (!values.length) {
    return <p className="text-sm text-muted-foreground">{emptyLabel ?? null}</p>
  }
  const pad = 2
  const min = Math.min(0, ...values)
  const max = Math.max(0, ...values)
  const x = (i: number) => data.length === 1 ? width / 2 : pad + (i * (width - pad * 2)) / (data.length - 1)
  const y = (v: number) => max === min ? height / 2 : pad + ((max - v) / (max - min)) * (height - pad * 2)
  const path = data.map((v, i) => {
    if (!Number.isFinite(v)) return ''
    return `${Number.isFinite(data[i - 1]) ? 'L' : 'M'}${x(i)},${y(v)}`
  }).join(' ')
  const summary = `${label}: ${values.map(formatValue).join(', ')}`
  return (
    <span className="inline-block">
      <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} aria-hidden focusable="false" className="block">
        {values.length > 1 ? <path d={path} fill="none" strokeWidth={2} className={toneStroke[tone]} /> : null}
        {data.map((v, i) => Number.isFinite(v) ? (
          <rect key={i} x={x(i) - pad} y={y(v) - pad} width={4} height={4} className={toneFill[tone]} />
        ) : null)}
      </svg>
      <span className="sr-only">{summary}</span>
    </span>
  )
}

export type BarDatum = { label: string; value: number; tone?: ChartTone }

type BarSeriesProps = {
  data: readonly BarDatum[]
  /** Accessible summary prefix; each datum is also listed visibly. */
  label: string
  emptyLabel?: ReactNode
  formatValue?: (value: number) => string
  height?: number
  /** Legend names per tone, localized by the caller (EN+ES). */
  toneLabels?: Partial<Record<ChartTone, string>>
}

// Vertical bars with a value above and category label below every bar
// (never color-alone); a legend appears only when tones differ.
export function BarSeries({ data, label, emptyLabel, formatValue = String, height = 120, toneLabels }: BarSeriesProps) {
  const rows = data
    .filter((d) => Number.isFinite(d.value))
    .map((d) => ({ ...d, value: Math.max(0, d.value) }))
  if (rows.length === 0) {
    return <p className="text-sm text-muted-foreground">{emptyLabel ?? null}</p>
  }
  const max = Math.max(...rows.map((r) => r.value), 0)
  const tones = [...new Set(rows.map((r) => r.tone ?? 'primary'))]
  const summary = `${label}: ${rows.map((r) => `${r.label} ${formatValue(r.value)}`).join(', ')}`
  // SVG coordinate space: 1 unit per bar slot (min 24), bar area excludes
  // the value-label row on top and category-label row below.
  const slot = 32
  const width = rows.length * slot
  const plotH = height - 36
  const baseline = 18 + plotH
  return (
    <figure className="m-0">
      <svg viewBox={`0 0 ${width} ${height}`} className="block w-full max-w-(--max-width-chart)" role="img" aria-label={summary} preserveAspectRatio="xMidYMid meet">
        {rows.map((r, i) => {
          const h = max > 0 ? (r.value / max) * plotH : 0
          const cx = i * slot + slot / 2
          const bw = Math.min(20, slot - 12)
          const tone = r.tone ?? 'primary'
          return (
            <g key={i}>
              <title>{`${r.label}: ${formatValue(r.value)}`}</title>
              {h > 0 ? (
                <rect x={cx - bw / 2} y={baseline - h} width={bw} height={h} rx={2} className={toneFill[tone]} />
              ) : (
                <line x1={cx - bw / 2} x2={cx + bw / 2} y1={baseline} y2={baseline} strokeWidth={2} className={toneStroke.muted} />
              )}
              <text x={cx} y={baseline - h - 4} textAnchor="middle" fontSize={11} className="fill-foreground font-medium tabular-nums">
                {formatValue(r.value)}
              </text>
              <text x={cx} y={height - 2} textAnchor="middle" fontSize={11} className="fill-muted-foreground">
                {r.label}
              </text>
            </g>
          )
        })}
        <line x1={0} x2={width} y1={baseline} y2={baseline} strokeWidth={1} className="stroke-border-strong" />
      </svg>
      <span className="sr-only">{summary}</span>
      {tones.length > 1 ? (
        <ul className="mt-2 flex flex-wrap gap-4 text-sm text-muted-foreground" aria-label={label}>
          {tones.map((tone) => (
            <li key={tone} className="flex items-center gap-2">
              <span aria-hidden className={`inline-block size-3 rounded-sm ${toneSwatch[tone]}`} />
              {toneLabels?.[tone] ?? tone}
            </li>
          ))}
        </ul>
      ) : null}
    </figure>
  )
}
