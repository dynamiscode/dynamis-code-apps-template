import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Panel } from '../components/ui/panel'

const meta = { title: 'Components/Panel', component: Panel } satisfies Meta<typeof Panel>
export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = { render: () => <Panel className="w-80"><h2 className="font-semibold">Workspace</h2><p>Manage your workspace settings.</p></Panel> }
export const Spacious: Story = { render: () => <Panel padding="p6" className="w-80"><h2 className="font-semibold">Workspace</h2><p>Manage your workspace settings.</p></Panel> }
