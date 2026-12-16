import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Alert } from '../components/ui/alert'

const meta = { title: 'Components/Alert', component: Alert, args: { children: 'Your changes have been saved.' } } satisfies Meta<typeof Alert>
export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Success: Story = { args: { variant: 'success', children: 'Your changes have been saved.' } }
export const Warning: Story = { args: { variant: 'warning', children: 'Your session will expire soon.' } }
export const Destructive: Story = { args: { variant: 'destructive', children: 'Your changes could not be saved.' } }
