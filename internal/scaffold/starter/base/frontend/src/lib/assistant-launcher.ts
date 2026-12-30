import { createContext, useContext } from 'react'
import type { AssistantReferenceInput } from './assistant-references'

export type AssistantLauncher = {
  available: boolean
  referenceCount: number
  openWithReference: (reference: AssistantReferenceInput, label: string, summary?: string) => void
}

export const AssistantLauncherContext = createContext<AssistantLauncher>({
  available: false,
  referenceCount: 0,
  openWithReference: () => undefined,
})

export function useAssistantLauncher(): AssistantLauncher {
  return useContext(AssistantLauncherContext)
}
