# DCS-487 browser UX evidence (partial)

Tested branch: `dcs-487-private-conversations`; disposable Go backend + built TanStack SSR frontend + deterministic local fake worker/provider seam on loopback ports 19080/19090/19091. Synthetic data only; no real provider/network/money calls.

Partial desktop drive (1280x900, authenticated owner with synthetic conversations):
- Page 2 pagination rendered 10 rows and `Page 2 of 3`; Previous returned page 1 (`01-conversations-page2-desktop.png`).
- Title search `Alpha` returned only the 2 matching conversations (`02-search-alpha-desktop.png`).
- Rename dialog validation showed the 1-80 character error and announced it (`03-rename-validation-desktop.png`).
- Active run reopen/delete, draft preservation, keyboard and narrow journeys were scripted but the full drive did not complete before the run budget ended. Remaining screenshots/assertions are not claimed.
- Go service/private UI tests cover author-only list/search/pagination, owner/non-author denial, cross-workspace isolation, rename validation/audit, inactive/active delete, cancellation failure -> deletion pending -> reconcile, unknown-outcome pending without duplicate effects, audit preservation, and concurrent runs. Frontend unit tests cover per-conversation draft state, return-href guard, conversation list/rename/delete BFF calls.
- Unresolved: full rendered-browser completion (including narrow, keyboard focus recovery after delete/rename, denied/unavailable/empty/error visual states) and representative-user testing remain incomplete.
