import type { AssistantReferenceInput } from '../server/private-ui-types'
import { assistantDraftKey } from './assistant-drafts'

export type { AssistantReferenceInput }

export const MAX_ASSISTANT_REFERENCES = 8

export type AssistantReferenceType =
  | 'client'
  | 'engagement'
  | 'file'
  | 'clients'
  | 'engagements'
  | 'files'
  | 'transactions'

export type AssistantReferenceDraft = {
  key: string
  kind: 'record' | 'list'
  type: AssistantReferenceType
  id?: string
  query?: string
  label: string
  summary?: string
  available?: boolean | null
}

let localReferenceCounter = 0

export function newAssistantReferenceKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  localReferenceCounter += 1
  return `ref-${Date.now()}-${localReferenceCounter}`
}

export function makeAssistantRecordReference(
  type: 'client' | 'engagement' | 'file',
  id: string,
  label: string,
  summary?: string,
): AssistantReferenceDraft {
  return { key: newAssistantReferenceKey(), kind: 'record', type, id, label, summary, available: null }
}

export function makeAssistantListReference(
  type: 'clients' | 'engagements' | 'files' | 'transactions',
  query: string,
  label: string,
  summary?: string,
): AssistantReferenceDraft {
  return { key: newAssistantReferenceKey(), kind: 'list', type, query, label, summary, available: null }
}

export function toAssistantReferenceInput(reference: AssistantReferenceDraft): AssistantReferenceInput {
  if (reference.kind === 'record') {
    return { kind: 'record', type: reference.type, id: reference.id ?? '' }
  }
  return { kind: 'list', type: reference.type, query: reference.query ?? '' }
}

export function assistantReferencesFor(
  references: Record<string, AssistantReferenceDraft[]>,
  conversationId: string | null | undefined,
): AssistantReferenceDraft[] {
  return references[assistantDraftKey(conversationId)] ?? []
}

export function withAssistantReferences(
  references: Record<string, AssistantReferenceDraft[]>,
  conversationId: string | null | undefined,
  next: AssistantReferenceDraft[],
): Record<string, AssistantReferenceDraft[]> {
  const key = assistantDraftKey(conversationId)
  if (next.length === 0) {
    if (!(key in references)) return references
    const copy = { ...references }
    delete copy[key]
    return copy
  }
  return { ...references, [key]: next }
}

export function appendAssistantReference(
  references: AssistantReferenceDraft[],
  reference: AssistantReferenceDraft,
): AssistantReferenceDraft[] {
  if (references.length >= MAX_ASSISTANT_REFERENCES) return references
  return [...references, reference]
}

export function removeAssistantReference(
  references: AssistantReferenceDraft[],
  key: string,
): AssistantReferenceDraft[] {
  return references.filter((reference) => reference.key !== key)
}

export function hasUnavailableReference(references: AssistantReferenceDraft[]): boolean {
  return references.some((reference) => reference.available === false)
}

export function listReferenceQuery(
  search: Record<string, unknown>,
  keys: readonly string[],
): string {
  const params = new URLSearchParams()
  for (const key of keys) {
    const value = search[key]
    if (Array.isArray(value)) {
      for (const entry of value) {
        if (typeof entry === 'string' && entry !== '') params.append(key, entry)
        else if (typeof entry === 'number' && Number.isFinite(entry)) params.append(key, String(entry))
      }
    } else if (typeof value === 'string' && value !== '') {
      params.set(key, value)
    } else if (typeof value === 'number' && Number.isFinite(value)) {
      params.set(key, String(value))
    }
  }
  return params.toString()
}

export function referenceDisplay(reference: AssistantReferenceDraft): { label: string; summary: string; available: boolean | null } {
  return {
    label: reference.label,
    summary: reference.summary ?? '',
    available: reference.available ?? null,
  }
}
