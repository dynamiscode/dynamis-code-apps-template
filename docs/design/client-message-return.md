# Returning from client message composition

Keep a directory search attached to the selected client when staff inspect a recipient, reconsider a message or leave the editor. Build the route first and carry the directory query as one encoded `list` value. Never store the subject or body in that query. Direct entry falls back to the same client without a search. The signed-out redirect still omits the directory query.

The dedicated page keeps recipient review, access checks, permission changes and confirmation in their current order. Browser Back alone does not cover explicit links or a new tab. Moving composition into a drawer would require reproducing those steps without solving direct entry.

## C07.2 verification

Chrome used a disposable SQLite workspace, a synthetic owner, three client records and the search `q=River`. Two records matched. Open Ben River, choose Compose message, enter a subject, cancel and use Back to clients. Repeat with touch at 360 × 840 and Enter at 1280 × 840 in the application and full generated starter.

- At `0683ee57`, every return cleared the query and showed all three clients.
- At `338c7f11`, all four returns showed the original search and both matching clients. The client page and directory both left focus on the document body. The app still showed a total of three clients above the two matching rows.
- At 360 px, opening Compose directly showed a blank subject and an unfiltered Cancel destination. Requesting review without choosing a purpose retained 2,000 characters without horizontal overflow. The named client link preserved the search. A member with read-only access saw a return link with the search and no subject field.

The browser exercise did not queue messages. It does not establish frequency, unaided discovery, screen reader behavior or real-device usability.
