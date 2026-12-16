import type { ReactNode, Ref } from 'react'

// DC-S4: settings denied screen. Callers resolve locale labels via
// useLocale() + their LABELS dict and pass strings; back/home links stay
// caller-supplied children so each site's typed <Link> markup is unchanged.
// alert={false} covers the minority denied variant rendered without
// role="alert" (e.g. webhooks/$webhookId/deliveries). as="div" covers
// denied blocks nested in a page instead of a top-level screen;
// headingRef/tabIndex pass through to the h1 for caller-managed focus.
export function DeniedScreen({
  title,
  body,
  alert = true,
  as: Tag = 'main',
  headingRef,
  tabIndex,
  children,
}: {
  title: string
  body: string
  alert?: boolean
  as?: 'main' | 'div'
  headingRef?: Ref<HTMLHeadingElement>
  tabIndex?: number
  children?: ReactNode
}) {
  return (
    <Tag role={alert ? 'alert' : undefined}>
      <h1 ref={headingRef} tabIndex={tabIndex} className="text-2xl font-bold">{title}</h1>
      <p className="mt-2">{body}</p>
      {children}
    </Tag>
  )
}
