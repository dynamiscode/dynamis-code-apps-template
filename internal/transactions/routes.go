package transactions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

const (
	uiPrefix  = "/_internal/ui/v1/workspaces/{workspaceId}"
	apiPrefix = "/api/v1/workspaces/{workspaceId}"
)

// UI response types mirror the legacy private UI JSON shapes so exact route
// bindings can replace the legacy handlers without changing the wire contract.
type uiTransactionEntry struct {
	ID                string `json:"id"`
	Revision          int64  `json:"revision"`
	Description       string `json:"description"`
	Direction         string `json:"direction"`
	AmountMinor       int64  `json:"amountMinor"`
	AmountFormatted   string `json:"amountFormatted"`
	Currency          string `json:"currency"`
	PaymentMethod     string `json:"paymentMethod"`
	PaymentMethodName string `json:"paymentMethodName"`
	OccurredOn        string `json:"occurredOn"`
	ClientID          string `json:"clientId"`
	ClientName        string `json:"clientName"`
	CategoryID        string `json:"categoryId"`
	CategoryName      string `json:"categoryName"`
	Note              string `json:"note"`
	CreatedBy         int64  `json:"createdBy"`
	AuthorName        string `json:"authorName"`
	CreatedAt         string `json:"createdAt"`
	VoidedBy          int64  `json:"voidedBy"`
	VoiderName        string `json:"voiderName"`
	VoidedAt          string `json:"voidedAt"`
	VoidReason        string `json:"voidReason"`
	ReplacesEntryID   string `json:"replacesEntryId"`
	RefundOfEntryID   string `json:"refundOfEntryId"`
	RefundCount       int    `json:"refundCount"`
	CanUpdate         bool   `json:"canUpdate"`
	CanVoid           bool   `json:"canVoid"`
	DetailOnly        bool   `json:"detailOnly"`
}

type uiTransactionActionResult struct {
	OK    bool                `json:"ok"`
	Entry *uiTransactionEntry `json:"entry"`
}

type uiMethodSaveResult struct {
	Method *Method `json:"method"`
}

type uiMethodContext struct {
	WorkspaceID int64    `json:"workspaceId"`
	CanRead     bool     `json:"canRead"`
	CanCreate   bool     `json:"canCreate"`
	CanUpdate   bool     `json:"canUpdate"`
	Methods     []Method `json:"methods"`
}

type uiExpenseCategory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

type uiCategoryChangeResult struct {
	Category *uiExpenseCategory `json:"category"`
	Saved    bool               `json:"saved"`
}

type uiCategoryContext struct {
	WorkspaceID int64               `json:"workspaceId"`
	CanRead     bool                `json:"canRead"`
	CanCreate   bool                `json:"canCreate"`
	CanUpdate   bool                `json:"canUpdate"`
	CanArchive  bool                `json:"canArchive"`
	Categories  []uiExpenseCategory `json:"categories"`
}

func uiTransactionEntryOf(entry Entry, locale string) *uiTransactionEntry {
	if entry.ID == 0 {
		return nil
	}
	view := &uiTransactionEntry{
		ID: entry.ID.String(), Revision: entry.Revision, Description: entry.Description,
		Direction: entry.Direction, AmountMinor: entry.AmountMinor,
		AmountFormatted: FormatAmount(entry.AmountMinor, entry.Currency, locale),
		Currency:        entry.Currency, PaymentMethod: entry.PaymentMethod,
		PaymentMethodName: entry.PaymentMethodName, OccurredOn: entry.OccurredOn,
		CategoryName: entry.CategoryName, Note: entry.Note,
		CreatedBy: int64(entry.CreatedBy), CreatedAt: entry.CreatedAt.Format(time.RFC3339),
		VoidedBy: int64(entry.VoidedBy), VoidedAt: entry.VoidedAt, VoidReason: entry.VoidReason,
	}
	if entry.ClientID != nil {
		view.ClientID = entry.ClientID.String()
	}
	if entry.CategoryID != nil {
		view.CategoryID = entry.CategoryID.String()
	}
	if entry.ReplacesEntryID != 0 {
		view.ReplacesEntryID = entry.ReplacesEntryID.String()
	}
	if entry.RefundOfEntryID != 0 {
		view.RefundOfEntryID = entry.RefundOfEntryID.String()
	}
	return view
}

