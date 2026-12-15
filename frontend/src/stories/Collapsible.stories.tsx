import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Collapsible } from '../components/ui/collapsible'

const meta = {
  title: 'Components/Collapsible',
  component: Collapsible,
  args: {
    trigger: 'Order details',
    children: <p className="px-3 pb-3 text-sm">Your order includes two items and standard shipping.</p>,
    className: 'max-w-md',
  },
} satisfies Meta<typeof Collapsible>

export default meta
type Story = StoryObj<typeof meta>

export const Closed: Story = {}
export const Open: Story = { args: { defaultOpen: true } }
