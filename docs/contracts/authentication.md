# Authentication and Workspace Authorization

Identity is global. Workspace authority comes only from an active membership;
instance administration never grants workspace access.

[Decision 0033](../decisions/0033-customer-public-access.md) approves a separate,
planned customer-to-client grant. It is not workspace membership and does not
grant ordinary workspace authority.

## First owner

Bootstrap runs once and creates the first user, workspace, and owner membership
and instance-admin record in one transaction. It has no default credentials.
Choose one of these deployment-safe paths:

### Environment bootstrap

Set all three admin variables before starting the server. The application
creates the first owner before accepting traffic:

```sh
export BOOTSTRAP_ADMIN_EMAIL=owner@example.com
export BOOTSTRAP_ADMIN_WORKSPACE=Example
read -s BOOTSTRAP_ADMIN_PASSWORD
export BOOTSTRAP_ADMIN_PASSWORD
go run ./cmd/server
unset BOOTSTRAP_ADMIN_PASSWORD
```

### Browser setup

For an uninitialized database, open `/setup` from a browser on any address. When
`BOOTSTRAP_SETUP_TOKEN` is absent, empty, or whitespace-only, the form omits the
token field and accepts a valid first-owner submission. Anyone who can reach a
publicly exposed, uninitialized setup page can claim the first user, workspace
owner membership, and instance administrator role. CSRF protection does not
authenticate visitors.

If a nonblank token is configured, use a high-entropy secret. The form requires
its exact value. Any nonblank string up to 1,024 UTF-16 code units is accepted.
Choose Plain text for ordinary tokens. For tokens containing line breaks or other
bytes that cannot be entered exactly, select Base64 and enter the standard padded
Base64 encoding of the exact token bytes, without line breaks. Generate it in a
trusted environment without writing the secret to a file or shell history, for
example `printf %s "$BOOTSTRAP_SETUP_TOKEN" | base64 | tr -d '\n'`.
Base64 is a credential, not encryption; protect it like the token. The token is
held as a hash for constant-time comparison and is not stored or logged:

```sh
read -s BOOTSTRAP_SETUP_TOKEN
export BOOTSTRAP_SETUP_TOKEN
go run ./cmd/server
unset BOOTSTRAP_SETUP_TOKEN
```

For a public deployment, use deployment-level access control (for example,
temporary gateway authentication or an IP allowlist) until the first owner is
created. The setup route disables itself after successful bootstrap.

### CLI fallback

The explicit command remains useful for operators with shell access. Its
password is still supplied through the environment, never an argument:

```sh
read -s BOOTSTRAP_ADMIN_PASSWORD
export BOOTSTRAP_ADMIN_PASSWORD
go run ./cmd/bootstrap-admin \
  -email owner@example.com \
  -workspace Example
unset BOOTSTRAP_ADMIN_PASSWORD
```

Environment, browser, and CLI paths grant the first user separate instance administration as well
as owner membership. Instance administration never grants workspace access.
When the database is already bootstrapped, bootstrap variables are ignored and
`/setup` is disabled. Any authenticated user may create another workspace and
becomes its owner. The browser home page exposes workspace creation and membership
listing. Workspace management is available through the Settings screens at
`/workspaces/{workspaceId}/settings/members`,
`/workspaces/{workspaceId}/settings/invitations`,
`/workspaces/{workspaceId}/settings/tokens`,
`/workspaces/{workspaceId}/settings/provisioning`,
`/workspaces/{workspaceId}/settings/export`, and
`/workspaces/{workspaceId}/settings/import`;
`/workspaces/{workspaceId}/settings/audit` is the read-only audit history
for members with `audit:read`;
the export screen's `Download JSON` action uses
`/workspaces/{workspaceId}/settings/export/download`. `/sessions` manages the
current user's browser sessions. `/account` manages the profile, locale,
timezone, theme, notification preferences, email verification, password change,
and account deletion flow. Deletion requires current-password reauthentication
and an explicit confirmation. `/notifications` lists in-app notifications and
marks them read. `/password-reset` starts a generic password reset request.
Workspace deletion, suspension, and archival are not exposed until their data
lifecycle is implemented.

## Local authentication

New local passwords must be 12–1024 UTF-8 bytes, not characters. This applies
to bootstrap, invitations, password changes, and password resets.

Passwords use Argon2id with a random 16-byte salt, 19 MiB memory, two
iterations, one lane, and a 32-byte result. Authentication returns the same
public error for an unknown email, invalid email, missing local password, or
wrong password.

Session and CSRF secrets are independent 256-bit values. Only SHA-256 hashes
are stored. Sessions expire, can be listed and revoked, and re-evaluate current
workspace membership on protected operations. Browser handlers use
`HttpOnly`, `SameSite=Lax`, and Secure cookies by default. Only explicit local
HTTP mode disables Secure; never expose that mode publicly. Handlers verify the
session-bound CSRF secret on state-changing requests.

### MFA and passkeys

