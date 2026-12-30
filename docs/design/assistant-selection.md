# Attaching a selection to an AI draft

Keep the selection intact when an action has a lower limit than the table. The action should either include every selected record or explain how to proceed before changing the draft. Keep unrelated bulk operations available.

The [assistant contract](../contracts/private-ui-api.md) accepts at most eight references per message. A reference to a list includes all matching records, even beyond the current page. Replacing a selection with that list could expose extra records to the assistant. Truncating the selection loses context. Limiting the entire table to eight would restrict other actions, including stage moves. Only “Ask AI about selected” checks the remaining space in the current workspace and conversation.

## C07.4 verification

Use a synthetic owner with 14 clients in local SQLite. Search for River, which matches 12 clients, and show ten per page. Choose all ten by keyboard at 1280 × 840 and individually by touch at 360 × 840 in Chrome. Inspect the unsent draft. Do not submit messages or stage changes.

- At `0683ee57`, both trials showed ten selected. Only the first eight appeared in the draft, without a warning. Both clients on the second page fit when selected separately.
- At `9a5155b3`, selecting ten showed the limit before opening the draft. The action stayed focusable after Clear selection. Enter, Space and touch added nothing. Selecting eight attached all eight. Removing one reference left room for one additional selection. A full draft explained how to free space.
- On page two, both clients appeared in the draft. Selecting ten engagements kept Edit available while the AI action was unavailable. The component regression also checks two selections with seven references already attached.
- At 360 px the eight references wrapped into four rows. The full-draft notice wrapped to two lines above the selection controls. At 320 × 840 a member without client access saw “Clients are not available” with no visible names or selection action. The initial automated check stopped at two nested main landmarks on this screen. The denial was verified visually.

This check covers draft preparation. It does not measure screen reader announcements, physical-device behavior, human discovery or model responses. Single-record and whole-list actions are outside the selection toolbar.
