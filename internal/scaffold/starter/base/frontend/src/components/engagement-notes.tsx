import { lazy, Suspense, useEffect, useState } from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { requiresPlainSource } from './notes-source'

const RichNotesEditor = lazy(() => import('./rich-notes-editor'))

export function EngagementNotesDisplay({ notes }: { notes: string }) {
  return <div className="break-words"><Markdown remarkPlugins={[remarkGfm]}>{notes}</Markdown></div>
}

export function EngagementNotesInput({ initial, label, spanish }: { initial: string; label: string; spanish: boolean }) {
  const [notes, setNotes] = useState(initial)
  const [hydrated, setHydrated] = useState(false)
  const [sourceOnly, setSourceOnly] = useState(() => requiresPlainSource(initial))
  useEffect(() => { setHydrated(true) }, [])
  return <div>
    <label>{label}<textarea className="textarea" name="notes" value={notes} maxLength={5000} onChange={(event) => setNotes(event.target.value)} hidden={hydrated && !sourceOnly} /></label>
    {hydrated && sourceOnly && <p role="status">{spanish ? 'Este Markdown contiene contenido que puede no conservarse visualmente. Edítalo en modo de código fuente.' : 'This Markdown contains content that may not be preserved visually. Edit it in source mode.'}</p>}
    {hydrated && !sourceOnly && <Suspense fallback={<p>{spanish ? 'Cargando editor…' : 'Loading editor…'}</p>}><RichNotesEditor initial={notes} label={label} spanish={spanish} onChange={(value, source) => { setNotes(value); if (source && requiresPlainSource(value)) setSourceOnly(true) }} /></Suspense>}
  </div>
}
