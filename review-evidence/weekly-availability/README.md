# Publishing weekly availability

An owner sets up two time ranges on each weekday for Studio A. They need Saturday to stay open, Studio B to remain untouched and lunch to stay unavailable. The fixture used synthetic records, UTC, Chrome at 1280 × 844 with keyboard activation and 360 × 844 with simulated touch and keyboard time entry. The screenshots include full page content.

## Before

In `5f1d53f2060db679468c55e377d18871ad0e5068`, the [desktop editor](before-start-1280.png) added one range per save. By the [last entry on mobile](before-last-360.png), nine partial versions of the week had already been saved. The completed task took ten saves and twenty time entries at either width.

## Options

1. Adding several individual rows at once would have retained every repeated time entry.
2. Copying a day made individual days clear but required a longer form on mobile.
3. Editing from booking would not address initial setup and could change hours for other bookings.
4. Selecting days per shift reused each time range while keeping the resource in view.
5. Inheriting team defaults introduced new scheduling rules and uncertainty about which resources would change.

On matched prototypes, copying a day took ten activations, selecting individual days per shift took fifteen, and adding an explicit weekday shortcut to the shift editor took seven. Each required four time entries. These counts exclude typing. Individual day selection stayed available. The complete week is reviewed before publication.

The task efficiency ratings were 16, 12 and 20 points out of 20 respectively. Copying a day scored 4/5 for clarity and 6/10 for responsive fit. Both shift variants scored 3/5 and 8/10. These are expert assessments. No aggregate score or human task time was measured.

## Application and starter

The updated app and full starter used `76b21acd4757e1e9e517b145095c68d8a588d642`. The owner entered four times, selected weekdays twice and published one reviewed week. Reopening showed eleven intervals, including the original Saturday. Studio B kept its own schedule.

- [Draft on desktop](root-draft-1280.png) and [review on mobile](root-review-360.png)
- [Starter review](generated-full-review-1280.png) and [reopened hours](generated-full-returned-360.png)
- [Friday exception](root-extended-friday-1280.png) and [overlap correction](root-extended-overlap-1280.png)
- [Newer Saturday preserved](generated-full-conflict-360.png) with the stale draft read-only
- [Read-only schedule and long name](root-extended-read-360.png) and [permission revoked at save](root-extended-denied-360.png)

The booking trial used the desktop fixture. After saving, the next keyboard action opened Book. The [noon attempt](generated-full-extended-lunch-1280.png) was rejected and 09:00 was accepted. No external booking or notification was sent.

The generated extension first timed out when the script sent Enter directly through the transition from Review week to Close all days. At the same revision, starting on the review heading, pressing Tab to the displayed confirmation and pressing Enter completed the [explicit closure](generated-full-extended-empty-1280.png). The same trial verified [recovery after a lost response](generated-full-extended-uncertain-1280.png) without a repeat write and [explicit replacement of hidden hours](generated-full-extended-hidden-360.png) with update-only permission.

## Review

The independent reviewer approved the L4 workflow on `76b21acd`. Both tracked browser regressions and the extended app trial passed on the first run. The generated extended trial passed on the targeted keyboard replay above. The reviewer verified the complete-week replacement, cancellation, conflict protection and prompt return to booking. Immediate repeated Enter during the focus transition remains unverified. Physical phone keyboards, screen readers and unaided discovery were not studied.
