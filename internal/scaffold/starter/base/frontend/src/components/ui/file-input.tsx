import * as React from 'react'
import {
  FileInput as FileInputPrimitive,
  FileInputDropzone,
  FileInputItem,
  FileInputItemRemove,
  FileInputList,
  FileInputTrigger,
  formatFileSize,
} from '@ui-sdk/react/file-input'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'

// Mirror of frontend ui/file-input.tsx (SDK-020) with starter tokens
// (buttonVariants from starter ui/button.tsx) and inline SVG icons
// (starter has no lucide-react dep). No `error` prop here (starter
// styling layer is aria-invalid only, per SDK-036 §2); the dropzone
// mirrors an invalid trigger's border via has-[aria-invalid].
//
// Caller-facing name for the SDK file input; the SDK sub-parts stay
// internal. `name`/`multiple`/`accept`/`required`/`disabled`/`value`/
// `defaultValue` pass through to the SDK root, which renders a real
// native file input carrier — so files submit with the form (multipart)
// exactly like a native `<input type="file">`, before hydration included
// (SDK file-input docs, Forms). `trigger` is required with no default,
// like Dialog's `closeLabel`: the consumer supplies its locale text.
// `id` lands on the trigger (the labelled control), so
// `<label htmlFor>` opens the picker. `removeLabel` names each item's
// remove button (the SDK default is English-only "Remove <file name>"),
// so callers pass their locale copy.
type FileInputProps = Omit<Parameters<typeof FileInputPrimitive>[0], 'className' | 'children' | 'id'> & {
  id?: string
  className?: string
  trigger: React.ReactNode
  /** Localized accessible name for a file's remove button, given the file name. */
  removeLabel: (fileName: string) => string
  triggerClassName?: string
  dropzoneClassName?: string
  listClassName?: string
  children?: React.ReactNode
}

function FileIcon() {
  return (
    <svg aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z" />
      <path d="M14 2v4a2 2 0 0 0 2 2h4" />
    </svg>
  )
}

function CloseIcon() {
  return (
    <svg aria-hidden="true" className="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
      <path d="M18 6 6 18M6 6l12 12" />
    </svg>
  )
}

function FileInput({ id, className, trigger, removeLabel, triggerClassName, dropzoneClassName, listClassName, children, ...props }: FileInputProps) {
  return (
    <FileInputPrimitive data-slot="file-input" {...props} className={cn('w-full', className)}>
      <FileInputDropzone className={cn('rounded-sm border border-dashed border-input p-3 has-[[aria-invalid="true"]]:border-destructive data-[dragging]:border-primary data-[drag-accept]:border-primary data-[drag-reject]:border-destructive', dropzoneClassName)}>
        <div className="flex flex-wrap items-center gap-3">
          <FileInputTrigger id={id} className={cn(buttonVariants({ variant: 'secondary' }), triggerClassName)}>
            {trigger}
          </FileInputTrigger>
          {children}
        </div>
        <FileInputList className={cn('mt-3 flex flex-col gap-2 empty:mt-0', listClassName)}>
          <FileInputItem className="flex min-w-0 items-center gap-2 text-sm">
            {({ file }) => (
              <>
                <FileIcon />
                <span className="min-w-0 truncate">{file.name}</span>
                <span className="shrink-0 text-muted-foreground">{formatFileSize(file.size)}</span>
                <FileInputItemRemove aria-label={removeLabel(file.name)} className={cn(buttonVariants({ variant: 'ghost', size: 'icon' }), 'ml-auto shrink-0')}>
                  <CloseIcon />
                </FileInputItemRemove>
              </>
            )}
          </FileInputItem>
        </FileInputList>
      </FileInputDropzone>
    </FileInputPrimitive>
  )
}

export { FileInput }
export type { FileInputProps }
