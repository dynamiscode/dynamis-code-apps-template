import { Alert } from '../../../../components/ui/alert'
import { Badge } from '../../../../components/ui/badge'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { busyFormOptions, useAppForm } from '../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link, redirect, useRouter } from '@tanstack/react-router'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { clientFieldsOptions, createClientFieldBatch, createClientFieldOption, type ClientFieldsView } from '../../../../server/client-fields'
import type { ClientSettingsFieldItem } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

// Legacy client-field strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Custom fields', setup: 'Workspace setup', back: 'Back to clients',
    help: 'Custom fields add your own information to every client. Archived fields leave forms and keep their values.',
    signedOut: 'Sign in to manage custom fields.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    readOnly: 'You can view custom fields. Owners and admins can change them.',
    newField: 'New custom field', label: 'Field label', type: 'Type', addField: 'Add field', creating: 'Adding field…',
    typeText: 'Text', typeNumber: 'Number', typeDate: 'Date', typeYesNo: 'Yes/no', typeSingleChoice: 'Single choice',
    archive: 'Archive', restore: 'Restore', deleteField: 'Delete permanently',
    deleteConfirm: 'Permanently delete this field? Its value is removed from every client and its choices are deleted. This cannot be undone.',
    confirm: 'Confirm', cancel: 'Cancel', archived: 'Archived', active: 'Active',
    options: 'Options', optionNone: 'No options yet.', optionLabel: 'Option label', addOption: 'Add option', removeOption: 'Remove option',
    deleteOption: 'Delete option',
    optionDeleteConfirm: 'Delete this option? Clients that chose it lose that value. This cannot be undone.',
    saved: 'Custom field saved.',
    errorFieldLabel: 'Enter a field label of up to 100 characters.',
    errorFieldLimit: 'The custom field limit is reached. Archived fields count toward it.',
    errorNotArchived: 'Archive the custom field before deleting it.',
    errorFieldArchived: 'This custom field is archived.',
    errorOptionLabel: 'Enter an option label of up to 100 characters.',
    errorOptionLimit: 'A single-choice field can have at most 100 options. Delete one to add another.',
    failure: 'The custom field could not be saved. Review the current list and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    none: 'No custom fields yet.',
  },
  es: {
    title: 'Campos personalizados', setup: 'Configuración del espacio de trabajo', back: 'Volver a clientes',
    help: 'Los campos personalizados agregan tu propia información a cada cliente. Los campos archivados salen de los formularios y conservan sus valores.',
    signedOut: 'Inicia sesión para administrar los campos personalizados.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    readOnly: 'Puedes ver los campos personalizados. Los propietarios y administradores pueden cambiarlos.',
    newField: 'Nuevo campo personalizado', label: 'Etiqueta del campo', type: 'Tipo', addField: 'Agregar campo', creating: 'Agregando campo…',
    typeText: 'Texto', typeNumber: 'Número', typeDate: 'Fecha', typeYesNo: 'Sí/no', typeSingleChoice: 'Opción única',
    archive: 'Archivar', restore: 'Restaurar', deleteField: 'Eliminar permanentemente',
    deleteConfirm: '¿Eliminar este campo de forma permanente? Su valor se quita de todos los clientes y sus opciones se eliminan. No se puede deshacer.',
    confirm: 'Confirmar', cancel: 'Cancelar', archived: 'Archivado', active: 'Activo',
    options: 'Opciones', optionNone: 'Aún no hay opciones.', optionLabel: 'Nombre de la opción', addOption: 'Añadir opción', removeOption: 'Quitar opción',
    deleteOption: 'Eliminar opción',
    optionDeleteConfirm: '¿Eliminar esta opción? Los clientes que la eligieron perderán ese valor. No se puede deshacer.',
    saved: 'Campo personalizado guardado.',
    errorFieldLabel: 'Escribe una etiqueta de hasta 100 caracteres.',
    errorFieldLimit: 'Se alcanzó el límite de campos personalizados. Los campos archivados cuentan para el límite.',
    errorNotArchived: 'Archiva el campo personalizado antes de eliminarlo.',
    errorFieldArchived: 'Este campo personalizado está archivado.',
    errorOptionLabel: 'Escriba un nombre de opción de hasta 100 caracteres.',
    errorOptionLimit: 'Un campo de opción única admite como máximo 100 opciones. Elimine una para añadir otra.',
    failure: 'El campo personalizado no se pudo guardar. Revisa la lista actual e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    none: 'Aún no hay campos personalizados.',
  },
}

