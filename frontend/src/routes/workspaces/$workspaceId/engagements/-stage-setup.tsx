import { useCallback, useEffect, useRef, useState } from 'react'
import { Check, RotateCcw } from 'lucide-react'
import { getRouteApi, Link, useBlocker, useLocation } from '@tanstack/react-router'
import { goToLogin } from '../../../../lib/auth-redirects'
import { Badge } from '../../../../components/ui/badge'
import { Button, buttonVariants } from '../../../../components/ui/button'
import {
  STAGE_EDITOR_COPY,
  STAGE_KINDS,
  StageEditor,
  StageEditorNotice,
  StageSaveBar,
  StageSequence,
  applyStageMove,
  formatStageCopy,
  type StageEditorCopy,
  type StageEditorHandle,
  type StageEditorStage,
  type StageKind,
  type StageMove,
} from '../../../../components/stage-editor'
import { loadEngagementStages, createEngagementStageConfiguration, type EngagementStagesLoadResult } from '../../../../server/engagement-stages'
import { settingsPageById } from '../../../../settings-manifest.gen'
import { SettingsLink } from '../../../../settings/SettingsLink'
import type { Locale } from '../../../../lib/locale'
import { applyWorkspaceTerms } from '../../../../lib/workspace-terms'
import {
  DEFAULT_SETUP_FLOW,
  SETUP_FLOW_KEYS,
  parseSetupSnapshot,
  removeSetupFlowDraft,
  serializeSetupSnapshot,
  setupStorageKey,
  type SetupDraftEntry,
  type SetupFlowKey,
} from './-stage-setup-draft'

type SetupCopy = StageEditorCopy & {
  loading: string
  loadFailed: string
  retry: string
  noPermissionTitle: string
  noPermissionBody: string
  title: string
  description: string
  requirement: string
  chooseFlow: string
  flowEditorTitle: string
  stagesCount: string
  groupCount: string
  defaultFlow: string
  selectedFlow: string
  useThisFlow: string
  startBlank: string
  blankName: string
  blankSummary: string
  unsavedDraft: string
  loadedTemplate: string
  draftRestored: string
  restoreTemplate: string
  restoredTemplate: string
  unsaved: string
  noChanges: string
  save: string
  saving: string
  saveDisabledNames: string
  openRequired: string
  saveFailed: string
  stale: string
  check: string
  uncertain: string
  forbidden: string
  removedStage: string
  undo: string
  restoredRemoved: string
  savedNotice: string
  savedTitle: string
  savedDescription: string
  create: string
  manageStages: string
  backToEngagements: string
  firstStage: string
  leaveTitle: string
  leaveBody: string
  discard: string
  keepEditing: string
  noScriptNotice: string
  templateName: Record<'simple' | 'sales' | 'client-work', string>
  stageNames: Record<string, string>
}

