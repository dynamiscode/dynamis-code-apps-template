import {
  Menu as MenuPrimitive,
  MenuCheckboxItem,
  MenuContent,
  MenuGroup,
  MenuGroupLabel,
  MenuItem,
  MenuItemIcon,
  MenuItemIndicator,
  MenuRadioGroup,
  MenuRadioItem,
  MenuSeparator,
  MenuTrigger,
  type MenuContentProps,
  type MenuProps as MenuPrimitiveProps,
} from '@ui-sdk/react/menu'
import { Check } from 'lucide-react'
import type { ReactElement, ReactNode } from 'react'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'
import { focusRingClass } from './class-names'

export const menuItemClass = `flex min-h-11 w-full cursor-pointer items-center gap-2 rounded-md px-3 py-1.5 text-left text-sm outline-none hover:bg-accent hover:text-accent-foreground data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[destructive]:text-destructive data-[pending]:opacity-50 ${focusRingClass}`

type MenuActionItemDef = {
  type?: 'item'
  value: string
  label: ReactNode
  icon?: ReactNode
  hint?: ReactNode
  shortcut?: string
  disabled?: boolean
  destructive?: boolean
  closeOnSelect?: boolean
  href?: string
  render?: ReactElement
  current?: boolean
  form?: { action: string; method?: 'get' | 'post'; fields: Record<string, string> }
  onSelect?: () => unknown
  dataOperation?: string
}

export type MenuItemDef =
  | MenuActionItemDef
  | { type: 'separator' }
  | { type: 'group'; label?: ReactNode; items: MenuItemDef[] }
  | {
      type: 'checkbox'
      value: string
      label: ReactNode
      icon?: ReactNode
      hint?: ReactNode
      checked?: boolean
      defaultChecked?: boolean
      disabled?: boolean
      closeOnSelect?: boolean
    }
  | {
      type: 'radio-group'
      name: string
      label?: ReactNode
      value?: string | null
      defaultValue?: string | null
      items: { value: string; label: ReactNode; icon?: ReactNode; disabled?: boolean }[]
    }

type MenuProps = Omit<MenuPrimitiveProps, 'children' | 'items'> & {
  trigger: ReactNode
  triggerLabel?: string
  triggerClassName?: string
  contentClassName?: string
  align?: MenuContentProps['align']
  side?: MenuContentProps['side']
  items?: MenuItemDef[]
  children?: ReactNode
}

function itemLabel(label: ReactNode, hint?: ReactNode) {
  return (
    <span className="min-w-0 flex-1">
      {label}
      {hint ? <span className="block text-xs text-muted-foreground">{hint}</span> : null}
    </span>
  )
}

function actionContent(item: MenuActionItemDef) {
  return (
    <>
      {item.icon ? <MenuItemIcon className="shrink-0">{item.icon}</MenuItemIcon> : null}
      {itemLabel(item.label, item.hint)}
      {item.current ? <Check size={16} aria-hidden="true" className="shrink-0" /> : null}
    </>
  )
}

function renderItem(item: MenuItemDef, index: number): ReactNode {
  if (typeof item !== 'object' || item === null) return null
  if (item.type === 'separator') {
    return <MenuSeparator key={index} className="my-1 h-px bg-border" />
  }
  if (item.type === 'group') {
    return (
      <MenuGroup key={index}>
        {item.label ? (
          <MenuGroupLabel className="px-3 py-1.5 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
            {item.label}
          </MenuGroupLabel>
        ) : null}
        {item.items.map(renderItem)}
      </MenuGroup>
    )
  }
  if (item.type === 'checkbox') {
    return (
      <MenuCheckboxItem
        key={item.value}
        value={item.value}
        label={typeof item.label === 'string' ? item.label : undefined}
        checked={item.checked}
        defaultChecked={item.defaultChecked}
        disabled={item.disabled}
        closeOnSelect={item.closeOnSelect}
        className={menuItemClass}
      >
        <MenuItemIndicator keepMounted className="flex size-4 shrink-0 items-center justify-center">
          <Check size={16} aria-hidden="true" />
        </MenuItemIndicator>
        {item.icon ? <MenuItemIcon className="shrink-0">{item.icon}</MenuItemIcon> : null}
        {itemLabel(item.label, item.hint)}
      </MenuCheckboxItem>
    )
  }
  if (item.type === 'radio-group') {
    return (
      <MenuRadioGroup
        key={item.name}
        name={item.name}
        value={item.value}
        defaultValue={item.defaultValue}
      >
        {item.label ? (
          <MenuGroupLabel className="px-3 py-1.5 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
            {item.label}
          </MenuGroupLabel>
        ) : null}
        {item.items.map((radio) => (
          <MenuRadioItem
            key={radio.value}
            value={radio.value}
            label={typeof radio.label === 'string' ? radio.label : undefined}
            disabled={radio.disabled}
            className={menuItemClass}
          >
            <MenuItemIndicator keepMounted className="flex size-4 shrink-0 items-center justify-center">
              <Check size={16} aria-hidden="true" />
            </MenuItemIndicator>
            {radio.icon ? <MenuItemIcon className="shrink-0">{radio.icon}</MenuItemIcon> : null}
            {itemLabel(radio.label)}
          </MenuRadioItem>
        ))}
      </MenuRadioGroup>
    )
  }
  const common = {
    value: item.value,
    label: typeof item.label === 'string' ? item.label : undefined,
    disabled: item.disabled,
    shortcut: item.shortcut,
    destructive: item.destructive,
    closeOnSelect: item.closeOnSelect,
    onSelect: item.onSelect ? () => item.onSelect?.() : undefined,
    'aria-current': item.current || undefined,
    'data-private-ui-operation': item.dataOperation,
    className: menuItemClass,
  }
  if (item.form) {
    return (
      <form key={item.value} action={item.form.action} method={item.form.method ?? 'post'}>
        {Object.entries(item.form.fields).map(([name, value]) => (
          <input key={name} type="hidden" name={name} value={value} />
        ))}
        <MenuItem {...common} render={<button type="submit" />}>
          {actionContent(item)}
        </MenuItem>
      </form>
    )
  }
  if (item.render) {
    return (
      <MenuItem key={item.value} {...common} render={item.render}>
        {actionContent(item)}
      </MenuItem>
    )
  }
  if (item.href) {
    return (
      <MenuItem key={item.value} {...common} render={<a href={item.href} />}>
        {actionContent(item)}
      </MenuItem>
    )
  }
  return (
    <MenuItem key={item.value} {...common}>
      {actionContent(item)}
    </MenuItem>
  )
}

function Menu({
  trigger,
  triggerLabel,
  triggerClassName,
  contentClassName,
  align,
  side,
  items,
  children,
  ...props
}: MenuProps) {
  return (
    <MenuPrimitive {...props}>
      <MenuTrigger
        aria-label={triggerLabel}
        className={cn(buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11 max-w-full' }), triggerClassName)}
      >
        {trigger}
      </MenuTrigger>
      <MenuContent
        data-slot="menu"
        align={align}
        side={side}
        className={cn(
          'z-50 min-w-56 max-w-[min(20rem,calc(100vw-1.5rem))] rounded-lg border border-border bg-surface-raised p-1 text-foreground shadow-pop',
          contentClassName,
        )}
      >
        {items?.map(renderItem)}
        {children}
      </MenuContent>
    </MenuPrimitive>
  )
}

export { Menu }
export type { MenuProps }
