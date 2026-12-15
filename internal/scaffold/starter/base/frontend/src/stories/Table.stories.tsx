import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Table } from '../components/ui/table'

const meta = { title: 'Components/Table', component: Table } satisfies Meta<typeof Table>
export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = { render: () => <Table><caption>Workspace members</caption><thead><tr><th scope="col">Name</th><th scope="col">Role</th></tr></thead><tbody><tr><td>Ada Lovelace</td><td>Owner</td></tr><tr><td>Grace Hopper</td><td>Member</td></tr></tbody></Table> }
