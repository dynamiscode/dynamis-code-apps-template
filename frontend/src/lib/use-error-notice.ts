import { useCallback, useEffect, useRef, useState } from 'react'

export function useErrorNotice(initial?: { error?: string | null; notice?: string | null }) {
  const [error, setError] = useState<string | null>(initial?.error ?? null)
  const [notice, setNotice] = useState<string | null>(initial?.notice ?? null)
  const errorRef = useRef<HTMLDivElement>(null)
  const noticeRef = useRef<HTMLDivElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (notice) noticeRef.current?.focus() }, [notice])
  const clear = useCallback(() => { setError(null); setNotice(null) }, [])
  return { error, notice, setError, setNotice, clear, errorRef, noticeRef }
}
