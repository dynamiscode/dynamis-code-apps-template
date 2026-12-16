import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { TimeInput } from '../components/ui/time-input'

const meta = {
  title: 'Components/TimeInput',
  component: TimeInput,
  args: { 'aria-label': 'Meeting time' },
} satisfies Meta<typeof TimeInput>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Filled: Story = { args: { defaultValue: '09:30' } }
export const Disabled: Story = { args: { defaultValue: '09:30', disabled: true } }
export const Invalid: Story = { args: { 'aria-invalid': true } }
