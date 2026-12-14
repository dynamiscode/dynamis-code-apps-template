import { cardClass } from '../../../../components/ui/card'
import { alertVariants } from '../../../../components/ui/alert'
import { badgeVariants } from '../../../../components/ui/badge'
import { Combobox } from '../../../../components/ui/combobox'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { DateInput } from '../../../../components/ui/date-input'
import { NumberInput } from '../../../../components/ui/number-input'
import { buttonVariants } from '../../../../components/ui/button'
import { useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, useRouter } from '@tanstack/react-router'
import {
  createWorkspaceMemberToken,
  loadWorkspaceMemberTokens,
  revokeWorkspaceMemberToken,
  updateWorkspaceMemberToken,
  type WorkspaceMemberTokenActionOutcome,
} from '../../../../server/workspace-member-tokens'
import { handleWorkspaceTokenForm } from '../../../../server/workspace-token-form'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Member API tokens',
    subtitle: 'Access & integrations',
    tokensLink: 'API tokens',
    signedOut: 'You are signed out.',
    home: 'Go home',
    denied: 'Member tokens are not available.',
    deniedBody: 'You do not have permission to manage member tokens in this workspace.',
    saved: 'Changes saved.',
    processed: 'Request processed. This does not confirm whether a change was made.',
    secretWarning: 'Copy this token now. It will not be shown again.',
    blindWarning:
      'Changes are processed without revealing whether the member or token exists. New secrets are not shown without member read access.',
    view: 'View tokens',
    list: 'Member tokens',
    empty: 'No tokens for this member. Create one below.',
    createError:
      'Could not create the token. Check the member, name and future expiry. Each scope must be held by both you and the member, and listed only once.',
    updateError:
      'Could not update the token. Check the member and active token ID. Each scope must be held by both you and the member, and listed only once.',
    revokeError: 'Could not revoke the token. Check the member and active token ID, then try again.',
    revoked: 'Revoked',
    createTitle: 'Create member token',
    name: 'Token name',
    scopes: 'Scopes (space separated)',
    expiry: 'Expires on (optional)',
    create: 'Create token',
    updateTitle: 'Update token scopes',
    tokenId: 'Token ID',
    update: 'Update scopes',
    revokeTitle: 'Revoke member token',
    revoke: 'Revoke token',
    member: 'Member',
    selectMember: 'Select a member',
    memberId: 'Member ID', increase: 'Increase', decrease: 'Decrease',
    notFound: 'The requested member was not found.',
  },
  es: {
    title: 'Tokens API de miembros',
    subtitle: 'Acceso e integraciones',
    tokensLink: 'Tokens de API',
    signedOut: 'Has cerrado sesión.',
    home: 'Ir al inicio',
    denied: 'Los tokens de miembros no están disponibles.',
    deniedBody:
      'No tienes permiso para administrar tokens de miembros en este espacio de trabajo.',
    saved: 'Cambios guardados.',
    processed: 'Solicitud procesada. Esto no confirma si se realizó algún cambio.',
    secretWarning: 'Copia este token ahora. No se volverá a mostrar.',
    blindWarning:
      'Los cambios se procesan sin revelar si existe el miembro o el token. Los secretos nuevos no se muestran sin acceso de lectura a miembros.',
    view: 'Ver tokens',
    list: 'Tokens del miembro',
    empty: 'Este miembro no tiene tokens. Crea uno abajo.',
    createError:
      'No se pudo crear el token. Revisa el miembro, el nombre y la fecha de caducidad futura. Cada permiso debe pertenecer tanto a ti como al miembro y aparecer una sola vez.',
    updateError:
      'No se pudo actualizar el token. Revisa el miembro y el ID del token activo. Cada permiso debe pertenecer tanto a ti como al miembro y aparecer una sola vez.',
    revokeError:
      'No se pudo revocar el token. Revisa el miembro y el ID del token activo y vuelve a intentarlo.',
    revoked: 'Revocado',
    createTitle: 'Crear token de miembro',
    name: 'Nombre del token',
    scopes: 'Permisos (separados por espacios)',
    expiry: 'Fecha de caducidad (opcional)',
    create: 'Crear token',
    updateTitle: 'Actualizar permisos del token',
    tokenId: 'ID del token',
    update: 'Actualizar permisos',
    revokeTitle: 'Revocar token de miembro',
    revoke: 'Revocar token',
    member: 'Miembro',
    selectMember: 'Selecciona un miembro',
    memberId: 'ID del miembro', increase: 'Aumentar', decrease: 'Reducir',
    notFound: 'No se encontró al miembro solicitado.',
  },
}

type MemberTokensSearch = {
  member_id?: number
}

