import * as React from 'react'
import { Label as LabelPrimitive } from '@ui-sdk/react/label'

// SDK Label renders a native <label>; standalone it preserves an explicit
// htmlFor and makes a press reach non-labelable button controls (checkbox).
// Local API (native label props + caller className) stays unchanged.
function Label({ className, ...props }: React.ComponentProps<'label'>) {
  return (
    <LabelPrimitive
      {...(props as React.ComponentProps<'label'>)}
      data-slot="label"
      className={className}
    />
  )
}

export { Label }
