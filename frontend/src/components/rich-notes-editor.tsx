import { useState } from 'react'
import {
  MDXEditor, BoldItalicUnderlineToggles, DiffSourceToggleWrapper, ListsToggle,
  UndoRedo, codeBlockPlugin, diffSourcePlugin, headingsPlugin, linkDialogPlugin,
  linkPlugin, listsPlugin, quotePlugin, tablePlugin, thematicBreakPlugin, toolbarPlugin, useCellValue, viewMode$,
} from '@mdxeditor/editor'
import '@mdxeditor/editor/style.css'

function NotesToolbar() {
  const mode = useCellValue(viewMode$)
  return <>
    <fieldset disabled={mode !== 'rich-text'} aria-label="Formatting">
      <UndoRedo /><BoldItalicUnderlineToggles /><ListsToggle />
    </fieldset>
    <DiffSourceToggleWrapper><></></DiffSourceToggleWrapper>
  </>
}

export default function RichNotesEditor({ initial, label, spanish, onChange }: { initial: string; label: string; spanish: boolean; onChange: (value: string) => void }) {
  const [error, setError] = useState(false)
  return <div role="group" aria-label={label}>
    {error && <p role="alert">{spanish ? 'Este Markdown no se puede representar visualmente. Usa el modo de código fuente para conservarlo y editarlo.' : 'This Markdown cannot be represented visually. Use source mode to preserve and edit it.'}</p>}
    <MDXEditor
      markdown={initial}
      onChange={(value, initialNormalization) => { if (!initialNormalization) onChange(value) }}
      onError={() => setError(true)}
      contentEditableClassName="prose"
      trim={false}
      plugins={[
        headingsPlugin(), listsPlugin(), quotePlugin(), thematicBreakPlugin(),
        linkPlugin(), linkDialogPlugin(), tablePlugin(), codeBlockPlugin(),
        diffSourcePlugin({ viewMode: 'rich-text' }),
        toolbarPlugin({ toolbarContents: () => <NotesToolbar /> }),
      ]}
    />
  </div>
}
