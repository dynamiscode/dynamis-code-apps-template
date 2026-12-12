import { Toggle as UIToggle } from '@ui-sdk/react/toggle'

type ToggleProps = Parameters<typeof UIToggle>[0]

export function Toggle(props: ToggleProps) {
  return <UIToggle {...props} className={`ui-toggle ${props.className ?? ''}`} />
}
