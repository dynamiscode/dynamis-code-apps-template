import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { PasswordInput } from '../components/ui/password-input'

const meta = {
  title: 'Components/PasswordInput',
  component: PasswordInput,
  args: { id: 'story-password', 'aria-label': 'Password', toggleLabel: 'Show password' },
} satisfies Meta<typeof PasswordInput>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Filled: Story = { args: { defaultValue: 'example-password' } }
export const Disabled: Story = { args: { defaultValue: 'example-password', disabled: true } }
export const Invalid: Story = { args: { 'aria-invalid': true } }
