import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Toggle } from '../components/ui/toggle'

const meta = {
  title: 'Components/Toggle',
  component: Toggle,
  args: { children: 'Bold' },
} satisfies Meta<typeof Toggle>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Pressed: Story = { args: { defaultPressed: true } }
export const Disabled: Story = { args: { disabled: true } }
