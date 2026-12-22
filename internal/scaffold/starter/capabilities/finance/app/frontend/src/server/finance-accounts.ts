import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { loadAuthedGet, mutateAuthed } from './private-ui'

export type FinanceAccount = { id: string; name: string; currency: string; balance: string; balanceMinor: string; movementVersion: string; openingAmount: string; openingOn: string; openingReference: string; archived: boolean; revision: number }
export type FinanceList = { accounts: FinanceAccount[]; currencies: { Code: string; Decimals: number; Default: boolean }[]; canRead: boolean; canCreate: boolean; locale: string; page: number; hasNext: boolean }
export type FinanceDetail = { account: FinanceAccount; movements: { id: string; date: string; amount: string; direction: 'in' | 'out'; sourceType: string; transactionId: string; transferId: string; counterpartAccountId: string; counterpartMovementId: string; settlementId: string; description: string; counterparty?: string; reference?: string; category: string; categoryId: string; corrected: boolean; reason: string; originalMovementId: string }[]; canUpdate: boolean; canRecord: boolean; canCorrect: boolean; canTransfer: boolean; canCorrectTransfer: boolean; locale: string }

const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/accounts`

export const loadFinanceList = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; archived: boolean; page?: number }) => input)
  .handler(async ({ data, context }) => {
    const params = new URLSearchParams({ page: String(data.page ?? 1) })
    if (data.archived) params.set('archived', '1')
    const result = await loadAuthedGet<FinanceList>(context, { path: `${base(data.workspaceId)}?${params}`, deniedStatuses: [403], errorMessage: 'Unable to load accounts' }, { onUnauthorized: () => clearSessionCookies() })
    return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
  })

export const loadFinanceDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; accountId: string }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<FinanceDetail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.accountId)}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load account' }, { onUnauthorized: () => clearSessionCookies() })
    return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
  })

export type SaveFinanceAccountInput = {
  workspaceId: number
  accountId?: string
  csrf: string
  locale: string
  operationKey: string
  name: string
  currency?: string
  amount?: string
  effectiveOn?: string
  reference?: string
  archived?: boolean
  revision?: number
}

export type FinanceAccountOutcome =
  | { status: 'saved'; id: string | null }
  | { status: 'error'; statusCode: number; message: string }

export const saveFinanceAccount = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SaveFinanceAccountInput) => input)
  .handler(async ({ data, context }): Promise<FinanceAccountOutcome> => {
    const es = data.locale === 'es'
    const t = (en: string, spanish: string) => es ? spanish : en
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    const body = data.accountId
      ? { name: data.name, archived: data.archived === true, revision: Number(data.revision), operationKey: data.operationKey }
      : { name: data.name, currency: data.currency ?? '', amount: data.amount ?? '', effectiveOn: data.effectiveOn ?? '', reference: data.reference ?? '', operationKey: data.operationKey }
    try {
      const outcome = await mutateAuthed<{ id?: string }>(
        context,
        { path: data.accountId ? `${base(data.workspaceId)}/${encodeURIComponent(data.accountId)}` : base(data.workspaceId), csrf: data.csrf, body },
        { onUnauthorized: () => clearSessionCookies() },
      )
      if (outcome.status >= 200 && outcome.status < 300) {
        return { status: 'saved', id: data.accountId || outcome.result?.id || null }
      }
      const message = outcome.status === 409
        ? t('This account changed. Keep your draft, return to the account and review the current values.', 'La cuenta cambió. Conserva tu borrador, vuelve a la cuenta y revisa los valores actuales.')
        : outcome.status === 401
          ? t('Your session ended. Keep your draft and sign in again before retrying.', 'Tu sesión terminó. Conserva tu borrador e inicia sesión de nuevo antes de reintentar.')
          : outcome.status === 403
            ? t('You do not have permission to save this account.', 'No tienes permiso para guardar esta cuenta.')
            : outcome.status === 422
              ? t('Check the name, date and reference. Enter a nonnegative amount with the currency precision.', 'Revisa el nombre, la fecha y la referencia. Introduce un importe no negativo con la precisión de la moneda.')
              : t('Accounts are unavailable. Keep your draft and try again.', 'Las cuentas no están disponibles. Conserva tu borrador e inténtalo de nuevo.')
      return { status: 'error', statusCode: outcome.status, message }
    } catch {
      return { status: 'error', statusCode: 502, message: t('The result is unknown. Retry using the same form to avoid a duplicate.', 'El resultado es desconocido. Reintenta con el mismo formulario para evitar duplicados.') }
    }
  })
