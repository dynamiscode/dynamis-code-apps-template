// DC-R22: hidden inputs preserving search params inside GET forms.
// Falsy scalar values (''/0/false/null/undefined) are omitted, matching the
// `value ? <input type="hidden" … /> : null` sites this replaces; array
// values render one input per element (e.g. repeated `filter`). Entry order
// and values are preserved exactly.
export type HiddenInputValue = string | number | readonly string[] | null | undefined | false

export type HiddenInputField = readonly [name: string, value: HiddenInputValue]

export function HiddenInputs({ fields }: { fields: readonly HiddenInputField[] | Record<string, HiddenInputValue> }) {
  const entries: readonly HiddenInputField[] = Array.isArray(fields) ? fields : Object.entries(fields)
  const inputs: React.ReactNode[] = []
  for (const [name, value] of entries) {
    if (Array.isArray(value)) {
      value.forEach((item, index) => {
        inputs.push(<input key={`${name}-${index}`} type="hidden" name={name} value={String(item)} />)
      })
    } else if (value) {
      inputs.push(<input key={name} type="hidden" name={name} value={String(value)} />)
    }
  }
  return <>{inputs}</>
}
