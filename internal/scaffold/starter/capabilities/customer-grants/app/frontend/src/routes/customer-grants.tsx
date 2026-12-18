import { createFileRoute } from '@tanstack/react-router'
import { handleCustomerGrantForm, loadCustomerGrantPage } from '../server/customer-grant'

export const Route = createFileRoute('/customer-grants')({
  loader: () => loadCustomerGrantPage(),
  head: () => ({ meta: [{ title: 'Customer access' }] }),
  server: { handlers: { POST: ({ request }) => handleCustomerGrantForm(request) } },
  component: CustomerGrantPage,
})

function CustomerGrantPage() {
  const { signedIn, csrf } = Route.useLoaderData()
  return <main className="mx-auto w-full max-w-xl px-4 py-8">
    <h1 className="text-2xl font-bold">Customer access</h1>
    <p className="mt-3">Use the invitation code provided by staff. You must sign in and verify the invited email address before reviewing the invitation.</p>
    {signedIn ? <form method="post" action="/customer-grants" className="mt-6 flex flex-col items-start gap-3">
      <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="operation" value="review" />
      <label htmlFor="invitation-code">Invitation code</label>
      <input id="invitation-code" name="code" autoComplete="off" required className="min-h-11 w-full rounded-md border border-input bg-background px-3" />
      <button type="submit" className="min-h-11 rounded-md border border-input px-4">Review invitation</button>
    </form> : <p className="mt-6"><a className="underline" href="/login?return_to=%2Fcustomer-grants">Sign in to continue</a></p>}
  </main>
}
