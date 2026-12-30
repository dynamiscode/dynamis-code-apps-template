# Reviewing direct workspace access

The owner needs to give a teammate directory access without making them an administrator. They also need to see who already holds that role. These are synthetic records on an isolated local app. No invitation was sent.

## Original task

At `5f1d53f2060db679468c55e377d18871ad0e5068`, a teammate already held Support. A second teammate held Support and Directory reader. The owner tried both starting lists on desktop and mobile. None of the four attempts could grant Directory reader in the browser.

- [Members at 360 px](before-member-360.png) showed passive badges. Manage access offered a Member or Admin decision.
- [Roles at 1280 px](before-roles-1280.png) showed the count but omitted the holder's identity. The name opened the shared definition.

The owner could still manage administrator status or use the full role-set API. Neither operation is the same as reviewing one direct assignment.

## Alternatives

Both prototypes and the shared panel used the same existing reader, target member, role names and task. The simulated cycle checked holders, inspected permissions, added the target, verified both people and revoked the new grant. Counts include explicit list switches, confirmations and returns. They exclude typing and are not time measurements.

| Starting point | B · Start with role | C · Start with person | Shared panel |
| --- | ---: | ---: | ---: |
| Members | 14 actions, 6 list switches | 11 actions, 0 switches | 8 actions, 0 switches |
| Roles | 8 actions, 0 switches | 17 actions, 6 switches | 8 actions, 0 switches |

A combined role and administrator editor risked confusing separate decisions. A batch matrix increased mobile review scope. A member-initiated request could not handle revocation. Keeping both starting points in one panel preserved the shortest role-first path and avoided a list round trip.

Expert assessments on the same synthetic fixture used the following weighted points. Completion and efficiency scored 16/20, 12/20 and 20/20 for B, C and the shared panel respectively. Navigation and context scored 8/10, 8/10 and 10/10. Each received 12/15 for cognitive simplicity, 8/10 for responsive fit and 4/5 for review clarity. Discoverability, accessibility, complete capability preservation and consistency were not measured in the prototypes. There is no aggregate usability score.

## Application replay

Chrome on `aeb692d2624869986215f1a3684dae4fc221492e` ran at 360 × 844 with simulated touch and 1280 × 844 with keyboard activation. Reduced motion was enabled. The script used named controls. These trials do not measure unaided discovery, full tab order or performance with a large directory.

1. The owner opened either a badge in Members or the [count in Roles](root-1280-roles-initial.png). Each exposed the same direct holder and permission.
2. [Reviewing an addition](root-360-members-review.png) identified the workspace, person, role, retained Support and the new directory permission. Cancelling restored focus without a write.
3. After confirmation, [two holders appeared](root-360-members-added.png). The owner closed and reopened the panel, checked the loss, removed only the newly assigned role and returned. The teammate remained a Member with Support. The other holder retained both roles.
4. Each of the four complete cycles took eight activations including closing twice, two writes and zero list switches. The original URL and focus returned. The cancellation check was separate.

The [narrow](root-360-conditional.png) and [desktop](root-1280-conditional.png) conditional reviews compare current workspace access against the proposed extra permission for client records the member created. The long role name wrapped without horizontal overflow. Cancelling did not write.

A [concurrent change](root-360-stale.png) rejected the old preview. A simulated [lost response](root-360-unknown.png) after a successful write offered a fresh read. Checking the saved grant made no duplicate write. A [role with zero holders](root-360-empty.png) was still inspectable. A [member with directory read access](root-1280-denied.png) saw the list without the owner's assignment controls.

## Generated starter replay

The Core and Identity starter from the same revision completed all four cycles, with the same counts and recovery checks. [Review from Members on desktop](generated-1280-members-review.png) and [success from Roles on mobile](generated-360-roles-added.png) show the target, workspace, retained role and direct holders. The starter does not include Clients. Only the app exercised the conditional client role.

## Independent review

On 2026-12-30 the independent access reviewer approved the shared model at L5 on `aeb692d2`. They compared the saved change with the baseline, final workspace and conditional access revision, replay log and five screenshots. The two extended trials and both tracked browser regressions passed. The reviewer found no lost capability in the exercised paths. General usability, screen reader behavior, full keyboard navigation and large directories remain unverified.
