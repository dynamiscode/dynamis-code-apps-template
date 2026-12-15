import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { SegmentedControl, SegmentedControlItem } from '../components/ui/segmented-control'

const meta = {
  title: 'Components/SegmentedControl',
  component: SegmentedControl,
  args: { 'aria-label': 'View' },
  render: (args) => (
    <SegmentedControl {...args}>
      <SegmentedControlItem value="list">List</SegmentedControlItem>
      <SegmentedControlItem value="grid">Grid</SegmentedControlItem>
      <SegmentedControlItem value="map" disabled>Map</SegmentedControlItem>
    </SegmentedControl>
  ),
} satisfies Meta<typeof SegmentedControl>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Selected: Story = { args: { defaultValue: 'grid' } }
export const Disabled: Story = { args: { defaultValue: 'list', disabled: true } }