func transactionUseCaseSurfaces(withAPI, withUI bool) []usecases.Surface {
	surfaces := []usecases.Surface{usecases.SurfaceAssistant}
	if withAPI {
		surfaces = append(surfaces, usecases.SurfaceAPI)
	}
	if withUI {
		surfaces = append(surfaces, usecases.SurfacePrivateUI)
	}
	return surfaces
}

func withTransactionSurfaces(withAPI, withUI bool) usecases.Option {
	return func(descriptor *usecases.Descriptor) {
		surfaces := transactionUseCaseSurfaces(withAPI, withUI)
		descriptor.SupportedSurfaces = surfaces
		descriptor.DefaultSurfaces = append([]usecases.Surface(nil), surfaces...)
	}
}

// withMCP adds the MCP surface to a descriptor that carries a legacy MCP
// tool with the same ID. Apply after withTransactionSurfaces.
func withMCP() usecases.Option {
	return func(descriptor *usecases.Descriptor) {
		descriptor.SupportedSurfaces = append(append([]usecases.Surface(nil), descriptor.SupportedSurfaces...), usecases.SurfaceMCP)
		descriptor.DefaultSurfaces = append(append([]usecases.Surface(nil), descriptor.DefaultSurfaces...), usecases.SurfaceMCP)
	}
}

func withMCPOnly() usecases.Option {
	return func(descriptor *usecases.Descriptor) {
		descriptor.SupportedSurfaces = []usecases.Surface{usecases.SurfaceMCP}
		descriptor.DefaultSurfaces = []usecases.Surface{usecases.SurfaceMCP}
	}
}

func (s *Service) permissionAllowed(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, permission identity.Permission) (bool, error) {
	plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, permission)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			return false, nil
		}
		return false, err
	}
	return plan.Allows(identity.ResourceAttributes{}), nil
}

type apiNoContent struct{}

func (apiNoContent) HTTPStatusCode() int { return http.StatusNoContent }

type apiHTTPProblem struct {
	status int
	code   string
	detail string
}

func (e apiHTTPProblem) Error() string { return e.code + ": " + e.detail }

func (e apiHTTPProblem) HTTPProblem() (int, string, string) { return e.status, e.code, e.detail }

// transactionAPIError maps domain failures to the sentinels the public API
// adapter classifies with the legacy status codes.
func transactionAPIError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrNotFound):
		return fmt.Errorf("%w: %v", identity.ErrNotFound, err)
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	case errors.Is(err, ErrLastMethod):
		return apiHTTPProblem{status: http.StatusConflict, code: "last-payment-method", detail: "At least one payment method must remain enabled."}
	case errors.Is(err, ErrDuplicateCategory), errors.Is(err, ErrInvalidInput), errors.Is(err, ErrActiveRefunds):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func transactionUIError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrNotFound):
		return fmt.Errorf("%w: %v", identity.ErrNotFound, err)
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	case errors.Is(err, ErrConflict), errors.Is(err, ErrActiveRefunds):
		return fmt.Errorf("%w: %v", workspacetools.ErrPreconditionFailed, err)
	case errors.Is(err, ErrLastMethod), errors.Is(err, ErrDuplicateCategory), errors.Is(err, ErrInvalidInput):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func (s *Service) categoryUseCaseReply(ctx context.Context, ex usecases.Execution, category Category, summary string) (usecases.Reply[any], error) {
	reference := &usecases.Reference{Type: "expense_category", ID: category.ID.String()}
	switch ex.Surface {
	case usecases.SurfaceMCP:
		return usecases.Reply[any]{Data: category, Summary: summary, Reference: reference}, nil
	case usecases.SurfaceAPI:
		if category.ID == 0 {
			return usecases.Reply[any]{Data: apiNoContent{}, Summary: summary, Reference: reference}, nil
		}
		return usecases.Reply[any]{Data: category, Summary: summary, Reference: reference}, nil
	case usecases.SurfacePrivateUI:
		result := uiCategoryChangeResult{Saved: true}
		if category.ID != 0 {
			allowed, err := s.permissionAllowed(ctx, ex.Actor, ex.WorkspaceID, "expense_categories:read")
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			if allowed {
				result.Category = &uiExpenseCategory{ID: category.ID.String(), Name: category.Name, Archived: category.Archived}
			}
		}
		return usecases.Reply[any]{Data: result, Summary: summary, Reference: reference}, nil
	default:
		return usecases.Reply[any]{
			Data:      transactionCategoryView{ID: category.ID.String(), Name: category.Name, Archived: category.Archived},
			Summary:   summary,
			Reference: reference,
		}, nil
	}
}

