import type { StageKind } from './stage-editor-copy'

export type StageEditorStage = {
  id: string
  name: string
  kind: StageKind
  archived?: boolean
  count?: number
  pending?: boolean
}

export type StageMove = {
  stageId: string
  kind: StageKind
  beforeId: string
  fromKind: StageKind
}

export function applyStageMove(stages: StageEditorStage[], move: StageMove): StageEditorStage[] {
  const fromIndex = stages.findIndex((stage) => stage.id === move.stageId)
  if (fromIndex < 0) return stages
  const moved = { ...stages[fromIndex], kind: move.kind }
  const rest = stages.filter((stage) => stage.id !== move.stageId)
  if (move.beforeId) {
    const beforeIndex = rest.findIndex((stage) => stage.id === move.beforeId)
    if (beforeIndex >= 0) {
      rest.splice(beforeIndex, 0, moved)
      return rest
    }
  }
  let lastOfKind = -1
  for (let index = 0; index < rest.length; index++) {
    if (rest[index].kind === move.kind && !rest[index].archived) lastOfKind = index
  }
  if (lastOfKind >= 0) {
    rest.splice(lastOfKind + 1, 0, moved)
    return rest
  }
  return [...rest, moved]
}
