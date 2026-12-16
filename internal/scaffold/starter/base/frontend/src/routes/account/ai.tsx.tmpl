import { useEffect, useMemo, useState } from 'react'
import { Link, createFileRoute, getRouteApi } from '@tanstack/react-router'
import { useQueryClient, useQuery } from '@tanstack/react-query'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { PageHeader } from '../../components/PageHeader'
import { panelVariants } from '../../components/ui/panel'
import { AI_REASONING_LEVELS } from '../../lib/ai-settings'
import { createLabels, useLabels } from '../../lib/locale'
import { headingPageClass, headingSectionClass, pageStackClass, textLinkClass } from '../../lib/table-classes'
import { loginReturnTo } from '../../lib/auth-redirects'
import { assistantPreferencesOptions, saveAssistantPreferences } from '../../server/assistant'
import type { AssistantPreferences } from '../../server/private-ui-types'

const rootApi = getRouteApi('__root__')

const LABELS = createLabels({
  title: 'AI preferences', eyebrow: 'Account',
  description: 'Choose the approved model and supported reasoning level used for new AI conversations in each workspace. You can still override them in the chat header for a specific conversation.',
  workspace: 'Workspace', noWorkspaces: 'AI is not available in your workspaces.',
  noWorkspacesBody: 'The optional AI capability is not configured for any workspace you belong to.',
  loading: 'Loading AI preferences…', unableLoad: 'Unable to load AI preferences.', denied: 'AI preferences are not available for this workspace.',
  signedOut: 'You are signed out.', home: 'Home',
  noAccess: 'AI access is not granted in this workspace.', noAccessBody: 'Ask a workspace owner to grant AI access to your role or account.',
  model: 'Default model', reasoning: 'Reasoning level', selectModel: 'Select an approved model', standardReasoning: 'No separate reasoning level',
  reasoningLow: 'Low', reasoningMedium: 'Medium', reasoningHigh: 'High',
  save: 'Save AI preferences', saving: 'Saving…', saved: 'AI preferences saved.',
  selectionRequired: 'Your saved default model or reasoning level is no longer available. Choose an approved model and supported reasoning level to continue.',
  noModels: 'No approved models are configured for this workspace yet.', modelsUnavailable: 'AI model choices are not available for this workspace.',
  modelUnavailable: 'That model or reasoning level is no longer approved. Choose another and save again.',
  accessDenied: 'AI access is not granted in this workspace.',
  modelRequired: 'Choose an approved model before saving.',
  invalid: 'Check the selected model and reasoning level, then try again.',
  unableSave: 'Unable to save AI preferences.', stale: 'Preferences changed while you were loading. Refresh and try again.',
  currentSelection: 'Effective new-conversation selection', savedSelection: 'Saved selection', workspaceHelp: 'Only models and reasoning levels approved by the workspace owner are shown.',
}, {
  title: 'Preferencias de IA', eyebrow: 'Cuenta',
  description: 'Elige el modelo aprobado y el nivel de razonamiento admitido para las nuevas conversaciones de IA en cada espacio. Aún puedes cambiarlos en el encabezado del chat para una conversación concreta.',
  workspace: 'Espacio de trabajo', noWorkspaces: 'La IA no está disponible en tus espacios de trabajo.',
  noWorkspacesBody: 'La capacidad opcional de IA no está configurada en ningún espacio al que pertenezcas.',
  loading: 'Cargando preferencias de IA…', unableLoad: 'No se pudieron cargar las preferencias de IA.', denied: 'Las preferencias de IA no están disponibles para este espacio.',
  signedOut: 'Has cerrado sesión.', home: 'Inicio',
  noAccess: 'No tienes acceso a IA en este espacio.', noAccessBody: 'Pide al propietario del espacio que conceda acceso a IA a tu rol o cuenta.',
  model: 'Modelo predeterminado', reasoning: 'Nivel de razonamiento', selectModel: 'Selecciona un modelo aprobado', standardReasoning: 'Sin nivel de razonamiento separado',
  reasoningLow: 'Bajo', reasoningMedium: 'Medio', reasoningHigh: 'Alto',
  save: 'Guardar preferencias de IA', saving: 'Guardando…', saved: 'Preferencias de IA guardadas.',
  selectionRequired: 'Tu modelo predeterminado o nivel de razonamiento guardado ya no está disponible. Elige un modelo aprobado y un nivel de razonamiento admitido para continuar.',
  noModels: 'Aún no hay modelos aprobados configurados para este espacio.', modelsUnavailable: 'Las opciones de modelo de IA no están disponibles para este espacio.',
  modelUnavailable: 'Ese modelo o nivel de razonamiento ya no está aprobado. Elige otro y guarda de nuevo.',
  accessDenied: 'No tienes acceso a IA en este espacio.',
  modelRequired: 'Elige un modelo aprobado antes de guardar.',
  invalid: 'Revisa el modelo y el nivel de razonamiento seleccionados e inténtalo de nuevo.',
  unableSave: 'No se pudieron guardar las preferencias de IA.', stale: 'Las preferencias cambiaron mientras cargabas. Actualiza e inténtalo de nuevo.',
  currentSelection: 'Selección efectiva para nuevas conversaciones', savedSelection: 'Selección guardada', workspaceHelp: 'Solo se muestran los modelos y niveles de razonamiento aprobados por el propietario del espacio.',
})

