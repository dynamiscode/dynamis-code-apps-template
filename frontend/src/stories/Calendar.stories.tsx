import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Calendar } from '../components/ui/calendar'

const meta = {
  title: 'Components/Calendar',
  component: Calendar,
  args: {
    'aria-label': 'Appointment date',
    defaultValue: '2026-10-16',
    previousLabel: 'Previous month',
    nextLabel: 'Next month',
  },
} satisfies Meta<typeof Calendar>

export default meta
type Story = StoryObj<typeof meta>

export const SingleDate: Story = {}
export const Range: Story = {
  args: { mode: 'range', months: 2, defaultValue: ['2026-10-12', '2026-10-16'] },
}
