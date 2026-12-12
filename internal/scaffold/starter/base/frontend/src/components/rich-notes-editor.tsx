import { useEffect, useRef, useState } from 'react'
import {
  MDXEditor, BoldItalicUnderlineToggles, ListsToggle,
  UndoRedo, codeBlockPlugin, headingsPlugin, linkDialogPlugin,
  linkPlugin, listsPlugin, quotePlugin, tablePlugin, thematicBreakPlugin, toolbarPlugin,
  type MDXEditorMethods,
} from '@mdxeditor/editor'
import { sameMarkdownStructure } from './notes-source'
import '@mdxeditor/editor/style.css'

export default function RichNotesEditor({ initial, label, spanish, onChange, onSource, onUnsupported }: {
  initial: string
  label: string
  spanish: boolean
  onChange: (value: string) => void
  onSource: () => void
  onUnsupported: () => void
}) {
  const initialValue = useRef(initial).current
  const editor = useRef<MDXEditorMethods>(null)
  const verified = useRef(false)
  const failed = useRef(false)
  const [ready, setReady] = useState(false)
  const unsupported = useRef(onUnsupported)
  unsupported.current = onUnsupported
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      if (failed.current) return
      const exported = editor.current?.getMarkdown()
      if (exported === undefined || !sameMarkdownStructure(initialValue, exported)) {
        unsupported.current()
        return
      }
      verified.current = true
      setReady(true)
    })
    return () => cancelAnimationFrame(frame)
  }, [initialValue])
  return <div role="group" aria-label={label}>
    {!ready && <p role="status">{spanish ? 'Comprobando el formato…' : 'Checking formatting…'}</p>}
    <div style={{ visibility: ready ? 'visible' : 'hidden' }} aria-hidden={!ready}>
      <MDXEditor
        ref={editor}
        markdown={initialValue}
        onChange={(value, initialNormalization) => { if (verified.current && !initialNormalization) onChange(value) }}
        onError={() => { failed.current = true; unsupported.current() }}
        contentEditableClassName="prose"
        trim={false}
        plugins={[
          headingsPlugin(), listsPlugin(), quotePlugin(), thematicBreakPlugin(),
          linkPlugin(), linkDialogPlugin(), tablePlugin(), codeBlockPlugin(),
          toolbarPlugin({ toolbarContents: () => <><UndoRedo /><BoldItalicUnderlineToggles /><ListsToggle /><button type="button" onClick={onSource}>{spanish ? 'Código fuente' : 'Source'}</button></> }),
        ]}
      />
    </div>
  </div>
}
