import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { DatePicker } from '../components/ui/date-picker'

const meta = {
  title: 'Components/DatePicker',
  component: DatePicker,
  args: {
    'aria-label': 'Due date',
    defaultValue: '2026-10-16',
    triggerLabel: 'Choose date',
    previousLabel: 'Previous month',
    nextLabel: 'Next month',
  },
} satisfies Meta<typeof DatePicker>

export default meta
type Story = StoryObj<typeof meta>

export const SingleDate: Story = {}
export const Range: Story = {
  args: {
    mode: 'range',
    defaultValue: ['2026-10-12', '2026-10-16'],
    'aria-label': 'Start date',
    endAriaLabel: 'End date',
  },
}