func strictJSONBody(request *http.Request, destination any, requireContentType bool) (json.RawMessage, error) {
	if requireContentType {
		mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			return nil, errors.New("Content-Type must be application/json")
		}
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("request body must contain one JSON value")
	}
	return json.Marshal(destination)
}

type apiTransactionCreateBody struct {
	Description     string `json:"description"`
	Direction       string `json:"direction"`
	AmountMinor     int64  `json:"amountMinor"`
	Currency        string `json:"currency"`
	PaymentMethod   string `json:"paymentMethod"`
	OccurredOn      string `json:"occurredOn"`
	ClientID        string `json:"clientId"`
	CategoryID      string `json:"categoryId"`
	Note            string `json:"note"`
	ReplacesEntryID string `json:"replacesEntryId"`
	RefundOfEntryID string `json:"refundOfEntryId"`
}

func decodeAPICreateTransaction(request *http.Request) (json.RawMessage, error) {
	var body apiTransactionCreateBody
	if _, err := strictJSONBody(request, &body, true); err != nil {
		return nil, err
	}
	return json.Marshal(transactionCreateUseCaseInput{
		Description: body.Description, Direction: body.Direction, AmountMinor: body.AmountMinor,
		Currency: body.Currency, PaymentMethod: body.PaymentMethod, OccurredOn: body.OccurredOn,
		ClientID: body.ClientID, CategoryID: body.CategoryID, Note: body.Note,
		ReplacesEntryID: body.ReplacesEntryID, RefundOfEntryID: body.RefundOfEntryID,
	})
}

func decodeAPIListTransactions(request *http.Request) (json.RawMessage, error) {
	query := request.URL.Query()
	page := 1
	if raw := query.Get("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 1000000 {
			return nil, errors.New("page is invalid")
		}
		page = value
	}
	return json.Marshal(transactionListArgs{
		Page: page, ClientID: query.Get("clientId"), CategoryID: query.Get("categoryId"),
		Direction: query.Get("direction"), From: query.Get("from"), To: query.Get("to"),
		PaymentMethod: query.Get("paymentMethod"),
	})
}

func decodeUITransactionList(request *http.Request) (json.RawMessage, error) {
	if _, err := ParseListQuery(request.URL.Query()); err != nil {
		return nil, err
	}
	return json.Marshal(transactionListArgs{Query: request.URL.RawQuery})
}

func decodeAPITotals(request *http.Request) (json.RawMessage, error) {
	query := request.URL.Query()
	return json.Marshal(transactionTotalsUseCaseInput{
		Period: query.Get("period"), Start: query.Get("start"), End: query.Get("end"),
	})
}

type apiTransactionVoidBody struct {
	Reason string `json:"reason"`
	Kind   string `json:"kind"`
}

