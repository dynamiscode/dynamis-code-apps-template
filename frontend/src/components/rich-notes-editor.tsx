import { useEffect, useRef } from 'react'
import {
  MDXEditor, BoldItalicUnderlineToggles, DiffSourceToggleWrapper, ListsToggle,
  UndoRedo, codeBlockPlugin, diffSourcePlugin, headingsPlugin, linkDialogPlugin,
  linkPlugin, listsPlugin, quotePlugin, tablePlugin, thematicBreakPlugin, toolbarPlugin, useCellValue, viewMode$,
} from '@mdxeditor/editor'
import '@mdxeditor/editor/style.css'

function NotesToolbar({ onMode }: { onMode: (mode: string) => void }) {
  const mode = useCellValue(viewMode$)
  useEffect(() => { onMode(mode) }, [mode, onMode])
  return <>
    <fieldset disabled={mode !== 'rich-text'} aria-label="Formatting">
      <UndoRedo /><BoldItalicUnderlineToggles /><ListsToggle />
    </fieldset>
    <DiffSourceToggleWrapper><></></DiffSourceToggleWrapper>
  </>
}

export default function RichNotesEditor({ initial, label, onChange }: { initial: string; label: string; spanish: boolean; onChange: (value: string, source: boolean) => void }) {
  const mode = useRef('rich-text')
  return <div role="group" aria-label={label}>
    <MDXEditor
      markdown={initial}
      onChange={(value, initialNormalization) => { if (!initialNormalization) onChange(value, mode.current !== 'rich-text') }}
      onError={({ source }) => onChange(source, true)}
      contentEditableClassName="prose"
      trim={false}
      plugins={[
        headingsPlugin(), listsPlugin(), quotePlugin(), thematicBreakPlugin(),
        linkPlugin(), linkDialogPlugin(), tablePlugin(), codeBlockPlugin(),
        diffSourcePlugin({ viewMode: 'rich-text' }),
        toolbarPlugin({ toolbarContents: () => <NotesToolbar onMode={(value) => { mode.current = value }} /> }),
      ]}
    />
  </div>
}
