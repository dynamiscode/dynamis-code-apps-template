import * as React from 'react'
import { Label as LabelPrimitive } from '@ui-sdk/react/label'

// Mirror of frontend ui/label.tsx (SDK-013). SDK Label renders a native
// <label>; standalone it preserves an explicit htmlFor and makes a press
// reach non-labelable button controls (checkbox). Local API (native label
// props + caller className) stays unchanged. This is the ui/ twin beside
// atoms.tsx `Label` (which shadows by import path, SDK-036 §2) — atoms is
// untouched and keeps serving its existing callers.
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
