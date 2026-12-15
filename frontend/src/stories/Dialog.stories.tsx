import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { useState } from 'react'
import { Button } from '../components/ui/button'
import { Dialog } from '../components/ui/dialog'

function DialogPreview() {
  const [open, setOpen] = useState(false)

  return (
    <>
      <Button onClick={() => setOpen(true)}>View project details</Button>
      <Dialog open={open} onClose={() => setOpen(false)} title="Project details" closeLabel="Close dialog">
        <p>A shared workspace for planning the next release.</p>
        <Button onClick={() => setOpen(false)}>Done</Button>
      </Dialog>
    </>
  )
}

const meta = { title: 'Components/Dialog', component: DialogPreview } satisfies Meta<typeof DialogPreview>
export default meta
type Story = StoryObj<typeof meta>
export const Default: Story = {}
