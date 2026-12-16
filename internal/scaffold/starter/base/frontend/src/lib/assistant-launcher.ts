import { createContext, useContext } from 'react'
import type { AssistantReferenceInput } from './assistant-references'

export type AssistantLauncher = {
  available: boolean
  openWithReference: (reference: AssistantReferenceInput, label: string, summary?: string) => void
}

export const AssistantLauncherContext = createContext<AssistantLauncher>({
  available: false,
  openWithReference: () => undefined,
})

export function useAssistantLauncher(): AssistantLauncher {
  return useContext(AssistantLauncherContext)
}
