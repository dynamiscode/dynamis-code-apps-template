import { useEffect, useRef, useState } from 'react'
import { Textarea } from './ui/textarea'
import { MAX_NOTES_LENGTH, canAttemptVisual, prefixNotesLines, wrapNotesSelection } from './notes-source'

type RichNotesLabels = {
  checkingFormatting: string
  formatting: string
  undo: string
  redo: string
  bold: string
  italic: string
  underline: string
  bulletedList: string
  numberedList: string
  checkList: string
  source: string
}

const MAX_LENGTH = MAX_NOTES_LENGTH

export default function RichNotesEditor({ initial, label, labels, onChange, onSource, onUnsupported }: {
  initial: string
  label: string
  labels: RichNotesLabels
  onChange: (value: string) => void
  onSource: () => void
  onUnsupported: () => void
}) {
  const initialValue = useRef(initial).current
  const textarea = useRef<HTMLTextAreaElement>(null)
  const pendingSelection = useRef<{ start: number; end: number } | null>(null)
  // Toolbar activation moves focus off the textarea (WebKit collapses its
  // selection to 0), so helpers read the last in-textarea selection instead.
  const lastSelection = useRef<{ start: number; end: number } | null>(null)
  const readSelection = () => {
    const el = textarea.current
    if (el && document.activeElement === el) return { start: el.selectionStart ?? value.length, end: el.selectionEnd ?? el.selectionStart ?? value.length }
    return lastSelection.current ?? { start: el?.selectionStart ?? value.length, end: el?.selectionEnd ?? value.length }
  }
  const valueRef = useRef(initialValue)
  const [value, setValue] = useState(initialValue)
  const [ready, setReady] = useState(false)
  const unsupported = useRef(onUnsupported)
  unsupported.current = onUnsupported
  const change = useRef(onChange)
  change.current = onChange

  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      if (!canAttemptVisual(initialValue)) { unsupported.current(); return }
      setReady(true)
    })
    return () => cancelAnimationFrame(frame)
  }, [initialValue])

  // Restore cursor after React re-renders the controlled textarea with helper output.
  useEffect(() => {
    const pending = pendingSelection.current
    if (!pending) return
    pendingSelection.current = null
    const el = textarea.current
    if (!el) return
    el.focus()
    el.setSelectionRange(Math.min(pending.start, el.value.length), Math.min(pending.end, el.value.length))
  }, [value])

  // Reject (never truncate) over-limit formatting results. Whole-value edits go
  // through execCommand('insertText') so one Undo reverts the formatting;
  // the [value] effect restores the cursor after React re-renders.
  const apply = (next: string, start: number, end: number) => {
    if (next.length > MAX_LENGTH) return
    pendingSelection.current = { start: Math.min(start, next.length), end: Math.min(end, next.length) }
    const el = textarea.current
    let inserted = false
    if (el && typeof document.execCommand === 'function') {
      el.focus()
      el.setSelectionRange(0, el.value.length)
      inserted = document.execCommand('insertText', false, next)
    }
    valueRef.current = next
    setValue(next)
    change.current(next)
    if (inserted && el) el.setSelectionRange(pendingSelection.current.start, pendingSelection.current.end)
  }

  const handleInput = (next: string) => {
    valueRef.current = next
    setValue(next)
    change.current(next)
  }

  const wrap = (left: string, right: string) => {
    const { start, end } = readSelection()
    const edit = wrapNotesSelection(value, start, end, left, right)
    if (edit) apply(edit.value, edit.start, edit.end)
  }

  const prefixLines = (kind: 'bullet' | 'numbered' | 'check') => {
    const { start, end } = readSelection()
    const edit = prefixNotesLines(value, start, end, kind)
    if (edit) apply(edit.value, edit.start, edit.end)
  }

  const nativeHistory = (command: 'undo' | 'redo') => {
    const el = textarea.current
    if (!el) return
    el.focus()
    if (typeof document.execCommand === 'function') document.execCommand(command)
    // execCommand mutates the DOM node; sync React state from it unless its input event already did.
    requestAnimationFrame(() => {
      const domValue = textarea.current?.value
      if (domValue !== undefined && domValue !== valueRef.current) handleInput(domValue)
    })
  }

  const toolbarButton = (text: string, onClick: () => void) => (
    <button key={text} type="button" aria-label={text} onClick={onClick}>{text}</button>
  )

  return <div role="group" aria-label={label}>
    {!ready && <p role="status">{labels.checkingFormatting}</p>}
    <div style={{ visibility: ready ? 'visible' : 'hidden' }} aria-hidden={!ready}>
      <fieldset aria-label={labels.formatting}>
        {toolbarButton(labels.undo, () => nativeHistory('undo'))}
        {toolbarButton(labels.redo, () => nativeHistory('redo'))}
        {toolbarButton(labels.bold, () => wrap('**', '**'))}
        {toolbarButton(labels.italic, () => wrap('*', '*'))}
        {toolbarButton(labels.underline, () => wrap('<u>', '</u>'))}
        {toolbarButton(labels.bulletedList, () => prefixLines('bullet'))}
        {toolbarButton(labels.numberedList, () => prefixLines('numbered'))}
        {toolbarButton(labels.checkList, () => prefixLines('check'))}
        <button type="button" onClick={onSource}>{labels.source}</button>
      </fieldset>
      <Textarea
        ref={textarea}
        aria-label={label}
        value={value}
        maxLength={MAX_LENGTH}
        onChange={(event) => handleInput(event.currentTarget.value)}
        onSelect={(event) => { lastSelection.current = { start: event.currentTarget.selectionStart ?? 0, end: event.currentTarget.selectionEnd ?? 0 } }}
      />
    </div>
  </div>
}
