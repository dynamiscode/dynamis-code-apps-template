export function receivableClientLabel(client: { clientName?: string; clientId: number }, es: boolean) {
  return client.clientName?.trim() || (es
    ? `Nombre no disponible · Cliente #${client.clientId}`
    : `Name unavailable · Client #${client.clientId}`)
}
