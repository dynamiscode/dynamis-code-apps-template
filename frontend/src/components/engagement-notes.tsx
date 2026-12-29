import { useState } from 'react'
import Markdown from 'react-markdown'
import rehypeHighlight from 'rehype-highlight'
import remarkGfm from 'remark-gfm'
import type { Element, Root } from 'hast'
import { canAttemptVisual } from './notes-source'
import RichNotesEditor from './rich-notes-editor'
import { useAppForm } from '../lib/app-form'

export type EngagementNotesLabels = {
  formatting: string
  undo: string
  redo: string
  bold: string
  italic: string
  underline: string
  bulletedList: string
  numberedList: string
  checkList: string
  lists: string
  visualEditing: string
  unsupported: string
  loadingEditor: string
  checkingFormatting: string
  source: string
}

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
  return <div className="break-words [&_pre]:overflow-x-auto [&_pre]:rounded-md [&_pre]:bg-muted [&_pre]:p-3 [&_.hljs-keyword]:text-primary [&_.hljs-built_in]:text-primary [&_.hljs-title]:text-primary [&_.hljs-string]:text-secondary [&_.hljs-regexp]:text-secondary [&_.hljs-comment]:text-foreground/60 [&_.hljs-comment]:italic"><Markdown remarkPlugins={[remarkGfm]} rehypePlugins={[rehypeNotesUnderline, rehypeHighlight]}>{notes}</Markdown></div>
}

export function EngagementNotesInput({ initial, label, labels }: { initial: string; label: string; labels: EngagementNotesLabels }) {
  const [notes, setNotes] = useState(initial)
  const [sourceOnly, setSourceOnly] = useState(() => !canAttemptVisual(initial))
  const [unsupported, setUnsupported] = useState(sourceOnly)
  // Carrier: RichNotesEditor's textarea is unnamed, so this named textarea
  // stays mounted (hidden in visual mode) as the submit-time FormData source.
  // Internal form only backs TextareaField; the surrounding page form still
  // reads the textarea DOM value (name="notes") at submit.
  const form = useAppForm({ defaultValues: { notes: initial }, onSubmit: async () => {} })
  const onRichChange = (value: string) => { setNotes(value); form.setFieldValue('notes', value) }
  return <div>
    {sourceOnly && <>
      <fieldset disabled aria-label={labels.formatting}>
        <button type="button">{labels.undo}</button><button type="button">{labels.redo}</button><button type="button">{labels.bold}</button><button type="button">{labels.italic}</button><button type="button">{labels.underline}</button><button type="button">{labels.lists}</button>
      </fieldset>
      <button type="button" onClick={() => { if (canAttemptVisual(notes)) { setUnsupported(false); setSourceOnly(false) } else setUnsupported(true) }}>{labels.visualEditing}</button>
      {unsupported && <p role="status">{labels.unsupported}</p>}
    </>}
    <form.AppField name="notes">
      {(field) => <field.TextareaField label={label} labelClassName="" name="notes" maxLength={5000} hidden={!sourceOnly} onInput={(event) => setNotes(event.currentTarget.value)} />}
    </form.AppField>
    {!sourceOnly && <RichNotesEditor initial={notes} label={label} labels={labels} onChange={onRichChange} onSource={() => { setUnsupported(false); setSourceOnly(true) }} onUnsupported={() => { setUnsupported(true); setSourceOnly(true) }} />}
  </div>
}
