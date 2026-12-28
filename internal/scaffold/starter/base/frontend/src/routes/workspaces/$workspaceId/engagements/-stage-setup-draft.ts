import type { StageEditorStage } from '../../../../components/stage-editor-model'
import type { StageKind } from '../../../../components/stage-editor-copy'

export type SetupFlowKey = 'simple' | 'sales' | 'client-work' | 'blank'
export type SetupDraftEntry = { stages: StageEditorStage[]; baseline: StageEditorStage[] }
export type SetupState = { activeFlow: SetupFlowKey; drafts: Record<SetupFlowKey, SetupDraftEntry> }

export const SETUP_FLOW_KEYS: readonly SetupFlowKey[] = ['simple', 'sales', 'client-work', 'blank']
const STAGE_KINDS: readonly StageKind[] = ['open', 'won', 'lost']
export const DEFAULT_SETUP_FLOW: SetupFlowKey = 'simple'
export const SETUP_STORAGE_PREFIX = 'dynamis:stage-setup:v2:'
export const MAX_STORED_STAGES = 200
export const MAX_STORED_NAME = 10_000

export function setupStorageKey(workspaceId: number, actorId: number): string {
  return `${SETUP_STORAGE_PREFIX}${workspaceId}:${actorId}`
}

export function isSetupFlowKey(value: unknown): value is SetupFlowKey {
  return typeof value === 'string' && (SETUP_FLOW_KEYS as readonly string[]).includes(value)
}

export function parseStoredStages(value: unknown): StageEditorStage[] | null {
  if (!Array.isArray(value) || value.length > MAX_STORED_STAGES) return null
  const seenIds = new Set<string>()
  const stages: StageEditorStage[] = []
  for (const item of value) {
    if (!item || typeof item !== 'object') return null
    const candidate = item as Record<string, unknown>
    const { id, name, kind } = candidate
    if (typeof id !== 'string' || id.length === 0 || id.length > 200 || seenIds.has(id)) return null
    if (typeof name !== 'string' || name.length > MAX_STORED_NAME) return null
    if (typeof kind !== 'string' || !STAGE_KINDS.includes(kind as StageKind)) return null
    seenIds.add(id)
    stages.push({ id, name, kind: kind as StageKind })
  }
  return stages
}

export function parseSetupSnapshot(
  raw: string | null,
  initial: SetupState,
  createBaseline: (flow: SetupFlowKey) => StageEditorStage[],
): { state: SetupState; nextExtraStageId: number } {
  if (!raw) return { state: initial, nextExtraStageId: 0 }
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object') return { state: initial, nextExtraStageId: 0 }
    const data = parsed as Record<string, unknown>
    const restoredDrafts = { ...initial.drafts }
    let nextExtraStageId = 0
    const storedDrafts = data.drafts && typeof data.drafts === 'object'
      ? data.drafts as Record<string, unknown>
      : null
    if (storedDrafts) {
      for (const key of SETUP_FLOW_KEYS) {
        const rawEntry = storedDrafts[key]
        if (!rawEntry || typeof rawEntry !== 'object') continue
        const entry = rawEntry as Record<string, unknown>
        const stages = parseStoredStages(entry.stages)
        if (!stages) continue
        const parsedBaseline = parseStoredStages(entry.baseline)
        const baseline = parsedBaseline && parsedBaseline.length > 0 ? parsedBaseline : createBaseline(key)
        restoredDrafts[key] = { stages, baseline }
        for (const stage of [...stages, ...baseline]) {
          const match = /^extra-(\d+)$/.exec(stage.id)
          if (match) nextExtraStageId = Math.max(nextExtraStageId, Number(match[1]) + 1)
        }
      }
    }
    return {
      state: {
        activeFlow: isSetupFlowKey(data.activeFlow) ? data.activeFlow : initial.activeFlow,
        drafts: restoredDrafts,
      },
      nextExtraStageId,
    }
  } catch {
    return { state: initial, nextExtraStageId: 0 }
  }
}

export function serializeSetupSnapshot(
  activeFlow: SetupFlowKey,
  drafts: Partial<Record<SetupFlowKey, SetupDraftEntry>>,
): string {
  return JSON.stringify({ activeFlow, drafts })
}

export function removeSetupFlowDraft(raw: string | null, flow: SetupFlowKey): string | null {
  if (!raw) return null
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object') return null
    const data = parsed as Record<string, unknown>
    const storedDrafts = data.drafts && typeof data.drafts === 'object'
      ? { ...(data.drafts as Record<string, unknown>) }
      : {}
    delete storedDrafts[flow]
    return JSON.stringify({ ...data, drafts: storedDrafts })
  } catch {
    return null
  }
}
