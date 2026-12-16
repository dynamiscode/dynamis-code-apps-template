import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Card, CardContent } from '../components/ui/card'

const meta = { title: 'Components/Card', component: Card } satisfies Meta<typeof Card>
export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = { render: () => <Card className="w-80"><CardContent><h2 className="font-semibold">Workspace</h2><p>Manage your workspace settings.</p></CardContent></Card> }