const SETUP_COPY: Record<Locale, SetupCopy> = {
  en: {
    ...STAGE_EDITOR_COPY.en,
    loading: 'Loading stage setup…',
    loadFailed: 'Unable to load stage setup.',
    retry: 'Try again',
    noPermissionTitle: 'Stages need to be set up',
    noPermissionBody: 'Ask a workspace administrator to set up stages before you create engagements.',
    title: 'Set up engagement stages',
    description: 'Choose a starting flow, then adjust its stages for how your work moves.',
    requirement: 'You need at least one Open stage. Won and Lost stages are optional.',
    chooseFlow: 'Choose a starting flow.',
    flowEditorTitle: 'Stages in {name}',
    stagesCount: '{count} stages',
    groupCount: '{count} {group}',
    defaultFlow: 'Default',
    selectedFlow: 'Selected',
    useThisFlow: 'Use this flow',
    startBlank: 'Start blank',
    blankName: 'Blank setup',
    blankSummary: 'Start with one Open stage, then add stages as you need them.',
    unsavedDraft: 'Unsaved draft',
    loadedTemplate: 'Loaded “{name}” as a draft.',
    draftRestored: 'Restored your “{name}” draft.',
    restoreTemplate: 'Restore template',
    restoredTemplate: 'Restored “{name}” to its original stages.',
    unsaved: 'Unsaved changes',
    noChanges: 'No changes',
    save: 'Use these stages',
    saving: 'Saving…',
    saveDisabledNames: 'Enter a name for every stage to save.',
    openRequired: 'Add at least one Open stage to save.',
    saveFailed: 'The stages could not be saved. Review them and try again.',
    stale: 'Different stages are already active. Your draft was not applied.',
    check: 'Check saved stages',
    uncertain: 'We couldn’t confirm whether your stages were saved. Check again before saving.',
    forbidden: 'You do not have permission to save stages.',
    removedStage: 'Removed “{name}”.',
    undo: 'Undo',
    restoredRemoved: 'Stage restored.',
    savedNotice: 'Stages saved.',
    savedTitle: 'Stages are ready',
    savedDescription: 'Engagements can now move through these stages.',
    create: 'Create engagement',
    manageStages: 'Manage stages',
    backToEngagements: 'Back to engagements',
    firstStage: 'New engagements will start in {name}.',
    leaveTitle: 'Discard unsaved stage changes?',
    leaveBody: 'You’ll lose unsaved stage changes in every flow.',
    discard: 'Discard changes',
    keepEditing: 'Keep editing',
    noScriptNotice: 'JavaScript is required to edit stages here. Open Manage stages to use the native stage forms.',
    templateName: { simple: 'Simple pipeline', sales: 'Sales pipeline', 'client-work': 'Client work' },
    stageNames: {
      init: 'Initial',
      won: 'Won',
      lost: 'Lost',
      qualified: 'Qualified',
      proposal: 'Proposal',
      newLead: 'New lead',
      contacted: 'Contacted',
      negotiation: 'Negotiation',
      intake: 'Intake',
      inProgress: 'In progress',
      inReview: 'In review',
      delivered: 'Delivered',
    },
  },
  es: {
    ...STAGE_EDITOR_COPY.es,
    loading: 'Cargando configuración de etapas…',
    loadFailed: 'No se pudo cargar la configuración de etapas.',
    retry: 'Volver a intentar',
    noPermissionTitle: 'Hay que configurar las etapas',
    noPermissionBody: 'Pide a un administrador del espacio de trabajo que configure las etapas antes de crear gestiones.',
    title: 'Configurar etapas de gestión',
    description: 'Elige un flujo inicial y ajusta sus etapas según cómo avanza tu trabajo.',
    requirement: 'Necesitas al menos una etapa abierta. Las etapas ganada y perdida son opcionales.',
    chooseFlow: 'Elige un flujo inicial.',
    flowEditorTitle: 'Etapas de {name}',
    stagesCount: '{count} etapas',
    groupCount: '{count} {group}',
    defaultFlow: 'Predeterminado',
    selectedFlow: 'Seleccionado',
    useThisFlow: 'Usar este flujo',
    startBlank: 'Empezar en blanco',
    blankName: 'Configuración en blanco',
    blankSummary: 'Empieza con una etapa abierta y añade las etapas que necesites.',
    unsavedDraft: 'Borrador sin guardar',
    loadedTemplate: 'Se cargó «{name}» como borrador.',
    draftRestored: 'Se restauró tu borrador de «{name}».',
    restoreTemplate: 'Restaurar plantilla',
    restoredTemplate: 'Se restauraron las etapas originales de «{name}».',
    unsaved: 'Cambios sin guardar',
    noChanges: 'Sin cambios',
    save: 'Usar estas etapas',
    saving: 'Guardando…',
    saveDisabledNames: 'Escribe un nombre para cada etapa antes de guardar.',
    openRequired: 'Añade al menos una etapa abierta antes de guardar.',
    saveFailed: 'No se pudieron guardar las etapas. Revísalas e inténtalo de nuevo.',
    stale: 'Ya hay otras etapas activas. Tu borrador no se aplicó.',
    check: 'Comprobar etapas guardadas',
    uncertain: 'No pudimos confirmar si se guardaron las etapas. Vuelve a comprobarlo antes de guardar.',
    forbidden: 'No tienes permiso para guardar etapas.',
    removedStage: 'Se quitó «{name}».',
    undo: 'Deshacer',
    restoredRemoved: 'Se restauró la etapa.',
    savedNotice: 'Etapas guardadas.',
    savedTitle: 'Las etapas están listas',
    savedDescription: 'Las gestiones ya pueden avanzar por estas etapas.',
    create: 'Crear gestión',
    manageStages: 'Gestionar etapas',
    backToEngagements: 'Volver a gestiones',
    firstStage: 'Las nuevas gestiones empezarán en {name}.',
    leaveTitle: '¿Descartar los cambios sin guardar de las etapas?',
    leaveBody: 'Perderás los cambios sin guardar en todos los flujos.',
    discard: 'Descartar cambios',
    keepEditing: 'Seguir editando',
    noScriptNotice: 'Se necesita JavaScript para editar etapas aquí. Abre Gestionar etapas para usar los formularios nativos de etapas.',
    templateName: { simple: 'Flujo simple', sales: 'Flujo de ventas', 'client-work': 'Trabajo de clientes' },
    stageNames: {
      init: 'Inicial',
      won: 'Ganada',
      lost: 'Perdida',
      qualified: 'Cualificado',
      proposal: 'Propuesta',
      newLead: 'Nuevo contacto',
      contacted: 'Contactado',
      negotiation: 'Negociación',
      intake: 'Recepción',
      inProgress: 'En progreso',
      inReview: 'En revisión',
      delivered: 'Entregado',
    },
  },
}

