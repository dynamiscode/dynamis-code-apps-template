import { useEffect, useRef, type ReactNode, type RefObject } from 'react'
import { headingPageClass } from './table-classes'

// DC-A6: terminal "unavailable" screens. Default rendering is the dominant
// centered-card form (outer shell + section + inner stack + heading + text);
// oauth's bare form omits section/inner via sectionClassName={null}. Focus
// variants: autoFocus (oauth), focusOnMount (self-focused heading), or a
// caller-owned headingRef (managed-invitations/$token, shared focus effect).
// Links stay caller-supplied children so each site's <p>/<Link> markup is
// unchanged.
export function StatePage({
  headingId,
  title,
  text,
  textClassName = 'mt-2',
  textAlert = false,
  sectionClassName = 'rounded-2xl bg-background shadow-xl',
  innerClassName = 'flex flex-col gap-2 p-6 sm:p-8',
  headingClassName = headingPageClass,
  headingTabIndex,
  headingRef,
  autoFocus = false,
  focusOnMount = false,
  children,
}: {
  headingId?: string
  title: string
  text: string
  textClassName?: string
  textAlert?: boolean
  sectionClassName?: string | null
  innerClassName?: string
  headingClassName?: string
  headingTabIndex?: number
  headingRef?: RefObject<HTMLHeadingElement | null>
  autoFocus?: boolean
  focusOnMount?: boolean
  children?: ReactNode
}) {
  const ownRef = useRef<HTMLHeadingElement>(null)
  const ref = headingRef ?? (focusOnMount ? ownRef : undefined)

  useEffect(() => {
    if (focusOnMount && !headingRef) ownRef.current?.focus()
  }, [focusOnMount, headingRef])

  const heading = (
    <h1
      id={headingId}
      ref={ref}
      tabIndex={headingTabIndex}
      autoFocus={autoFocus || undefined}
      className={headingClassName}
    >
      {title}
    </h1>
  )
  const body = (
    <>
      {heading}
      <p role={textAlert ? 'alert' : undefined} className={textClassName}>
        {text}
      </p>
      {children}
    </>
  )

  if (sectionClassName === null) {
    return <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">{body}</div>
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby={headingId} className={sectionClassName}>
        <div className={innerClassName}>{body}</div>
      </section>
    </div>
  )
}
