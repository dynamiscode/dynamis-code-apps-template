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
import { File, X } from 'lucide-react'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'
import { errorClass } from './class-names'

// Caller-facing name for the SDK file input; the SDK sub-parts stay internal.
// `name`/`multiple`/`accept`/`required`/`disabled`/`value`/`defaultValue`
// pass through to the SDK root, which renders a real native file input
// carrier — so files submit with the form (multipart) exactly like a
// native `<input type="file">`, before hydration included (SDK file-input
// docs, Forms). `trigger` is required with no default, like Dialog's
// `closeLabel`: the consumer supplies its locale text. `id` lands on the
// trigger (the labelled control), so `<label htmlFor>` opens the picker.
// `error` is the primitive layer only (aria-invalid + error border);
// field-level messages stay with app-form's FieldChrome. `removeLabel`
// names each item's remove button (the SDK default is English-only
// "Remove <file name>"), so callers pass their locale copy.
type FileInputProps = Omit<Parameters<typeof FileInputPrimitive>[0], 'className' | 'children' | 'id'> & {
  id?: string
  className?: string
  error?: boolean
  trigger: React.ReactNode
  /** Localized accessible name for a file's remove button, given the file name. */
  removeLabel: (fileName: string) => string
  triggerClassName?: string
  dropzoneClassName?: string
  listClassName?: string
  children?: React.ReactNode
}

function FileInput({ id, className, error, trigger, removeLabel, triggerClassName, dropzoneClassName, listClassName, children, ...props }: FileInputProps) {
  return (
    <FileInputPrimitive data-slot="file-input" {...props} className={cn('w-full', className)}>
      <FileInputDropzone className={cn(`rounded-md border border-dashed border-border-strong p-3 data-[dragging]:border-primary data-[drag-accept]:border-primary data-[drag-reject]:border-destructive`, error && errorClass, dropzoneClassName)}>
        <div className="flex flex-wrap items-center gap-3">
          <FileInputTrigger id={id} aria-invalid={error || undefined} className={cn(buttonVariants({ variant: 'secondary' }), error && errorClass, triggerClassName)}>
            {trigger}
          </FileInputTrigger>
          {children}
        </div>
        <FileInputList className={cn('mt-3 flex flex-col gap-2 empty:mt-0', listClassName)}>
          <FileInputItem className="flex min-w-0 items-center gap-2 text-sm">
            {({ file }) => (
              <>
                <File aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
                <span className="min-w-0 truncate">{file.name}</span>
                <span className="shrink-0 text-muted-foreground">{formatFileSize(file.size)}</span>
                <FileInputItemRemove aria-label={removeLabel(file.name)} className={cn(buttonVariants({ variant: 'ghost', size: 'icon' }), 'ml-auto size-8 shrink-0 pointer-coarse:size-11')}>
                  <X aria-hidden="true" className="size-4" />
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
