# Web and realtime interface

The browser uses the TanStack Start frontend in `frontend`. Its server renders pages and acts as a backend-for-frontend (BFF) for the private Go UI API. Go owns identity, workspace membership, permissions, and application behavior. The public REST API remains separate. The [TanStack route inventory](../design/tanstack-route-inventory.md) maps screen ownership; it is not proof of behavioral parity.

## Authorization and request handling

TanStack forwards the Go-issued session to the private UI API from the server. The private service credential is also required; it does not replace the user's session or permissions. Go checks current membership and permission for each operation. Authenticated mutations require the session-bound CSRF token, and browser mutations require an appropriate same-origin check. Hiding a control does not authorize its operation.

The private API preserves Go's authorization and error responses. In particular, callers must preserve workspace concealment and permission denials rather than infer access from a workspace ID. Do not log service credentials, cookies, CSRF values, invitation secrets, or authorization headers. The [private UI API design](private-ui-api.md) describes the intended trust boundary and operation contracts; check implementation and its status before relying on a specific detail.

Go retains OIDC initiation and callback protocol handlers, notification and client event streams, workspace export, and file upload and download handlers. These routes are registered in `internal/appmodules/rootweb`. TanStack also proxies the corresponding private operations. Deploy the Go private API on a private network; a URL prefix alone is not an access boundary.

## Localization

The frontend provides English and Spanish browser content. Account and workspace language settings are handled through the private UI API. Review the affected page and its tests for locale fallback and message behavior; identifiers and machine-facing API contracts must not be translated.

## Theme

The TanStack frontend owns browser theme presentation. Verify affected pages under light and dark preferences in a real browser. Do not infer TanStack theme behavior from the retired Go templates or their historical screenshots.

## Rendering migration inventory

The [route inventory](../design/tanstack-route-inventory.md) records the former Go page families and their TanStack owners. The Go page handlers, templ views, and embedded browser assets have been removed. Retained protocol handlers are separate from page rendering.

## Browser journey coverage reconciliation

`make accessibility-smoke` checks the configured TanStack journeys in English and Spanish. `make browser-regression` runs the frontend SSR browser cases, including selected root and generated-app authentication, invitation, workspace settings, and email validation journeys. These checks do not cover every route, role, or failure state. See [accessibility](../design/accessibility.md) for the checks and their limits.

## WebMCP progressive enhancement

WebMCP is optional, browser-only, and bound to visible controls in the current page. It prepares an ordinary user action; it does not replace Go authorization, CSRF validation, or user confirmation. Browsers without native support retain the ordinary controls. The registration code is in `frontend/src/webmcp.ts`.

| Tool | Input | Preparation |
|---|---|---|
| `workspace-create-v1` | `name` | Fill workspace name and focus the control. |
| `member-role-update-v1` | `memberId`, `role` | Select the role and focus the action. |
| `member-remove-v1` | `memberId` | Focus the visible removal control. |
| `ownership-transfer-v1` | `memberId` | Focus the visible transfer control. |
| `invitation-revoke-v1` | `invitationId` | Focus the visible revoke control. |
| `token-revoke-v1` | `tokenId` | Focus the visible revoke control. |
| `session-revoke-v1` | `sessionId` | Focus the visible revoke control. |
| `workspace-export-v1` | none | Focus the authorized download link. |

Schemas are versioned and reject extra fields. The tools do not expose passwords, authentication or reauthentication fields, OIDC state, invitation URLs or secrets, token secrets, session or CSRF values, hidden form fields, audit controls, or export content. Invitation creation and acceptance, token creation, SCIM credential setup, and webhook management remain outside this tool set.

Preparation does not submit the form or activate the download. The user completes the visible action. The frontend sends `Permissions-Policy: tools=(self)` and `Origin-Agent-Cluster: ?1`; same-origin state and server authorization remain necessary. `make webmcp-smoke` exercises the root frontend, and `make starter-webmcp-smoke` exercises the generated starter. Native tool assertions require a browser with WebMCP support.

## Realtime contract

Go serves legacy `GET /notifications/events` and `GET /workspaces/{workspaceId}/clients/events` routes as well as private UI stream operations. TanStack proxies its event streams and forwards the response body without buffering it. Private responses use `Cache-Control: private, no-store`; the legacy streams use `no-store`.

Streams require a valid session. The client stream also checks current workspace `clients:read` permission and rechecks it while the stream runs. Notification events are limited to the authenticated recipient. Client events carry change metadata, not client fields. Non-members are concealed; authorized membership without the required permission is denied.

`Last-Event-ID` takes precedence over the `after` query cursor. Invalid or unavailable cursors trigger `resync`. Streams send heartbeats and close at the configured lifetime so clients can reconnect. Connection limits return `429` with `Retry-After`. The shared stream handler applies its limits to both private and legacy connections. Do not expose one user's notifications or another workspace's changes.

## Transactions expense categories

Expense categories and their permissions remain Go application behavior. See the [API](api.md), the relevant private UI operations, and the TanStack route inventory for current routes rather than the removed Go page implementation.
