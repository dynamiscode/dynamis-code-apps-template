import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Button } from '../components/ui/button'

const meta = {
  title: 'Components/Button',
  component: Button,
  args: { children: 'Save changes' },
} satisfies Meta<typeof Button>

export default meta
type Story = StoryObj<typeof meta>

export const Primary: Story = {}
export const Disabled: Story = { args: { disabled: true } }
