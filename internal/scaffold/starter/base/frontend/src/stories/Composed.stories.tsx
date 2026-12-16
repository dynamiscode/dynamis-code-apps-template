import { useState } from 'react'
import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { ActionMenu, ConfirmationDialog, EmptyState, FieldGroup, FormActionBar, PageHeading, Pagination, ResponsiveDataView, SearchFilterBar, Toast } from '../components/ui/composed'
import { Button, Input, Label } from '../components/ui/atoms'
import { ToastHost } from '../components/ui/toast'

const meta = { title: 'Starter/Composed' } satisfies Meta
export default meta
type Story = StoryObj<typeof meta>

export const FieldGroups: Story = { render: () => <FieldGroup legend="Profile" description="Details visible to your team."><div className="atom-field"><Label htmlFor="profile-name">Name</Label><Input id="profile-name" defaultValue="Ada Lovelace" /></div></FieldGroup> }
export const PageHeadings: Story = { render: () => <PageHeading title="Projects" description="Manage your team's projects." actions={<Button>New project</Button>} /> }

function SearchFilterExample() {
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState('all')
  return <SearchFilterBar query={query} searchLabel="Search projects" onQueryChange={setQuery} filterLabel="Status" filterValue={filter} filterOptions={[{ value: 'all', label: 'All statuses' }, { value: 'active', label: 'Active' }, { value: 'archived', label: 'Archived' }]} onFilterChange={setFilter} />
}
export const SearchFilters: Story = { render: () => <SearchFilterExample /> }

function ConfirmationExample() {
  const [open, setOpen] = useState(false)
  return <><Button variant="danger" onClick={() => setOpen(true)}>Delete project</Button><ConfirmationDialog open={open} title="Delete project?" description="This action cannot be undone." confirmLabel="Delete" onConfirm={() => setOpen(false)} onOpenChange={setOpen} /></>
}
export const ConfirmationDialogs: Story = { render: () => <ConfirmationExample /> }
function ActionMenuExample() {
  const [selection, setSelection] = useState('No action selected')
  return <><ActionMenu items={[{ label: 'Edit', onSelect: () => setSelection('Edit selected') }, { label: 'Archive', onSelect: () => setSelection('Archive selected') }]} /><p role="status">{selection}</p></>
}
export const ActionMenus: Story = { render: () => <ActionMenuExample /> }

function ToastExample() {
  const [visible, setVisible] = useState(false)
  return <><Button onClick={() => setVisible(true)}>Show notification</Button><ToastHost />{visible && <Toast message="Changes saved" onDismiss={() => setVisible(false)} />}</>
}
export const Toasts: Story = { render: () => <ToastExample /> }
export const EmptyStates: Story = { render: () => <EmptyState title="No projects yet" description="Create a project to get started." action={<Button>New project</Button>} /> }

const members = [{ id: 'ada', name: 'Ada Lovelace', role: 'Owner' }, { id: 'grace', name: 'Grace Hopper', role: 'Member' }]
export const ResponsiveDataViews: Story = { render: () => <ResponsiveDataView caption="Workspace members" rows={members} rowKey={row => row.id} columns={[{ key: 'name', header: 'Name', render: row => row.name }, { key: 'role', header: 'Role', render: row => row.role }]} cardTitle={row => row.name} cardDetails={row => <><dt>Role</dt><dd>{row.role}</dd></>} /> }

function PaginationExample() {
  const [page, setPage] = useState(2)
  return <Pagination page={page} pageCount={5} onPageChange={setPage} />
}
export const Paginations: Story = { render: () => <PaginationExample /> }
export const FormActionBars: Story = { render: () => <FormActionBar><Button variant="secondary">Cancel</Button><Button>Save changes</Button></FormActionBar> }
