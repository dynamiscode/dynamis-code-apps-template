import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../components/ui/tabs'

const meta = {
  title: 'Components/Tabs',
  component: Tabs,
} satisfies Meta<typeof Tabs>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {
  render: () => (
    <Tabs defaultValue="overview" className="max-w-md">
      <TabsList aria-label="Project sections">
        <TabsTrigger value="overview">Overview</TabsTrigger>
        <TabsTrigger value="activity">Activity</TabsTrigger>
        <TabsTrigger value="reports" disabled>Reports</TabsTrigger>
      </TabsList>
      <TabsContent value="overview" className="py-3 text-sm">Your project is on track.</TabsContent>
      <TabsContent value="activity" className="py-3 text-sm">The project was updated yesterday.</TabsContent>
      <TabsContent value="reports" className="py-3 text-sm">Reports are not yet available.</TabsContent>
    </Tabs>
  ),
}
