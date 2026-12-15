import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Avatar, AvatarFallback, AvatarImage } from '../components/ui/avatar'

const meta = { title: 'Components/Avatar', component: Avatar } satisfies Meta<typeof Avatar>
export default meta
type Story = StoryObj<typeof meta>

export const Fallback: Story = { render: () => <Avatar><AvatarFallback><span aria-hidden="true">AL</span><span className="sr-only">Ada Lovelace</span></AvatarFallback></Avatar> }
export const Image: Story = { render: () => <Avatar><AvatarImage src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 40 40'%3E%3Crect width='40' height='40' fill='%23cbd5e1'/%3E%3Ccircle cx='20' cy='15' r='8' fill='%23475569'/%3E%3Cpath d='M5 40a15 15 0 0 1 30 0' fill='%23475569'/%3E%3C/svg%3E" alt="Ada Lovelace" /><AvatarFallback><span aria-hidden="true">AL</span><span className="sr-only">Ada Lovelace</span></AvatarFallback></Avatar> }
export const Sizes: Story = { render: () => <div className="flex items-center gap-4">{(['sm', 'default', 'lg'] as const).map(size => <Avatar key={size} size={size}><AvatarFallback><span aria-hidden="true">AL</span><span className="sr-only">Ada Lovelace</span></AvatarFallback></Avatar>)}</div> }
