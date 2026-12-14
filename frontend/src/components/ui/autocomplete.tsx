import * as React from 'react'
import {
  Autocomplete as AutocompletePrimitive,
  AutocompleteClear,
  AutocompleteContent,
  AutocompleteEmpty,
  AutocompleteGroup,
  AutocompleteGroupLabel,
  AutocompleteInput,
  AutocompleteItem,
  AutocompleteList,
  AutocompleteSeparator,
  AutocompleteStatus,
  type ListData,
} from '@ui-sdk/react/autocomplete'
import {
  useAsyncOptions,
  type AsyncOptionsContext,
  type AsyncOptionsOptions,
} from '@ui-sdk/react/async-options'
import { X } from 'lucide-react'
import { cn } from '../../lib/utils'
import { controlClass, errorClass } from './class-names'

export type { ListData }

type AutocompleteSuggestion = { value: string; label: string; disabled?: boolean }
type AutocompleteLoader = (
  query: string,
  context: AsyncOptionsContext,
) => Promise<string[] | { items: string[]; hasMore?: boolean }>

const noLoader = async (): Promise<string[]> => []

// Free-text sibling of ui/combobox.tsx (SDK-018): suggestions fill the
// field, but any typed text is the value and submits under `name`.
// Suggestions come from `items` (client-filtered) or `loader`
// (server-filtered via useAsyncOptions, `filter={false}`). Use Combobox
// when the value must be one of the options.
type AutocompleteProps = Omit<
  React.ComponentProps<typeof AutocompletePrimitive>,
  'children' | 'items' | 'filter' | 'status' | 'onValueChange' | 'onLoadMore'
> & {
  /** Sync suggestions as data (text values; kept on the SDK root for pre-open rendering). Mutually exclusive with `loader`. */
  items?: ListData<string>
  /** Async suggestions loader (useAsyncOptions); server owns matching/order and paging. */
  loader?: AutocompleteLoader
  loaderOptions?: AsyncOptionsOptions
  /** Primitive error layer: sets aria-invalid + error border on the control unless caller overrides aria-invalid. */
  error?: boolean
  /** Input props (the visible control). */
  id?: string
  placeholder?: string
  'aria-label'?: string
  'aria-labelledby'?: string
  'aria-describedby'?: string
  'aria-invalid'?: React.AriaAttributes['aria-invalid']
  onBlur?: React.FocusEventHandler<HTMLInputElement>
  ref?: React.Ref<HTMLInputElement>
  /** Row (control chrome) classes, merged last. */
  className?: string
  inputClassName?: string
  contentClassName?: string
  /** When set, a clear button (X) renders while there is text; its accessible name. */
  clearLabel?: string
  emptyMessage?: React.ReactNode
  loadingMessage?: React.ReactNode
  loadErrorMessage?: React.ReactNode
  /** Fires after the async loader sees the same text change. */
  onValueChange?: React.ComponentProps<typeof AutocompletePrimitive>['onValueChange']
}

function itemContent(suggestion: AutocompleteSuggestion) {
  return (
    <AutocompleteItem
      key={suggestion.value}
      value={suggestion.value}
      label={suggestion.label}
      disabled={suggestion.disabled}
      className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-2 text-base outline-none data-[highlighted]:bg-accent data-[disabled]:pointer-events-none data-[disabled]:opacity-50 md:text-sm"
    >
      <span className="min-w-0 flex-1 truncate">{suggestion.label}</span>
    </AutocompleteItem>
  )
}

function renderItems(items: ListData<string>): React.ReactNode {
  return items.map((entry, index) => {
    if (typeof entry === 'string') return itemContent({ value: entry, label: entry })
    if ('value' in entry) return itemContent(entry)
    if (entry.type === 'separator') {
      return <AutocompleteSeparator key={`separator-${index}`} className="my-1 h-px bg-border" />
    }
    return (
      <AutocompleteGroup key={`group-${entry.label ?? index}`}>
        {entry.label ? (
          <AutocompleteGroupLabel className="px-2 py-1.5 text-sm font-medium text-muted-foreground">
            {entry.label}
          </AutocompleteGroupLabel>
        ) : null}
        {entry.items.map((item) =>
          typeof item === 'string' ? itemContent({ value: item, label: item }) : itemContent(item),
        )}
      </AutocompleteGroup>
    )
  })
}

function Autocomplete({
  items,
  loader,
  loaderOptions,
  error,
  id,
  placeholder,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
  'aria-describedby': ariaDescribedBy,
  'aria-invalid': ariaInvalid,
  onBlur,
  ref,
  className,
  inputClassName,
  contentClassName,
  clearLabel,
  emptyMessage,
  loadingMessage,
  loadErrorMessage,
  onValueChange,
  ...props
}: AutocompleteProps) {
  const asyncOptions = useAsyncOptions<string>(loader ?? noLoader, loaderOptions)
  const suggestions = loader ? asyncOptions.items : items
  const hasStatusMessages = loader != null || loadingMessage != null || loadErrorMessage != null

  return (
    <AutocompletePrimitive
      {...props}
      items={suggestions}
      filter={loader ? false : undefined}
      status={loader ? asyncOptions.status : undefined}
      onLoadMore={loader ? asyncOptions.loadMore : undefined}
      onValueChange={(value, details) => {
        if (loader) asyncOptions.setQuery(value, details)
        onValueChange?.(value, details)
      }}
    >
      <div
        data-slot="autocomplete"
        className={cn(
          `flex min-h-10 w-full min-w-0 items-center gap-1 pointer-coarse:min-h-11 ${controlClass} px-1 py-0 focus-within:border-primary focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2 md:text-sm`,
          error && errorClass,
          className,
        )}
      >
        <AutocompleteInput
          ref={ref}
          id={id}
          placeholder={placeholder}
          onBlur={onBlur}
          aria-label={ariaLabel}
          aria-labelledby={ariaLabelledBy}
          aria-describedby={ariaDescribedBy}
          aria-invalid={ariaInvalid ?? (error || undefined)}
          className={cn(
            'min-w-0 flex-1 rounded-none border-0 bg-transparent px-2 py-2 text-base outline-none placeholder:text-muted-foreground focus-visible:ring-0 focus-visible:ring-offset-0 md:text-sm',
            inputClassName,
          )}
        />
        {clearLabel ? (
          <AutocompleteClear
            aria-label={clearLabel}
            className="inline-flex size-9 shrink-0 items-center justify-center self-center rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:size-11"
          >
            <X size={16} aria-hidden="true" />
          </AutocompleteClear>
        ) : null}
      </div>
      <AutocompleteContent
        className={cn(
          'z-50 max-h-[min(20rem,var(--available-height,20rem))] min-w-[min(100%,var(--anchor-width,10rem))] overflow-y-auto rounded-md border border-border bg-surface-raised p-1 text-foreground shadow-pop',
          contentClassName,
        )}
      >
        {hasStatusMessages ? (
          <AutocompleteStatus className="px-2 py-1.5 text-sm text-muted-foreground">
            {(state) =>
              state.status === 'error'
                ? loadErrorMessage
                : state.loading
                  ? loadingMessage
                  : null
            }
          </AutocompleteStatus>
        ) : null}
        {emptyMessage ? <AutocompleteEmpty className="px-2 py-1.5 text-sm text-muted-foreground">{emptyMessage}</AutocompleteEmpty> : null}
        <AutocompleteList>{(state) => renderItems(state.items as ListData<string>)}</AutocompleteList>
      </AutocompleteContent>
    </AutocompletePrimitive>
  )
}

export { Autocomplete }
export type { AutocompleteProps, AutocompleteSuggestion, AutocompleteLoader }
