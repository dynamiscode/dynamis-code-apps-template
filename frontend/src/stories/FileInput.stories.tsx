import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { FileInput } from '../components/ui/file-input'

const meta = {
  title: 'Components/FileInput',
  component: FileInput,
  args: {
    'aria-label': 'Upload documents',
    trigger: 'Choose files',
    removeLabel: (fileName) => `Remove ${fileName}`,
    multiple: true,
  },
} satisfies Meta<typeof FileInput>

export default meta
type Story = StoryObj<typeof meta>

export const Default: Story = {}
export const Disabled: Story = { args: { disabled: true } }
export const Invalid: Story = { args: { error: true } }
