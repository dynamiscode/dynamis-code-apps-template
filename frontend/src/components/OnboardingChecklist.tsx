import { useEffect, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { Briefcase, ReceiptText, Users, X } from 'lucide-react'
import { Panel } from './ui/panel'

export type OnboardingChecklistLabels = {
  title: string
  description: string
  createClient: string
  createEngagement: string
  recordEntry: string
  progress: string
  dismiss: string
}

// P3: first-run card for an empty workspace (zero clients and zero
// engagements, decided by the caller from loader counts). Dismissal is a
// client-only enhancement in localStorage, per workspace: SSR renders the
// card, JS hides it once dismissed; without JS it simply stays visible.
export function OnboardingChecklist({
  workspaceId,
  labels,
}: {
  workspaceId: number
  labels: OnboardingChecklistLabels
}) {
  const storageKey = `onboarding-dismissed-${workspaceId}`
  const [dismissed, setDismissed] = useState(false)

  useEffect(() => {
    try {
      if (window.localStorage.getItem(storageKey)) setDismissed(true)
    } catch {
      // Storage unavailable (private mode): card stays, dismissal is a no-op.
    }
  }, [storageKey])

  if (dismissed) return null

  const base = `/workspaces/${workspaceId}`
  const steps = [
    { href: `${base}/clients/new`, label: labels.createClient, Icon: Users },
    { href: `${base}/engagements/new`, label: labels.createEngagement, Icon: Briefcase },
    { href: `${base}/transactions`, label: labels.recordEntry, Icon: ReceiptText },
  ]
  const done = 0

  return (
    <Panel className="relative gap-3" aria-labelledby="onboarding-title">
      <div className="flex items-start justify-between gap-4 pr-11">
        <div className="flex flex-col gap-1">
          <h2 id="onboarding-title" className="text-base font-semibold">
            {labels.title}
          </h2>
          <p className="text-sm text-muted-foreground">{labels.description}</p>
          <p className="text-sm tabular-nums text-muted-foreground">
            {labels.progress.replace('{done}', String(done)).replace('{total}', String(steps.length))}
          </p>
        </div>
      </div>
      <button
        type="button"
        className="absolute right-2 top-2 flex min-h-11 min-w-11 items-center justify-center rounded-md hover:bg-muted"
        aria-label={labels.dismiss}
        onClick={() => {
          try {
            window.localStorage.setItem(storageKey, '1')
          } catch {
            // Storage unavailable: hide for this view only.
          }
          setDismissed(true)
        }}
      >
        <X size={16} aria-hidden />
      </button>
      <ol className="flex flex-col gap-1">
        {steps.map(({ href, label, Icon }) => (
          <li key={href}>
            <Link
              to={href}
              className="flex min-h-11 items-center gap-2 rounded-md px-2 text-sm font-medium hover:bg-muted"
            >
              <Icon size={16} aria-hidden />
              {label}
            </Link>
          </li>
        ))}
      </ol>
    </Panel>
  )
}
