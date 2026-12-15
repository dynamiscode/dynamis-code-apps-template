import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Button } from '../components/ui/button'
import { Tooltip } from '../components/ui/tooltip'

const meta = {
  title: 'Components/Tooltip',
  component: Tooltip,
  args: {
    label: 'Save your changes',
    children: <Button variant="outline">Save</Button>,
  },
} satisfies Meta<typeof Tooltip>
export default meta
type Story = StoryObj<typeof meta>
export const Default: Story = {}
