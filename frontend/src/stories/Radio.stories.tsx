import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Radio, RadioGroup } from '../components/ui/radio'

const meta = {
  title: 'Components/Radio',
  component: RadioGroup,
  args: { 'aria-label': 'Plan' },
  render: (args) => (
    <RadioGroup {...args} className="flex flex-col gap-3">
      <label className="flex items-center gap-2"><Radio value="basic" /> Basic</label>
      <label className="flex items-center gap-2"><Radio value="pro" /> Pro</label>
      <label className="flex items-center gap-2"><Radio value="enterprise" disabled /> Enterprise</label>
    </RadioGroup>
  ),
} satisfies Meta<typeof RadioGroup>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Selected: Story = { args: { defaultValue: 'pro' } }
export const Disabled: Story = { args: { defaultValue: 'basic', disabled: true } }
