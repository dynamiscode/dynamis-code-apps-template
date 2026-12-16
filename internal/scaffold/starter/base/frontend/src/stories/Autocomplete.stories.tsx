import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Autocomplete } from '../components/ui/autocomplete'

const meta = {
  title: 'Components/Autocomplete',
  component: Autocomplete,
  args: {
    'aria-label': 'City',
    items: ['Austin', 'Bogotá', 'Madrid', 'Toronto'],
    placeholder: 'Search cities',
    clearLabel: 'Clear city',
    emptyMessage: 'No matching cities',
    className: 'max-w-sm',
  },
} satisfies Meta<typeof Autocomplete>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const WithValue: Story = { args: { defaultValue: 'Madrid' } }
