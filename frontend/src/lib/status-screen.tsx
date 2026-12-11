import type { ReactNode } from 'react'

// DC-S4: settings denied screen. Callers resolve locale labels via
// useLocale() + their LABELS dict and pass strings; back/home links stay
// caller-supplied children so each site's typed <Link> markup is unchanged.
// alert={false} covers the minority denied variant rendered without
// role="alert" (e.g. webhooks/$webhookId/deliveries).
export function DeniedScreen({
  title,
  body,
  alert = true,
  children,
}: {
  title: string
  body: string
  alert?: boolean
  children?: ReactNode
}) {
  return (
    <main role={alert ? 'alert' : undefined}>
      <h1 className="text-2xl font-bold">{title}</h1>
      <p className="mt-2">{body}</p>
      {children}
    </main>
  )
}
