import { useState } from 'react'

// Scope to the list query so opening a detail keeps selection, but changing results clears it.
export function usePageSelection<Value extends boolean = boolean>(query: object) {
  const scope = JSON.stringify(query)
  const [previous, setPrevious] = useState(scope)
  const [selected, setSelected] = useState<Record<string, Value>>({})
  if (scope !== previous) {
    setPrevious(scope)
    setSelected({})
  }
  return [selected, setSelected] as const
}
