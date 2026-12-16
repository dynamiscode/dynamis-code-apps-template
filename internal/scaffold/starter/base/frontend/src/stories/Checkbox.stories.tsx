import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Checkbox } from '../components/ui/checkbox'

const meta = {
  title: 'Components/Checkbox',
  component: Checkbox,
  args: { 'aria-label': 'Accept terms' },
} satisfies Meta<typeof Checkbox>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Checked: Story = { args: { defaultChecked: true } }
export const Indeterminate: Story = { args: { defaultChecked: 'indeterminate' } }
export const Disabled: Story = { args: { disabled: true, defaultChecked: true } }
export const Invalid: Story = { args: { 'aria-invalid': true } }
