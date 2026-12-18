package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// workspaceCatalogService is the slice of the legacy catalog service the
// private UI adapter drives. Every method re-authorizes and re-checks the
// catalog feature inside the service transaction; the BFF carries no
// permission rule beyond forwarding the Go session and CSRF token.
type workspaceCatalogService interface {
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, includeArchived bool) ([]catalog.Entry, error)
	Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, name string, duration *int, prices []catalog.PriceOption) (catalog.Entry, error)
	Update(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID catalog.EntryID, name string, duration *int, revision int64) error
	SetArchived(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID catalog.EntryID, archived bool) error
	Delete(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID catalog.EntryID) error
	AddPrice(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID string, option catalog.PriceOption) (catalog.PriceOption, error)
	UpdatePriceAtRevision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID catalog.EntryID, priceID catalog.PriceID, option catalog.PriceOption, revision int64) error
	DeletePrice(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID catalog.EntryID, priceID catalog.PriceID) error
}

type workspaceCatalogCurrencies interface {
	ListCurrencies(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]currency.Currency, error)
}

const (
	permissionCatalogCreate      identity.Permission = "catalog_entries:create"
	permissionCatalogUpdate      identity.Permission = "catalog_entries:update"
	permissionCatalogArchive     identity.Permission = "catalog_entries:archive"
	permissionCatalogRestore     identity.Permission = "catalog_entries:restore"
	permissionCatalogDelete      identity.Permission = "catalog_entries:delete"
	permissionCatalogPriceCreate identity.Permission = "prices:create"
	permissionCatalogPriceUpdate identity.Permission = "prices:update"
	permissionCatalogPriceDelete identity.Permission = "prices:delete"
	permissionCurrenciesRead     identity.Permission = "currencies:read"
)

type catalogPriceJSON struct {
	ID          string  `json:"id"`
	Revision    int64   `json:"revision"`
	Mode        string  `json:"mode"`
	Amount      *string `json:"amount"`
	Currency    string  `json:"currency"`
	Variant     string  `json:"variant"`
	Eligibility string  `json:"eligibility"`
}

type catalogEntryJSON struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	DurationMinutes *int               `json:"durationMinutes"`
	Revision        int64              `json:"revision"`
	Archived        bool               `json:"archived"`
	Prices          []catalogPriceJSON `json:"prices"`
}

type catalogCurrencyJSON struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
	Default  bool   `json:"default"`
}

type workspaceCatalogContextJSON struct {
	WorkspaceID    int64                 `json:"workspaceId"`
	CatalogEnabled bool                  `json:"catalogEnabled"`
	CanRead        bool                  `json:"canRead"`
	CanCreate      bool                  `json:"canCreate"`
	CanUpdate      bool                  `json:"canUpdate"`
	CanArchive     bool                  `json:"canArchive"`
	CanRestore     bool                  `json:"canRestore"`
	CanDelete      bool                  `json:"canDelete"`
	CanPriceCreate bool                  `json:"canPriceCreate"`
	CanPriceUpdate bool                  `json:"canPriceUpdate"`
	CanPriceDelete bool                  `json:"canPriceDelete"`
	Entries        []catalogEntryJSON    `json:"entries"`
	Currencies     []catalogCurrencyJSON `json:"currencies"`
}

type catalogPriceInput struct {
	Mode        string  `json:"mode"`
	Amount      *string `json:"amount"`
	Currency    string  `json:"currency"`
	Variant     string  `json:"variant"`
	Eligibility string  `json:"eligibility"`
}

func (in catalogPriceInput) option() catalog.PriceOption {
	return catalog.PriceOption{
		Mode: in.Mode, Amount: in.Amount, Currency: in.Currency,
		Variant: in.Variant, Eligibility: in.Eligibility,
	}
}

func catalogPriceToJSON(price catalog.PriceOption) catalogPriceJSON {
	return catalogPriceJSON{
		ID: price.ID.String(), Revision: price.Revision, Mode: price.Mode,
		Amount: price.Amount, Currency: price.Currency,
		Variant: price.Variant, Eligibility: price.Eligibility,
	}
}

