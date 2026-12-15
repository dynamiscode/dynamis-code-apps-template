import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Textarea } from '../components/ui/textarea'

const meta = {
  title: 'Components/Textarea',
  component: Textarea,
  args: { 'aria-label': 'Notes', placeholder: 'Add a note' },
} satisfies Meta<typeof Textarea>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Filled: Story = { args: { defaultValue: 'Discuss the project timeline.' } }
export const Disabled: Story = { args: { defaultValue: 'Notes are unavailable.', disabled: true } }
export const Invalid: Story = { args: { 'aria-invalid': true } }
