import { useEffect, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { X } from 'lucide-react'
import { Panel } from './ui/panel'
import { Checkbox } from './ui/checkbox'
import { Progress } from './ui/progress'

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
    { href: `${base}/clients/new`, label: labels.createClient },
    { href: `${base}/engagements/new`, label: labels.createEngagement },
    { href: `${base}/transactions`, label: labels.recordEntry },
  ]
  const done = 0
  const progressText = labels.progress
    .replace('{done}', String(done))
    .replace('{total}', String(steps.length))

  return (
    <Panel className="relative gap-3" aria-labelledby="onboarding-title">
      <div className="flex items-start justify-between gap-4 pr-11">
        <div className="flex flex-col gap-1">
          <h2 id="onboarding-title" className="text-base font-semibold">
            {labels.title}
          </h2>
          <p className="text-sm text-muted-foreground">{labels.description}</p>
          <p className="text-sm tabular-nums text-muted-foreground">{progressText}</p>
          <Progress value={done} max={steps.length} aria-label={progressText} className="mt-1" />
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
        {steps.map(({ href, label }) => (
          <li key={href}>
            <Link
              to={href}
              className="flex min-h-11 items-center gap-2 rounded-md px-2 text-sm font-medium hover:bg-muted"
            >
              {/* Pending state only (card shows when nothing is created
                  yet): visual checkbox, the link keeps the accessible name
                  and the progress bar above carries the 0-of-N count. */}
              <Checkbox checked={false} disabled aria-hidden tabIndex={-1} />
              {label}
            </Link>
          </li>
        ))}
      </ol>
    </Panel>
  )
}