func catalogEntryToJSON(entry catalog.Entry) catalogEntryJSON {
	prices := make([]catalogPriceJSON, 0, len(entry.Prices))
	for _, price := range entry.Prices {
		prices = append(prices, catalogPriceToJSON(price))
	}
	return catalogEntryJSON{
		ID: entry.ID.String(), Name: entry.Name, DurationMinutes: entry.DurationMinutes,
		Revision: entry.Revision, Archived: entry.Archived, Prices: prices,
	}
}

// catalogProblem maps catalog service errors. The conflict code differs
// between entry and price saves so the BFF can word the recovery hint.
func (h *Handler) catalogProblem(w http.ResponseWriter, r *http.Request, err error, conflictCode string) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "The requested catalog action is not available.", requestID(r))
	case errors.Is(err, catalog.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "catalog-not-found", "The catalog entry was not found.", requestID(r))
	case errors.Is(err, catalog.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "catalog-invalid", "Check the entered values, then try again.", requestID(r))
	case errors.Is(err, catalog.ErrLastPrice):
		writeProblem(w, http.StatusConflict, "catalog-last-price", "An entry must have at least one price.", requestID(r))
	case errors.Is(err, catalog.ErrInUse):
		writeProblem(w, http.StatusConflict, "catalog-in-use", "This entry is in use. Archive it instead of deleting it.", requestID(r))
	case errors.Is(err, catalog.ErrConflict):
		writeProblem(w, http.StatusConflict, conflictCode, "The catalog entry changed. Review the current values and try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "catalog-failed", "Unable to complete the catalog request.", requestID(r))
	}
}

func parseCatalogWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

func (h *Handler) catalogActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

