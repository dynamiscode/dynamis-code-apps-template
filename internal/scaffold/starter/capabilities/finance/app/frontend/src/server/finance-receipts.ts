import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, publicOrigin } from './private-ui'
import type { PrivateUIContext } from './private-ui'

export type ReceiptContext = { receipts: { id: string; accountId: string; transactionId?: string; movementId?: string; amount: string; amountMinor: string; currency: string; effectiveOn: string; paymentMethod: string; reference: string; correctionOf: string | null; reason: string; createdAt: string }[]; outstanding: string | null; outstandingMinor: string | null; reconciliationRequired: boolean; resultingOutstanding?: string; currency: string; canRecord: boolean; canCorrect: boolean; account?: { id: string; name: string; currency: string; balance: string; balanceMinor: string; movementVersion: string; archived: boolean } }
export const receiptPath = (workspace: number, id: string) => `/_internal/ui/v1/workspaces/${workspace}/finance/receivables/${encodeURIComponent(id)}/receipts`

type AuthedContext = PrivateUIContext & { csrfCookie: string | null }

function guardMutation(context: AuthedContext, csrf: string): number | null {
 if (!context.session) return 401
 if (!publicOrigin || context.origin !== publicOrigin) return 403
 if (!csrf || csrf !== context.csrfCookie) return 403
 return null
}

export type ReceiptDraft = { accountId: string; amount: string; effectiveOn: string; paymentMethod: string; reference: string; reason: string }
export type ReceiptPreviewOutcome =
 | { kind: 'ok'; data: ReceiptContext; original: ReceiptContext['receipts'][number] | null; expectedOutstandingMinor: string; expectedBalanceMinor: string; expectedRevision: string }
 | { kind: 'reconciliation'; status: number }
 | { kind: 'invalid'; status: number }
 | { kind: 'unavailable'; status: number }
 | { kind: 'failure'; status: number }

export const previewReceipt = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; receivableId: string; csrf: string; correction: boolean; receiptId?: string; draft: ReceiptDraft }) => input)
 .handler(async ({ data, context }): Promise<ReceiptPreviewOutcome> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { kind: 'failure', status: denied }
  const receiptId = data.receiptId ?? ''
  const query = new URLSearchParams({
   accountId: data.draft.accountId,
   preview: data.correction ? 'correct' : 'record',
   amount: data.draft.amount,
   receiptId,
   effectiveOn: data.draft.effectiveOn,
  })
  const response = await fetchAuthed(context, { path: `${receiptPath(data.workspaceId, data.receivableId)}?${query}`, method: 'GET' }).catch(() => undefined)
  if (!response) return { kind: 'failure', status: 502 }
  if (response.status === 401) clearSessionCookies()
  if (response.status === 409) {
   try {
    const current = await fetchAuthed(context, { path: receiptPath(data.workspaceId, data.receivableId), method: 'GET' })
    if (current.ok && (await current.json() as ReceiptContext).reconciliationRequired) return { kind: 'reconciliation', status: 409 }
   } catch {}
  }
  if (!response.ok) return response.status === 422 ? { kind: 'invalid', status: 422 } : { kind: 'failure', status: response.status }
  let dataPage: ReceiptContext
  try { dataPage = await response.json() as ReceiptContext } catch { return { kind: 'failure', status: 502 } }
  const account = dataPage.account
  if (dataPage.reconciliationRequired || dataPage.outstanding === null || dataPage.outstandingMinor === null) return { kind: 'reconciliation', status: 409 }
  const original = dataPage.receipts.find(item => item.id === receiptId && item.correctionOf === null && item.accountId === data.draft.accountId) ?? null
  if (!account || account.archived || account.currency !== dataPage.currency || (data.correction && (!dataPage.canCorrect || !original || dataPage.receipts.some(item => String(item.correctionOf) === receiptId))) || (!data.correction && !dataPage.canRecord)) return { kind: 'unavailable', status: 409 }
  return {
   kind: 'ok', data: dataPage, original,
   expectedOutstandingMinor: dataPage.outstandingMinor,
   expectedBalanceMinor: account.balanceMinor,
   expectedRevision: account.movementVersion,
  }
 })

export type ReceiptSubmitOutcome =
 | { kind: 'saved' }
 | { kind: 'uncertain'; status: number }
 | { kind: 'conflict'; status: number }
 | { kind: 'failed'; status: number }

export const submitReceipt = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; receivableId: string; csrf: string; correction: boolean; receiptId?: string; draft: ReceiptDraft; expectedOutstandingMinor: string; expectedBalanceMinor: string; expectedRevision: string; operationKey: string }) => input)
 .handler(async ({ data, context }): Promise<ReceiptSubmitOutcome> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { kind: 'failed', status: denied }
  const body = {
   operationKey: data.operationKey,
   accountId: data.draft.accountId,
   amount: data.draft.amount,
   effectiveOn: data.draft.effectiveOn,
   paymentMethod: data.draft.paymentMethod,
   reference: data.draft.reference,
   reason: data.draft.reason,
   expectedOutstandingMinor: data.expectedOutstandingMinor,
   expectedBalanceMinor: data.expectedBalanceMinor,
   expectedRevision: data.expectedRevision,
  }
  const path = data.correction
   ? `${receiptPath(data.workspaceId, data.receivableId)}/${encodeURIComponent(data.receiptId ?? '')}/corrections`
   : receiptPath(data.workspaceId, data.receivableId)
  const response = await fetchAuthed(context, { path, method: 'POST', csrf: data.csrf, body: JSON.stringify(body) }).catch(() => undefined)
  if (!response) return { kind: 'uncertain', status: 502 }
  if (response.status === 401) clearSessionCookies()
  if (response.ok) return { kind: 'saved' }
  if (response.status >= 500) return { kind: 'uncertain', status: response.status }
  if (response.status === 409) return { kind: 'conflict', status: 409 }
  return { kind: 'failed', status: response.status }
 })
