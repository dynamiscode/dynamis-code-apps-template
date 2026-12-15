import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { ScrollArea } from '../components/ui/scroll-area'

const meta = {
  title: 'Components/ScrollArea',
  component: ScrollArea,
  args: {
    'aria-label': 'Recent activity',
    className: 'h-40 w-64 border border-border',
    children: (
      <ul className="space-y-2 p-3 text-sm">
        {['Order created', 'Payment received', 'Order packed', 'Carrier notified', 'Order shipped', 'Out for delivery', 'Delivered'].map((event) => (
          <li key={event}>{event}</li>
        ))}
      </ul>
    ),
  },
} satisfies Meta<typeof ScrollArea>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
