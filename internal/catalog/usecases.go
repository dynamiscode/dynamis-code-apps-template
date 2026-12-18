package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type catalogListInput struct {
	IncludeArchived bool `json:"includeArchived,omitempty"`
}

type catalogPriceInput struct {
	Mode        string  `json:"mode"`
	Amount      *string `json:"amount,omitempty"`
	Currency    string  `json:"currency"`
	Variant     string  `json:"variant"`
	Eligibility string  `json:"eligibility,omitempty"`
}

func (in catalogPriceInput) option() PriceOption {
	return PriceOption{
		Mode: in.Mode, Amount: in.Amount, Currency: in.Currency,
		Variant: in.Variant, Eligibility: in.Eligibility,
	}
}

type catalogCreateInput struct {
	Name            string              `json:"name"`
	DurationMinutes *int                `json:"durationMinutes,omitempty"`
	Prices          []catalogPriceInput `json:"prices"`
}

type catalogUpdateInput struct {
	EntryID         string `json:"entryId"`
	Name            string `json:"name"`
	DurationMinutes *int   `json:"durationMinutes,omitempty"`
	Revision        int64  `json:"revision"`
}

type catalogEntryInput struct {
	EntryID string `json:"entryId"`
}

type catalogPriceAddInput struct {
	EntryID     string  `json:"entryId"`
	Mode        string  `json:"mode"`
	Amount      *string `json:"amount,omitempty"`
	Currency    string  `json:"currency"`
	Variant     string  `json:"variant"`
	Eligibility string  `json:"eligibility,omitempty"`
}

type catalogPriceUpdateInput struct {
	EntryID     string  `json:"entryId"`
	PriceID     string  `json:"priceId"`
	Revision    int64   `json:"revision"`
	Mode        string  `json:"mode"`
	Amount      *string `json:"amount,omitempty"`
	Currency    string  `json:"currency"`
	Variant     string  `json:"variant"`
	Eligibility string  `json:"eligibility,omitempty"`
}

type catalogPriceDeleteInput struct {
	EntryID string `json:"entryId"`
	PriceID string `json:"priceId"`
}

type catalogPriceView struct {
	ID          string  `json:"id"`
	Revision    int64   `json:"revision"`
	Mode        string  `json:"mode"`
	Amount      *string `json:"amount"`
	Currency    string  `json:"currency"`
	Variant     string  `json:"variant"`
	Eligibility string  `json:"eligibility"`
	noContent   bool
}

func (v catalogPriceView) HTTPStatusCode() int {
	if v.noContent {
		return http.StatusNoContent
	}
	return 0
}

type catalogEntryView struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	DurationMinutes *int               `json:"durationMinutes"`
	Revision        int64              `json:"revision"`
	Archived        bool               `json:"archived"`
	Prices          []catalogPriceView `json:"prices"`
	noContent       bool
}

func (v catalogEntryView) HTTPStatusCode() int {
	if v.noContent {
		return http.StatusNoContent
	}
	return 0
}

type catalogEntryResult struct {
	EntryID string `json:"entryId"`
}

type catalogPriceResult struct {
	EntryID string `json:"entryId"`
	PriceID string `json:"priceId"`
}

func catalogPriceViewOf(price PriceOption) catalogPriceView {
	id := ""
	if price.ID != 0 {
		id = price.ID.String()
	}
	return catalogPriceView{
		ID: id, Revision: price.Revision, Mode: price.Mode, Amount: price.Amount,
		Currency: price.Currency, Variant: price.Variant, Eligibility: price.Eligibility,
	}
}

func catalogEntryViewOf(entry Entry) catalogEntryView {
	prices := make([]catalogPriceView, 0, len(entry.Prices))
	for _, price := range entry.Prices {
		prices = append(prices, catalogPriceViewOf(price))
	}
	return catalogEntryView{
		ID: entry.ID.String(), Name: entry.Name, DurationMinutes: entry.DurationMinutes,
		Revision: entry.Revision, Archived: entry.Archived, Prices: prices,
	}
}

func catalogUseCaseMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, classification usecases.ActionClassification, permissions ...identity.Permission) usecases.Meta {
	surfaces := []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceAssistant}
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: classification, AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: surfaces, DefaultSurfaces: surfaces,
	}
}

