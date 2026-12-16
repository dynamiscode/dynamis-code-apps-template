import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Badge } from '../components/ui/badge'

const meta = { title: 'Components/Badge', component: Badge, args: { children: 'Active' } } satisfies Meta<typeof Badge>
export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Secondary: Story = { args: { variant: 'secondary', children: 'Draft' } }
export const Outline: Story = { args: { variant: 'outline', children: 'Pending' } }
export const Destructive: Story = { args: { variant: 'destructive', children: 'Failed' } }
export const Success: Story = { args: { variant: 'success', children: 'Complete' } }
export const Warning: Story = { args: { variant: 'warning', children: 'Attention' } }
export const Info: Story = { args: { variant: 'info', children: 'New' } }
