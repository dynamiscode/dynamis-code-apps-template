# Login and workspace home loading UX evidence

Captured from disposable SQLite data on the `fix/login-home-loading-latency` branch using the real Go API and TanStack/Vite frontend at 1280x900 unless noted. Synthetic accounts/data only; no credentials or session values are recorded here.

| Screenshot | Viewport | Role | State | Action / outcome |
| --- | --- | --- | --- | --- |
| `home-empty.png` | 1280x900 | workspace owner, empty workspace | empty | Signed in and reached an empty workspace home; Spanish locale persisted from the accessibility smoke; onboarding/empty sections visible, no fabricated zero values for unavailable extras |
| `home-populated.png` | 1280x900 | workspace owner, seeded table fixture | populated / success | Signed in; home core rendered with sidebar, then counts, money, files, and next booking filled |
| `home-extras-loading.png` | 1280x900 | workspace owner, seeded table fixture | loading fallback | Delayed the home extras request by 1.8 seconds; core home and sidebar stayed visible while hero/status skeletons rendered |
| `home-extras-error.png` | 1280x900 | workspace owner, seeded table fixture | error | Returned HTTP 500 for home extras only; core home stayed visible with local “Dashboard details could not be loaded.” alert and “Try again” |
| `home-permission.png` | 1280x900 | restricted member, seeded table fixture | permission | Signed in as restricted member; home displayed only permitted counts/sections and did not expose hidden records |
| `home-narrow.png` | 390x844 | workspace owner, seeded table fixture | long-content / narrow | Signed in at narrow viewport with 26 clients/engagements; no horizontal overflow; cards reflowed |
| `login-error.png` | 1280x900 | signed-out user | error | Submitted invalid credentials; saw invalid-credentials alert and form re-enabled while retaining the page |

Local verification also ran `frontend/accessibility-smoke.mjs` for both `en` and `es`: all audited pages had 0 violations / 0 critical or serious, keyboard/focus, 320px reflow, and accessibility tree passed.
