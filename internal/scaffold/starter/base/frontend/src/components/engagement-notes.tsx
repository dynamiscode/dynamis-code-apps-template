import { Textarea } from './ui/textarea'
import { useState } from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import type { Element, Root } from 'hast'
import { canAttemptVisual } from './notes-source'
import RichNotesEditor from './rich-notes-editor'

function rehypeNotesUnderline() {
  function visit(parent: Element) {
    const { children } = parent
    const openings: number[] = []
    for (let index = 0; index < children.length; index++) {
      const node = children[index]
      if (node.type === 'element') visit(node)
      if (node.type !== 'raw') continue
      // Convert paired, attribute-free markers only; leave other raw HTML escaped.
      if (/^<u\s*>$/i.test(node.value)) {
        openings.push(index)
      } else if (/^<\/u\s*>$/i.test(node.value)) {
        const start = openings.pop()
        if (start === undefined) continue
        const underline: Element = { type: 'element', tagName: 'u', properties: {}, children: children.slice(start + 1, index) }
        children.splice(start, index - start + 1, underline)
        index = start
      }
    }
  }
  return (root: Root) => {
    for (const child of root.children) if (child.type === 'element') visit(child)
  }
}

export function EngagementNotesDisplay({ notes }: { notes: string }) {
  return <div className="break-words"><Markdown remarkPlugins={[remarkGfm]} rehypePlugins={[rehypeNotesUnderline]}>{notes}</Markdown></div>
}

export function EngagementNotesInput({ initial, label, spanish }: { initial: string; label: string; spanish: boolean }) {
  const [notes, setNotes] = useState(initial)
  const [sourceOnly, setSourceOnly] = useState(() => !canAttemptVisual(initial))
  const [unsupported, setUnsupported] = useState(sourceOnly)
  // Carrier: RichNotesEditor's textarea is unnamed, so this named textarea
  // stays mounted (hidden in visual mode) as the submit-time FormData source.
  const labels = {
    checkingFormatting: spanish ? 'Comprobando el formato…' : 'Checking formatting…',
    formatting: spanish ? 'Formato' : 'Formatting',
    undo: spanish ? 'Deshacer' : 'Undo',
    redo: spanish ? 'Rehacer' : 'Redo',
    bold: spanish ? 'Negrita' : 'Bold',
    italic: spanish ? 'Cursiva' : 'Italic',
    underline: spanish ? 'Subrayado' : 'Underline',
    bulletedList: spanish ? 'Lista con viñetas' : 'Bulleted list',
    numberedList: spanish ? 'Lista numerada' : 'Numbered list',
    checkList: spanish ? 'Lista de verificación' : 'Check list',
    lists: spanish ? 'Listas' : 'Lists',
    visualEditing: spanish ? 'Edición visual' : 'Visual editing',
    unsupported: spanish ? 'Este Markdown contiene contenido que no se puede conservar visualmente. Sigue editándolo en modo de código fuente.' : 'This Markdown contains content that cannot be preserved visually. Continue editing it in source mode.',
    source: spanish ? 'Código fuente' : 'Source',
  }
  return <div>
    {sourceOnly && <>
      <fieldset disabled aria-label={labels.formatting}>
        <button type="button">{labels.undo}</button><button type="button">{labels.redo}</button><button type="button">{labels.bold}</button><button type="button">{labels.italic}</button><button type="button">{labels.underline}</button><button type="button">{labels.lists}</button>
      </fieldset>
      <button type="button" onClick={() => { if (canAttemptVisual(notes)) { setUnsupported(false); setSourceOnly(false) } else setUnsupported(true) }}>{labels.visualEditing}</button>
      {unsupported && <p role="status">{labels.unsupported}</p>}
    </>}
    <label>{label}<Textarea name="notes" value={notes} maxLength={5000} onChange={(event) => setNotes(event.target.value)} hidden={!sourceOnly} className="[&[hidden]]:hidden" /></label>
    {!sourceOnly && <RichNotesEditor initial={notes} label={label} labels={labels} onChange={setNotes} onSource={() => { setUnsupported(false); setSourceOnly(true) }} onUnsupported={() => { setUnsupported(true); setSourceOnly(true) }} />}
  </div>
}
