import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { DateInput } from '../components/ui/date-input'

const meta = {
  title: 'Components/DateInput',
  component: DateInput,
  args: { 'aria-label': 'Due date' },
} satisfies Meta<typeof DateInput>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Filled: Story = { args: { defaultValue: '2026-10-16' } }
export const Disabled: Story = { args: { defaultValue: '2026-10-16', disabled: true } }
export const Invalid: Story = { args: { 'aria-invalid': true } }
