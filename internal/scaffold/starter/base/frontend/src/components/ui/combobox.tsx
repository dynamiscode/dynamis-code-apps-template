import * as React from 'react'
import {
  Combobox as ComboboxPrimitive,
  ComboboxClear,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxGroup,
  ComboboxGroupLabel,
  ComboboxInput,
  ComboboxItem,
  ComboboxItemIndicator,
  ComboboxList,
  ComboboxSeparator,
  ComboboxStatus,
  ComboboxTrigger,
  type ComboboxProps as SDKComboboxProps,
  type ListData,
} from '@ui-sdk/react/combobox'
import {
  useAsyncOptions,
  type AsyncOptionsContext,
  type AsyncOptionsOptions,
} from '@ui-sdk/react/async-options'
import { cn } from '../../lib/utils'

export type { ListData }

type ComboboxOption = { value: string; label: string; disabled?: boolean; keywords?: string[] }
type ComboboxLoader = (
  query: string,
  context: AsyncOptionsContext,
) => Promise<ComboboxOption[] | { items: ComboboxOption[]; hasMore?: boolean }>

const noLoader = async (): Promise<ComboboxOption[]> => []

// Single-select combobox (SDK-018): typed filter over a list, value submits
// under `name`. Options come from `items` (client-filtered, SDK default
// "contains") or from `loader` (server-filtered via useAsyncOptions:
// debounce, stale-request cancel, paging; `filter={false}`, status wired).
// `multiple`/chips and create/custom values are not exposed until a caller
// needs them. Form participation is the SDK carrier (name/required/disabled),
// verified by SSR smoke — see /tmp/ui-sdk-notes/SDK-018.md. Mirror of the
// frontend twin without its `error` prop — style via `aria-invalid`, like
// starter Input (SDK-036 §2).
type ComboboxProps = Omit<
  // SDKComboboxProps unions the multiple/single value shapes; Extract keeps
  // only the single-select branch so value/onValueChange stay scalar.
  Extract<SDKComboboxProps<string, false>, { multiple?: false }>,
  'children' | 'items' | 'filter' | 'status' | 'onQueryChange' | 'onLoadMore' | 'multiple'
> & {
  /** Sync options as data; kept on the SDK root so the selected label renders before the list opens (incl. SSR). Mutually exclusive with `loader`. */
  items?: ListData
  /** Async options loader (useAsyncOptions). When set, server owns matching/order (`filter={false}`) and `onLoadMore` is wired to paging. */
  loader?: ComboboxLoader
  loaderOptions?: AsyncOptionsOptions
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
  /** Accessible name for the chevron button (locale copy stays at the call site). */
  triggerLabel?: string
  /** When set, a clear button (X) renders while there is text/selection; its accessible name. */
  clearLabel?: string
  emptyMessage?: React.ReactNode
  loadingMessage?: React.ReactNode
  loadErrorMessage?: React.ReactNode
  /** Fires after the async loader sees the same query change. */
  onQueryChange?: SDKComboboxProps['onQueryChange']
  /** Optional action rendered inside the popup after the list (e.g. New client). */
  footer?: React.ReactNode
}

function flattenOptions(items: ListData | undefined): ComboboxOption[] {
  if (!items) return []
  const out: ComboboxOption[] = []
  for (const entry of items) {
    if (typeof entry === 'string') out.push({ value: entry, label: entry })
    else if ('value' in entry) out.push(entry)
    else if (entry.type === 'group') {
      for (const item of entry.items) {
        out.push(typeof item === 'string' ? { value: item, label: item } : item)
      }
    }
  }
  return out
}

function itemContent(option: ComboboxOption) {
  return (
    <ComboboxItem
      key={option.value}
      value={option.value}
      label={option.label}
      keywords={option.keywords}
      disabled={option.disabled}
      className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-2 text-base outline-none data-[highlighted]:bg-accent data-[selected]:font-medium data-[disabled]:pointer-events-none data-[disabled]:opacity-50"
    >
      <span className="min-w-0 flex-1 truncate">{option.label}</span>
      <ComboboxItemIndicator>
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" className="shrink-0">
          <path d="M20 6 9 17l-5-5" />
        </svg>
      </ComboboxItemIndicator>
    </ComboboxItem>
  )
}