type catalogHTTPProblem struct {
	status int
	code   string
	detail string
	cause  error
}

func (e catalogHTTPProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.detail
}

func (e catalogHTTPProblem) Unwrap() error { return e.cause }

func (e catalogHTTPProblem) HTTPProblem() (int, string, string) { return e.status, e.code, e.detail }

func catalogUseCaseError(surface usecases.Surface, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrForbidden):
		return err
	case errors.Is(err, ErrNotFound):
		if surface == usecases.SurfaceAPI {
			return fmt.Errorf("%w: %w", identity.ErrNotFound, err)
		}
		if surface == usecases.SurfacePrivateUI {
			return catalogHTTPProblem{status: http.StatusNotFound, code: "catalog-not-found", detail: "The catalog entry was not found.", cause: err}
		}
		return fmt.Errorf("%w: %w", identity.ErrForbidden, err)
	case errors.Is(err, ErrConflict):
		cause := fmt.Errorf("%w: %w", workspacetools.ErrPreconditionFailed, err)
		if surface == usecases.SurfaceAPI {
			return catalogHTTPProblem{status: http.StatusPreconditionFailed, code: "precondition-failed", detail: "The entity tag is invalid or stale.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return catalogHTTPProblem{status: http.StatusConflict, code: "catalog-changed", detail: "The catalog entry changed. Review the current values and try again.", cause: cause}
		}
		return cause
	case errors.Is(err, ErrInUse):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return catalogHTTPProblem{status: http.StatusConflict, code: "in-use", detail: "Catalog entry is in use; archive it instead.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return catalogHTTPProblem{status: http.StatusConflict, code: "catalog-in-use", detail: "This entry is in use. Archive it instead of deleting it.", cause: cause}
		}
		return cause
	case errors.Is(err, ErrLastPrice):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return catalogHTTPProblem{status: http.StatusConflict, code: "last-price", detail: "Catalog entry must have at least one price.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return catalogHTTPProblem{status: http.StatusConflict, code: "catalog-last-price", detail: "An entry must have at least one price.", cause: cause}
		}
		return cause
	case errors.Is(err, ErrInvalidInput):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return catalogHTTPProblem{status: http.StatusUnprocessableEntity, code: "invalid-input", detail: "Catalog entry or price is invalid.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return catalogHTTPProblem{status: http.StatusUnprocessableEntity, code: "catalog-invalid", detail: "Check the entered values, then try again.", cause: cause}
		}
		return cause
	default:
		return err
	}
}

const (
	catalogUIPrefix  = "/_internal/ui/v1"
	catalogAPIPrefix = "/api/v1"
)

func catalogRouteObject(r *http.Request, pathParams ...string) (map[string]json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(r)
	if err != nil {
		return nil, err
	}
	body := map[string]json.RawMessage{}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
		if body == nil {
			body = map[string]json.RawMessage{}
		}
	}
	for _, name := range pathParams {
		if value := r.PathValue(name); value != "" {
			encoded, err := json.Marshal(value)
			if err != nil {
				return nil, err
			}
			body[name] = encoded
		}
	}
	return body, nil
}

func catalogPathRoute(r *http.Request, pathParams ...string) (json.RawMessage, error) {
	body := make(map[string]string, len(pathParams))
	for _, name := range pathParams {
		if value := r.PathValue(name); value != "" {
			body[name] = value
		}
	}
	return json.Marshal(body)
}

func parseCatalogETag(value string) (int64, bool) {
	if len(value) < 4 || !strings.HasPrefix(value, `"v`) || !strings.HasSuffix(value, `"`) {
		return 0, false
	}
	version, err := strconv.ParseInt(value[2:len(value)-1], 10, 64)
	return version, err == nil && version > 0
}

func catalogListAPIRoute(r *http.Request) (json.RawMessage, error) {
	return json.Marshal(catalogListInput{IncludeArchived: r.URL.Query().Get("includeArchived") == "true"})
}

func catalogListUIRoute(*http.Request) (json.RawMessage, error) {
	return json.Marshal(catalogListInput{IncludeArchived: true})
}