export const Route = createFileRoute('/account/ai')({
  head: () => ({ meta: [{ title: 'AI preferences' }] }),
  component: AccountAIPreferencesPage,
})

function AccountAIPreferencesPage() {
  const labels = useLabels(LABELS)
  const shell = rootApi.useLoaderData()?.shell
  const workspaces = useMemo(() => (shell?.workspaces ?? []).filter((workspace) => workspace.features?.includes('ai')), [shell?.workspaces])
  const [workspaceId, setWorkspaceId] = useState<number | null>(() => (workspaces[0] ? workspaces[0].id : null))
  useEffect(() => {
    if (workspaceId === null && workspaces.length > 0) setWorkspaceId(workspaces[0]!.id)
    if (workspaceId !== null && !workspaces.some((workspace) => workspace.id === workspaceId)) {
      setWorkspaceId(workspaces[0]?.id ?? null)
    }
  }, [workspaceId, workspaces])

  return (
    <div className={pageStackClass}>
      <PageHeader eyebrow={labels.eyebrow} title={labels.title} description={labels.description} />
      {workspaces.length === 0 ? (
        <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-prefs-empty-heading">
          <h2 id="ai-prefs-empty-heading" className={headingSectionClass}>{labels.noWorkspaces}</h2>
          <p className="mt-2 max-w-2xl">{labels.noWorkspacesBody}</p>
        </section>
      ) : (
        <>
          <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-prefs-workspace-heading">
            <div className="max-w-md">
              <label htmlFor="ai-prefs-workspace" className="block font-medium">{labels.workspace}</label>
              <select
                id="ai-prefs-workspace"
                value={workspaceId === null ? '' : String(workspaceId)}
                onChange={(event) => setWorkspaceId(Number(event.target.value))}
                className="mt-1 min-h-11 w-full rounded-md border border-input bg-background px-3 py-2 text-sm focus-visible:outline-none"
              >
                {workspaces.map((workspace) => (
                  <option key={workspace.id} value={String(workspace.id)}>{workspace.name}</option>
                ))}
              </select>
            </div>
          </section>
          {workspaceId !== null ? <AIPreferencesEditor workspaceId={workspaceId} workspaceName={workspaces.find((workspace) => workspace.id === workspaceId)?.name ?? ''} /> : null}
        </>
      )}
    </div>
  )
}

