# 0031: Single-source permission model

- Status: accepted
- Date: 2026-12-17
- Owners: product and application maintainers
- Task: DCS-510 / PD-01 (spec parent DCS-507)

## Context

Workspace permissions are consumed by several surfaces at once: the role
editor and role grant validation, API-token scope listing, use-case
descriptor validation, and kernel/surface checks at composition and
registration time. Each consumer needs more than a permission key. It needs
the group and action a key belongs to, which grant conditions the permission
supports, and whether the permission may be granted to a custom workspace
role at all.

Two candidate sources for that metadata were considered:

1. Derive the catalog from use-case descriptors alone, because descriptors
   already name the permissions each use case requires.
2. Keep an explicit declaration table, and derive the catalog by combining
   those declarations with descriptor usage.

Descriptor-only derivation cannot carry the required metadata. A descriptor
states only permission keys. It does not state group, action, supported
grant conditions, or grantable status; any group/action split from a key
string would be a heuristic, not an authoritative declaration. It would
also lose handler-only permissions: permissions enforced by handlers or
shared policy rather than named on a descriptor would vanish from the
catalog, even though they remain valid permissions.

Moving the declaration table into `usecases` is not viable either.
`identity` owns the `Permission` type and the role and token logic that
validates grants against the catalog, and `usecases` already imports
`identity`. If declarations lived in `usecases`, `identity` would have to
import `usecases` to read them, forming an import cycle. The declaration
table must therefore stay in a leaf package that both sides can depend on.

## Decision

Permission definitions stay in the leaf package in
`identity.PermissionDeclarations()`. Each declaration is the authoritative
record for one workspace permission, stating its permission key, group,
action, supported conditions, and whether it is role-grantable. The
permission declaration table is exactly two things:
`identity.PermissionDeclarations()` plus explicit
`Registry.DeclarePermission` registrations for registry-only permissions.
Descriptor permission strings are never a source of permission metadata.

`usecases.Registry` derives the authoritative catalog from those
declarations plus descriptor usage:

- `Registry.Permissions()` returns every declared permission with its
  declaration metadata, enriched with the use cases, scopes, and scope
  resolvers that require it, sorted by permission key.
- `Registry.RoleCatalog()` returns the role-grantable subset in declaration
  order, for role-editor options and role grant validation.

Consumers read the registry-derived catalog, not a private copy:

- Composition installs `Registry.RoleCatalog()` into identity with
  `SetPermissionCatalog`, and role options and grant validation read that
  installed catalog. When no catalog is installed, `Service.roleCatalog()`
  falls back to `GrantablePermissionDeclarations()`.
- API-token scope listing reads the same service catalog, and token
  minting rejects any scope outside the grantable set installed on the
  service, so minted token scopes cannot exceed what the catalog declares
  grantable — with one named legacy exception: `resources:read` and
  `resources:write` remain mintable because the MCP server's API-token
  scope check still requires them for tools without a more specific
  scope (see Consequences).
- Kernel and surface checks validate descriptor permissions against the
  declaration table (`identity.LookupPermission` / `KnownPermission`) at
  registration and validation time, so an undeclared permission fails
  startup instead of failing open at request time.

Descriptor-only permissions fail closed. Descriptor usage can attach use
cases, scopes, and resolvers to a declared permission, but it cannot create
a grantable permission. A permission that appears only in a descriptor is
never grantable by default; making it grantable requires an explicit
declaration (`DeclarePermission`, per PD-03/PD-06), never inference from
descriptor usage.

Non-grantable declarations remain valid permissions. They pass registry
validation and stay available to owner, admin, and service policy, but they
are excluded from role-editor options, custom-role grants, and token
scopes, except the legacy `resources:read`/`resources:write` MCP token
scopes named above and in Consequences.

## Consequences

Adding a permission means adding one declaration to
`identity.PermissionDeclarations()` with explicit group, action, conditions,
and grantable status, then referencing that key from descriptors as needed.
For a registry-only permission, add an explicit `Registry.DeclarePermission`
registration instead, declared before its descriptors register. No handler,
editor, token, or kernel surface keeps its own hardcoded
permission-metadata list, apart from the retained exceptions named in this
same section:

Retained beside the declaration table, deliberately not folded into it:

- `identity` built-in role defaults (`rolePermissions` in
  `identity/policy.go`) and the coarse `Can*` policy helpers: what
  owner/admin/member/viewer roles hold by default, including
  non-grantable legacy scopes the catalog does not express.
- `featureForPermission` (`identity/managed_workspace_features.go`): maps
  permissions to managed-workspace features, a different axis from the
  permission catalog.
- The MCP OAuth scope allowlist (`identity.MCPSupportedScopes`, consumed
  by `mcpserver` discovery metadata): a protocol list, not the catalog.
  It includes non-grantable `resources:read`/`resources:write` and omits
  most declared permissions by design; authorization still plans access
  per scope.
- Legacy `resources:read`/`resources:write` API-token scopes: the MCP
  server's API-token middleware still falls back to these scopes for
  tools without a specific scope mapping, so token minting keeps them as
  a named exception to the grantable-only rule. Token scope listing
  still exposes only grantable scopes.
- Frontend scope/group label maps (i18n): display text only; gating
  facts come from the Go session/catalog responses.

Invariants for PD-02 through PD-08:

- The declaration table — `identity.PermissionDeclarations()` plus
  explicit `Registry.DeclarePermission` registrations — is the only
  source of permission metadata. Descriptor permission strings are never
  a source. Descriptor usage enriches the catalog; it never defines
  metadata and never makes a permission grantable. The retained
  exceptions above sit beside the table; they are not sources for it.
- Every later permission-model change must keep all consumers on the
  registry-derived catalog: roles, API-token scopes, and kernel surface
  checks must not fork their own permission-metadata lists or filters
  (the retained exceptions above aside).
- Undeclared permissions fail closed at registration/validation. Later
  tickets must not add a path that accepts, grants, or exposes an
  undeclared permission by default.
- Grantable status is an explicit declaration decision. Changing a
  permission to grantable is a product decision recorded in the table, not
  a side effect of registering a descriptor that names it.
- Catalog output stays deterministic: `Permissions()` sorted by permission
  key, `RoleCatalog()` in declaration order, with cloned condition slices so
  consumers cannot mutate shared metadata.

Costs accepted: adding a permission is a two-part change (declaration plus
descriptor references), and `identity` carries the group/action table for
all workspace features. That coupling is the price of one catalog that
every consumer can trust.

Rejected alternatives:

- Descriptor-only derivation: missing group/action/conditions/grantable
  metadata, and handler-only permissions would vanish from the catalog.
- Moving declarations into `usecases`: `identity` would need to import
  `usecases` for the table `usecases` imports from `identity`, creating a
  cycle.
- Per-surface permission lists: simpler locally, but role, token, and
  kernel surfaces would drift apart and grant or expose different sets.

## Revisit when

- A new leaf permissions package is introduced that owns the `Permission`
  type and declaration metadata, and both `identity` and `usecases` can
  depend on it without a cycle. Declarations would move there wholesale;
  the single-source rule and fail-closed invariants above would carry over.
- Descriptors gain richer, authoritative permission requirements that state
  group, action, conditions, and grantable status per requirement, making
  a separate declaration table redundant rather than merely convenient.
- Evidence shows handler-only permissions are being lost or duplicated in
  practice, requiring a registration mechanism for permissions that no
  descriptor names. Any such mechanism must preserve the fail-closed and
  never-grantable-by-default rules in this record.
