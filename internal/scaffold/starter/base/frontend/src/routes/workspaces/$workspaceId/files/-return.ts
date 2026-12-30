import type { MouseEvent } from 'react'

export function returnToFiles(event: MouseEvent<HTMLAnchorElement>) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
  if (history.state?.filesFrom !== event.currentTarget.pathname) return
  event.preventDefault()
  history.back()
}