// workspaceCatalog serves the legacy catalog read: catalog_entries:read
// loads the list (active and archived), a create-only editor with
// prices:create and currencies:read sees the form facts without the list,
// and neither is a 403. Prices reach the response only when the service
// itself exposes them (prices:read + currencies:read), matching List.
// catalogEnabled is the Go feature fact: when false the service still
// denies every mutation except owner entry deletion.
func (h *Handler) workspaceCatalog(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	facts := map[identity.Permission]bool{}
	var principal identity.Principal
	havePrincipal := false
	for _, permission := range []identity.Permission{
		"catalog_entries:read", permissionCatalogCreate, permissionCatalogUpdate,
		permissionCatalogArchive, permissionCatalogRestore, permissionCatalogDelete,
		permissionCatalogPriceCreate, permissionCatalogPriceUpdate, permissionCatalogPriceDelete,
		permissionCurrenciesRead, "prices:read",
	} {
		if authorized, err := h.identity.Authorize(ctx, session.UserID, workspaceID, permission); err == nil {
			facts[permission] = true
			principal = authorized
			havePrincipal = true
		}
	}
	if !facts["catalog_entries:read"] && !(facts[permissionCatalogCreate] && facts[permissionCatalogPriceCreate] && facts[permissionCurrenciesRead]) {
		// A restricted catalog feature fails every catalog permission probe
		// at the identity layer. Fall back to the workspace read probe and
		// derive the catalog facts from its permission map, matching the
		// legacy page gate, so the disabled state stays honest.
		if fallback, err := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceRead); err == nil {
			principal = fallback
			havePrincipal = true
			for permission := range fallback.Permissions {
				facts[permission] = true
			}
		}
	}
	facts[permissionCurrenciesRead] = facts[permissionCurrenciesRead] && h.useCaseExposed("currency_settings_get_v1")
	canRead := facts["catalog_entries:read"] && h.useCaseExposed("catalog_list_v1")
	canCreate := facts[permissionCatalogCreate] && facts[permissionCatalogPriceCreate] && facts[permissionCurrenciesRead] && h.useCaseExposed("catalog_create_v1")
	if !canRead && !canCreate {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	_ = havePrincipal
	catalogEnabled, featureErr := h.identity.FeatureAvailable(ctx, workspaceID, "catalog")
	if featureErr != nil {
		h.catalogProblem(w, r, featureErr, "catalog-changed")
		return
	}
	entries := []catalogEntryJSON{}
	if canRead && catalogEnabled {
		listed, err := h.catalog.List(ctx, principal, workspaceID, true)
		if err != nil {
			h.catalogProblem(w, r, err, "catalog-changed")
			return
		}
		for _, entry := range listed {
			entries = append(entries, catalogEntryToJSON(entry))
		}
	}
	currencies := []catalogCurrencyJSON{}
	if facts[permissionCurrenciesRead] && h.catalogCurrencies != nil {
		stored, err := h.catalogCurrencies.ListCurrencies(ctx, principal, workspaceID)
		if err != nil {
			h.catalogProblem(w, r, err, "catalog-changed")
			return
		}
		for _, configured := range stored {
			if canonical, known := currency.Canonical(configured.Code); known && canonical.Decimals == configured.Decimals {
				currencies = append(currencies, catalogCurrencyJSON{Code: configured.Code, Decimals: configured.Decimals, Default: configured.Default})
			}
		}
	}
	writeJSON(w, http.StatusOK, workspaceCatalogContextJSON{
		WorkspaceID: int64(workspaceID), CatalogEnabled: catalogEnabled,
		CanRead: canRead, CanCreate: canCreate,
		CanUpdate: facts[permissionCatalogUpdate] && h.useCaseExposed("catalog_update_v1"), CanArchive: facts[permissionCatalogArchive] && h.useCaseExposed("catalog_archive_v1"),
		CanRestore: facts[permissionCatalogRestore] && h.useCaseExposed("catalog_unarchive_v1"), CanDelete: facts[permissionCatalogDelete] && h.useCaseExposed("catalog_delete_v1"),
		CanPriceCreate: facts[permissionCatalogPriceCreate] && facts[permissionCurrenciesRead] && h.useCaseExposed("catalog_price_add_v1"),
		CanPriceUpdate: facts[permissionCatalogPriceUpdate] && facts[permissionCurrenciesRead] && h.useCaseExposed("catalog_price_update_v1"),
		CanPriceDelete: facts[permissionCatalogPriceDelete] && facts[permissionCurrenciesRead] && h.useCaseExposed("catalog_price_delete_v1"),
		Entries:        entries, Currencies: currencies,
	})
}

type createCatalogEntryInput struct {
	Name            string            `json:"name"`
	DurationMinutes *int              `json:"durationMinutes"`
	Price           catalogPriceInput `json:"price"`
}

// createCatalogEntry mirrors the legacy create form: a blank variant is
// "Standard" and a blank mode is inferred from the amount's presence.
// Price shape, currency precision, and the feature gate are validated by
// the catalog service.
func (h *Handler) createCatalogEntry(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.catalogActor(w, r, session, workspaceID, permissionCatalogCreate)
	if !ok {
		return
	}
	var input createCatalogEntryInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	price := input.Price.option()
	price.Variant = strings.TrimSpace(price.Variant)
	if price.Variant == "" {
		price.Variant = "Standard"
	}
	if price.Mode == "" {
		price.Mode = "manual"
		if price.Amount != nil {
			price.Mode = "fixed"
		}
	}
	entry, err := h.catalog.Create(r.Context(), principal, workspaceID, input.Name, input.DurationMinutes, []catalog.PriceOption{price})
	if err != nil {
		h.catalogProblem(w, r, err, "catalog-changed")
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Entry catalogEntryJSON `json:"entry"`
	}{Entry: catalogEntryToJSON(entry)})
}

type updateCatalogEntryInput struct {
	Name            string `json:"name"`
	DurationMinutes *int   `json:"durationMinutes"`
	Revision        int64  `json:"revision"`
}

