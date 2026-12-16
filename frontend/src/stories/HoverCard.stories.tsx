import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { HoverCard } from '../components/ui/hover-card'

const meta = {
  title: 'Components/HoverCard',
  component: HoverCard,
  args: {
    href: '#project-details',
    children: 'Release planning',
    content: <p>Release planning: a shared workspace for the next release.</p>,
  },
  render: (args) => (
    <>
      <HoverCard {...args} />
      <p id="project-details">Release planning: a shared workspace for the next release.</p>
    </>
  ),
} satisfies Meta<typeof HoverCard>
export default meta
type Story = StoryObj<typeof meta>
export const Default: Story = {}
