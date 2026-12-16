import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { useState } from 'react'
import { AlertDialog } from '../components/ui/alert-dialog'
import { Button } from '../components/ui/button'

function AlertDialogPreview() {
  const [open, setOpen] = useState(false)
  const [archived, setArchived] = useState(false)

  return (
    <>
      <Button onClick={() => setOpen(true)}>Archive project</Button>
      <p aria-live="polite">{archived ? 'Project archived.' : 'Project is active.'}</p>
      <AlertDialog
        open={open}
        onOpenChange={setOpen}
        title="Archive project?"
        description="The project will no longer appear in your active projects."
        confirmLabel="Archive project"
        confirmVariant="destructive"
        onConfirm={() => setArchived(true)}
      />
    </>
  )
}

const meta = { title: 'Components/AlertDialog', component: AlertDialogPreview } satisfies Meta<typeof AlertDialogPreview>
export default meta
type Story = StoryObj<typeof meta>
export const Default: Story = {}