type MemberTokenAction = 'create' | 'update' | 'revoke'

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/member-tokens')({
  server: { handlers: { POST: ({ request, params }) => handleWorkspaceTokenForm(request, Number(params.workspaceId), 'member-tokens') } },
  validateSearch: (search: Record<string, unknown>): MemberTokensSearch => {
    const raw = Number(search.member_id)
    return { member_id: Number.isInteger(raw) && raw > 0 ? raw : undefined }
  },
  loaderDeps: ({ search }: { search: MemberTokensSearch }) => search,
  loader: ({ params, deps }: { params: { workspaceId: string }; deps: MemberTokensSearch }) =>
    loadWorkspaceMemberTokens({
      data: { workspaceId: Number(params.workspaceId), memberId: deps.member_id },
    }),
  component: MemberTokensPage,
})

function MemberTokensPage() {
  const data = Route.useLoaderData()
  const router = useRouter()
  const [secret, setSecret] = useState<string | null>(null)
  const [savedKind, setSavedKind] = useState<'saved' | 'processed' | null>(null)
  const [actionError, setActionError] = useState<{ action: MemberTokenAction; text: string } | null>(
    null,
  )
  const errorRef = useRef<HTMLDivElement>(null)
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user?.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="underline underline-offset-4" href="/">
            {labels.home}
          </a>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status !== 'ok') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const ctx = data.memberTokens
  const csrfToken = data.csrf ?? ''
  const workspaceId = ctx.workspaceId
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/settings/member-tokens`

  const actionErrorText = (action: MemberTokenAction) =>
    action === 'create' ? labels.createError : action === 'update' ? labels.updateError : labels.revokeError

  const problemText = (problem: { code?: string; detail?: string } | null, action: MemberTokenAction) => {
    switch (problem?.code) {
      case 'member-token-create-failed':
        return labels.createError
      case 'member-token-update-failed':
        return labels.updateError
      case 'member-token-revoke-failed':
        return labels.revokeError
      case 'member-token-not-found':
        return labels.notFound
      case 'member-tokens-denied':
        return labels.deniedBody
      case 'member-token-invalid':
        return actionErrorText(action)
      default:
        return problem?.detail ?? actionErrorText(action)
    }
  }

  const showError = (action: MemberTokenAction, text: string) => {
    setSavedKind(null)
    setActionError({ action, text })
    requestAnimationFrame(() => errorRef.current?.focus())
  }

  async function runAction(action: MemberTokenAction, call: () => Promise<WorkspaceMemberTokenActionOutcome>) {
    try {
      const result = await call()
      if (result.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
        return
      }
      if (result.problem) {
        showError(action, problemText(result.problem, action))
        return
      }
      setActionError(null)
      if (result.result?.secret) setSecret(result.result.secret)
      setSavedKind(ctx.blind ? 'processed' : 'saved')
      await router.invalidate()
    } catch {
      showError(action, actionErrorText(action))
    }
  }

  async function onCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSecret(null)
    const form = new FormData(event.currentTarget)
    await runAction('create', () =>
      createWorkspaceMemberToken({
        data: {
          workspaceId,
          body: {
            memberId: Number(form.get('member_id')),
            name: String(form.get('name') ?? ''),
            scopes: String(form.get('scopes') ?? ''),
            expiresAt: String(form.get('expires_at') ?? ''),
          },
          csrf: csrfToken,
        },
      }),
    )
  }

  async function onUpdate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSecret(null)
    const form = new FormData(event.currentTarget)
    await runAction('update', () =>
      updateWorkspaceMemberToken({
        data: {
          workspaceId,
          body: {
            memberId: Number(form.get('member_id')),
            tokenId: Number(form.get('token_id')),
            scopes: String(form.get('scopes') ?? ''),
          },
          csrf: csrfToken,
        },
      }),
    )
  }

  async function onRevoke(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSecret(null)
    const form = new FormData(event.currentTarget)
    await runAction('revoke', () =>
      revokeWorkspaceMemberToken({
        data: {
          workspaceId,
          body: { memberId: Number(form.get('member_id')), tokenId: Number(form.get('token_id')) },
          csrf: csrfToken,
        },
      }),
    )
  }

  const targetField = (id: string) =>
    ctx.blind ? (
      <div className="mt-4">
        <label htmlFor={id} className="block font-medium">
          {labels.memberId}
        </label>
        <NumberInput
          id={id}
          name="member_id"
          min={1}
          required
          incrementLabel={labels.increase}
          decrementLabel={labels.decrease}
          className="mt-1 min-h-11 w-full max-w-md"
        />
      </div>
    ) : (
      <div className="mt-4">
        <label htmlFor={id} className="block font-medium">
          {labels.member}
        </label>
        <Combobox id={id} name="member_id" required defaultValue={String(ctx.selectedMemberId || '')} className="mt-1 min-h-11 w-full max-w-md" items={[{ value: '', label: labels.selectMember }, ...ctx.members.map((member) => (
            ({ value: String(member.id), label: member.email })
          ))]} />
      </div>
    )

  const textField = (
    id: string,
    label: string,
    name: string,
    attrs: { type?: string; required?: boolean; maxLength?: number },
  ) => (
    <div className="mt-4">
      <label htmlFor={id} id={`${id}-label`} className="block font-medium">
        {label}
      </label>
      {attrs.type === 'number' ? (
        <NumberInput
          id={id}
          name={name}
          required={attrs.required}
          incrementLabel={labels.increase}
          decrementLabel={labels.decrease}
          className="mt-1 min-h-11 w-full max-w-md"
        />
      ) : attrs.type === 'date' ? (
        <DateInput
          id={id}
          name={name}
          aria-labelledby={`${id}-label`}
          className="mt-1 min-h-11 w-full max-w-md"
        />
      ) : (
        <ShadcnInput
          id={id}
          name={name}
          type="text"
          required={attrs.required}
          maxLength={attrs.maxLength}
          className="mt-1 min-h-11 w-full max-w-md"
        />
      )}
    </div>
  )

  const errorAlert = (action: MemberTokenAction) =>
    actionError?.action === action ? (
      <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}>
        <span>{actionError.text}</span>
      </div>
    ) : null

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
      </header>

      <p>
        <a className="underline underline-offset-4" href={`${base}/settings/tokens`}>
          {labels.tokensLink}
        </a>
      </p>

      {savedKind ? (
        <p role="status" className={alertVariants({ variant: 'success' })}>
          <span>{savedKind === 'saved' ? labels.saved : labels.processed}</span>
        </p>
      ) : null}
      {secret ? (
        <div role="alert" className={alertVariants({ variant: 'warning', className: 'flex-col items-start' })}>
          <p>{labels.secretWarning}</p>
          <code className="break-all">{secret}</code>
        </div>
      ) : null}
      {ctx.blind ? <p className="text-sm opacity-80">{labels.blindWarning}</p> : null}

      {!ctx.blind ? (
        <>
          <form method="get" action={pagePath}>
            {targetField('view-member')}
            <button type="submit" className={buttonVariants({ variant: 'outline', className: 'mt-4 min-h-11 w-full sm:w-auto' })}>
              {labels.view}
            </button>
          </form>
          {ctx.selectedMemberId ? (
            <section aria-labelledby="member-token-list-title">
              <h2 id="member-token-list-title" className="text-lg font-semibold">
                {labels.list}
              </h2>
              {ctx.tokens.length === 0 ? (
                <p className="mt-2 text-sm opacity-80">{labels.empty}</p>
              ) : (
                <ul className="mt-2 flex flex-col gap-2">
                  {ctx.tokens.map((token) => (
                    <li key={token.id} className="flex flex-wrap items-center gap-2">
                      <strong>{token.name}</strong>
                      <code>{token.id}</code>
                      {token.scopes.map((scope) => (
                        <code key={scope} className={badgeVariants({ variant: 'secondary' })}>
                          {scope}
                        </code>
                      ))}
                      {token.revokedAt ? <span className={badgeVariants({ variant: 'destructive' })}>{labels.revoked}</span> : null}
                    </li>
                  ))}
                </ul>
              )}
            </section>
          ) : null}
        </>
      ) : null}

      <section aria-labelledby="member-token-create-title" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="member-token-create-title" className="text-lg font-semibold">
            {labels.createTitle}
          </h2>
          {errorAlert('create')}
          <form method="post" onSubmit={(event) => void onCreate(event)}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="action" value="create" />
            {targetField('create-member')}
            {textField('member-token-name', labels.name, 'name', { required: true, maxLength: 100 })}
            {textField('member-token-scopes-create', labels.scopes, 'scopes', { required: true })}
            {textField('member-token-expiry', labels.expiry, 'expires_at', { type: 'date' })}
            <button type="submit" className={buttonVariants({ variant: 'default', className: 'mt-4 min-h-11 w-full sm:w-auto' })}>
              {labels.create}
            </button>
          </form>
        </div>
      </section>

      <section aria-labelledby="member-token-update-title" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="member-token-update-title" className="text-lg font-semibold">
            {labels.updateTitle}
          </h2>
          {errorAlert('update')}
          <form method="post" onSubmit={(event) => void onUpdate(event)}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="action" value="update" />
            {targetField('update-member')}
            {textField('member-token-update-id', labels.tokenId, 'token_id', {
              type: 'number',
              required: true,
            })}
            {textField('member-token-scopes-update', labels.scopes, 'scopes', { required: true })}
            <button type="submit" className={buttonVariants({ variant: 'default', className: 'mt-4 min-h-11 w-full sm:w-auto' })}>
              {labels.update}
            </button>
          </form>
        </div>
      </section>

      <section aria-labelledby="member-token-revoke-title" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="member-token-revoke-title" className="text-lg font-semibold">
            {labels.revokeTitle}
          </h2>
          {errorAlert('revoke')}
          <form method="post" onSubmit={(event) => void onRevoke(event)}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="action" value="revoke" />
            {targetField('revoke-member')}
            {textField('member-token-revoke-id', labels.tokenId, 'token_id', {
              type: 'number',
              required: true,
            })}
            <button type="submit" className={buttonVariants({ variant: 'destructive', className: 'mt-4 min-h-11 w-full sm:w-auto' })}>
              {labels.revoke}
            </button>
          </form>
        </div>
      </section>
    </div>
  )
}
