import type { Locale } from '../lib/locale'

export type StageKind = 'open' | 'won' | 'lost'

export type StageEditorCopy = {
  groups: Record<StageKind, string>
  unnamedStage: string
  stageNamePlaceholder: string
  newStageNamePlaceholder: string
  newStageNameLabel: string
  newStageBadge: string
  newStageHint: string
  newStageCount: string
  cancelNewStage: string
  stageNameLabel: string
  groupSelectLabel: string
  removeStage: string
  addStage: Record<StageKind, string>
  groupEmpty: string
  dragToReorder: string
  reorderLabel: string
  rowMenu: string
  moveUp: string
  moveDown: string
  moveTo: string
  archiveStage: string
  keyboardHelp: string
  dragging: string
  groupChangeHint: string
  movedPosition: string
  movedGroupPosition: string
  canceled: string
  stageNameRequired: string
  stageNameTooLong: string
  engagementCount: string
  archivedTitle: string
  archivedNote: string
  archivedBadge: string
}

export function formatStageCopy(template: string, values: Record<string, string | number>): string {
  return template.replace(/\{(\w+)\}/g, (match, key: string) => {
    const value = values[key]
    return value === undefined ? match : String(value)
  })
}

export const STAGE_EDITOR_COPY: Record<Locale, StageEditorCopy> = {
  en: {
    groups: { open: 'Open', won: 'Won', lost: 'Lost' },
    unnamedStage: 'Unnamed stage',
    stageNamePlaceholder: 'Stage name',
    newStageNamePlaceholder: 'New stage name',
    newStageNameLabel: 'New stage name in {group}',
    newStageBadge: 'New stage',
    newStageHint: 'Press Enter to add this stage.',
    newStageCount: '{count} new',
    cancelNewStage: 'Cancel new stage in {group}',
    stageNameLabel: 'Stage name {position} in {group}',
    groupSelectLabel: 'Group for {name}',
    removeStage: 'Remove {name}',
    addStage: { open: 'Add Open stage', won: 'Add Won stage', lost: 'Add Lost stage' },
    groupEmpty: 'No stages in this group.',
    dragToReorder: 'Drag to reorder',
    reorderLabel: 'Reorder {name}. Drag, or press Alt and arrow keys, or open the stage menu.',
    rowMenu: 'Stage actions for {name}',
    moveUp: 'Move up',
    moveDown: 'Move down',
    moveTo: 'Move to {group}',
    archiveStage: 'Archive {name}',
    keyboardHelp: 'Drag to reorder a stage. Open its menu for Move up and Move down, or focus the drag handle and press Alt and arrow keys.',
    dragging: 'Dragging “{name}”. Drop to place it.',
    groupChangeHint: 'Moving “{name}” from {from} to {to}. Drop to change its group.',
    movedPosition: '{name} moved to position {position} of {count} {group} stages.',
    movedGroupPosition: '{name} moved from {from} to {to}, position {position} of {count} {group} stages.',
    canceled: 'Move canceled. Original order restored.',
    stageNameRequired: 'Enter a name for this stage.',
    stageNameTooLong: 'Use at most 200 characters.',
    engagementCount: '{count} engagements',
    archivedTitle: 'Archived stages',
    archivedNote: 'Archived stages are read-only. Work can still be moved out.',
    archivedBadge: 'Archived',
  },
  es: {
    groups: { open: 'Abierta', won: 'Ganada', lost: 'Perdida' },
    unnamedStage: 'Etapa sin nombre',
    stageNamePlaceholder: 'Nombre de la etapa',
    newStageNamePlaceholder: 'Nombre de la nueva etapa',
    newStageNameLabel: 'Nombre de la nueva etapa en {group}',
    newStageBadge: 'Etapa nueva',
    newStageHint: 'Pulsa Enter para añadir esta etapa.',
    newStageCount: '{count} por guardar',
    cancelNewStage: 'Cancelar la nueva etapa en {group}',
    stageNameLabel: 'Nombre de la etapa {position} en {group}',
    groupSelectLabel: 'Grupo para {name}',
    removeStage: 'Quitar {name}',
    addStage: { open: 'Añadir etapa abierta', won: 'Añadir etapa ganada', lost: 'Añadir etapa perdida' },
    groupEmpty: 'No hay etapas en este grupo.',
    dragToReorder: 'Arrastra para reordenar',
    reorderLabel: 'Reordenar {name}. Arrastra, pulsa Alt y las flechas, o abre el menú de la etapa.',
    rowMenu: 'Acciones de la etapa {name}',
    moveUp: 'Subir',
    moveDown: 'Bajar',
    moveTo: 'Mover a {group}',
    archiveStage: 'Archivar {name}',
    keyboardHelp: 'Arrastra una etapa para reordenarla. Abre su menú para Subir y Bajar, o enfoca el asa de arrastre y pulsa Alt y las flechas.',
    dragging: 'Arrastrando «{name}». Suéltala para colocarla.',
    groupChangeHint: 'Moviendo «{name}» de {from} a {to}. Suéltala para cambiar su grupo.',
    movedPosition: '«{name}» se movió a la posición {position} de {count} etapas {group}.',
    movedGroupPosition: '«{name}» se movió de {from} a {to}, posición {position} de {count} etapas {group}.',
    canceled: 'Movimiento cancelado. Se restauró el orden original.',
    stageNameRequired: 'Escribe un nombre para esta etapa.',
    stageNameTooLong: 'Usa como máximo 200 caracteres.',
    engagementCount: '{count} gestiones',
    archivedTitle: 'Etapas archivadas',
    archivedNote: 'Las etapas archivadas son de solo lectura. Las gestiones todavía se pueden mover fuera de ellas.',
    archivedBadge: 'Archivada',
  },
}