func catalogCreateUIRoute(r *http.Request) (json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(r)
	if err != nil {
		return nil, err
	}
	var rawBody map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawBody); err != nil {
		return nil, err
	}
	var fields struct {
		Name            string              `json:"name"`
		DurationMinutes *int                `json:"durationMinutes"`
		Price           *catalogPriceInput  `json:"price"`
		Prices          []catalogPriceInput `json:"prices"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	prices := fields.Prices
	if _, hasPrice := rawBody["price"]; hasPrice {
		price := catalogPriceInput{}
		if fields.Price != nil {
			price = *fields.Price
		}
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
		prices = []catalogPriceInput{price}
	} else if len(prices) == 0 {
		prices = []catalogPriceInput{{}}
	}
	return json.Marshal(catalogCreateInput{Name: fields.Name, DurationMinutes: fields.DurationMinutes, Prices: prices})
}

func catalogCreateAPIRoute(r *http.Request) (json.RawMessage, error) {
	body, err := catalogRouteObject(r)
	if err != nil {
		return nil, err
	}
	if _, ok := body["name"]; !ok {
		body["name"] = json.RawMessage(`""`)
	}
	if _, ok := body["prices"]; !ok {
		body["prices"] = json.RawMessage(`[]`)
	}
	return json.Marshal(body)
}

func catalogPriceRouteObject(r *http.Request, pathParams ...string) (map[string]json.RawMessage, error) {
	body, err := catalogRouteObject(r, pathParams...)
	if err != nil {
		return nil, err
	}
	for _, field := range []string{"mode", "currency", "variant"} {
		if _, ok := body[field]; !ok {
			body[field] = json.RawMessage(`""`)
		}
	}
	return body, nil
}

func catalogUpdateAPIRoute(r *http.Request) (json.RawMessage, error) {
	body, err := catalogRouteObject(r, "entryId")
	if err != nil {
		return nil, err
	}
	revision := int64(-1)
	if tag := r.Header.Get("If-Match"); tag != "" {
		if parsed, ok := parseCatalogETag(tag); ok {
			revision = parsed
		} else {
			revision = -2
		}
	}
	encoded, err := json.Marshal(revision)
	if err != nil {
		return nil, err
	}
	body["revision"] = encoded
	return json.Marshal(body)
}

func catalogUpdateUIRoute(r *http.Request) (json.RawMessage, error) {
	body, err := catalogRouteObject(r, "entryId")
	if err != nil {
		return nil, err
	}
	return json.Marshal(body)
}

func catalogArchiveUIRoute(r *http.Request) (json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		Archived *bool `json:"archived"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if body.Archived == nil || !*body.Archived {
		return nil, errors.New("archived must be true")
	}
	return catalogPathRoute(r, "entryId")
}

func catalogDeleteUIRoute(r *http.Request) (json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, errors.New("confirm is required")
	}
	return catalogPathRoute(r, "entryId")
}

func catalogPriceUpdateAPIRoute(r *http.Request) (json.RawMessage, error) {
	body, err := catalogPriceRouteObject(r, "entryId", "priceId")
	if err != nil {
		return nil, err
	}
	body["revision"] = json.RawMessage("0")
	return json.Marshal(body)
}

func catalogProposal(targetType string, targetKey int64, summary, consequences, precondition string, arguments any) (workspacetools.Proposal, error) {
	raw, err := json.Marshal(arguments)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	sum := sha256.Sum256([]byte(precondition))
	return workspacetools.Proposal{
		TargetType: targetType, TargetKey: targetKey, TargetSummary: summary,
		Consequences: consequences, PreconditionHash: hex.EncodeToString(sum[:]),
		PreconditionSummary: summary, Arguments: raw,
	}, nil
}

