import { cardClass } from '../../components/ui/card'
import { buttonVariants } from '../../components/ui/button'
import { useEffect, useRef } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { startManagedInvitation } from '../../server/managed-invitation-start'

const unavailableMessage =
  'This invitation is unavailable. Ask the sender for a new invitation.'

export const Route = createFileRoute('/managed-invitations/$token')({
  loader: ({ params }) => startManagedInvitation({ data: { token: params.token } }),
  head: () => ({ meta: [{ title: 'Workspace invitation' }] }),
  component: ManagedInvitationStartPage,
})

function ManagedInvitationStartPage() {
  const { valid } = Route.useLoaderData()
  const headingRef = useRef<HTMLHeadingElement>(null)

  useEffect(() => {
    headingRef.current?.focus()
  }, [])

  if (!valid) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="managed-invitation-heading" className={cardClass}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h1 id="managed-invitation-heading" ref={headingRef} tabIndex={-1} className="text-2xl font-bold outline-none">
              Workspace creation invitation
            </h1>
            <p className="mt-2">{unavailableMessage}</p>
            <p className="mt-4">
              <a className="underline underline-offset-4" href="/">
                Home
              </a>
            </p>
          </div>
        </section>
      </div>
    )
  }

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="managed-invitation-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="managed-invitation-heading" ref={headingRef} tabIndex={-1} className="text-2xl font-bold outline-none">
            Workspace creation invitation
          </h1>
          <p className="mt-2">
            You have been invited to create a workspace. Continue to review what is offered
            and sign in or register your account.
          </p>
          <p className="mt-6">
            <a className={buttonVariants({ variant: 'default' })} href="/managed-invitations/continue">
              Continue
            </a>
          </p>
        </div>
      </section>
    </div>
  )
}
