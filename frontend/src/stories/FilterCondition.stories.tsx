import { useState } from 'react'
import type { Meta, StoryObj } from '@storybook/tanstack-react'
import { FilterConditionEditor } from '../components/FilterCondition'

function StatusFilter() {
  const [field, setField] = useState('status')
  const [value, setValue] = useState('active')
  const [visible, setVisible] = useState(true)

  if (!visible) return <p>Condition removed</p>
  return (
    <FilterConditionEditor
      field={field}
      fields={[{ value: 'status', label: 'Status' }]}
      onFieldChange={setField}
      operator="is"
      value={{ kind: 'select', name: 'status', value, onChange: setValue, options: [{ value: 'active', label: 'Active' }, { value: 'inactive', label: 'Inactive' }] }}
      labels={{ field: 'Field', operator: 'Operator', value: 'Value', remove: 'Remove condition' }}
      onRemove={() => setVisible(false)}
    />
  )
}

const meta = { title: 'Components/Filter condition', component: StatusFilter } satisfies Meta<typeof StatusFilter>
export default meta
type Story = StoryObj<typeof meta>
export const ActiveStatus: Story = {}
