import type { ReactNode } from 'react'
import { eventName } from '../lib/event-names'

export function EventName({ code, locale, visibleAction }: { code: string; locale: 'en' | 'es'; visibleAction?: string }) {
  const name = eventName(code, locale)
  if (name && code === visibleAction) return name
  return <>{name}<code className={name ? 'block font-normal text-muted-foreground' : undefined}>{code}</code></>
}

export const eventTableClass = 'wrap-anywhere [&_td]:align-top @max-3xl:block @max-3xl:[&_thead]:sr-only @max-3xl:[&_tbody]:block @max-3xl:[&_tbody_tr]:flex @max-3xl:[&_tbody_tr]:flex-col @max-3xl:[&_tbody_tr]:py-3 @max-3xl:[&_td]:py-1!'

export function EventCell({ field, label, children }: { field: string; label: ReactNode; children: ReactNode }) {
  const emphasis = field === 'event' ? '@max-3xl:order-first font-semibold'
    : field === 'status' || field === 'outcome' ? '@max-3xl:-order-2 font-medium'
    : field === 'time' || field === 'created' ? '@max-3xl:-order-1'
    : field === 'attempts' || field === 'httpStatus' ? '@3xl:text-right tabular-nums'
    : ''

  return (
    <td className={emphasis}>
      <span aria-hidden="true" className="hidden @max-3xl:inline text-muted-foreground">{label}: </span>
      {children}
    </td>
  )
}