type TemplateStage = { name: string; kind: StageKind }
type TemplateDef = { id: 'simple' | 'sales' | 'client-work'; stages: TemplateStage[] }
type FlowKey = SetupFlowKey
type DraftEntry = SetupDraftEntry

const DEFAULT_FLOW: FlowKey = DEFAULT_SETUP_FLOW

const TEMPLATE_DEFS: TemplateDef[] = [
  {
    id: 'simple',
    stages: [
      { name: 'qualified', kind: 'open' },
      { name: 'proposal', kind: 'open' },
      { name: 'won', kind: 'won' },
      { name: 'lost', kind: 'lost' },
    ],
  },
  {
    id: 'sales',
    stages: [
      { name: 'newLead', kind: 'open' },
      { name: 'contacted', kind: 'open' },
      { name: 'proposal', kind: 'open' },
      { name: 'negotiation', kind: 'open' },
      { name: 'won', kind: 'won' },
      { name: 'lost', kind: 'lost' },
    ],
  },
  {
    id: 'client-work',
    stages: [
      { name: 'intake', kind: 'open' },
      { name: 'inProgress', kind: 'open' },
      { name: 'inReview', kind: 'open' },
      { name: 'delivered', kind: 'won' },
      { name: 'lost', kind: 'lost' },
    ],
  },
]

const FLOW_KEYS: readonly FlowKey[] = SETUP_FLOW_KEYS

let extraStageId = 0

function stagesAreEqual(left: StageEditorStage[], right: StageEditorStage[]): boolean {
  if (left.length !== right.length) return false
  return left.every((stage, index) => {
    const other = right[index]
    return other !== undefined && stage.id === other.id && stage.name === other.name && stage.kind === other.kind
  })
}

function createBaseline(flow: FlowKey, copy: SetupCopy): StageEditorStage[] {
  if (flow === 'blank') return [{ id: 'blank-0', name: '', kind: 'open' }]
  const template = TEMPLATE_DEFS.find((item) => item.id === flow) ?? TEMPLATE_DEFS[0]
  return template.stages.map((stage, index) => ({
    id: `${template.id}-${index}`,
    name: copy.stageNames[stage.name] ?? stage.name,
    kind: stage.kind,
  }))
}

function createDraftEntry(flow: FlowKey, copy: SetupCopy): DraftEntry {
  const baseline = createBaseline(flow, copy)
  return { stages: baseline.map((stage) => ({ ...stage })), baseline }
}

function createInitialDrafts(copy: SetupCopy): Record<FlowKey, DraftEntry> {
  return Object.fromEntries(FLOW_KEYS.map((key) => [key, createDraftEntry(key, copy)])) as Record<FlowKey, DraftEntry>
}

function flowDisplayName(flow: FlowKey, copy: SetupCopy): string {
  return flow === 'blank' ? copy.blankName : copy.templateName[flow]
}

function readSetupState(key: string, copy: SetupCopy): { activeFlow: FlowKey; drafts: Record<FlowKey, DraftEntry> } {
  const initial: { activeFlow: FlowKey; drafts: Record<FlowKey, DraftEntry> } = {
    activeFlow: DEFAULT_FLOW,
    drafts: createInitialDrafts(copy),
  }
  if (typeof window === 'undefined') return initial
  try {
    const raw = window.sessionStorage.getItem(key)
    const { state, nextExtraStageId } = parseSetupSnapshot(raw, initial, (flow) => createBaseline(flow, copy))
    extraStageId = Math.max(extraStageId, nextExtraStageId)
    return state
  } catch {
    return initial
  }
}

function writeSetupDrafts(key: string, activeFlow: FlowKey, drafts: Record<FlowKey, DraftEntry>): void {
  try {
    window.sessionStorage.setItem(key, serializeSetupSnapshot(activeFlow, drafts))
  } catch {
    // Storage can be unavailable or full; drafts still live in memory.
  }
}

function clearSetupDrafts(key: string): void {
  try {
    window.sessionStorage.removeItem(key)
  } catch {
    // Nothing else to clear when storage is unavailable.
  }
}

function clearSavedFlowDraft(key: string, flow: FlowKey): void {
  try {
    const next = removeSetupFlowDraft(window.sessionStorage.getItem(key), flow)
    if (next === null) window.sessionStorage.removeItem(key)
    else window.sessionStorage.setItem(key, next)
  } catch {
    // Storage can be unavailable; there is no persisted draft to clear.
  }
}

type StageSetupContext = Extract<EngagementStagesLoadResult, { status: 'ok' }>

