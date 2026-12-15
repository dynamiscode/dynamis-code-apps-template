import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Alert, Badge, Button, Checkbox, FieldError, Icon, Input, Label, Link, Progress, Radio, Skeleton, Switch } from '../components/ui/atoms'

const meta = { title: 'Starter/Atoms' } satisfies Meta
export default meta
type Story = StoryObj<typeof meta>

export const Buttons: Story = { render: () => <div className="flex flex-wrap gap-2"><Button>Save</Button><Button variant="secondary">Cancel</Button><Button variant="danger">Delete</Button><Button variant="quiet">More</Button><Button loading>Saving</Button></div> }
export const Links: Story = { render: () => <Link href="#details">View details</Link> }
export const Labels: Story = { render: () => <div className="atom-field"><Label htmlFor="atom-name">Name</Label><Input id="atom-name" placeholder="Your name" /></div> }
export const Inputs: Story = { render: () => <div className="atom-field"><Label htmlFor="atom-email">Email</Label><Input id="atom-email" type="email" defaultValue="ada@example.com" /></div> }
export const Checkboxes: Story = { render: () => <label className="flex items-center gap-2"><Checkbox defaultChecked /> Email updates</label> }
export const Radios: Story = { render: () => <fieldset><legend>Plan</legend><label className="flex items-center gap-2"><Radio name="plan" defaultChecked /> Monthly</label><label className="flex items-center gap-2"><Radio name="plan" /> Yearly</label></fieldset> }
export const Switches: Story = { render: () => <label className="flex items-center gap-2"><Switch defaultChecked /> Notifications</label> }
export const FieldErrors: Story = { render: () => <div className="atom-field"><Label htmlFor="invalid-email">Email</Label><Input id="invalid-email" type="email" aria-invalid="true" aria-describedby="email-error" defaultValue="invalid" /><FieldError id="email-error">Enter a valid email address.</FieldError></div> }
export const Badges: Story = { render: () => <div className="flex gap-2"><Badge>Open</Badge><Badge tone="priority">Priority</Badge><Badge tone="overdue">Overdue</Badge><Badge tone="success">Complete</Badge></div> }
export const Alerts: Story = { render: () => <div className="space-y-2"><Alert>New updates are available.</Alert><Alert tone="success">Changes saved.</Alert><Alert tone="warning">Your session will expire soon.</Alert><Alert tone="error">Changes could not be saved.</Alert></div> }
export const Skeletons: Story = { render: () => <div aria-label="Loading profile" className="space-y-2"><Skeleton className="h-5 w-40" /><Skeleton className="h-4 w-64" /></div> }
export const ProgressBars: Story = { render: () => <div className="w-80 space-y-4"><Progress aria-label="Upload progress" value={0.65} /><Progress aria-label="Connecting" /></div> }
export const Icons: Story = { render: () => <div className="flex gap-4">{(['check', 'alert', 'arrow', 'loader', 'calendar', 'search'] as const).map(name => <Icon key={name} name={name} aria-label={name} role="img" className="size-6" />)}</div> }
