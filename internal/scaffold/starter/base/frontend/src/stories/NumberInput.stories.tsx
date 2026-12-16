import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { NumberInput } from '../components/ui/number-input'

const meta = {
  title: 'Components/NumberInput',
  component: NumberInput,
  args: { id: 'story-quantity', 'aria-label': 'Quantity', incrementLabel: 'Increase quantity', decrementLabel: 'Decrease quantity' },
} satisfies Meta<typeof NumberInput>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Filled: Story = { args: { defaultValue: 3, min: 0, max: 10 } }
export const Disabled: Story = { args: { defaultValue: 3, disabled: true } }
export const Invalid: Story = { args: { defaultValue: 3, 'aria-invalid': true } }