type StageSetupProps = {
  workspaceId: number
  locale: Locale
  canReadStages: boolean
  onSaved: () => void
  onCreate: () => void
}

export function StageSetup(props: StageSetupProps) {
  const actorId = getRouteApi('__root__').useLoaderData()?.shell?.user.id
  if (!actorId) return null
  const draftKey = setupStorageKey(props.workspaceId, actorId)
  return <StageSetupEditor key={draftKey} draftKey={draftKey} {...props} />
}

function StageSetupEditor({ workspaceId, locale, canReadStages, onSaved, onCreate, draftKey }: StageSetupProps & { draftKey: string }) {
  const [restored] = useState(() => readSetupState(draftKey, SETUP_COPY[locale]))
  const [loaded, setLoaded] = useState<StageSetupContext | null>(null)
  const copy = applyWorkspaceTerms(SETUP_COPY[locale], locale, loaded?.status === 'ok' ? loaded.context.label : '', loaded?.status === 'ok' ? loaded.context.labelPlural : '')
  const [loadFailed, setLoadFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)
  const [drafts, setDrafts] = useState<Record<FlowKey, DraftEntry>>(() => restored.drafts)
  const [activeFlow, setActiveFlow] = useState<FlowKey>(() => restored.activeFlow)
  const [saved, setSaved] = useState(false)
  const [savedStages, setSavedStages] = useState<StageEditorStage[]>([])
  const [busy, setBusy] = useState(false)
  const savingRef = useRef(false)
  const signingIn = useRef(false)
  const [notice, setNotice] = useState<{ text: string; variant?: 'default' | 'success' | 'warning' } | null>(null)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [recovery, setRecovery] = useState<'unknown' | 'stale' | null>(null)
  const [undoRemoved, setUndoRemoved] = useState<{ flow: FlowKey; stage: StageEditorStage; index: number } | null>(null)
  const [confirmDiscard, setConfirmDiscard] = useState(false)
  const keepEditingRef = useRef<HTMLButtonElement>(null)
  const editorRef = useRef<StageEditorHandle>(null)
  const permissions = getRouteApi('__root__').useLoaderData()?.shell?.currentWorkspace?.permissions
  const path = useLocation({ select: (location) => location.pathname.replace(/\/$/, '') })
  const engagementStagesPage = path.endsWith('/settings/engagement-stages') ? null : settingsPageById.engagementStages

  const activeEntry = drafts[activeFlow]
  const activeStages = activeEntry.stages
  const activeDirty = !stagesAreEqual(activeStages, activeEntry.baseline)
  const anyDraftChanges = FLOW_KEYS.some((key) => !stagesAreEqual(drafts[key].stages, drafts[key].baseline))
  const unsavedChanges = !saved && anyDraftChanges

  const shouldBlockNav = useCallback(() => true, [])
  const blocker = useBlocker({
    shouldBlockFn: shouldBlockNav,
    disabled: !unsavedChanges,
    enableBeforeUnload: false,
    withResolver: true,
  })

  useEffect(() => {
    if (blocker.status === 'blocked') setConfirmDiscard(true)
  }, [blocker.status])

  useEffect(() => {
    if (!confirmDiscard) return
    keepEditingRef.current?.focus()
  }, [confirmDiscard])

  useEffect(() => {
    if (!unsavedChanges) return
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      if (signingIn.current) return
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [unsavedChanges])

  useEffect(() => {
    if (saved || !canReadStages) return
    if (!anyDraftChanges) {
      clearSetupDrafts(draftKey)
      return
    }
    writeSetupDrafts(draftKey, activeFlow, drafts)
  }, [activeFlow, anyDraftChanges, canReadStages, drafts, saved, draftKey])

  useEffect(() => {
    if (!saveError && !recovery) return
    document.getElementById('stage-setup-save-error')?.focus()
  }, [saveError, recovery])

  useEffect(() => {
    const copyForLocale = SETUP_COPY[locale]
    setDrafts((current) => {
      let next: Record<FlowKey, DraftEntry> | null = null
      for (const key of FLOW_KEYS) {
        const entry = current[key]
        if (!stagesAreEqual(entry.stages, entry.baseline)) continue
        const baseline = createBaseline(key, copyForLocale)
        if (stagesAreEqual(entry.stages, baseline)) continue
        next ??= { ...current }
        next[key] = { stages: baseline.map((stage) => ({ ...stage })), baseline }
      }
      return next ?? current
    })
  }, [locale])

  useEffect(() => {
    if (!canReadStages) return
    let active = true
    setLoadFailed(false)
    void loadEngagementStages({ data: { workspaceId } }).then((result) => {
      if (!active) return
      if (result.status === 'ok') {
        setLoaded(result)
      } else if (result.status === 'signed-out') {
        signingIn.current = true
        goToLogin(window.location.pathname + window.location.search)
      } else {
        setLoadFailed(true)
      }
    }).catch(() => { if (active) setLoadFailed(true) })
    return () => { active = false }
  }, [canReadStages, workspaceId, attempt])

  const rowErrors: Record<string, string> = {}
  for (const stage of activeStages) {
    const trimmed = stage.name.trim()
    if (!trimmed) rowErrors[stage.id] = copy.stageNameRequired
    else if (Array.from(trimmed).length > 200) rowErrors[stage.id] = copy.stageNameTooLong
  }
  const openCount = activeStages.filter((stage) => stage.kind === 'open').length
  const groupErrors: Partial<Record<StageKind, string>> = openCount === 0 ? { open: copy.openRequired } : {}
  const hasRowErrors = Object.keys(rowErrors).length > 0
  const canSaveDraft = !recovery && activeStages.length > 0 && !hasRowErrors && openCount > 0
  const disabledReason = !recovery && !canSaveDraft
    ? [openCount === 0 ? copy.openRequired : null, hasRowErrors ? copy.saveDisabledNames : null].filter(Boolean).join(' ')
    : ''

  function selectFlow(flow: FlowKey) {
    if (busy || flow === activeFlow) return
    setActiveFlow(flow)
    setUndoRemoved(null)
    setSaveError(null)
    const entry = drafts[flow]
    setNotice({
      text: stagesAreEqual(entry.stages, entry.baseline)
        ? formatStageCopy(copy.loadedTemplate, { name: flowDisplayName(flow, copy) })
        : formatStageCopy(copy.draftRestored, { name: flowDisplayName(flow, copy) }),
    })
  }

  function renameStage(stageId: string, name: string) {
    setDrafts((current) => {
      const entry = current[activeFlow]
      return {
        ...current,
        [activeFlow]: {
          ...entry,
          stages: entry.stages.map((stage) => stage.id === stageId ? { ...stage, name } : stage),
        },
      }
    })
    if (saveError && loaded?.context.canCreate) setSaveError(null)
  }

  function moveStage(move: StageMove) {
    setDrafts((current) => {
      const entry = current[activeFlow]
      const nextStages = applyStageMove(entry.stages, move)
      if (stagesAreEqual(nextStages, entry.stages)) return current
      return { ...current, [activeFlow]: { ...entry, stages: nextStages } }
    })
    setNotice(null)
    setSaveError(null)
    setUndoRemoved(null)
  }

  function addStage(kind: StageKind) {
    const stage: StageEditorStage = { id: `extra-${extraStageId++}`, name: '', kind }
    setDrafts((current) => {
      const entry = current[activeFlow]
      return { ...current, [activeFlow]: { ...entry, stages: [...entry.stages, stage] } }
    })
    setNotice(null)
    setSaveError(null)
    setUndoRemoved(null)
  }

  function removeStage(stageId: string) {
    const entry = drafts[activeFlow]
    const index = entry.stages.findIndex((stage) => stage.id === stageId)
    if (index < 0) return
    const stage = entry.stages[index]
    setDrafts((current) => {
      const currentEntry = current[activeFlow]
      return {
        ...current,
        [activeFlow]: { ...currentEntry, stages: currentEntry.stages.filter((item) => item.id !== stageId) },
      }
    })
    setUndoRemoved({ flow: activeFlow, stage, index })
    setNotice(null)
    setSaveError(null)
  }

  function undoRemove() {
    if (!undoRemoved) return
    const { flow, stage, index } = undoRemoved
    setDrafts((current) => {
      const entry = current[flow]
      if (entry.stages.some((item) => item.id === stage.id)) return current
      const nextStages = [...entry.stages]
      nextStages.splice(Math.min(index, nextStages.length), 0, stage)
      return { ...current, [flow]: { ...entry, stages: nextStages } }
    })
    setUndoRemoved(null)
    setNotice({ text: copy.restoredRemoved })
  }

  function restoreTemplate() {
    const baseline = createBaseline(activeFlow, copy)
    setDrafts((current) => ({
      ...current,
      [activeFlow]: { stages: baseline.map((stage) => ({ ...stage })), baseline },
    }))
    setUndoRemoved(null)
    setSaveError(null)
    setNotice({ text: formatStageCopy(copy.restoredTemplate, { name: flowDisplayName(activeFlow, copy) }) })
  }

  async function save() {
    if (savingRef.current || busy || saved || recovery === 'stale') return
    const entry = drafts[activeFlow]
    const trimmed = entry.stages.map((stage) => ({ ...stage, name: stage.name.trim() }))
    const invalid = trimmed.length === 0
      || trimmed.some((stage) => !stage.name || Array.from(stage.name).length > 200)
      || !trimmed.some((stage) => stage.kind === 'open')
    if (invalid) {
      editorRef.current?.focusFirstInvalid()
      return
    }
    if (!loaded || !loaded.csrf || !loaded.context.canCreate) {
      setSaveError(copy.forbidden)
      return
    }
    function finishSave(stages: StageSetupContext['context']['stages']) {
      const active = stages.filter((stage) => !stage.archived)
      clearSavedFlowDraft(draftKey, activeFlow)
      setSavedStages(active.length ? active.map((stage) => ({ ...stage, id: String(stage.id) })) : trimmed)
      setSaved(true)
      setNotice({ text: copy.savedNotice, variant: 'success' })
      onSaved()
    }

    async function verifySave() {
      const fresh = await loadEngagementStages({ data: { workspaceId } }).catch(() => null)
      if (fresh?.status === 'signed-out') {
        signingIn.current = true
        goToLogin(window.location.pathname + window.location.search)
        return
      }
      if (fresh?.status !== 'ok') {
        setRecovery('unknown')
        return
      }
      setLoaded(fresh)
      const active = fresh.context.stages.filter((stage) => !stage.archived)
      if (!active.length) {
        setRecovery(null)
        setSaveError(fresh.context.canCreate ? copy.saveFailed : copy.forbidden)
        return
      }
      if (active.length !== trimmed.length || active.some((stage, i) =>
        stage.name !== trimmed[i].name || stage.kind !== trimmed[i].kind)) {
        setRecovery('stale')
        return
      }
      finishSave(active)
    }

    savingRef.current = true
    setBusy(true)
    setSaveError(null)
    setNotice(null)
    setUndoRemoved(null)
    try {
      if (recovery === 'unknown') {
        await verifySave()
        return
      }
      const outcome = await createEngagementStageConfiguration({
        data: {
          workspaceId,
          stages: trimmed.map((stage) => ({ name: stage.name, kind: stage.kind })),
          csrf: loaded.csrf,
        },
      })
      const result = outcome.result
      if ((outcome.status === 200 || outcome.status === 201) && result?.saved) {
        finishSave(result.stages)
        return
      }
      if (outcome.status === 401) {
        signingIn.current = true
        goToLogin(window.location.pathname + window.location.search)
        return
      }
      if (outcome.status === 403) {
        setSaveError(copy.forbidden)
        return
      }
      if (outcome.status >= 400 && outcome.status < 500 && outcome.status !== 409 && outcome.problem?.code !== 'engagement-stages-stale') {
        setSaveError(copy.saveFailed)
        return
      }
      await verifySave()
    } catch {
      await verifySave()
    } finally {
      savingRef.current = false
      setBusy(false)
    }
  }

  function discardChanges() {
    clearSetupDrafts(draftKey)
    setDrafts(createInitialDrafts(copy))
    setActiveFlow(DEFAULT_FLOW)
    setUndoRemoved(null)
    setNotice(null)
    setSaveError(null)
    setRecovery(null)
    setConfirmDiscard(false)
    if (blocker.status === 'blocked') blocker.proceed()
  }

  function keepEditing() {
    setConfirmDiscard(false)
    if (blocker.status === 'blocked') blocker.reset()
    const firstStageId = activeStages[0]?.id
    if (firstStageId) editorRef.current?.focusStageName(firstStageId)
  }

  const workspaceExit = (
    <Link to="/workspaces/$workspaceId" params={{ workspaceId: String(workspaceId) }} className="underline underline-offset-2">
      {locale === 'es' ? 'Volver al espacio de trabajo' : 'Back to workspace'}
    </Link>
  )
  const noscriptFallback = (
    <noscript>
      <p className="text-sm text-muted-foreground">
        {copy.noScriptNotice}
        {engagementStagesPage ? (
          <>
            {' '}
            <SettingsLink
              workspaceId={String(workspaceId)}
              path={engagementStagesPage.path}
              className="underline underline-offset-2"
            >
              {copy.manageStages}
            </SettingsLink>
          </>
        ) : null}
      </p>
    </noscript>
  )

  if (!canReadStages) {
    return (
      <section className="rounded-md border border-border bg-card p-6 text-card-foreground">
        <h2 className="text-lg font-semibold">{copy.noPermissionTitle}</h2>
        <p className="mt-1 text-sm text-muted-foreground">{copy.noPermissionBody}</p>
        {workspaceExit}
        {noscriptFallback}
      </section>
    )
  }

  if (loadFailed) {
    return (
      <section role="alert" className="rounded-md border border-border bg-card p-6 text-card-foreground">
        <p>{copy.loadFailed}</p>
        <Button type="button" variant="outline" className="mt-3 min-h-11" onClick={() => { setLoadFailed(false); setAttempt((value) => value + 1) }}>{copy.retry}</Button>
      </section>
    )
  }

  if (!loaded) {
    return (
      <div className="flex flex-col gap-2">
        <p role="status" className="text-sm text-muted-foreground">{copy.loading}</p>
        {noscriptFallback}
      </div>
    )
  }

  if (!loaded.context.canCreate && !saved && !recovery && !saveError) {
    return (
      <section className="rounded-md border border-border bg-card p-6 text-card-foreground">
        <h2 className="text-lg font-semibold">{copy.noPermissionTitle}</h2>
        <p className="mt-1 text-sm text-muted-foreground">{copy.noPermissionBody}</p>
        {workspaceExit}
      </section>
    )
  }

  const archivedStages: StageEditorStage[] = loaded.context.stages
    .filter((stage) => stage.archived)
    .map((stage) => ({
      id: String(stage.id),
      name: stage.name,
      kind: stage.kind,
      archived: true,
      count: stage.count,
    }))

  if (saved) {
    const firstOpen = savedStages.find((stage) => stage.kind === 'open')
    const firstName = firstOpen?.name.trim() || copy.unnamedStage
    return (
      <section aria-labelledby="stages-ready-title" className="flex flex-col gap-4 rounded-md border border-border bg-card p-6 text-card-foreground">
        <div className="flex size-10 items-center justify-center rounded-full border border-border bg-background text-primary"><Check size={18} aria-hidden="true" /></div>
        <div>
          <h2 id="stages-ready-title" className="text-xl font-semibold">{copy.savedTitle}</h2>
          <p className="mt-1 text-sm text-muted-foreground">{copy.savedDescription}</p>
        </div>
        <StageSequence stages={savedStages} labels={copy} ariaLabel={copy.title} />
        {firstOpen ? (
          <p className="text-sm font-medium [overflow-wrap:anywhere]">{formatStageCopy(copy.firstStage, { name: firstName })}</p>
        ) : null}
        {notice ? <StageEditorNotice variant={notice.variant ?? 'success'}>{notice.text}</StageEditorNotice> : null}
        <div className="flex flex-wrap gap-2">
          {permissions?.includes('engagements:create') ? (
            <Button type="button" className="min-h-11" onClick={onCreate}>{copy.create}</Button>
          ) : null}
          {engagementStagesPage ? (
            <SettingsLink
              workspaceId={String(workspaceId)}
              path={engagementStagesPage.path}
              className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
            >
              {copy.manageStages}
            </SettingsLink>
          ) : null}
          {!permissions?.includes('engagements:read') ? workspaceExit : !path.endsWith('/engagements') ? <Link
            className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
            to="/workspaces/$workspaceId/engagements"
            params={{ workspaceId: String(workspaceId) }}
          >
            {copy.backToEngagements}
          </Link> : null}
        </div>
      </section>
    )
  }

  const feedback = (
    <>
      {undoRemoved && undoRemoved.flow === activeFlow ? (
        <StageEditorNotice
          variant="default"
          action={<Button type="button" variant="outline" className="min-h-11" onClick={undoRemove}>{copy.undo}</Button>}
        >
          {formatStageCopy(copy.removedStage, { name: undoRemoved.stage.name.trim() || copy.unnamedStage })}
        </StageEditorNotice>
      ) : null}
      {notice ? <StageEditorNotice variant={notice.variant ?? 'default'}>{notice.text}</StageEditorNotice> : null}
      {saveError || recovery ? (
        <StageEditorNotice
          id="stage-setup-save-error"
          variant="destructive"
          action={recovery === 'unknown' ? (
            <Button type="button" variant="outline" className="min-h-11" disabled={busy} onClick={() => void save()}>{copy.check}</Button>
          ) : undefined}
        >
          {recovery === 'unknown' ? copy.uncertain : recovery === 'stale' ? copy.stale : saveError}
          {recovery === 'stale' ? (
            <StageSequence
              stages={loaded.context.stages.filter((stage) => !stage.archived).map((stage) => ({ ...stage, id: String(stage.id) }))}
              labels={copy}
              ariaLabel={copy.manageStages}
            />
          ) : null}
        </StageEditorNotice>
      ) : null}
    </>
  )

  return (
    <section aria-labelledby="stage-setup-title" className="flex flex-col gap-4">
      {confirmDiscard ? (
        <div role="alertdialog" aria-labelledby="stage-discard-title" aria-describedby="stage-discard-body" className="flex flex-col items-start gap-3 rounded-md border border-border bg-muted p-4">
          <div>
            <h2 id="stage-discard-title" className="font-semibold">{copy.leaveTitle}</h2>
            <p id="stage-discard-body" className="mt-1 text-sm">{copy.leaveBody}</p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="destructive" className="min-h-11" onClick={discardChanges}>{copy.discard}</Button>
            <Button ref={keepEditingRef} type="button" variant="outline" className="min-h-11" onClick={keepEditing}>{copy.keepEditing}</Button>
          </div>
        </div>
      ) : null}

      {noscriptFallback}

      <div>
        <h2 id="stage-setup-title" className="text-xl font-semibold">{copy.title}</h2>
        <p className="mt-1 text-sm text-muted-foreground">{copy.description}</p>
        <p className="mt-2 text-sm font-medium">{copy.requirement}</p>
      </div>

      <div className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-3 sm:p-4">
        <h3 className="text-base font-semibold">{copy.chooseFlow}</h3>
        <div className="grid gap-3 lg:grid-cols-3">
          {TEMPLATE_DEFS.map((template) => {
            const preview = drafts[template.id].stages
            const isActive = activeFlow === template.id
            const isDefault = template.id === DEFAULT_FLOW
            const name = copy.templateName[template.id]
            const counts = STAGE_KINDS
              .map((kind) => ({ kind, count: preview.filter((stage) => stage.kind === kind).length }))
              .filter((item) => item.count > 0)
            return (
              <div
                key={template.id}
                className={`flex min-w-0 flex-col gap-2 rounded-md border p-3 ${isActive ? 'border-primary' : 'border-border'}`}
              >
                <div className="flex flex-wrap items-center gap-2">
                  <h4 className="min-w-0 break-words font-medium">{name}</h4>
                  {isDefault ? <Badge variant="secondary">{copy.defaultFlow}</Badge> : null}
                  {isActive ? <Badge variant="info">{copy.selectedFlow}</Badge> : null}
                </div>
                <p className="text-xs text-muted-foreground">
                  {formatStageCopy(copy.stagesCount, { count: preview.length })}
                  {counts.length > 0 ? ` · ${counts.map(({ kind, count }) => formatStageCopy(copy.groupCount, { count, group: copy.groups[kind] })).join(' · ')}` : ''}
                </p>
                <StageSequence stages={preview} labels={copy} ariaLabel={name} className="min-w-0" />
                <div className="mt-auto pt-1">
                  <Button
                    type="button"
                    variant={isDefault ? 'default' : 'outline'}
                    className="min-h-11 w-full sm:w-auto"
                    disabled={busy || recovery === 'unknown'}
                    aria-pressed={isActive}
                    onClick={() => selectFlow(template.id)}
                  >
                    {copy.useThisFlow}
                  </Button>
                </div>
              </div>
            )
          })}
        </div>
        <div className="flex flex-col gap-2 rounded-md border border-dashed border-border p-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="min-w-0">
            <p className="font-medium">{copy.blankName}</p>
            <p className="mt-1 text-xs text-muted-foreground">{copy.blankSummary}</p>
          </div>
          <Button
            type="button"
            variant="outline"
            className="min-h-11 w-full sm:w-auto"
            disabled={busy || recovery === 'unknown'}
            aria-pressed={activeFlow === 'blank'}
            onClick={() => selectFlow('blank')}
          >
            {copy.startBlank}
          </Button>
        </div>
      </div>

      <div className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-3 sm:p-4">
        <div className="flex flex-wrap items-center gap-2">
          <h3 id="stage-flow-editor-title" className="text-base font-semibold">
            {formatStageCopy(copy.flowEditorTitle, { name: flowDisplayName(activeFlow, copy) })}
          </h3>
          {activeDirty ? <Badge variant="warning">{copy.unsavedDraft}</Badge> : null}
        </div>
        <StageEditor
          ref={editorRef}
          mode="setup"
          stages={activeStages}
          archivedStages={archivedStages}
          labels={copy}
          locked={busy || recovery === 'unknown'}
          busy={busy}
          rowErrors={rowErrors}
          groupErrors={groupErrors}
          onRename={renameStage}
          onMove={moveStage}
          onAdd={addStage}
          onRemove={removeStage}
          feedback={feedback}
          footer={(
            <StageSaveBar
              statusText={activeDirty ? copy.unsaved : copy.noChanges}
              saveLabel={copy.save}
              savingLabel={copy.saving}
              saving={busy}
              locked={busy || recovery === 'unknown'}
              canSave={canSaveDraft}
              disabledReason={disabledReason}
              onSave={() => {
                if (!canSaveDraft) {
                  editorRef.current?.focusFirstInvalid()
                  return
                }
                void save()
              }}
              secondaryActions={(
                <Button
                  type="button"
                  variant="outline"
                  className="min-h-11"
                  onClick={restoreTemplate}
                  disabled={!activeDirty || busy || recovery === 'unknown'}
                >
                  <RotateCcw size={14} aria-hidden="true" />
                  {copy.restoreTemplate}
                </Button>
              )}
            />
          )}
        />
      </div>
    </section>
  )
}