func decodeAPIVoidTransaction(request *http.Request) (json.RawMessage, error) {
	var body apiTransactionVoidBody
	if _, err := strictJSONBody(request, &body, true); err != nil {
		return nil, err
	}
	return json.Marshal(transactionVoidUseCaseInput{
		EntryID: request.PathValue("entryId"), Reason: body.Reason, Kind: body.Kind,
	})
}

type uiTransactionCreateBody struct {
	Description     string `json:"description"`
	Direction       string `json:"direction"`
	Amount          string `json:"amount"`
	AmountMode      string `json:"amountMode"`
	AmountLocale    string `json:"amountLocale"`
	Currency        string `json:"currency"`
	PaymentMethod   string `json:"paymentMethod"`
	OccurredOn      string `json:"occurredOn"`
	ClientID        string `json:"clientId"`
	CategoryID      string `json:"categoryId"`
	Note            string `json:"note"`
	ReplacesEntryID string `json:"replacesEntryId"`
	RefundOfEntryID string `json:"refundOfEntryId"`
}

func decodeUICreateTransaction(request *http.Request) (json.RawMessage, error) {
	var body uiTransactionCreateBody
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	currency := strings.ToUpper(strings.TrimSpace(body.Currency))
	locale := body.AmountLocale
	if locale == "" {
		locale = "en"
	}
	var amount int64
	var err error
	switch body.AmountMode {
	case "", "decimal":
		amount, err = ParseAmount(body.Amount, currency, locale)
	case "minor":
		amount, err = strconv.ParseInt(strings.TrimSpace(body.Amount), 10, 64)
	default:
		err = ErrInvalidInput
	}
	if err != nil || amount <= 0 {
		return nil, fmt.Errorf("%w: entry details are invalid", ErrInvalidInput)
	}
	return json.Marshal(transactionCreateUseCaseInput{
		Description: body.Description, Direction: body.Direction, AmountMinor: amount,
		Currency: currency, PaymentMethod: body.PaymentMethod, OccurredOn: body.OccurredOn,
		ClientID: body.ClientID, CategoryID: body.CategoryID, Note: body.Note,
		ReplacesEntryID: body.ReplacesEntryID, RefundOfEntryID: body.RefundOfEntryID,
		Locale: locale,
	})
}

type uiTransactionUpdateFieldBody struct {
	Version int64  `json:"version"`
	Field   string `json:"field"`
	Value   string `json:"value"`
	Locale  string `json:"locale"`
	Kind    string `json:"kind"`
}

func decodeUIUpdateTransactionField(request *http.Request) (json.RawMessage, error) {
	var body uiTransactionUpdateFieldBody
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	if body.Version <= 0 {
		return nil, fmt.Errorf("%w: version must be positive", ErrInvalidInput)
	}
	field := body.Field
	if field == "amount_minor" {
		field = "amount"
	}
	return json.Marshal(transactionUpdateUseCaseInput{
		EntryID: request.PathValue("entryId"), ExpectedRevision: body.Version,
		Field: field, Value: body.Value, Kind: body.Kind, Locale: body.Locale,
	})
}

type uiTransactionVoidBody struct {
	Reason  string `json:"reason"`
	Kind    string `json:"kind"`
	Confirm bool   `json:"confirm"`
}

func decodeUIVoidTransaction(request *http.Request) (json.RawMessage, error) {
	var body uiTransactionVoidBody
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, fmt.Errorf("%w: confirm that you want to void this entry", ErrInvalidInput)
	}
	return json.Marshal(transactionVoidUseCaseInput{
		EntryID: request.PathValue("entryId"), Reason: body.Reason, Kind: body.Kind,
	})
}

type apiMethodCreateBody struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled *bool  `json:"enabled"`
}

func decodeAPICreateMethod(request *http.Request) (json.RawMessage, error) {
	var body apiMethodCreateBody
	if _, err := strictJSONBody(request, &body, true); err != nil {
		return nil, err
	}
	if body.ID != "" {
		return nil, errors.New("id must be empty when creating a payment method")
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	return json.Marshal(transactionMethodUseCaseInput{Name: body.Name, Enabled: enabled})
}

type apiMethodUpdateBody struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled *bool  `json:"enabled"`
}

