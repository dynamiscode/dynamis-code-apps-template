import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Timeline, TimelineConnector, TimelineDescription, TimelineItem, TimelineMarker, TimelineTime, TimelineTitle } from '../components/ui/timeline'

const meta = {
  title: 'Components/Timeline',
  component: Timeline,
} satisfies Meta<typeof Timeline>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {
  render: () => (
    <Timeline aria-label="Order activity" className="max-w-md">
      <TimelineItem>
        <TimelineMarker />
        <TimelineConnector />
        <TimelineTitle>Order placed</TimelineTitle>
        <TimelineTime dateTime="2026-10-16T09:30">October 16, 9:30 AM</TimelineTime>
        <TimelineDescription>We received your order.</TimelineDescription>
      </TimelineItem>
      <TimelineItem>
        <TimelineMarker />
        <TimelineConnector />
        <TimelineTitle>Order shipped</TimelineTitle>
        <TimelineTime dateTime="2026-10-17T10:30">October 17, 10:30 AM</TimelineTime>
        <TimelineDescription>Your package is on its way.</TimelineDescription>
      </TimelineItem>
    </Timeline>
  ),
}