// UseCases registers catalog entry and price use cases on the shared registry.
// Each handler reuses the catalog service for authorization, feature checks,
// revision guards, currency validation, and in-use protection.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("catalog use cases require the catalog service")
	}
	list, err := usecases.Define(catalogUseCaseMeta(
		"catalog_list_v1", "List catalog entries",
		"List workspace catalog entries and visible price options, excluding archived entries unless includeArchived is true.",
		"", "", usecases.RiskRead, usecases.OrdinaryAction(),
		"catalog_entries:read",
	), func(ctx context.Context, ex usecases.Execution, input catalogListInput) (usecases.Reply[[]catalogEntryView], error) {
		entries, err := s.List(ctx, ex.Actor, ex.WorkspaceID, input.IncludeArchived)
		if err != nil {
			return usecases.Reply[[]catalogEntryView]{}, catalogUseCaseError(ex.Surface, err)
		}
		views := make([]catalogEntryView, 0, len(entries))
		for _, entry := range entries {
			views = append(views, catalogEntryViewOf(entry))
		}
		return usecases.Reply[[]catalogEntryView]{
			Data:    views,
			Summary: fmt.Sprintf("Listed %d catalog entr(ies).", len(views)),
		}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog",
			DecodeRequest: catalogListAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          catalogUIPrefix + "/workspaces/{workspaceId}/catalog",
			DecodeRequest: catalogListUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(catalogUseCaseMeta(
		"catalog_create_v1", "Create catalog entry",
		"Create one workspace catalog entry with at least one price option.",
		"catalog_entry.create", "Archive the created entry to hide it, or delete it when no booking uses it.",
		usecases.RiskWrite, usecases.OrdinaryAction(),
		"catalog_entries:create", "prices:create", "currencies:read",
	), func(ctx context.Context, ex usecases.Execution, input catalogCreateInput) (usecases.Reply[catalogEntryView], error) {
		prices := make([]PriceOption, 0, len(input.Prices))
		for _, price := range input.Prices {
			prices = append(prices, price.option())
		}
		entry, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, input.Name, input.DurationMinutes, prices)
		if err != nil {
			return usecases.Reply[catalogEntryView]{}, catalogUseCaseError(ex.Surface, err)
		}
		if entry.ID == 0 {
			view := catalogEntryView{noContent: ex.Surface == usecases.SurfaceAPI}
			return usecases.Reply[catalogEntryView]{
				Data:    view,
				Summary: "Created catalog entry " + input.Name + ".",
			}, nil
		}
		return usecases.Reply[catalogEntryView]{
			Data:      catalogEntryViewOf(entry),
			Summary:   "Created catalog entry " + entry.Name + ".",
			Reference: &usecases.Reference{Type: "catalog_entry", ID: entry.ID.String(), Title: entry.Name},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(catalogCreateInput)
		return catalogProposal("catalog_entry", 0, "Create catalog entry "+input.Name,
			"Adds one catalog entry with its price options to the workspace.", "catalog-entry-create-v1:"+input.Name, input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: catalogCreateAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          catalogUIPrefix + "/workspaces/{workspaceId}/catalog",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: catalogCreateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	update, err := usecases.Define(catalogUseCaseMeta(
		"catalog_update_v1", "Update catalog entry",
		"Update one catalog entry's name and duration when its current revision matches.",
		"catalog_entry.update", "Edit the entry again with its current revision to restore the prior values.",
		usecases.RiskWrite, usecases.OrdinaryAction(),
		"catalog_entries:update",
	), func(ctx context.Context, ex usecases.Execution, input catalogUpdateInput) (usecases.Reply[catalogEntryResult], error) {
		if ex.Surface == usecases.SurfaceAPI {
			switch input.Revision {
			case -1:
				return usecases.Reply[catalogEntryResult]{}, catalogHTTPProblem{status: http.StatusPreconditionRequired, code: "precondition-required", detail: "If-Match is required.", cause: fmt.Errorf("%w: If-Match is required", usecases.ErrInvalidInput)}
			case -2:
				return usecases.Reply[catalogEntryResult]{}, catalogHTTPProblem{status: http.StatusPreconditionFailed, code: "precondition-failed", detail: "The entity tag is invalid or stale.", cause: fmt.Errorf("%w: If-Match is invalid", usecases.ErrInvalidInput)}
			}
		}
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return usecases.Reply[catalogEntryResult]{}, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		if input.Revision <= 0 {
			return usecases.Reply[catalogEntryResult]{}, fmt.Errorf("%w: revision is required", usecases.ErrInvalidInput)
		}
		if err := s.Update(ctx, ex.Actor, ex.WorkspaceID, entryID, input.Name, input.DurationMinutes, input.Revision); err != nil {
			return usecases.Reply[catalogEntryResult]{}, catalogUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[catalogEntryResult]{
			Data:      catalogEntryResult{EntryID: entryID.String()},
			Summary:   "Updated catalog entry " + entryID.String() + ".",
			Reference: &usecases.Reference{Type: "catalog_entry", ID: entryID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(catalogUpdateInput)
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 || input.Revision <= 0 {
			return nil, fmt.Errorf("%w: entryId and revision are required", usecases.ErrInvalidInput)
		}
		return catalogProposal("catalog_entry", int64(entryID), "Update catalog entry "+input.EntryID,
			"Changes the name or duration of one catalog entry when its revision still matches.",
			fmt.Sprintf("catalog-entry-update-v1:%s:%d", entryID, input.Revision), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: catalogUpdateAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          catalogUIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/edit",
			DecodeRequest: catalogUpdateUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	archive, err := usecases.Define(catalogUseCaseMeta(
		"catalog_archive_v1", "Archive catalog entry",
		"Archive one catalog entry so it is hidden from active catalog lists and booking choices.",
		"catalog_entry.archive", "Restore the entry with the unarchive action.",
		usecases.RiskWrite, usecases.OrdinaryAction(),
		"catalog_entries:archive",
	), func(ctx context.Context, ex usecases.Execution, input catalogEntryInput) (usecases.Reply[catalogEntryResult], error) {
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return usecases.Reply[catalogEntryResult]{}, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		if err := s.SetArchived(ctx, ex.Actor, ex.WorkspaceID, entryID, true); err != nil {
			return usecases.Reply[catalogEntryResult]{}, catalogUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[catalogEntryResult]{
			Data:      catalogEntryResult{EntryID: entryID.String()},
			Summary:   "Archived catalog entry " + entryID.String() + ".",
			Reference: &usecases.Reference{Type: "catalog_entry", ID: entryID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(catalogEntryInput)
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return nil, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		return catalogProposal("catalog_entry", int64(entryID), "Archive catalog entry "+input.EntryID,
			"Hides the entry from active catalog lists and booking choices; existing bookings remain.",
			"catalog-entry-archive-v1:"+entryID.String(), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/archive",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) { return catalogPathRoute(r, "entryId") },
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          catalogUIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/archive",
			DecodeRequest: catalogArchiveUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	unarchive, err := usecases.Define(catalogUseCaseMeta(
		"catalog_unarchive_v1", "Restore catalog entry",
		"Restore one archived catalog entry to active catalog lists and booking choices.",
		"catalog_entry.restore", "Archive the entry again to reverse the change.",
		usecases.RiskWrite, usecases.OrdinaryAction(),
		"catalog_entries:restore",
	), func(ctx context.Context, ex usecases.Execution, input catalogEntryInput) (usecases.Reply[catalogEntryResult], error) {
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return usecases.Reply[catalogEntryResult]{}, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		if err := s.SetArchived(ctx, ex.Actor, ex.WorkspaceID, entryID, false); err != nil {
			return usecases.Reply[catalogEntryResult]{}, catalogUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[catalogEntryResult]{
			Data:      catalogEntryResult{EntryID: entryID.String()},
			Summary:   "Restored catalog entry " + entryID.String() + ".",
			Reference: &usecases.Reference{Type: "catalog_entry", ID: entryID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(catalogEntryInput)
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return nil, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		return catalogProposal("catalog_entry", int64(entryID), "Restore catalog entry "+input.EntryID,
			"Restores the archived entry to active catalog lists and booking choices.",
			"catalog-entry-unarchive-v1:"+entryID.String(), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/unarchive",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) { return catalogPathRoute(r, "entryId") },
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          catalogUIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/unarchive",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) { return catalogPathRoute(r, "entryId") },
		}),
	)
	if err != nil {
		return nil, err
	}
	deleteEntry, err := usecases.Define(catalogUseCaseMeta(
		"catalog_delete_v1", "Permanently delete catalog entry",
		"Permanently delete one unused catalog entry. Entries referenced by bookings cannot be deleted; archive them instead.",
		"catalog_entry.delete", "Restoration requires an operator-encrypted backup; no in-app undo.",
		usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryDestructive),
		"catalog_entries:delete",
	), func(ctx context.Context, ex usecases.Execution, input catalogEntryInput) (usecases.Reply[catalogEntryResult], error) {
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return usecases.Reply[catalogEntryResult]{}, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		if err := s.Delete(ctx, ex.Actor, ex.WorkspaceID, entryID); err != nil {
			return usecases.Reply[catalogEntryResult]{}, catalogUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[catalogEntryResult]{
			Data:      catalogEntryResult{EntryID: entryID.String()},
			Summary:   "Deleted catalog entry " + entryID.String() + ".",
			Reference: &usecases.Reference{Type: "catalog_entry", ID: entryID.String()},
		}, nil
	}, usecases.WithOwnerRecoveryAccess(identity.Permission("catalog_entries:delete")), usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(catalogEntryInput)
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return nil, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		return catalogProposal("catalog_entry", int64(entryID), "Permanently delete catalog entry "+input.EntryID,
			"Permanently removes the entry and its prices. Entries used by bookings cannot be deleted.",
			"catalog-entry-delete-v1:"+entryID.String(), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) { return catalogPathRoute(r, "entryId") },
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          catalogUIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/delete",
			DecodeRequest: catalogDeleteUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	deleteEntry.ExceptionCandidate = true
	priceAdd, err := usecases.Define(catalogUseCaseMeta(
		"catalog_price_add_v1", "Add catalog price",
		"Add one price option to an active workspace catalog entry.",
		"catalog_price.create", "Delete the new price option if it is no longer needed.",
		usecases.RiskWrite, usecases.OrdinaryAction(),
		"prices:create", "catalog_entries:read", "currencies:read",
	), func(ctx context.Context, ex usecases.Execution, input catalogPriceAddInput) (usecases.Reply[catalogPriceView], error) {
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return usecases.Reply[catalogPriceView]{}, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		price, err := s.AddPrice(ctx, ex.Actor, ex.WorkspaceID, entryID.String(), catalogPriceInput{
			Mode: input.Mode, Amount: input.Amount, Currency: input.Currency,
			Variant: input.Variant, Eligibility: input.Eligibility,
		}.option())
		if err != nil {
			return usecases.Reply[catalogPriceView]{}, catalogUseCaseError(ex.Surface, err)
		}
		view := catalogPriceViewOf(price)
		if price.ID == 0 && ex.Surface == usecases.SurfaceAPI {
			view.noContent = true
		}
		reference := &usecases.Reference{Type: "catalog_entry", ID: entryID.String()}
		if price.ID != 0 {
			reference = &usecases.Reference{Type: "catalog_price", ID: price.ID.String()}
		}
		return usecases.Reply[catalogPriceView]{
			Data: view, Summary: "Added a price option to catalog entry " + entryID.String() + ".",
			Reference: reference,
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(catalogPriceAddInput)
		entryID := ParseEntryID(input.EntryID)
		if entryID <= 0 {
			return nil, fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
		}
		return catalogProposal("catalog_entry", int64(entryID), "Add catalog price to "+input.EntryID,
			"Adds one price option to an existing catalog entry.",
			"catalog-price-add-v1:"+entryID.String(), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/prices",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := catalogPriceRouteObject(r, "entryId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          catalogUIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/prices",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := catalogRouteObject(r, "entryId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	priceUpdate, err := usecases.Define(catalogUseCaseMeta(
		"catalog_price_update_v1", "Update catalog price",
		"Update one catalog price option when its current revision matches.",
		"catalog_price.update", "Edit the price again with its current revision to restore the prior values.",
		usecases.RiskWrite, usecases.OrdinaryAction(),
		"prices:update", "catalog_entries:read", "currencies:read",
	), func(ctx context.Context, ex usecases.Execution, input catalogPriceUpdateInput) (usecases.Reply[catalogPriceResult], error) {
		entryID := ParseEntryID(input.EntryID)
		priceID := ParsePriceID(input.PriceID)
		if entryID <= 0 || priceID <= 0 {
			return usecases.Reply[catalogPriceResult]{}, fmt.Errorf("%w: entryId and priceId are required", usecases.ErrInvalidInput)
		}
		option := PriceOption{
			Mode: input.Mode, Amount: input.Amount, Currency: input.Currency,
			Variant: input.Variant, Eligibility: input.Eligibility,
		}
		var err error
		if ex.Surface == usecases.SurfaceAPI && input.Revision == 0 {
			err = s.UpdatePrice(ctx, ex.Actor, ex.WorkspaceID, entryID, priceID, option)
		} else {
			if input.Revision <= 0 {
				return usecases.Reply[catalogPriceResult]{}, fmt.Errorf("%w: revision is required", usecases.ErrInvalidInput)
			}
			err = s.UpdatePriceAtRevision(ctx, ex.Actor, ex.WorkspaceID, entryID, priceID, option, input.Revision)
		}
		if ex.Surface == usecases.SurfacePrivateUI && errors.Is(err, ErrConflict) {
			return usecases.Reply[catalogPriceResult]{}, catalogHTTPProblem{status: http.StatusConflict, code: "catalog-price-conflict", detail: "The catalog entry changed. Review the current values and try again.", cause: err}
		}
		if err != nil {
			return usecases.Reply[catalogPriceResult]{}, catalogUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[catalogPriceResult]{
			Data:      catalogPriceResult{EntryID: entryID.String(), PriceID: priceID.String()},
			Summary:   "Updated catalog price " + priceID.String() + ".",
			Reference: &usecases.Reference{Type: "catalog_price", ID: priceID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(catalogPriceUpdateInput)
		entryID := ParseEntryID(input.EntryID)
		priceID := ParsePriceID(input.PriceID)
		if entryID <= 0 || priceID <= 0 || input.Revision <= 0 {
			return nil, fmt.Errorf("%w: entryId, priceId, and revision are required", usecases.ErrInvalidInput)
		}
		return catalogProposal("catalog_price", int64(priceID), "Update catalog price "+input.PriceID,
			"Changes the mode, amount, currency, variant, or eligibility of one price when its revision still matches.",
			fmt.Sprintf("catalog-price-update-v1:%s:%s:%d", entryID, priceID, input.Revision), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: catalogPriceUpdateAPIRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: catalogUIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}/edit",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := catalogRouteObject(r, "entryId", "priceId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	priceDelete, err := usecases.Define(catalogUseCaseMeta(
		"catalog_price_delete_v1", "Delete catalog price",
		"Delete one price option from a catalog entry while leaving at least one price.",
		"catalog_price.delete", "A deleted price option cannot be restored in-app; add it again if needed.",
		usecases.RiskWrite, usecases.OrdinaryAction(),
		"prices:delete", "catalog_entries:read", "currencies:read",
	), func(ctx context.Context, ex usecases.Execution, input catalogPriceDeleteInput) (usecases.Reply[catalogPriceResult], error) {
		entryID := ParseEntryID(input.EntryID)
		priceID := ParsePriceID(input.PriceID)
		if entryID <= 0 || priceID <= 0 {
			return usecases.Reply[catalogPriceResult]{}, fmt.Errorf("%w: entryId and priceId are required", usecases.ErrInvalidInput)
		}
		if err := s.DeletePrice(ctx, ex.Actor, ex.WorkspaceID, entryID, priceID); err != nil {
			return usecases.Reply[catalogPriceResult]{}, catalogUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[catalogPriceResult]{
			Data:      catalogPriceResult{EntryID: entryID.String(), PriceID: priceID.String()},
			Summary:   "Deleted catalog price " + priceID.String() + ".",
			Reference: &usecases.Reference{Type: "catalog_price", ID: priceID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(catalogPriceDeleteInput)
		entryID := ParseEntryID(input.EntryID)
		priceID := ParsePriceID(input.PriceID)
		if entryID <= 0 || priceID <= 0 {
			return nil, fmt.Errorf("%w: entryId and priceId are required", usecases.ErrInvalidInput)
		}
		return catalogProposal("catalog_price", int64(priceID), "Delete catalog price "+input.PriceID,
			"Removes one price option from the catalog entry; the last remaining price cannot be deleted.",
			"catalog-price-delete-v1:"+entryID.String()+":"+priceID.String(), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path:          catalogAPIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return catalogPathRoute(r, "entryId", "priceId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: catalogUIPrefix + "/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}/delete",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := catalogRouteObject(r, "entryId", "priceId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{list, create, update, archive, unarchive, deleteEntry, priceAdd, priceUpdate, priceDelete}, nil
}