function AIPreferencesEditor({ workspaceId, workspaceName }: { workspaceId: number; workspaceName: string }) {
  const labels = useLabels(LABELS)
  const queryClient = useQueryClient()
  const preferencesQuery = useQuery({ ...assistantPreferencesOptions({ workspaceId }), staleTime: 0 })
  const data = preferencesQuery.data
  const preferences = data?.status === 'ok' ? data.preferences : null
  const csrf = data?.status === 'ok' ? (data.csrf ?? '') : ''

  const approvedModels = preferences?.models ?? []
  const [selectedModel, setSelectedModel] = useState('')
  const [selectedReasoning, setSelectedReasoning] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const prefsKey = preferences
    ? `${workspaceId}:${preferences.selectionState}:${preferences.model}:${preferences.reasoningLevel}:${preferences.defaultModel}:${preferences.defaultReasoningLevel}:${approvedModels.map((option) => `${option.model}/${option.reasoningLevels.join(',')}`).join('|')}`
    : `${workspaceId}:none`

  useEffect(() => {
    if (!preferences) return
    const models = preferences.models ?? []
    if (preferences.selectionState === 'ok') {
      setSelectedModel(preferences.model)
      setSelectedReasoning(preferences.reasoningLevel)
      return
    }
    if (preferences.selectionState === 'unset' && preferences.defaultModel && models.some((option) => option.model === preferences.defaultModel)) {
      setSelectedModel(preferences.defaultModel)
      const levels: string[] = models.find((option) => option.model === preferences.defaultModel)?.reasoningLevels ?? []
      setSelectedReasoning(levels.includes(preferences.defaultReasoningLevel) ? preferences.defaultReasoningLevel : (levels[0] ?? ''))
      return
    }
    // Unavailable or invalid saved selections require explicit reselection; never echo or substitute the old model.
    setSelectedModel('')
    setSelectedReasoning('')
  }, [prefsKey]) // eslint-disable-line react-hooks/exhaustive-deps

  const selectedOption = approvedModels.find((option) => option.model === selectedModel)
  const reasoningLevels: string[] = selectedOption ? [...selectedOption.reasoningLevels] : []

  function onModelChange(nextModel: string) {
    setSelectedModel(nextModel)
    const levels: string[] = approvedModels.find((option) => option.model === nextModel)?.reasoningLevels ?? []
    if (levels.length === 0) setSelectedReasoning('')
    else if (!levels.includes(selectedReasoning)) setSelectedReasoning(levels[0]!)
  }

  async function onSave() {
    if (!preferences || busy) return
    setError(null)
    setNotice(null)
    if (!selectedModel) {
      setError(labels.modelRequired)
      return
    }
    if (selectedOption && selectedOption.reasoningLevels.length > 0 && !(selectedOption.reasoningLevels as readonly string[]).includes(selectedReasoning)) {
      setError(labels.invalid)
      return
    }
    setBusy(true)
    try {
      const outcome = await saveAssistantPreferences({ data: { workspaceId, csrf, model: selectedModel, reasoningLevel: selectedReasoning } })
      if (outcome.status === 401) {
        window.location.href = loginReturnTo('/account/ai')
        return
      }
      if (outcome.preferences) {
        setNotice(labels.saved)
        setSelectedModel(outcome.preferences.model || outcome.preferences.defaultModel)
        setSelectedReasoning(outcome.preferences.reasoningLevel || outcome.preferences.defaultReasoningLevel)
        await queryClient.invalidateQueries({ queryKey: ['assistant-preferences', { workspaceId }] })
        return
      }
      switch (outcome.problem?.code) {
        case 'assistant-model-unavailable': setError(labels.modelUnavailable); break
        case 'assistant-access-denied': setError(labels.accessDenied); break
        case 'assistant-model-selection-required': setError(labels.modelRequired); break
        case 'assistant-invalid': setError(labels.invalid); break
        default: setError(labels.unableSave)
      }
    } catch {
      setError(labels.unableSave)
    } finally {
      setBusy(false)
    }
  }

  if (preferencesQuery.isPending) {
    return (
      <section className={panelVariants({ className: 'min-w-0' })} aria-busy="true" role="status">
        <p>{labels.loading}</p>
      </section>
    )
  }
  if (preferencesQuery.isError) {
    return <Alert variant="destructive" role="alert"><span>{labels.unableLoad}</span></Alert>
  }
  if (data?.status === 'signed-out') {
    return (
      <section className={panelVariants({ className: 'min-w-0' })}>
        <h2 className={headingPageClass}>{labels.signedOut}</h2>
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </section>
    )
  }
  if (!preferences || data?.status !== 'ok') {
    return <Alert variant="destructive" role="alert"><span>{labels.denied}</span></Alert>
  }
  if (!preferences.accessGranted) {
    return (
      <Alert variant="warning" role="status">
        <span><strong>{labels.noAccess}</strong> {labels.noAccessBody}</span>
      </Alert>
    )
  }
  const showSelectionRequired = preferences.selectionState === 'selection_required'
  const modelsEmpty = approvedModels.length === 0
  return (
    <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-prefs-form-heading">
      <h2 id="ai-prefs-form-heading" className={headingSectionClass}>{workspaceName || labels.workspace}</h2>
      <p className="mt-1 max-w-2xl text-sm opacity-80">{labels.workspaceHelp}</p>
      {showSelectionRequired ? (
        <Alert variant="warning" role="alert" className="mt-4"><span>{labels.selectionRequired}</span></Alert>
      ) : null}
      {error ? <Alert variant="destructive" role="alert" className="mt-4"><span>{error}</span></Alert> : null}
      {notice && !error ? <Alert variant="success" role="status" className="mt-4"><span>{notice}</span></Alert> : null}
      {modelsEmpty ? (
        <p className="mt-4 max-w-2xl" role="status">{preferences.canUse ? labels.noModels : labels.modelsUnavailable}</p>
      ) : (
        <form
          method="post"
          noValidate
          className="mt-4 flex flex-col gap-4"
          onSubmit={(event) => { event.preventDefault(); void onSave() }}
          aria-busy={busy}
        >
          <div>
            <label htmlFor="ai-pref-model" className="block font-medium">{labels.model}</label>
            <select
              id="ai-pref-model"
              value={selectedModel}
              onChange={(event) => onModelChange(event.target.value)}
              aria-describedby="ai-pref-workspace-help"
              className="mt-1 min-h-11 w-full max-w-md rounded-md border border-input bg-background px-3 py-2 text-sm focus-visible:outline-none"
            >
              <option value="">{labels.selectModel}</option>
              {approvedModels.map((option) => (
                <option key={option.model} value={option.model}>{option.model}</option>
              ))}
            </select>
            <p id="ai-pref-workspace-help" className="mt-1 text-sm opacity-80">{labels.workspaceHelp}</p>
          </div>
          {selectedModel && reasoningLevels.length > 0 ? (
            <div>
              <label htmlFor="ai-pref-reasoning" className="block font-medium">{labels.reasoning}</label>
              <select
                id="ai-pref-reasoning"
                value={selectedReasoning}
                onChange={(event) => setSelectedReasoning(event.target.value)}
                className="mt-1 min-h-11 w-full max-w-md rounded-md border border-input bg-background px-3 py-2 text-sm focus-visible:outline-none"
              >
                {AI_REASONING_LEVELS.filter((level) => reasoningLevels.includes(level)).map((level) => (
                  <option key={level} value={level}>{level === 'low' ? labels.reasoningLow : level === 'medium' ? labels.reasoningMedium : labels.reasoningHigh}</option>
                ))}
              </select>
            </div>
          ) : selectedModel ? (
            <p className="text-sm opacity-80">{labels.standardReasoning}</p>
          ) : null}
          <dl className="grid gap-2 text-sm sm:grid-cols-2">
            <div>
              <dt className="opacity-80">{labels.savedSelection}</dt>
              <dd className="break-all font-medium">{preferences.selectionState === 'ok' ? `${preferences.model}${preferences.reasoningLevel ? ` / ${preferences.reasoningLevel}` : ''}` : preferences.selectionState === 'selection_required' ? labels.selectionRequired : preferences.defaultModel ? `${preferences.defaultModel}${preferences.defaultReasoningLevel ? ` / ${preferences.defaultReasoningLevel}` : ''}` : labels.standardReasoning}</dd>
            </div>
            <div>
              <dt className="opacity-80">{labels.currentSelection}</dt>
              <dd className="break-all font-medium">{selectedModel ? `${selectedModel}${selectedReasoning ? ` / ${selectedReasoning}` : ''}` : labels.selectModel}</dd>
            </div>
          </dl>
          <div>
            <Button type="submit" className="min-h-11" disabled={busy || !selectedModel || !csrf}>
              {busy ? labels.saving : labels.save}
            </Button>
          </div>
        </form>
      )}
    </section>
  )
}
