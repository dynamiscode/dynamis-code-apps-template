import { cardClass } from '../components/ui/card'
import { alertVariants } from '../components/ui/alert'
import { Input as ShadcnInput } from '../components/ui/input'
import { buttonVariants } from '../components/ui/button'
import { useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { createFileRoute, redirect } from '@tanstack/react-router'
import type { ShellWorkspace } from '../server/private-ui-types'
import { loadShellContext } from '../server/shell'
import { createWorkspace, handleWorkspaceCreateNative } from '../server/workspace-selection'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    chooseWorkspace: 'Choose a workspace',
    chooseHint: 'Select a workspace to continue. Use the arrow keys to move between workspaces.',
    noWorkspace: 'No workspace yet',
    noWorkspaceBody: 'You do not belong to a workspace yet. Ask an administrator for an invitation, or create one below if you are permitted.',
    noWorkspaceNoCreate: 'You do not belong to a workspace yet. Ask an administrator for an invitation.',
    recoverDeleted: 'Recover a deleted workspace',
    workspaceName: 'Workspace name',
    createWorkspace: 'Create workspace',
    creating: 'Creating…',
    createFailed: 'Unable to create the workspace. Please try again.',
    role: 'Role',
  },
  es: {
    chooseWorkspace: 'Elige un espacio de trabajo',
    chooseHint: 'Selecciona un espacio de trabajo para continuar. Usa las flechas para moverte entre espacios.',
    noWorkspace: 'Aún no hay un espacio de trabajo',
    noWorkspaceBody: 'Aún no perteneces a un espacio de trabajo. Pide una invitación a un administrador o crea uno abajo si tienes permiso.',
    noWorkspaceNoCreate: 'Aún no perteneces a un espacio de trabajo. Pide una invitación a un administrador.',
    recoverDeleted: 'Recuperar un espacio de trabajo eliminado',
    workspaceName: 'Nombre del espacio de trabajo',
    createWorkspace: 'Crear espacio de trabajo',
    creating: 'Creando…',
    createFailed: 'No se pudo crear el espacio de trabajo. Inténtalo de nuevo.',
    role: 'Rol',
  },
}

function workspaceParam(search: Record<string, unknown>): string | undefined {
  const raw = search.workspaceId
  return typeof raw === 'string' && raw !== '' ? raw : typeof raw === 'number' ? String(raw) : undefined
}

function findMember(workspaces: ShellWorkspace[], raw: string | undefined): ShellWorkspace | undefined {
  if (!raw) return undefined
  return workspaces.find((workspace) => String(workspace.id) === raw)
}

export const Route = createFileRoute('/')({
  validateSearch: (search: Record<string, unknown>) => ({
    workspaceId: typeof search.workspaceId === 'string' ? search.workspaceId : undefined,
  }),
  loaderDeps: ({ search }) => ({ workspaceId: search.workspaceId }),
  loader: async ({ deps }) => {
    const parsed = deps.workspaceId !== undefined ? Number(deps.workspaceId) : undefined
    const requested = parsed !== undefined && Number.isInteger(parsed) && parsed > 0 ? parsed : undefined
    const { shell, csrf } = await loadShellContext({ data: requested ? { workspaceId: requested } : {} })
    if (!shell) throw redirect({ href: '/login?return_to=%2F' })
    const selected = findMember(shell.workspaces, deps.workspaceId)
    if (selected) throw redirect({ href: `/workspaces/${selected.id}` })
    if (shell.workspaces.length === 1) throw redirect({ href: `/workspaces/${shell.workspaces[0]!.id}` })
    return { shell, csrf }
  },
  head: () => ({ meta: [{ title: 'Select workspace' }] }),
  server: { handlers: { POST: ({ request }) => handleWorkspaceCreateNative(request) } },
  component: WorkspaceSelection,
})

