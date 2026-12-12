import { lazy, Suspense, useState } from 'react'
import { useHydrated } from '@tanstack/react-router'
import { createClientOnlyFn } from '@tanstack/react-start'
import Markdown from 'react-markdown'
import rehypeHighlight from 'rehype-highlight'
import remarkGfm from 'remark-gfm'
import { canAttemptVisual } from './notes-source'
import { useAppForm } from '../lib/app-form'

export type EngagementNotesLabels = {
  formatting: string
  undo: string
  redo: string
  bold: string
  italic: string
  underline: string
  lists: string
  visualEditing: string
  unsupported: string
  loadingEditor: string
  checkingFormatting: string
  source: string
}

const loadRichNotesEditor = createClientOnlyFn(() => import('./rich-notes-editor'))
const RichNotesEditor = lazy(loadRichNotesEditor)

export function EngagementNotesDisplay({ notes }: { notes: string }) {
  return <div className="break-words [&_pre]:overflow-x-auto [&_pre]:rounded-md [&_pre]:bg-muted [&_pre]:p-3 [&_.hljs-keyword]:text-primary [&_.hljs-built_in]:text-primary [&_.hljs-title]:text-primary [&_.hljs-string]:text-secondary [&_.hljs-regexp]:text-secondary [&_.hljs-comment]:text-foreground/60 [&_.hljs-comment]:italic"><Markdown remarkPlugins={[remarkGfm]} rehypePlugins={[rehypeHighlight]}>{notes}</Markdown></div>
}

export function EngagementNotesInput({ initial, label, labels }: { initial: string; label: string; labels: EngagementNotesLabels }) {
  const [notes, setNotes] = useState(initial)
  const hydrated = useHydrated()
  const [sourceOnly, setSourceOnly] = useState(() => !canAttemptVisual(initial))
  const [unsupported, setUnsupported] = useState(sourceOnly)
  // Internal form only backs TextareaField; the surrounding page form still
  // reads the textarea DOM value (name="notes") at submit.
  const form = useAppForm({ defaultValues: { notes: initial }, onSubmit: async () => {} })
  const onRichChange = (value: string) => { setNotes(value); form.setFieldValue('notes', value) }
  return <div>
    {hydrated && sourceOnly && <>
      <fieldset disabled aria-label={labels.formatting}>
        <button type="button">{labels.undo}</button><button type="button">{labels.redo}</button><button type="button">{labels.bold}</button><button type="button">{labels.italic}</button><button type="button">{labels.underline}</button><button type="button">{labels.lists}</button>
      </fieldset>
      <button type="button" onClick={() => { if (canAttemptVisual(notes)) { setUnsupported(false); setSourceOnly(false) } else setUnsupported(true) }}>{labels.visualEditing}</button>
      {unsupported && <p role="status">{labels.unsupported}</p>}
    </>}
    <form.AppField name="notes">
      {(field) => <field.TextareaField label={label} labelClassName="" name="notes" maxLength={5000} hidden={hydrated && !sourceOnly} onInput={(event) => setNotes(event.currentTarget.value)} />}
    </form.AppField>
    {hydrated && !sourceOnly && <Suspense fallback={<p>{labels.loadingEditor}</p>}><RichNotesEditor initial={notes} label={label} labels={labels} onChange={onRichChange} onSource={() => { setUnsupported(false); setSourceOnly(true) }} onUnsupported={() => { setUnsupported(true); setSourceOnly(true) }} /></Suspense>}
  </div>
}
