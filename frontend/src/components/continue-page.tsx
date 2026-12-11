import { Link } from '@tanstack/react-router'
import { loginReturnTo } from '../lib/auth-redirects'
import { StatePage } from '../lib/state-page'
import { buttonVariants } from './ui/button'

// DC-A8: shared skeleton for the two continuation pages
// (invitations/continue, managed-invitations/continue). Bodies and label
// dicts stay per route; this owns only the unavailable screen, the shared
// accept/decline outcome states, and refusal-code resolution.

export function ContinueUnavailable({
  headingId,
  title,
  text,
  homeLabel,
  homeClassName = buttonVariants({ variant: 'outline', size: 'sm' }),
}: {
  headingId: string
  title: string
  text: string
  homeLabel: string
  homeClassName?: string
}) {
  return (
    <StatePage headingId={headingId} title={title} text={text}>
      <p className="mt-4">
        <Link className={homeClassName} to="/">
          {homeLabel}
        </Link>
      </p>
    </StatePage>
  )
}

export type ContinueSharedOutcome =
  | { outcome: 'signed-out' }
  | { outcome: 'unavailable' }
  | { outcome: 'refused'; code: string; detail: string | undefined }

export type ContinueOutcome<Success> = Success | ContinueSharedOutcome

// Shared accept/decline outcome handling. Signed-out keeps the hard
// navigation to login (401 policy); the per-route success and refusal
// effects stay with the caller.
export function handleContinueOutcome<Success extends { outcome: 'accepted' | 'declined' }>(
  result: ContinueOutcome<Success>,
  handlers: {
    onSuccess: (result: Success) => void
    returnTo: string
    onUnavailable: () => void
    onRefused: (code: string, detail: string | undefined) => void
  },
): void {
  switch (result.outcome) {
    case 'signed-out':
      window.location.href = loginReturnTo(handlers.returnTo)
      return
    case 'unavailable':
      handlers.onUnavailable()
      return
    case 'refused':
      handlers.onRefused(result.code, result.detail)
      return
    default:
      handlers.onSuccess(result as Success)
      return
  }
}

// Resolve a refusal code to its label via the route's code -> label-key
// map, falling back to `fallbackKey` (default the accept failure copy).
// The allowance message interpolates the created/of counts from detail.
export function refusalMessage(
  labels: Record<string, string>,
  code: string,
  detail: string | undefined,
  labelKeyByCode: Record<string, string>,
  fallbackKey = 'acceptFailed',
): string {
  const key = labelKeyByCode[code] ?? fallbackKey
  const message = labels[key]
  if (key !== 'allowanceReached') return message
  const match = detail?.match(/created (\d+) of (\d+)/)
  return message
    .replace('{count}', match?.[1] ?? '')
    .replace('{limit}', match?.[2] ?? '')
}