function WorkspaceSelection() {
  const { shell, csrf } = Route.useLoaderData()
  const locale: Locale = shell.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const [name, setName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const submittingRef = useRef(false)
  const optionRefs = useRef<(HTMLAnchorElement | null)[]>([])

  const focusOption = (index: number) => {
    const count = shell.workspaces.length
    const wrapped = ((index % count) + count) % count
    optionRefs.current[wrapped]?.focus()
  }

  const onListKeyDown = (event: KeyboardEvent<HTMLUListElement>) => {
    const current = optionRefs.current.findIndex((el) => el === document.activeElement)
    if (current < 0) return
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      focusOption(current + 1)
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      focusOption(current - 1)
    } else if (event.key === 'Home') {
      event.preventDefault()
      focusOption(0)
    } else if (event.key === 'End') {
      event.preventDefault()
      focusOption(shell.workspaces.length - 1)
    } else if (event.key === ' ') {
      event.preventDefault()
      optionRefs.current[current]?.click()
    }
  }

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (submittingRef.current || !csrf) return
    submittingRef.current = true
    setSubmitting(true)
    setError(null)
    try {
      const result = await createWorkspace({ data: { name: name.trim(), locale, csrf } })
      if (result.status === 'ok') {
        window.location.href = `/workspaces/${result.workspaceId}`
        return
      }
      setError(result.detail || labels.createFailed!)
      requestAnimationFrame(() => errorRef.current?.focus())
    } catch {
      setError(labels.createFailed!)
      requestAnimationFrame(() => errorRef.current?.focus())
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }

  const canCreate = shell.canCreateWorkspace && csrf !== null
  const createForm = canCreate ? (
    <>
      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}
      <form className="mt-4" method="post" action="/" onSubmit={onSubmit} aria-busy={submitting} data-webmcp-tool="workspace-create-v1">
        <input type="hidden" name="csrf" value={csrf ?? ''} />
        <input type="hidden" name="locale" value={locale} />
        <label className="flex flex-col w-full" htmlFor="workspace-name">
          <span className="text-sm pb-1 font-semibold">{labels.workspaceName}</span>
          <ShadcnInput
            id="workspace-name" name="name" type="text" required maxLength={120}
            autoFocus={shell.workspaces.length === 0} value={name}
            onChange={(event) => setName(event.target.value)}
            className="min-h-11 w-full"
          />
        </label>
        <button type="submit" disabled={submitting} className={buttonVariants({ variant: 'default', className: 'mt-6 min-h-11 w-full' })}>
          {submitting ? labels.creating : labels.createWorkspace}
        </button>
      </form>
    </>
  ) : null

  if (shell.workspaces.length > 1) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="workspace-picker-heading" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h1 id="workspace-picker-heading" className="text-2xl font-bold">
              {labels.chooseWorkspace}
            </h1>
            <p id="workspace-picker-hint" className="mt-1 text-sm opacity-80">{labels.chooseHint}</p>
            <ul
              role="listbox"
              aria-labelledby="workspace-picker-heading"
              aria-describedby="workspace-picker-hint"
              className="mt-4 flex w-full flex-col gap-1 rounded-sm bg-muted p-2 [&_a]:flex [&_a]:items-center [&_a]:rounded-sm [&_a]:px-3 [&_a]:py-2 [&_a:hover]:bg-background [&_a:focus-visible]:outline-2"
              onKeyDown={onListKeyDown}
            >
              {shell.workspaces.map((workspace, index) => (
                <li key={String(workspace.id)} role="option" aria-selected="false">
                  <a
                    ref={(el) => {
                      optionRefs.current[index] = el
                    }}
                    href={`/workspaces/${workspace.id}`}
                    autoFocus={index === 0}
                    className="min-h-11"
                  >
                    <span className="min-w-0">
                      <strong className="block truncate">{workspace.name}</strong>
                      <span className="text-sm opacity-70">
                        {labels.role}: {workspace.role}
                      </span>
                    </span>
                  </a>
                </li>
              ))}
            </ul>
            {createForm}
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="workspace-empty-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="workspace-empty-heading" className="text-2xl font-bold">
            {labels.noWorkspace}
          </h1>
          <p className="mt-1">{canCreate ? labels.noWorkspaceBody : labels.noWorkspaceNoCreate}</p>
          <p className="mt-1">
            <a className="underline underline-offset-4" href="/workspaces/recoverable">{labels.recoverDeleted}</a>
          </p>

          {createForm}
        </div>
      </section>
    </div>
  )
}
