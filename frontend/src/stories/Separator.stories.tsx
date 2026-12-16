import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Separator } from '../components/ui/separator'

const meta = { title: 'Components/Separator', component: Separator } satisfies Meta<typeof Separator>
export default meta
type Story = StoryObj<typeof meta>

export const Horizontal: Story = { render: () => <div className="w-72 space-y-3"><p>Account</p><Separator /><p>Preferences</p></div> }
export const Vertical: Story = { render: () => <div className="flex h-8 items-center gap-4"><span>Profile</span><Separator orientation="vertical" /><span>Settings</span></div> }
