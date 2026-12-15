import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Drawer } from '../components/ui/drawer'

const meta = {
  title: 'Components/Drawer',
  component: Drawer,
  args: {
    trigger: 'Open project details',
    title: 'Project details',
    description: 'A shared workspace for planning the next release.',
    closeLabel: 'Close drawer',
    children: <p>Next milestone: design review.</p>,
  },
} satisfies Meta<typeof Drawer>
export default meta
type Story = StoryObj<typeof meta>
export const Default: Story = {}
export const Side: Story = { args: { side: 'start' } }
