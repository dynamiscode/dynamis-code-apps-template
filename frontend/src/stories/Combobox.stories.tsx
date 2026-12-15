import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Combobox } from '../components/ui/combobox'

const meta = {
  title: 'Components/Combobox',
  component: Combobox,
  args: {
    'aria-label': 'Assignee',
    items: [
      { value: 'ada', label: 'Ada Lovelace' },
      { value: 'grace', label: 'Grace Hopper' },
      { value: 'alan', label: 'Alan Turing', disabled: true },
    ],
    defaultValue: 'ada',
    placeholder: 'Search people',
    triggerLabel: 'Show assignees',
    clearLabel: 'Clear assignee',
    emptyMessage: 'No matching people',
    className: 'max-w-sm',
  },
} satisfies Meta<typeof Combobox>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Disabled: Story = { args: { disabled: true } }
