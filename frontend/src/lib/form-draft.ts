import { useEffect, useEffectEvent, useLayoutEffect, useState } from 'react'

// Session-scoped draft preservation for plain string-field forms (P25):
// values persist in sessionStorage so a typed entry survives a session
// expiry + re-login round trip in the same tab. Keys are caller-scoped
// (user + workspace) so a different account on the same tab never
// inherits the previous user's draft. Mirrors the invitations form
// pattern without its pre-hydration capture (these forms are fully
// controlled, so a post-mount restore cannot mismatch hydration).
export function readStringDraft(key: string): Record<string, string> | null {
  try {
    const raw = sessionStorage.getItem(key)
    if (!raw) return null
    const parsed: unknown = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null
    const draft: Record<string, string> = {}
    for (const [name, value] of Object.entries(parsed)) {
      if (typeof value === 'string') draft[name] = value
    }
    return draft
  } catch {
    return null
  }
}

export function clearStringDraft(key: string): void {
  try {
    sessionStorage.removeItem(key)
  } catch {
    // Storage may be unavailable; the form stays usable.
  }
}

// Restores any stored draft once per storageKey (returns true when a
// non-empty draft was applied), then mirrors later value changes back
// to storage, removing the draft once every field is empty again.
export function useFormDraft<Field extends string>({ storageKey, values, form }: {
  storageKey: string | null
  values: Record<Field, string>
  form: { reset(): void; setFieldValue(name: Field, value: string): void }
}): boolean {
  const [restored, setRestored] = useState(false)
  const [readyKey, setReadyKey] = useState<string | null>(null)
  const restore = useEffectEvent((key: string | null) => {
    const draft = key ? readStringDraft(key) : null
    form.reset()
    let applied = false
    for (const name in values) {
      const value = draft?.[name]
      if (!value) continue
      form.setFieldValue(name, value)
      applied = true
    }
    setRestored(applied)
  })

  // Replace every field before paint, including when the next scope has no storage.
  useLayoutEffect(() => {
    restore(storageKey)
    setReadyKey(storageKey)
  }, [storageKey])

  useEffect(() => {
    if (!storageKey || readyKey !== storageKey) return
    try {
      if (Object.values(values).some((value) => value !== '')) {
        sessionStorage.setItem(storageKey, JSON.stringify(values))
      } else {
        sessionStorage.removeItem(storageKey)
        setRestored(false)
      }
    } catch {
      // Storage may be unavailable; the form stays usable.
    }
  }, [storageKey, readyKey, values])

  return restored
}