func decodeAPIUpdateMethod(request *http.Request) (json.RawMessage, error) {
	var body apiMethodUpdateBody
	if _, err := strictJSONBody(request, &body, true); err != nil {
		return nil, err
	}
	if body.ID == "" || body.Enabled == nil {
		return nil, errors.New("id and enabled are required")
	}
	return json.Marshal(transactionMethodUseCaseInput{ID: body.ID, Name: body.Name, Enabled: *body.Enabled})
}

type uiMethodSaveBody struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

func decodeUISaveMethod(request *http.Request) (json.RawMessage, error) {
	var body uiMethodSaveBody
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	return json.Marshal(transactionMethodUseCaseInput{ID: body.ID, Name: body.Name, Enabled: body.Enabled})
}

type uiMethodCheckBody struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`
}

func decodeUICheckMethod(request *http.Request) (json.RawMessage, error) {
	var body uiMethodCheckBody
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	return json.Marshal(transactionMethodCheckUseCaseInput{Name: body.Name, ID: body.ID})
}

type apiCategoryNameBody struct {
	Name string `json:"name"`
}

func decodeAPICreateCategory(request *http.Request) (json.RawMessage, error) {
	var body apiCategoryNameBody
	if _, err := strictJSONBody(request, &body, true); err != nil {
		return nil, err
	}
	return json.Marshal(transactionCategoryUseCaseInput{Name: body.Name})
}

func decodeAPIRenameCategory(request *http.Request) (json.RawMessage, error) {
	var body apiCategoryNameBody
	if _, err := strictJSONBody(request, &body, true); err != nil {
		return nil, err
	}
	return json.Marshal(transactionCategoryUseCaseInput{CategoryID: request.PathValue("categoryId"), Name: body.Name})
}

func decodeAPIArchiveCategory(request *http.Request) (json.RawMessage, error) {
	return json.Marshal(transactionCategoryUseCaseInput{CategoryID: request.PathValue("categoryId")})
}

func decodeUICreateCategory(request *http.Request) (json.RawMessage, error) {
	var body apiCategoryNameBody
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	return json.Marshal(transactionCategoryUseCaseInput{Name: body.Name})
}

func decodeUIRenameCategory(request *http.Request) (json.RawMessage, error) {
	var body apiCategoryNameBody
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	return json.Marshal(transactionCategoryUseCaseInput{CategoryID: request.PathValue("categoryId"), Name: body.Name})
}

func decodeUIArchiveCategory(request *http.Request) (json.RawMessage, error) {
	var body struct{}
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	return json.Marshal(transactionCategoryUseCaseInput{CategoryID: request.PathValue("categoryId")})
}

type uiCategoryCheckBody struct {
	Name       string `json:"name"`
	CategoryID string `json:"categoryId,omitempty"`
}

func decodeUICheckCategory(request *http.Request) (json.RawMessage, error) {
	var body uiCategoryCheckBody
	if _, err := strictJSONBody(request, &body, false); err != nil {
		return nil, err
	}
	return json.Marshal(transactionCategoryCheckUseCaseInput{Name: body.Name, CategoryID: body.CategoryID})
}

func parseAPIClientID(raw string) (clients.ClientID, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	id, err := clients.ParseClientID(raw)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: clientId is invalid", ErrInvalidInput)
	}
	return id, nil
}

func parseAPICategoryID(raw string) (CategoryID, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	id, err := ParseCategoryID(raw)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: categoryId is invalid", ErrInvalidInput)
	}
	return id, nil
}

func parseEntryLink(raw string) (EntryID, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	id, err := ParseEntryID(strings.TrimSpace(raw))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: entry link is invalid", usecases.ErrInvalidInput)
	}
	return id, nil
}