func (h *Handler) updateCatalogEntry(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.catalogActor(w, r, session, workspaceID, permissionCatalogUpdate)
	if !ok {
		return
	}
	var input updateCatalogEntryInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	err := h.catalog.Update(r.Context(), principal, workspaceID, catalog.ParseEntryID(r.PathValue("entryId")), input.Name, input.DurationMinutes, input.Revision)
	if err != nil {
		h.catalogProblem(w, r, err, "catalog-changed")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Updated bool `json:"updated"`
	}{Updated: true})
}

func (h *Handler) archiveCatalogEntry(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	var input struct {
		Archived *bool `json:"archived"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	if input.Archived == nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	permission := permissionCatalogRestore
	if *input.Archived {
		permission = permissionCatalogArchive
	}
	principal, ok := h.catalogActor(w, r, session, workspaceID, permission)
	if !ok {
		return
	}
	if err := h.catalog.SetArchived(r.Context(), principal, workspaceID, catalog.ParseEntryID(r.PathValue("entryId")), *input.Archived); err != nil {
		h.catalogProblem(w, r, err, "catalog-changed")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Archived bool `json:"archived"`
	}{Archived: *input.Archived})
}

// deleteCatalogEntry gates on catalog_entries:delete when the caller holds
// it; otherwise it still hands the session principal to the service, which
// owns the owner-recovery path the legacy page allowed.
func (h *Handler) deleteCatalogEntry(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	var input struct {
		Confirm bool `json:"confirm"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "catalog-delete-confirmation-required", "Confirm the deletion before continuing.", requestID(r))
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permissionCatalogDelete)
	if err != nil {
		principal, err = h.identity.Authorize(r.Context(), session.UserID, workspaceID, "catalog_entries:read")
		if err != nil {
			principal, err = h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WorkspaceRead)
		}
		if err != nil {
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
			return
		}
	}
	if err := h.catalog.Delete(r.Context(), principal, workspaceID, catalog.ParseEntryID(r.PathValue("entryId"))); err != nil {
		h.catalogProblem(w, r, err, "catalog-changed")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Deleted bool `json:"deleted"`
	}{Deleted: true})
}

func (h *Handler) addCatalogPrice(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.catalogActor(w, r, session, workspaceID, permissionCatalogPriceCreate)
	if !ok {
		return
	}
	var input catalogPriceInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	price, err := h.catalog.AddPrice(r.Context(), principal, workspaceID, r.PathValue("entryId"), input.option())
	if err != nil {
		h.catalogProblem(w, r, err, "catalog-price-conflict")
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Price catalogPriceJSON `json:"price"`
	}{Price: catalogPriceToJSON(price)})
}

type updateCatalogPriceInput struct {
	catalogPriceInput
	Revision int64 `json:"revision"`
}

func (h *Handler) updateCatalogPrice(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.catalogActor(w, r, session, workspaceID, permissionCatalogPriceUpdate)
	if !ok {
		return
	}
	var input updateCatalogPriceInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	err := h.catalog.UpdatePriceAtRevision(r.Context(), principal, workspaceID,
		catalog.ParseEntryID(r.PathValue("entryId")), catalog.ParsePriceID(r.PathValue("priceId")),
		input.catalogPriceInput.option(), input.Revision)
	if err != nil {
		h.catalogProblem(w, r, err, "catalog-price-conflict")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Updated bool `json:"updated"`
	}{Updated: true})
}

func (h *Handler) deleteCatalogPrice(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.catalogActor(w, r, session, workspaceID, permissionCatalogPriceDelete)
	if !ok {
		return
	}
	var body struct{}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	err := h.catalog.DeletePrice(r.Context(), principal, workspaceID,
		catalog.ParseEntryID(r.PathValue("entryId")), catalog.ParsePriceID(r.PathValue("priceId")))
	if err != nil {
		h.catalogProblem(w, r, err, "catalog-price-conflict")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Deleted bool `json:"deleted"`
	}{Deleted: true})
}
