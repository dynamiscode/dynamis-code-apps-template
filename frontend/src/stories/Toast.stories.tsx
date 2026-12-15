import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { useEffect } from 'react'
import { Button } from '../components/ui/button'
import { ToastHost, toaster } from '../components/ui/toast'

function ToastPreview() {
  useEffect(() => () => { toaster.dismiss() }, [])

  return (
    <>
      <Button onClick={() => toaster({ title: 'Changes saved', duration: Infinity, cancel: { label: 'Dismiss notification' } })}>
        Show notification
      </Button>
      <ToastHost />
    </>
  )
}

const meta = { title: 'Components/Toast', component: ToastPreview } satisfies Meta<typeof ToastPreview>
export default meta
type Story = StoryObj<typeof meta>
export const Default: Story = {}
