import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Menu } from '../components/ui/menu'

const meta = {
  title: 'Components/Menu',
  component: Menu,
  args: {
    trigger: 'Project options',
    items: [
      { type: 'group', label: 'View', items: [
        { type: 'checkbox', value: 'completed', label: 'Show completed tasks', defaultChecked: true, closeOnSelect: false },
        { type: 'radio-group', name: 'layout', label: 'Layout', defaultValue: 'list', items: [
          { value: 'list', label: 'List' },
          { value: 'board', label: 'Board' },
        ] },
      ] },
      { type: 'separator' },
      { value: 'archive', label: 'Archive project', destructive: true, disabled: true },
    ],
  },
} satisfies Meta<typeof Menu>
export default meta
type Story = StoryObj<typeof meta>
export const Default: Story = {}