const TYPE_LABELS: Record<string, string> = {
  text: 'typeText', number: 'typeNumber', date: 'typeDate', yes_no: 'typeYesNo', single_choice: 'typeSingleChoice',
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit/members): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/client-fields')({
  // Keep server-only dependencies out of the client bundle.
  server: { handlers: { POST: async ({ request, params }) => (await import('../../../../server/client-fields-form')).handleClientFieldsForm(request, params.workspaceId) } },
  head: () => ({ meta: [{ title: 'Custom fields' }] }),
  // Reference data: within the gc window revisits reuse this loader's data
  // (shouldReload:false); JS mutations invalidate on success, native POSTs
  // 303-reload the page, so edits never wait out the window.
  staleTime: 60_000,
  gcTime: 60_000,
  shouldReload: false,
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/client-fields`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: custom fields is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Loader input is { workspaceId } only — no validateSearch,
    // filters, or page — so workspaceId is the complete query identity.
    const result = await context.queryClient.query(clientFieldsOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: ClientFieldsPage,
})

function ClientFieldsPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via ClientFieldsContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <ClientFieldsStatusView data={loaderData} />
  }
  return <ClientFieldsContent workspaceIdNum={workspaceIdNum} loaderData={loaderData} />
}

function ClientFieldsStatusView({ data }: { data: ClientFieldsView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  return null
}

function ClientFieldsContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: ClientFieldsView }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). 'signed-out' cannot arrive
  // from the loader (it redirects), so a client refetch returning it still
  // falls back to the loader-provided view, as before. Form drafts and
  // invalidations below are untouched. Any cold suspend is covered by
  // the route pendingComponent inside the shell.
  const { data: queryData } = useSuspenseQuery(clientFieldsOptions({ workspaceId: workspaceIdNum }))
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)

  const [optionDrafts, setOptionDrafts] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [errorTarget, setErrorTarget] = useState('')
  const [saved, setSaved] = useState(false)

  const context = data.status === 'ok' ? data.context : null
  const fields = data.status === 'ok' ? data.fields : []
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  const createForm = useAppForm(busyFormOptions({
    busyKey: 'new', setBusy,
    defaultValues: { label: '', type: 'text', options: [''] },
    onSubmit: async (value) => {
      const options = value.type === 'single_choice' ? value.options.filter((option) => option.trim() !== '') : []
      if (await run('new', () => createClientFieldBatch({ data: { workspaceId, label: value.label, type: value.type, options, csrf } }))) {
        createForm.setFieldValue('label', '')
        createForm.setFieldValue('options', [''])
      }
    },
  }))
  const creating = useSelector(createForm.store, (state) => state.isSubmitting)
  const newType = useSelector(createForm.store, (state) => state.values.type)
  const newOptions = useSelector(createForm.store, (state) => state.values.options)
  // No-JS has no type-driven hiding: SSR renders the option inputs, and
  // hydration narrows to single_choice only.
  const [hydrated, setHydrated] = useState(false)
  useEffect(() => { setHydrated(true) }, [])
  const showOptions = !hydrated || newType === 'single_choice'

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  function showProblem(code: string | undefined, status: number, target: string) {
    setErrorTarget('')
    if (code === 'field-invalid') {
      setError(labels.errorFieldLabel); setErrorTarget(target); return
    }
    if (code === 'option-invalid') {
      setError(labels.errorOptionLabel); setErrorTarget(target); return
    }
    if (code === 'field-limit') { setError(labels.errorFieldLimit); return }
    if (code === 'option-limit') { setError(labels.errorOptionLimit); return }
    if (code === 'field-not-archived') { setError(labels.errorNotArchived); return }
    if (code === 'field-archived') { setError(labels.errorFieldArchived); return }
    if (code === 'field-not-found') {
      setError(labels.failure); void queryClient.invalidateQueries({ queryKey: ['client-fields', { workspaceId }] }); return
    }
    if (status === 401) { void router.invalidate(); return }
    setError(labels.failure)
  }

  function clearNotice() {
    setError(null); setErrorTarget(''); setSaved(false)
  }

  async function run(busyKey: string, action: () => Promise<{ status: number; result: unknown; problem: { code?: string } | null }>): Promise<boolean> {
    clearNotice()
    setBusy(busyKey)
    try {
      const outcome = await action()
      if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['client-fields', { workspaceId }] })
        return true
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, busyKey)
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
    return false
  }

  async function onAddOption(field: ClientSettingsFieldItem, label: string) {
    await run(field.id, () =>
      createClientFieldOption({ data: { workspaceId, fieldId: field.id, label, csrf } }),
    )
  }

  const failedNew = error !== null && errorTarget === 'new'
  const readOnly = context?.canRead && !context.canCreate && !context.canArchive && !context.canRestore && !context.canDelete
  const typeLabel = (type: string) => labels[TYPE_LABELS[type] ?? 'typeText'] ?? type

  return (
    <div className="flex flex-col gap-4">
      <Link className="cursor-pointer underline w-fit" to="/workspaces/$workspaceId/clients" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link>
      <header>
        <p className="text-sm opacity-80">{labels.setup}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>
      <section className="settings-panel flex flex-col rounded-2xl min-w-0 bg-background p-5 shadow-xl" aria-labelledby="client-fields-heading">
        <h2 id="client-fields-heading" className="text-xl font-bold">{labels.title}</h2>
        <p className="mt-2">{labels.help}</p>

        {saved ? (
          <Alert variant="success" role="status" className="mt-4">
            <span>{labels.saved}</span>
          </Alert>
        ) : null}

        {error ? (
          <Alert variant="destructive" ref={errorRef} id="client-fields-error" tabIndex={-1} role="alert" className="mt-4 outline-none">
            <span>{error}</span>
          </Alert>
        ) : null}

        {readOnly ? <p className="mt-4 text-sm opacity-80">{labels.readOnly}</p> : null}

        {context?.canCreate ? (
          <form method="post" className="mt-4 flex max-w-xl flex-col gap-3" noValidate aria-busy={creating} onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="action" value="batch" />
            <div>
              <createForm.AppField name="label">
                {(field) => (
                  <field.TextField
                    id="client-field-new-label" name="label" type="text" maxLength={100} required autoComplete="off"
                    autoFocus={failedNew}
                    label={`${labels.newField}: ${labels.label}`} labelClassName="block font-medium"
                    aria-invalid={failedNew ? true : undefined}
                    aria-describedby={failedNew ? 'client-fields-error' : undefined}
                    className="mt-1 min-h-11 w-full"
                  />
                )}
              </createForm.AppField>
            </div>
            <div>
              <createForm.AppField name="type">
                {(field) => (
                  <field.NativeSelectField
                    id="client-field-new-type" name="type"
                    label={labels.type} labelClassName="block font-medium"
                    className="mt-1 min-h-11 w-full"
                  >
                    {Object.keys(TYPE_LABELS).map((type) => (
                      <option key={type} value={type}>{typeLabel(type)}</option>
                    ))}
                  </field.NativeSelectField>
                )}
              </createForm.AppField>
            </div>
            {showOptions ? (
              <div>
                <h3 className="font-medium">{labels.options}</h3>
                {newOptions.map((_, index) => (
                  <div key={index} className="mt-2 flex flex-wrap items-end gap-2">
                    <div className="min-w-0 flex-1">
                      <createForm.AppField name={`options[${index}]`}>
                        {(field) => (
                          <field.TextField
                            id={`client-field-new-option-${index}`} name="options[]" type="text" maxLength={100} autoComplete="off"
                            label={`${labels.optionLabel} ${index + 1}`} labelClassName="block font-medium"
                            aria-invalid={failedNew ? true : undefined}
                            aria-describedby={failedNew ? 'client-fields-error' : undefined}
                            className="mt-1 min-h-11 w-full"
                          />
                        )}
                      </createForm.AppField>
                    </div>
                    <Button type="button" variant="outline" className="min-h-11" onClick={() => createForm.setFieldValue('options', newOptions.filter((_, i) => i !== index))}>
                      {labels.removeOption}
                    </Button>
                  </div>
                ))}
                <Button type="button" variant="outline" className="min-h-11 mt-2" onClick={() => createForm.setFieldValue('options', [...newOptions, ''])}>
                  {labels.addOption}
                </Button>
              </div>
            ) : null}
            <div>
              <createForm.SubmitButton className="min-h-11" disabled={busy !== null} pendingChildren={labels.creating}>
                {labels.addField}
              </createForm.SubmitButton>
            </div>
          </form>
        ) : null}

        {context?.canRead ? (
          fields.length === 0 ? (
            <p className="mt-4 text-sm opacity-80">{labels.none}</p>
          ) : (
            <ul className="settings-records mt-4 grid list-none gap-4 p-0">
              {fields.map((field) => {
                const failed = error !== null && errorTarget === field.id
                const isChoice = field.type === 'single_choice'
                return (
                  <li key={field.id} className="settings-record flex flex-col rounded-2xl  bg-muted px-4 py-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium">{field.label}</span>
                      <span className="text-sm opacity-80">{typeLabel(field.type)}</span>
                      <Badge variant="secondary" >{field.archived ? labels.archived : labels.active}</Badge>
                    </div>

                    {isChoice ? (
                      <div className="mt-3">
                        <h3 className="font-medium">{labels.options}</h3>
                        {field.options.length === 0 ? (
                          <p className="mt-1 text-sm opacity-80">{labels.optionNone}</p>
                        ) : (
                          <ul className="mt-2 grid list-none gap-2 p-0">
                            {field.options.map((option) => {
                              return (
                                <li key={option.id} className="flex flex-wrap items-center gap-2">
                                  <span>{option.label}</span>
                                  {context.canDelete ? (
                                    <details>
                                      <summary className={buttonVariants({ variant: 'outline', className: 'min-h-11 cursor-pointer border-destructive text-destructive hover:text-destructive' })}>{labels.deleteOption}: {option.label}</summary>
                                      <form method="post">
                                        <Alert variant="warning">
                                          <span>{labels.optionDeleteConfirm}</span>
                                          <input type="hidden" name="csrf" value={csrf} />
                                          <input type="hidden" name="fieldId" value={field.id} />
                                          <input type="hidden" name="optionId" value={option.id} />
                                          <input type="hidden" name="confirm" value="yes" />
                                          <Button type="submit" name="action" value="delete-option" variant="destructive" className="min-h-11">{labels.confirm}</Button>
                                        </Alert>
                                      </form>
                                    </details>
                                  ) : null}
                                </li>
                              )
                            })}
                          </ul>
                        )}
                        {context.canCreate && !field.archived ? (
                          <AddOptionForm
                            field={field} labels={labels} csrf={csrf}
                            draft={optionDrafts[field.id] ?? ''} failed={failed} busy={busy}
                            onDraftChange={(label) => setOptionDrafts((current) => ({ ...current, [field.id]: label }))}
                            onAddOption={onAddOption}
                          />
                        ) : null}
                      </div>
                    ) : null}

                    <div className="mt-3 flex flex-wrap gap-2">
                      {((!field.archived && context.canArchive) || (field.archived && context.canRestore)) ? (
                        <form method="post">
                          <input type="hidden" name="csrf" value={csrf} />
                          <input type="hidden" name="fieldId" value={field.id} />
                          <Button type="submit" name="action" value={field.archived ? 'restore' : 'archive'} variant="outline" className="min-h-11">
                            {field.archived ? labels.restore : labels.archive}
                          </Button>
                        </form>
                      ) : null}
                      {context.canDelete ? (
                        <details>
                          <summary className={buttonVariants({ variant: 'outline', className: 'min-h-11 cursor-pointer border-destructive text-destructive hover:text-destructive' })}>{labels.deleteField}: {field.label}</summary>
                          <form method="post">
                            <Alert variant="warning">
                              <span>{labels.deleteConfirm}</span>
                              <input type="hidden" name="csrf" value={csrf} />
                              <input type="hidden" name="fieldId" value={field.id} />
                              <input type="hidden" name="confirm" value="yes" />
                              <Button type="submit" name="action" value="delete" variant="destructive" className="min-h-11">{labels.confirm}</Button>
                            </Alert>
                          </form>
                        </details>
                      ) : null}
                    </div>
                  </li>
                )
              })}
            </ul>
          )
        ) : null}
      </section>
    </div>
  )
}

function AddOptionForm({
  field, labels, csrf, draft, failed, busy, onDraftChange, onAddOption,
}: {
  field: ClientSettingsFieldItem
  labels: (typeof LABELS)[Locale]
  csrf: string
  draft: string
  failed: boolean
  busy: string | null
  onDraftChange: (label: string) => void
  onAddOption: (field: ClientSettingsFieldItem, label: string) => Promise<void>
}) {
  const form = useAppForm({
    defaultValues: { label: draft },
    onSubmit: async ({ value }) => {
      await onAddOption(field, value.label)
    },
  })
  const saving = useSelector(form.store, (state) => state.isSubmitting)
  return (
    <form method="post" className="mt-3 flex max-w-xl flex-wrap items-end gap-2" noValidate aria-busy={saving} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="action" value="option" />
      <input type="hidden" name="fieldId" value={field.id} />
      <div className="min-w-0 flex-1">
        <form.AppField name="label" listeners={{ onChange: ({ value }) => onDraftChange(value) }}>
          {(textField) => (
            <textField.TextField
              id={`client-field-option-${field.id}`} name="label" type="text" maxLength={100} required autoComplete="off"
              autoFocus={failed}
              label={labels.optionLabel} labelClassName="block font-medium"
              aria-invalid={failed ? true : undefined}
              aria-describedby={failed ? 'client-fields-error' : undefined}
              className="mt-1 min-h-11 w-full"
            />
          )}
        </form.AppField>
      </div>
      <form.SubmitButton variant="outline" className="min-h-11" disabled={busy !== null}>
        {labels.addOption}
      </form.SubmitButton>
    </form>
  )
}
