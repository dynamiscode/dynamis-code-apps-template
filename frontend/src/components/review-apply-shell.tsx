import { useEffect, useRef, type ReactNode } from 'react'
import { Button } from './ui/button'
import { CsrfHidden } from '../lib/app-form'
import { headingSectionClass } from '../lib/table-classes'

export type ReviewApplyShellProps = {
  /** id referenced by aria-labelledby; also the heading id. */
  titleId: string
  title: ReactNode
  /** Truthy value focuses the section when it changes (focus-on-enter). */
  focusSignal: string | boolean
  /** Optional alert rendered after children, before the confirm form (e.g. stale/unavailable). */
  staleAlert?: ReactNode
  children?: ReactNode
  csrfToken: string | null | undefined
  /** Extra hidden inputs between the CSRF input and the reviewToken input. */
  hiddenInputs?: ReactNode
  reviewToken: string
  onReviewTokenChange: (value: string) => void
  onSubmit: () => void
  submitting?: boolean
  formClassName?: string
  /** When set, cancel+confirm are wrapped in a div with this class; otherwise rendered directly in the form. */
  buttonsClassName?: string
  cancelLabel: ReactNode
  onCancel: () => void
  cancelDisabled?: boolean
  /** Form-local submit control (e.g. a form's SubmitButton), preserving its busy wiring. */
  confirm: ReactNode
}

export function ReviewApplyShell({
  titleId,
  title,
  focusSignal,
  staleAlert,
  children,
  csrfToken,
  hiddenInputs,
  reviewToken,
  onReviewTokenChange,
  onSubmit,
  submitting,
  formClassName,
  buttonsClassName,
  cancelLabel,
  onCancel,
  cancelDisabled,
  confirm,
}: ReviewApplyShellProps) {
  const reviewRef = useRef<HTMLElement>(null)

  useEffect(() => {
    if (focusSignal) reviewRef.current?.focus()
  }, [focusSignal])

  const buttons = (
    <>
      <Button
        type="button"
        variant="outline" className="min-h-11"
        disabled={cancelDisabled}
        onClick={onCancel}
      >
        {cancelLabel}
      </Button>
      {confirm}
    </>
  )

  return (
    <section ref={reviewRef} tabIndex={-1} aria-labelledby={titleId} className="outline-none">
      <h2 id={titleId} className={headingSectionClass}>{title}</h2>
      {children}
      {staleAlert}
      <form method="post" onSubmit={(event) => { event.preventDefault(); onSubmit() }} aria-busy={submitting} className={formClassName}>
        <CsrfHidden token={csrfToken} />
        {hiddenInputs}
        <input type="hidden" name="reviewToken" value={reviewToken} onChange={(event) => onReviewTokenChange(event.target.value)} />
        {buttonsClassName ? <div className={buttonsClassName}>{buttons}</div> : buttons}
      </form>
    </section>
  )
}