function renderItems(items: ListData): React.ReactNode {
  return items.map((entry, index) => {
    if (typeof entry === 'string') return itemContent({ value: entry, label: entry })
    if ('value' in entry) return itemContent(entry)
    if (entry.type === 'separator') {
      return <ComboboxSeparator key={`separator-${index}`} className="my-1 h-px bg-border" />
    }
    return (
      <ComboboxGroup key={`group-${entry.label ?? index}`}>
        {entry.label ? (
          <ComboboxGroupLabel className="px-2 py-1.5 text-sm font-medium text-muted-foreground">
            {entry.label}
          </ComboboxGroupLabel>
        ) : null}
        {entry.items.map((item) =>
          typeof item === 'string' ? itemContent({ value: item, label: item }) : itemContent(item),
        )}
      </ComboboxGroup>
    )
  })
}

function Combobox({
  items,
  loader,
  loaderOptions,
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
  triggerLabel,
  clearLabel,
  emptyMessage,
  loadingMessage,
  loadErrorMessage,
  onQueryChange,
  footer,
  itemToLabel,
  ...props
}: ComboboxProps) {
  const asyncOptions = useAsyncOptions<ComboboxOption>(loader ?? noLoader, loaderOptions)
  const options = React.useMemo(
    () => (loader ? asyncOptions.items : flattenOptions(items)),
    [loader, asyncOptions.items, items],
  )
  const labelByValue = React.useMemo(
    () => new Map(options.map((option) => [option.value, option.label])),
    [options],
  )
  const hasStatusMessages = loader != null || loadingMessage != null || loadErrorMessage != null

  return (
    <ComboboxPrimitive
      {...props}
      items={options}
      itemToLabel={itemToLabel ?? ((value: string) => labelByValue.get(value) ?? value)}
      filter={loader ? false : undefined}
      status={loader ? asyncOptions.status : undefined}
      onLoadMore={loader ? asyncOptions.loadMore : undefined}
      onQueryChange={(query, details) => {
        if (loader) asyncOptions.setQuery(query, details)
        onQueryChange?.(query, details)
      }}
    >
      <div
        data-slot="combobox"
        className={cn(
          'flex min-h-11 w-full min-w-0 items-center gap-1 rounded-sm border border-input bg-surface px-1 py-0 text-base text-foreground focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring has-[[aria-invalid="true"]]:border-destructive',
          className,
        )}
      >
        <ComboboxInput
          ref={ref}
          id={id}
          placeholder={placeholder}
          onBlur={onBlur}
          aria-label={ariaLabel}
          aria-labelledby={ariaLabelledBy}
          aria-describedby={ariaDescribedBy}
          aria-invalid={ariaInvalid}
          className={cn(
            'min-w-0 flex-1 rounded-none border-0 bg-transparent px-2 py-2 text-base outline-none placeholder:text-muted-foreground focus-visible:outline-none',
            inputClassName,
          )}
        />
        {clearLabel ? (
          <ComboboxClear
            aria-label={clearLabel}
            className="inline-flex size-9 shrink-0 items-center justify-center self-center rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring pointer-coarse:size-11"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </ComboboxClear>
        ) : null}
        {triggerLabel ? (
          <ComboboxTrigger
            aria-label={triggerLabel}
            className={cn(
              'inline-flex size-9 shrink-0 items-center justify-center self-center rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground pointer-coarse:size-11',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
            )}
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" className="opacity-60">
              <path d="m6 9 6 6 6-6" />
            </svg>
          </ComboboxTrigger>
        ) : null}
      </div>
      <ComboboxContent
        className={cn(
          'z-50 max-h-[min(20rem,var(--available-height,20rem))] min-w-[min(100%,var(--anchor-width,10rem))] overflow-y-auto rounded-sm border border-border bg-surface p-1 text-foreground shadow-lg',
          contentClassName,
        )}
      >
        {hasStatusMessages ? (
          <ComboboxStatus className="px-2 py-1.5 text-sm text-muted-foreground">
            {(state) =>
              state.status === 'error'
                ? loadErrorMessage
                : state.loading
                  ? loadingMessage
                  : null
            }
          </ComboboxStatus>
        ) : null}
        {emptyMessage ? <ComboboxEmpty className="px-2 py-1.5 text-sm text-muted-foreground">{emptyMessage}</ComboboxEmpty> : null}
        <ComboboxList>{(state) => renderItems(state.items as ListData)}</ComboboxList>
        {footer ? <div className="mt-1 border-t border-border pt-1">{footer}</div> : null}
      </ComboboxContent>
    </ComboboxPrimitive>
  )
}

export { Combobox }
export type { ComboboxProps, ComboboxOption, ComboboxLoader }
