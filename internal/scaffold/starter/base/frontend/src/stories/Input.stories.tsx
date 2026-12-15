import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Input, InputClear, InputGroup } from '../components/ui/input'

const meta = {
  title: 'Components/Input',
  component: Input,
  args: { 'aria-label': 'Email address', placeholder: 'you@example.com' },
} satisfies Meta<typeof Input>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Filled: Story = { args: { defaultValue: 'alex@example.com' } }
export const Disabled: Story = { args: { defaultValue: 'alex@example.com', disabled: true } }
export const Invalid: Story = { args: { defaultValue: 'not-an-email', 'aria-invalid': true } }
export const Search: Story = {
  render: () => (
    <InputGroup>
      <Input aria-label="Search" defaultValue="Design" />
      <InputClear aria-label="Clear search" />
    </InputGroup>
  ),
}
