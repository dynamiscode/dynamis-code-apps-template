import type { ReactNode } from 'react'

export function CustomerGrantDocument({ title, children }: { title: string; children: ReactNode }) {
  return <html lang="en"><head><meta charSet="utf-8" /><meta name="viewport" content="width=device-width,initial-scale=1" /><title>{title}</title></head><body><main style={{ maxWidth: '40rem', margin: '2rem auto', padding: '0 1rem', font: '1rem system-ui', lineHeight: 1.5 }}><h1>{title}</h1>{children}</main></body></html>
}

export function CustomerGrantFailure({ back }: { back: string }) {
  return <><p role="alert">This request could not be completed. Check the details and try again, or ask staff for a new invitation.</p><p><a href={back}>Go back</a></p></>
}

export function CustomerGrantIssued({ code, back }: { code: string; back: string }) {
  return <><p>Share this single-use code securely with the verified customer. It expires after 24 hours.</p><p><strong>Invitation code:</strong> <code>{code}</code></p><p>Ask the customer to sign in and visit <a href="/customer-grants">Customer access</a> to review and accept.</p><p><a href={back}>Back to client</a></p></>
}

export function CustomerGrantReview({ workspaceName, clientName, email, csrf, code }: { workspaceName: string; clientName: string; email: string; csrf: string; code: string }) {
  return <><p>Review these details before accepting.</p><dl><dt>Workspace</dt><dd>{workspaceName}</dd><dt>Client</dt><dd>{clientName}</dd><dt>Verified email</dt><dd>{email}</dd></dl><p>This grants access only to your linked client record, not workspace membership or staff permissions.</p><form method="post" action="/customer-grants"><input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="operation" value="accept" /><input type="hidden" name="code" value={code} /><button type="submit" style={{ minHeight: 44 }}>Accept customer access</button></form><p><a href="/customer-grants">Cancel</a></p></>
}

export function CustomerGrantAccepted() {
  return <><p role="status">Customer access accepted. This does not grant workspace membership.</p><p><a href="/">Home</a></p></>
}
