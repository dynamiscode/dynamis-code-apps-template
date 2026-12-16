import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Select } from '../components/ui/select'

const meta = {
  title: 'Components/Select',
  component: Select,
  args: {
    'aria-label': 'Status',
    items: [
      { value: 'active', label: 'Active' },
      { value: 'paused', label: 'Paused' },
      { value: 'archived', label: 'Archived', disabled: true },
    ],
  },
} satisfies Meta<typeof Select>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Selected: Story = { args: { defaultValue: 'active' } }
export const Disabled: Story = { args: { defaultValue: 'active', disabled: true } }
export const Invalid: Story = { args: { 'aria-invalid': true } }
