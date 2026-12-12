export async function confirmedAction(confirmed: boolean, action: () => Promise<void>): Promise<void> {
  if (confirmed) await action()
}
