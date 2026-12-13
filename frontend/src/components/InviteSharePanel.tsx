import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Check, Copy } from 'lucide-react'
import { Button } from './ui/button'
import { Input } from './ui/input'

export type InviteSharePendingItem = {
  id: string
  label: ReactNode
  meta?: ReactNode
}

type InviteSharePanelProps = {
  link: string
  linkLabel: string
  copyLabel: string
  copiedLabel: string
  inputId?: string
  pendingItems?: readonly InviteSharePendingItem[]
  pendingLabel?: string
  emptyLabel?: string
  children?: ReactNode
}

// Copy-link + pending-list pattern shared by invitation/share flows.
// Clipboard first; on failure/unavailability, select all text in the
// read-only input (and try the legacy copy command) so the user can
// still copy manually. Landing a new link resets the copied state.
export function InviteSharePanel({
  link,
  linkLabel,
  copyLabel,
  copiedLabel,
  inputId = 'invite-share-link',
  pendingItems,
  pendingLabel,
  emptyLabel,
  children,
}: InviteSharePanelProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const timerRef = useRef<number | undefined>(undefined)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    setCopied(false)
    clearTimeout(timerRef.current)
  }, [link])

  useEffect(() => () => {
    clearTimeout(timerRef.current)
  }, [])

  async function onCopy() {
    let ok = false
    try {
      if (typeof navigator !== 'undefined' && navigator.clipboard) {
        await navigator.clipboard.writeText(link)
        ok = true
      }
    } catch {
      ok = false
    }
    if (!ok) {
      const input = inputRef.current
      if (input) {
        input.focus()
        input.select()
        input.setSelectionRange?.(0, input.value.length)
        try {
          ok = document.execCommand('copy')
        } catch {
          ok = false
        }
      }
    }
    if (!ok) return
    setCopied(true)
    clearTimeout(timerRef.current)
    timerRef.current = window.setTimeout(() => setCopied(false), 2000)
  }

  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={inputId} role="status">{linkLabel}</label>
      <div className="flex flex-wrap gap-2">
        <Input
          id={inputId}
          ref={inputRef}
          type="text"
          readOnly
          value={link}
          aria-label={linkLabel}
          className="min-h-11 w-full max-w-xl"
        />
        <Button type="button" variant="outline" className="min-h-11" onClick={() => void onCopy()}>
          {copied ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
          {copied ? copiedLabel : copyLabel}
        </Button>
      </div>
      {children}
      {pendingItems ? (
        <div className="flex flex-col gap-2">
          {pendingLabel ? <p className="font-medium">{pendingLabel}</p> : null}
          {pendingItems.length > 0 ? (
            <ul className="flex flex-col gap-1">
              {pendingItems.map((item) => (
                <li key={item.id} className="flex flex-wrap gap-x-2">
                  <span>{item.label}</span>
                  {item.meta ? <span className="text-muted-foreground">{item.meta}</span> : null}
                </li>
              ))}
            </ul>
          ) : emptyLabel ? (
            <p className="text-muted-foreground">{emptyLabel}</p>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}