When enabled, WebAuthn/passkeys are the primary strong factor and TOTP is the
fallback. SMS is not supported. Passkey ceremonies bind to deployment-owned RP
ID and exact origin configuration, store challenge state server-side, expire
once, and update the authenticator sign counter on successful use. Credentials
are per-user, revocable, and listed without public-key or challenge material.
Passkeys are listed and removed by their ADR 0009 short ID (type `mfa_passkey`);
the WebAuthn credential ID stays a protocol identifier. MFA challenge tokens and
recovery codes are bearer secrets matched by hash only, and they are not short IDs.

TOTP enrollment requires fresh authentication (current password, recent OIDC
sign-in, or an MFA-authenticated session), encrypts the seed with the
deployment MFA key, and displays enrollment material only during enrollment.
Recovery codes are generated once, shown once, and stored as one-time hashes.
Login challenges expire, have bounded attempts, and are consumed atomically;
successful factor authentication creates a session with MFA authentication
level. Factor enrollment/removal and challenge outcomes append redacted audit
events. Removing a final factor is refused, and removing a passkey revokes the
user's active sessions.

Enrolling a factor opts a user into MFA at local and OIDC login. Owners and
administrators can additionally be required to use an enrolled factor for
protected workspace operations with `MFA_REQUIRE_FOR_ADMINS=true`; MFA remains
optional for other members by default.
Password changes also require the enrolled factor before issuing a replacement
browser session.
The admin policy also applies to API-token requests for protected workspace
operations.
REST MFA endpoints use the existing session cookie/CSRF boundary and return no
factor secrets after enrollment. MCP and CLI expose no MFA or secret flow.

Browser login challenges have four states: `active`, `consumed` (a factor was
accepted), `expired` (5 minutes after creation), and `locked` (5 failed
attempts). Only an `active` challenge loads; every other state and an unknown
token return the same invalid-challenge result. Starting a challenge sets
`mfa_challenge` and `mfa_return_to`. Successful completion, and a `/mfa` load that
finds the challenge invalid, clear `mfa_challenge`, `mfa_csrf`, and
`mfa_return_to` together. A challenge that locks on a failed
attempt keeps its cookies until the next `/mfa` load clears them. OIDC login
starts with return target `/`.

Bootstrap, invitation possession, and OIDC verified-email claims mark an email
verified. Other accounts can request a single-use, 24-hour verification link.
Password reset requests return the same browser response for known and unknown
emails; a single-use, 24-hour token sets a new local password and revokes all
sessions. A password mismatch keeps the reset form usable; an invalid or expired
link returns a generic error with a fresh request form. Password changes require
the current local password, set a new Argon2id hash, and revoke all sessions
before issuing a fresh browser session.
Account deletion requires local-password reauthentication and is refused while
the user owns any workspace; after ownership transfer it removes the account's
memberships, credentials, external identities, invitations created by the
user, notifications, and profile data while retaining a safe audit event. Items
created by the deleted user remain in their workspace and expose a null creator
reference.

Profile preferences store display name, locale, IANA timezone, and `system`,
`light`, or `dark` theme. In-app notification delivery is controlled by a
user preference and an optional per-workspace preference; disabled notifications
are not stored. Email verification and password-reset delivery reuse the
optional synchronous SMTP or Cloudflare Email Sending sender. Reliable retryable email delivery remains
outside the current webhook-focused background-job slice.

OIDC sessions retain only the provider identifier. Revocation returns that
identifier so the web layer can also use the provider's discovered logout
endpoint when available.

## Client email verification limits

Client email verification is separate from account email verification. A workspace
can issue at most three verification challenges for one client per hour. It can
process at most 20 code redemption attempts per UTC minute across all clients.
A single source can use that shared limit and temporarily block other clients.
The limit does not distinguish sources or prevent distributed abuse.

## Workspace permissions

Owners and administrators have all grantable workspace permissions. Other
members receive additive permissions through assigned workspace roles and their
inherited roles; a member without roles has no workspace permissions. Grants may
restrict access to records created by or assigned to the current member.

Checks deny by default and require an explicit workspace. Tokens are
intersected with the user's current permissions on every use. Only an owner can
promote or demote an administrator. Ownership transfer requires the current
owner and recipient to reauthenticate; the recipient must accept before the
previous owner becomes an administrator.

The read-only Settings → Audit history page requires `audit:read`.
It does not use the separate `exports:create` permission. Access also requires
current membership in the requested workspace.

### Reviewing one role assignment

The internal identity service requires both `members:read` and `roles:assign`
to inspect direct holders and inherited grants together. It previews adding
or removing one direct role for another ordinary member. The review names
the retained roles, reports effective gains and losses, and marks uncertain
conditional changes. It cannot change administrator or owner status.

Apply rechecks authority, the affected member and the role graph in the
write transaction. A changed snapshot, expired review or replay requires
a fresh review. The service audits the change with the previous and resulting
role sets. The existing full-replacement API keeps its original semantics.
Members and Roles share this review through the private UI. The public
full-set operation remains separate. Concurrent writes that cannot be
serialized require another review. Do not retry an unconfirmed change
automatically. Inspect the current assignment first.

