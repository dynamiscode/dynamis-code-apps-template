export const NEW_CONVERSATION_DRAFT = 'new'

export function assistantDraftKey(conversationId: string | null | undefined): string {
  return conversationId ?? NEW_CONVERSATION_DRAFT
}

export function assistantDraftFor(
  drafts: Record<string, string>,
  conversationId: string | null | undefined,
): string {
  return drafts[assistantDraftKey(conversationId)] ?? ''
}

export function withAssistantDraft(
  drafts: Record<string, string>,
  conversationId: string | null | undefined,
  draft: string,
): Record<string, string> {
  const key = assistantDraftKey(conversationId)
  if (draft === '') {
    if (!(key in drafts)) return drafts
    const next = { ...drafts }
    delete next[key]
    return next
  }
  if (drafts[key] === draft) return drafts
  return { ...drafts, [key]: draft }
}

export function safeConversationsReturnHref(workspaceId: number, raw: unknown): string {
  const fallback = `/workspaces/${workspaceId}/conversations`
  if (typeof raw !== 'string') return fallback
  const prefix = fallback
  if (raw.length > 2048) return fallback
  if (raw !== prefix && !raw.startsWith(`${prefix}?`)) return fallback
  if (raw.includes('#') || /[\r\n]/.test(raw)) return fallback
  return raw
}
