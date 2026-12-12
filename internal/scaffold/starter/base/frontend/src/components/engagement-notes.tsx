import { Textarea } from './ui/textarea'
import { lazy, Suspense, useEffect, useState } from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { canAttemptVisual } from './notes-source'

const RichNotesEditor = lazy(() => import('./rich-notes-editor'))

export function EngagementNotesDisplay({ notes }: { notes: string }) {
  return <div className="break-words"><Markdown remarkPlugins={[remarkGfm]}>{notes}</Markdown></div>
}

export function EngagementNotesInput({ initial, label, spanish }: { initial: string; label: string; spanish: boolean }) {
  const [notes, setNotes] = useState(initial)
  const [hydrated, setHydrated] = useState(false)
  const [sourceOnly, setSourceOnly] = useState(() => !canAttemptVisual(initial))
  const [unsupported, setUnsupported] = useState(sourceOnly)
  useEffect(() => { setHydrated(true) }, [])
  return <div>
    {hydrated && sourceOnly && <>
      <fieldset disabled aria-label={spanish ? 'Formato' : 'Formatting'}>
        <button type="button">{spanish ? 'Deshacer' : 'Undo'}</button><button type="button">{spanish ? 'Rehacer' : 'Redo'}</button><button type="button">{spanish ? 'Negrita' : 'Bold'}</button><button type="button">{spanish ? 'Cursiva' : 'Italic'}</button><button type="button">{spanish ? 'Subrayado' : 'Underline'}</button><button type="button">{spanish ? 'Listas' : 'Lists'}</button>
      </fieldset>
      <button type="button" onClick={() => { if (canAttemptVisual(notes)) { setUnsupported(false); setSourceOnly(false) } else setUnsupported(true) }}>{spanish ? 'Edición visual' : 'Visual editing'}</button>
      {unsupported && <p role="status">{spanish ? 'Este Markdown contiene contenido que no se puede conservar visualmente. Sigue editándolo en modo de código fuente.' : 'This Markdown contains content that cannot be preserved visually. Continue editing it in source mode.'}</p>}
    </>}
    <label>{label}<Textarea name="notes" value={notes} maxLength={5000} onChange={(event) => setNotes(event.target.value)} hidden={hydrated && !sourceOnly} className="[&[hidden]]:hidden" /></label>
    {hydrated && !sourceOnly && <Suspense fallback={<p>{spanish ? 'Cargando editor…' : 'Loading editor…'}</p>}><RichNotesEditor initial={notes} label={label} spanish={spanish} onChange={setNotes} onSource={() => { setUnsupported(false); setSourceOnly(true) }} onUnsupported={() => { setUnsupported(true); setSourceOnly(true) }} /></Suspense>}
  </div>
}