## Invitations and API tokens

Invitations belong to one workspace, a normalized email, and either
administrator status or one or more assigned roles. They expire, are single use,
support revocation, and rotate their 256-bit secret on resend. Acceptance
requires a verified matching email, current inviter authority, and unchanged
offered roles. A new local account must complete a separate email verification;
an existing account signs in instead. Invalid, expired, revoked, and already-used
links show the same recovery guidance.

Existing-account sign-in starts with a CSRF-protected form on the invitation
page. The server stores only the invitation ID and hashes of random handoff and
browser-binding values for at most ten minutes, capped by invitation expiry.
HttpOnly, SameSite=Lax cookies, Secure by default, bind that state to the
browser. Local login, MFA, and OIDC return to the fixed
`/invitations/continue` path; neither redirect nor handoff storage contains the
raw invitation secret. Acceptance checks the verified account email and consumes
the handoff in the same transaction as membership and role assignment. Resend
removes active handoffs. Expired handoffs are pruned by maintenance.

API tokens belong to one user and workspace. Their scopes limit the permissions
available through the token; current membership, role grants, and applicable
record conditions still apply. A member with `member_tokens:manage_others` can
manage eligible members' tokens within the manager's and recipient's authority.
Secrets appear only in the creation result and are stored as SHA-256 hashes.
Expiration, scope changes, last use, role changes, and revocation are enforced.

Bearer REST management uses the same workspace permission checks. Workspace listing and creation
remain browser-only. Invitation create/resend returns a copyable URL and delivery
status; email is optional and invitation rows commit before delivery is
attempted.

## SCIM provisioning

Enterprise provisioning uses REST-only SCIM 2.0 at `/scim/v2/{workspaceId}`
and supports Users and Groups. Members with `provisioning:manage` can
create or revoke the dedicated workspace credential with `POST` or `DELETE`
at `/api/v1/workspaces/{workspaceId}/scim-token`. The secret is shown once,
stored as a SHA-256 hash, and never accepted as an ordinary API token.
Creating a credential revokes the previous active credential. Its authority is
bounded by the creator's permissions at issuance and current permissions.
Authorized members can also manage the credential and the default provisioning
role from the browser Settings → Provisioning page. The browser does not provide
a SCIM directory; Users and Groups remain REST/IdP-only. CLI, MCP, and WebMCP
surfaces do not manage SCIM or expose its credentials.

SCIM normalizes `userName` and email to the account email and keeps a stable
workspace mapping from the user's short ID (the SCIM resource `id`) to the IdP
`externalId`. Account email, `userName`, and `displayName` are
immutable through SCIM; `displayName` is read-only because account profile
fields are not workspace-scoped.
New users are active members with no local password and receive the configured
default workspace role. Provisioning fails if that role is missing or deleted.
Users may claim their account through a verified OIDC email or the existing
password-reset enrollment flow; SCIM never sets a password. Groups map to
workspace roles; owner membership is never exposed or assignable.
`PATCH` and `DELETE` require the current strong ETag. Deactivation removes
workspace membership and revokes relevant credentials and sessions while retaining
the account, workspace, audit history, and final owner. DELETE is deactivation,
not destruction.

## OIDC

OIDC is disabled by default. One deployment-owned provider can be enabled by
the variables in [configuration](../operations/configuration.md). Startup performs discovery
through a public-HTTPS-only client that rejects loopback, private, link-local,
and unsafe redirect destinations.

Login selection uses the configured provider ID, never a request-supplied
issuer. Transactions bind provider, browser session, exact redirect, hashed
state, S256 PKCE verifier, and nonce. Callback processing validates the code,
signature, issuer, audience, expiration, nonce, and verified email. External
identity keys are issuer plus subject. A verified OIDC email may claim a
passwordless SCIM-provisioned account that has no external identity; all other
matching-email links remain explicit and require reauthentication.

Browser login starts at `GET /auth/oidc/{providerId}` and returns through the configured callback.
Login transactions use short-lived HTTP-only cookies. Linking starts from `/security`, requires the
current local password, and binds the transaction to the authenticated session and user ID.

WebMCP does not expose login, logout, passwords, reauthentication, OIDC state,
invitation URLs or secrets, token secrets, session credentials, or CSRF values.
It is an optional browser-tab enhancement for already authenticated pages and
cannot replace the server authorization and CSRF-protected authentication
flows.

## Audit data

Bootstrap, workspace creation, membership and ownership changes, session
creation/revocation, invitation lifecycle, token lifecycle/use, and external
identity creation/linking append audit events. Metadata contains role, scope,
provider ID, or outcome only—never credential values or authorization headers.
Audit access, retention, export, and deletion are defined in
[data lifecycle](data-lifecycle.md) and [operations](../operations/operations.md).
