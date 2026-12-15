import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Progress } from '../components/ui/progress'

const meta = { title: 'Components/Progress', component: Progress, args: { 'aria-label': 'Upload progress', value: 65 }, decorators: [Story => <div className="w-80"><Story /></div>] } satisfies Meta<typeof Progress>
export default meta
type Story = StoryObj<typeof meta>

export const InProgress: Story = {}
export const Complete: Story = { args: { value: 100 } }
export const Indeterminate: Story = { args: { value: null, 'aria-label': 'Connecting' } }
