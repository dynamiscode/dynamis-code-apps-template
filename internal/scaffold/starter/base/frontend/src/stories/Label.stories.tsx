import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Label } from '../components/ui/label'
import { Input } from '../components/ui/input'

const meta = {
  title: 'Components/Label',
  component: Label,
  args: { htmlFor: 'label-name', children: 'Display name' },
  render: (args) => (
    <div className="flex max-w-sm flex-col gap-2">
      <Label {...args} />
      <Input id="label-name" placeholder="Your name" />
    </div>
  ),
} satisfies Meta<typeof Label>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
