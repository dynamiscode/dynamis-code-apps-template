# Multi-provider catalog validation

Tested on a disposable SQLite/loopback stack with synthetic workspace data, a synthetic OpenAI-compatible provider server, and the real Go assistant worker with Temporal dev server. No workspace data or provider secrets were sent to catalog services.

## Results

- Catalog sync fetched models.dev and OpenRouter successfully: 928 normalized models in snapshot 1; failed-sync preservation covered by `internal/aicatalog` tests.
- Providers tab rendered all adapter definitions and saved an OpenAI-compatible connection with a valid credential. Validation called the provider `/models` endpoint and showed `Connected`; invalid credentials are stored/reported as `Invalid key` and cannot enable models.
- Models tab rendered the synchronized catalog with server-side search, provider/trait filters, pagination, and catalog freshness. Custom workspace model creation with pricing/limit/traits rendered in the workspace model table, marked Unverified, and defaulted as the workspace model.
- Overview recognized the connected provider and default model and enabled AI.
- Real assistant path: backend decrypted the workspace provider connection, worker called the synthetic OpenAI-compatible `/chat/completions` endpoint, streamed the text delta to the browser, and settled the run `completed` with `outcome_state=known`, `budget_state=reconciled`.
- Browser run had zero page errors, console errors, or HTTP 5xx responses.

## Artifacts

- [01-provider-valid.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-provider-catalog/01-provider-valid.jpg)
- [02-catalog-browse.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-provider-catalog/02-catalog-browse.jpg)
- [03-custom-model.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-provider-catalog/03-custom-model.jpg)

## Limits

- Synthetic provider only; real provider accounts were not called during this validation.
- Artificial Analysis enrichment is not yet wired; the catalog currently normalizes models.dev and OpenRouter.
- Provider-specific account model availability filtering is represented by connection validation; individual model access is enforced at execution time by the provider.
