export const ASSISTANT_PANEL_WIDTH_KEY = 'dcs-assistant-panel-width'
export const ASSISTANT_PANEL_WIDTH_DEFAULT = 400
export const ASSISTANT_PANEL_WIDTH_MIN = 360
export const ASSISTANT_PANEL_WIDTH_EVENT = 'assistant-panel-width-change'

export function clampAssistantPanelWidth(value: number, viewportWidth: number): number {
  const max = Math.max(ASSISTANT_PANEL_WIDTH_MIN, Math.floor(viewportWidth * 0.5))
  if (!Number.isFinite(value)) return ASSISTANT_PANEL_WIDTH_DEFAULT
  return Math.min(max, Math.max(ASSISTANT_PANEL_WIDTH_MIN, Math.round(value)))
}

export function readAssistantPanelWidth(viewportWidth: number): number {
  if (typeof window === 'undefined') return ASSISTANT_PANEL_WIDTH_DEFAULT
  const raw = window.localStorage.getItem(ASSISTANT_PANEL_WIDTH_KEY)
  return clampAssistantPanelWidth(raw ? Number(raw) : ASSISTANT_PANEL_WIDTH_DEFAULT, viewportWidth)
}

export function storeAssistantPanelWidth(width: number): void {
  if (typeof window === 'undefined') return
  window.localStorage.setItem(ASSISTANT_PANEL_WIDTH_KEY, String(Math.round(width)))
  window.dispatchEvent(new CustomEvent(ASSISTANT_PANEL_WIDTH_EVENT, { detail: width }))
}
