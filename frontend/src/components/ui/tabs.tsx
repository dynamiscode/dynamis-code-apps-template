import {
  Tabs as TabsPrimitive,
  TabsList as TabsListPrimitive,
  TabsPanel as TabsPanelPrimitive,
  TabsTab as TabsTabPrimitive,
} from '@ui-sdk/react/tabs'
import { cn } from '../../lib/utils'
import { focusRingClass } from './class-names'

type TabsProps = Omit<Parameters<typeof TabsPrimitive>[0], 'className'> & { className?: string }
type TabsListProps = Omit<Parameters<typeof TabsListPrimitive>[0], 'className'> & { className?: string }
type TabsTriggerProps = Omit<Parameters<typeof TabsTabPrimitive>[0], 'className'> & { className?: string }
type TabsContentProps = Omit<Parameters<typeof TabsPanelPrimitive>[0], 'className'> & { className?: string }

function Tabs({ className, ...props }: TabsProps) {
  return <TabsPrimitive data-slot="tabs" {...props} className={cn(className)} />
}

function TabsList({ className, ...props }: TabsListProps) {
  return <TabsListPrimitive data-slot="tabs-list" {...props} className={cn('flex flex-wrap gap-1 border-b border-border data-[orientation=vertical]:flex-col data-[orientation=vertical]:items-stretch data-[orientation=vertical]:border-b-0 data-[orientation=vertical]:border-l', className)} />
}

function TabsTrigger({ className, ...props }: TabsTriggerProps) {
  return <TabsTabPrimitive data-slot="tabs-tab" {...props} className={cn(`inline-flex min-h-11 items-center gap-2 border-b-2 border-transparent px-3 text-sm text-muted-foreground hover:bg-accent hover:text-accent-foreground focus-visible:outline-none ${focusRingClass} data-[selected]:border-primary data-[selected]:font-semibold data-[selected]:text-foreground data-[orientation=vertical]:justify-start data-[orientation=vertical]:border-b-0 data-[orientation=vertical]:border-l-2 data-[orientation=vertical]:border-l-transparent data-[orientation=vertical]:data-[selected]:border-l-primary data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50`, className)} />
}

function TabsContent({ className, ...props }: TabsContentProps) {
  return <TabsPanelPrimitive data-slot="tabs-panel" {...props} className={cn(className)} />
}

export { Tabs, TabsContent, TabsList, TabsTrigger }
export type { TabsContentProps, TabsListProps, TabsProps, TabsTriggerProps }
