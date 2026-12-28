# Managed workspace delegation research

Research date: 2026-11-30. These are product analogies, not claims that the
products implement this application's workspace model. Quotas and configuration
bundles need not imply billing, subscriptions, or a particular commercial plan.

## Hierarchical quotas

- [Google Cloud Quotas](https://docs.cloud.google.com/docs/quotas/overview)
  describes project, folder, and organization quotas. Folder usage includes
  child folders and projects; organization usage includes descendant folders and
  projects. Project quotas generally remain independent between projects. Quotas
  may constrain allocation, rates over a time period, or concurrent operations;
  their scope may also be global, regional, or zonal. Most over-limit requests
  fail. A quota is not the same as an immutable system limit.
- [Kubernetes HNC hierarchical resource quotas](https://github.com/kubernetes-retired/hierarchical-namespaces/blob/master/docs/user-guide/concepts.md#hierarchical-resource-quotas-hrqs)
  share a parent quota across a subtree. Delegates can create narrower child
  quotas, but a child cannot override a more restrictive ancestor. A shared cap
  is not a reservation: unused capacity is available to siblings, and a child
  limit does not guarantee capacity when the parent is exhausted. HNC HRQ was
  beta in v1.1 and required a separate installation; the repository is archived.
  This is a design reference, not a recommendation to adopt HNC.
- Example: a parent cap of 100 with children capped at 80 each permits neither
  child to use 80 if the other already uses 30. The child caps do not set aside
  80 for either child. If guaranteed shares are needed, reservations and their
  admission rules must be specified separately.

## Delegated authority and data access

- [HNC subnamespaces](https://github.com/kubernetes-retired/hierarchical-namespaces/blob/master/docs/user-guide/how-to.md#use-subns-create)
  can be created using permission to create an anchor in the parent, rather
  than broad cluster-level namespace creation. The
  [HNC quota model](https://github.com/kubernetes-retired/hierarchical-namespaces/blob/master/docs/user-guide/concepts.md#hierarchical-resource-quotas-hrqs)
  uses a separate policy parent to prevent a delegate from changing the parent
  quota while allowing narrower child quotas.
- [AWS Organizations delegated administrators](https://docs.aws.amazon.com/organizations/latest/userguide/orgs_integrate_delegated_admin.html)
  receive service-specific administrative permissions and specified read-only
  Organizations actions; the granted permissions depend on the service.
  Separately, an [Organizations delegation policy](https://docs.aws.amazon.com/organizations/latest/userguide/orgs-policy-delegate.html)
  can specify member accounts, actions, resources, and conditions. Users and
  roles in the delegated account also need corresponding IAM permissions.
- **Design implication:** scope authority by actor, operation, and subtree; keep
  authority to create or configure a workspace distinct from permission to read
  its data. These examples do not prove that every delegated administrator is
  denied all data access: service-specific grants must be examined separately.
  Also decide who can grant, narrow, revoke, and audit delegation.

## Reusable configuration

- [AWS Service Quotas request templates](https://docs.aws.amazon.com/servicequotas/latest/userguide/organization-templates.html)
  submit quota increase requests when new accounts are created after template
  association. Template changes affect requests for new accounts, not quota
  values in existing accounts. A request is not a guaranteed approved quota.
  This is a creation-time template example, not live propagation or a shared
  parent pool. AWS limits its availability and supports up to 10 quota entries.
- [Intune reusable settings groups](https://learn.microsoft.com/en-us/intune/device-security/reusable-settings-groups)
  contain multiple settings and can be used by multiple supported profiles.
  Editing a group automatically updates each profile using it and deploys the
  updated profiles according to their assignments. The feature is documented as
  public preview and is limited to supported profile types; propagation is not an
  instantaneous device-application guarantee.
- [Intune policy sets](https://learn.microsoft.com/en-us/intune/fundamentals/policy-sets)
  bundle references to existing apps, policies, and other management objects as
  a unit of assignment; changes to referenced objects are reflected in the set.
  This supports a reusable bundle analogy, not evidence that Intune combines
  workspace feature entitlements and hierarchical quotas in one native object.

## Conclusions and open decisions

A managed-workspace design can separate four concerns: a subtree ownership
boundary, scoped delegated operations, feature/settings entitlements, and
metered limits. A reusable configuration could combine features, settings, and
limits without becoming a billing product. Treat this as a proposed design, not
an established vendor behavior.

Choose explicitly whether assignment copies a versioned snapshot, follows a
live configuration, or supports both. Define rollout, overrides, conflicts,
revocation, and what happens to existing workspaces when a configuration changes.
For quotas, define metric and units, aggregation scope, time window, whether
parent-local usage counts, enforcement under concurrent requests, and behavior
when a limit is lowered below current usage. A shared cap alone cannot guarantee
child capacity; reservation and overcommit rules require a separate decision.
Define data permissions independently from delegated management permissions.

The sources do not establish this application's intended hierarchy, supported
features, quota metrics, reservation needs, propagation guarantees, or tenant
access policy. Those remain product decisions; no implementation or performance
claims were verified here.
