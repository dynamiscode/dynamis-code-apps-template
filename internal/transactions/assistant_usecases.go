package transactions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type transactionMethodUseCaseInput struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type transactionCategoryUseCaseInput struct {
	CategoryID string `json:"categoryId,omitempty"`
	Name       string `json:"name,omitempty"`
}

type transactionCreateUseCaseInput struct {
	Description     string `json:"description"`
	Direction       string `json:"direction"`
	AmountMinor     int64  `json:"amountMinor"`
	Currency        string `json:"currency"`
	PaymentMethod   string `json:"paymentMethod"`
	OccurredOn      string `json:"occurredOn"`
	ClientID        string `json:"clientId,omitempty"`
	CategoryID      string `json:"categoryId,omitempty"`
	Note            string `json:"note,omitempty"`
	ReplacesEntryID string `json:"replacesEntryId,omitempty"`
	RefundOfEntryID string `json:"refundOfEntryId,omitempty"`
	Locale          string `json:"locale,omitempty"`
}

type transactionMethodView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type transactionCategoryView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

type transactionCreateView struct {
	EntryID     string `json:"entryId"`
	Description string `json:"description"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

type transactionTotalsUseCaseInput struct {
	Period string `json:"period,omitempty"`
	Start  string `json:"start,omitempty"`
	End    string `json:"end,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}

type transactionMethodsUseCaseInput struct {
	Cursor string `json:"cursor,omitempty"`
}

type transactionCategoriesUseCaseInput struct {
	Page int `json:"page,omitempty"`
}

type transactionListPageView struct {
	Entries []Entry `json:"entries"`
	Page    int     `json:"page"`
}

type mcpMethodsOutput struct {
	Methods    []string `json:"methods"`
	NextCursor string   `json:"nextCursor,omitempty"`
}

type mcpMethodListOutput struct {
	Methods    []Method `json:"methods"`
	NextCursor string   `json:"nextCursor,omitempty"`
}

type mcpCategoriesOutput struct {
	Categories []Category `json:"categories"`
	Page       int        `json:"page"`
}

type mcpTotalsItem struct {
	Kind          string `json:"kind"`
	Currency      string `json:"currency"`
	ID            string `json:"id,omitempty"`
	Name          string `json:"name,omitempty"`
	Archived      bool   `json:"archived,omitempty"`
	Uncategorized bool   `json:"uncategorized,omitempty"`
	MoneyIn       string `json:"moneyIn,omitempty"`
	MoneyOut      string `json:"moneyOut"`
	Net           string `json:"net,omitempty"`
}

type mcpTotalsOutput struct {
	Period     string          `json:"period"`
	Start      string          `json:"start"`
	End        string          `json:"end"`
	Items      []mcpTotalsItem `json:"items"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

type transactionListView struct {
	Entries []Entry `json:"entries"`
	Total   int     `json:"total"`
	Page    int     `json:"page"`
}

type transactionMethodsView struct {
	Methods []Method `json:"methods"`
}

type transactionCategoriesView struct {
	Categories []Category `json:"categories"`
}

type transactionUpdateUseCaseInput struct {
	EntryID          string `json:"entryId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	Field            string `json:"field"`
	Value            string `json:"value"`
	Kind             string `json:"kind,omitempty"`
	Locale           string `json:"locale,omitempty"`
}

type transactionVoidUseCaseInput struct {
	EntryID string `json:"entryId"`
	Reason  string `json:"reason"`
	Kind    string `json:"kind,omitempty"`
}

type transactionMethodCheckUseCaseInput struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`
}

type transactionCategoryCheckUseCaseInput struct {
	Name       string `json:"name"`
	CategoryID string `json:"categoryId,omitempty"`
}

type transactionNameCheckView struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

// AssistantUseCases registers transaction actions available to the assistant
// through the shared kernel and approval pipeline. They reuse the transaction
// service for validation, feature checks, authorization, and audit.
func (s *Service) AssistantUseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("transaction assistant use cases require transactions service")
	}
	meta := func(id, title, description, auditAction, recovery string, permission identity.Permission, classification usecases.ActionClassification) usecases.Meta {
		return usecases.Meta{
			ID: id, Version: "v1", Title: title, Description: description,
			Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
			Risk: usecases.RiskWrite, Classification: classification, AuditAction: auditAction, Recovery: recovery,
			SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant},
			DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant},
		}
	}
	readMeta := func(id, title, description string, permission identity.Permission) usecases.Meta {
		return usecases.Meta{
			ID: id, Version: "v1", Title: title, Description: description,
			Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
			Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
			SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant},
			DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant},
		}
	}
	methodCreate, err := usecases.Define(meta(
		"transactions_method_create_v1", "Create payment method",
		"Create an enabled payment method in the workspace.",
		"payment_method.create", "Disable or rename the method if it is no longer used.",
		"payment_methods:create", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionMethodUseCaseInput) (usecases.Reply[any], error) {
		methodID := ""
		if ex.Surface == usecases.SurfacePrivateUI {
			methodID = input.ID
		}
		if methodID != "" {
			allowed, err := s.permissionAllowed(ctx, ex.Actor, ex.WorkspaceID, "payment_methods:update")
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			if !allowed {
				return usecases.Reply[any]{}, transactionUseCaseError(identity.ErrForbidden)
			}
		}
		enabled := input.Enabled
		if ex.Surface == usecases.SurfaceMCP {
			// Legacy MCP method creation always creates an enabled method;
			// its input has no enabled field.
			enabled = true
		}
		method, err := s.SaveMethod(ctx, ex.Actor, ex.WorkspaceID, methodID, input.Name, enabled)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		summary := "Created payment method " + method.Name + "."
		if methodID != "" {
			summary = "Updated payment method " + method.Name + "."
		}
		reference := &usecases.Reference{Type: "payment_method", ID: method.ID}
		switch ex.Surface {
		case usecases.SurfaceAPI:
			if method.ID == "" {
				return usecases.Reply[any]{Data: apiNoContent{}, Summary: summary, Reference: reference}, nil
			}
			return usecases.Reply[any]{Data: method, Summary: summary, Reference: reference}, nil
		case usecases.SurfacePrivateUI:
			result := uiMethodSaveResult{}
			if method.ID != "" {
				saved := method
				result.Method = &saved
			}
			return usecases.Reply[any]{Data: result, Summary: summary, Reference: reference}, nil
		default:
			return usecases.Reply[any]{
				Data:      transactionMethodView{ID: method.ID, Name: method.Name, Enabled: method.Enabled},
				Summary:   summary,
				Reference: reference,
			}, nil
		}
	}, usecases.WithPropose(transactionMethodProposal("Create payment method", "Creates one enabled payment method.", "2026-12-16-method-create-v1")),
		withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "POST",
			Path:          apiPrefix + "/transactions/methods",
			SuccessStatus: 201,
			DecodeRequest: decodeAPICreateMethod,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/settings/transactions/payment-methods",
			SuccessStatus: 201,
			DecodeRequest: decodeUISaveMethod,
		}))
	if err != nil {
		return nil, err
	}
	methodUpdate, err := usecases.Define(meta(
		"transactions_method_update_v1", "Update payment method",
		"Rename or enable or disable an existing payment method.",
		"payment_method.update", "Rename it again or change its enabled state.",
		"payment_methods:update", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionMethodUseCaseInput) (usecases.Reply[any], error) {
		if strings.TrimSpace(input.ID) == "" {
			return usecases.Reply[any]{}, fmt.Errorf("%w: id is required", usecases.ErrInvalidInput)
		}
		method, err := s.SaveMethod(ctx, ex.Actor, ex.WorkspaceID, input.ID, input.Name, input.Enabled)
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{}, transactionAPIError(err)
			}
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		reference := &usecases.Reference{Type: "payment_method", ID: method.ID}
		summary := "Updated payment method " + method.Name + "."
		if ex.Surface == usecases.SurfaceAPI {
			if method.ID == "" {
				return usecases.Reply[any]{Data: apiNoContent{}, Summary: summary, Reference: reference}, nil
			}
			return usecases.Reply[any]{Data: method, Summary: summary, Reference: reference}, nil
		}
		return usecases.Reply[any]{
			Data:      transactionMethodView{ID: method.ID, Name: method.Name, Enabled: method.Enabled},
			Summary:   summary,
			Reference: reference,
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(transactionMethodUseCaseInput)
		methods, err := s.ListMethods(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return nil, transactionUseCaseError(err)
		}
		for _, method := range methods {
			if method.ID == input.ID {
				return transactionProposal("payment_method", 0, "Update payment method "+method.Name, "Changes the name or enabled state of one payment method.", input, hashValues(method.ID, method.Name, method.Enabled))
			}
		}
		return nil, usecases.ErrInvalidInput
	}), withTransactionSurfaces(true, false),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "PUT",
			Path:          apiPrefix + "/transactions/methods",
			SuccessStatus: 200,
			DecodeRequest: decodeAPIUpdateMethod,
		}))
	if err != nil {
		return nil, err
	}
	categoryCreate, err := usecases.Define(meta(
		"transactions_category_create_v1", "Create expense category",
		"Create a workspace expense category.",
		"expense_category.create", "Rename or archive the category if it is no longer used.",
		"expense_categories:create", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionCategoryUseCaseInput) (usecases.Reply[any], error) {
		category, err := s.ChangeCategory(ctx, ex.Actor, ex.WorkspaceID, 0, input.Name, false)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		return s.categoryUseCaseReply(ctx, ex, category, "Created expense category "+category.Name+".")
	}, usecases.WithPropose(transactionMethodProposal("Create expense category", "Creates one workspace expense category.", "2026-12-16-category-create-v1")),
		withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "POST",
			Path:          apiPrefix + "/transactions/categories",
			SuccessStatus: 201,
			DecodeRequest: decodeAPICreateCategory,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/settings/transactions/categories",
			SuccessStatus: 201,
			DecodeRequest: decodeUICreateCategory,
		}))
	if err != nil {
		return nil, err
	}
	categoryRename, err := usecases.Define(meta(
		"transactions_category_rename_v1", "Rename expense category",
		"Rename an existing workspace expense category.",
		"expense_category.rename", "Rename the category back if the prior name is known.",
		"expense_categories:update", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionCategoryUseCaseInput) (usecases.Reply[any], error) {
		categoryID, err := ParseCategoryID(input.CategoryID)
		if err != nil || categoryID <= 0 {
			return usecases.Reply[any]{}, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
		}
		category, err := s.ChangeCategory(ctx, ex.Actor, ex.WorkspaceID, categoryID, input.Name, false)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		return s.categoryUseCaseReply(ctx, ex, category, "Renamed expense category to "+category.Name+".")
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(transactionCategoryUseCaseInput)
		categoryID, err := ParseCategoryID(input.CategoryID)
		if err != nil || categoryID <= 0 {
			return nil, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
		}
		categories, err := s.Categories(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return nil, transactionUseCaseError(err)
		}
		for _, category := range categories {
			if category.ID == categoryID {
				return transactionProposal("expense_category", 0, "Rename expense category "+category.Name, "Changes the name of one expense category.", input, hashValues(category.ID.String(), category.Name, category.Archived))
			}
		}
		return nil, usecases.ErrInvalidInput
	}), withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "PATCH",
			Path:          apiPrefix + "/transactions/categories/{categoryId}",
			SuccessStatus: 200,
			DecodeRequest: decodeAPIRenameCategory,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/settings/transactions/categories/{categoryId}/rename",
			SuccessStatus: 200,
			DecodeRequest: decodeUIRenameCategory,
		}))
	if err != nil {
		return nil, err
	}
	categoryArchive, err := usecases.Define(meta(
		"transactions_category_archive_v1", "Archive expense category",
		"Archive one workspace expense category while preserving its transaction history.",
		"expense_category.archive", "Restore is not exposed by an assistant tool; owner approval or database recovery may be required.",
		"expense_categories:archive", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionCategoryUseCaseInput) (usecases.Reply[any], error) {
		categoryID, err := ParseCategoryID(input.CategoryID)
		if err != nil || categoryID <= 0 {
			return usecases.Reply[any]{}, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
		}
		category, err := s.ChangeCategory(ctx, ex.Actor, ex.WorkspaceID, categoryID, "", true)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		return s.categoryUseCaseReply(ctx, ex, category, "Archived expense category "+category.Name+".")
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(transactionCategoryUseCaseInput)
		categoryID, err := ParseCategoryID(input.CategoryID)
		if err != nil || categoryID <= 0 {
			return nil, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
		}
		categories, err := s.Categories(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return nil, transactionUseCaseError(err)
		}
		for _, category := range categories {
			if category.ID == categoryID {
				return transactionProposal("expense_category", 0, "Archive expense category "+category.Name, "Archives one expense category. Existing entries remain readable.", input, hashValues(category.ID.String(), category.Name, category.Archived))
			}
		}
		return nil, usecases.ErrInvalidInput
	}), withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "DELETE",
			Path:          apiPrefix + "/transactions/categories/{categoryId}",
			SuccessStatus: 200,
			DecodeRequest: decodeAPIArchiveCategory,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/settings/transactions/categories/{categoryId}/archive",
			SuccessStatus: 200,
			DecodeRequest: decodeUIArchiveCategory,
		}))
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(meta(
		"transactions_create_v1", "Create transaction",
		"Create an immutable workspace transaction entry for an incoming or outgoing amount.",
		"transaction.create", "Void the entry after member approval if a correction is required.",
		"transactions:create", usecases.HighRiskAction(usecases.ActionCategoryFinancial),
	), func(ctx context.Context, ex usecases.Execution, input transactionCreateUseCaseInput) (usecases.Reply[any], error) {
		var clientID *clients.ClientID
		if input.ClientID != "" {
			parsed, err := clients.ParseClientID(input.ClientID)
			if err != nil || parsed <= 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
			}
			clientID = &parsed
		}
		var categoryID *CategoryID
		if input.CategoryID != "" {
			parsed, err := ParseCategoryID(input.CategoryID)
			if err != nil || parsed <= 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
			}
			categoryID = &parsed
		}
		replacesID, err := parseEntryLink(input.ReplacesEntryID)
		if err != nil {
			return usecases.Reply[any]{}, err
		}
		refundID, err := parseEntryLink(input.RefundOfEntryID)
		if err != nil {
			return usecases.Reply[any]{}, err
		}
		entry, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, Input{
			Description: input.Description, Direction: input.Direction, AmountMinor: input.AmountMinor,
			Currency: input.Currency, PaymentMethod: input.PaymentMethod, OccurredOn: input.OccurredOn,
			ClientID: clientID, CategoryID: categoryID, Note: input.Note,
			ReplacesEntryID: replacesID, RefundOfEntryID: refundID,
		})
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{}, transactionAPIError(err)
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{}, transactionUIError(err)
			}
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		reference := &usecases.Reference{Type: "transaction", ID: entry.ID.String()}
		summary := "Created transaction entry " + entry.ID.String() + "."
		switch ex.Surface {
		case usecases.SurfaceMCP:
			return usecases.Reply[any]{Data: entry, Summary: summary, Reference: reference}, nil
		case usecases.SurfaceAPI:
			if entry.ID == 0 {
				return usecases.Reply[any]{Data: apiNoContent{}, Summary: summary, Reference: reference}, nil
			}
			return usecases.Reply[any]{Data: entry, Summary: summary, Reference: reference}, nil
		case usecases.SurfacePrivateUI:
			locale := input.Locale
			if locale == "" {
				locale = "en"
			}
			return usecases.Reply[any]{
				Data:      uiTransactionActionResult{OK: true, Entry: uiTransactionEntryOf(entry, locale)},
				Summary:   summary,
				Reference: reference,
			}, nil
		default:
			return usecases.Reply[any]{
				Data:      transactionCreateView{EntryID: entry.ID.String(), Description: entry.Description, AmountMinor: entry.AmountMinor, Currency: entry.Currency},
				Summary:   summary,
				Reference: reference,
			}, nil
		}
	}, usecases.WithPropose(transactionMethodProposal("Create transaction", "Creates one immutable transaction entry.", "2026-12-16-transaction-create-v1")),
		withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "POST",
			Path:          apiPrefix + "/transactions/entries",
			SuccessStatus: 201,
			DecodeRequest: decodeAPICreateTransaction,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/transactions",
			SuccessStatus: 201,
			DecodeRequest: decodeUICreateTransaction,
		}))
	if err != nil {
		return nil, err
	}
	list, err := usecases.Define(readMeta(
		"transactions_list_v1", "List transactions",
		"List one bounded page of authorized workspace transaction entries, optionally filtered by client, direction, dates, or payment method.",
		"transactions:read",
	), func(ctx context.Context, ex usecases.Execution, input transactionListArgs) (usecases.Reply[any], error) {
		if ex.Surface == usecases.SurfaceAPI {
			clientID, err := parseAPIClientID(input.ClientID)
			if err != nil {
				return usecases.Reply[any]{}, transactionAPIError(err)
			}
			categoryID, err := parseAPICategoryID(input.CategoryID)
			if err != nil {
				return usecases.Reply[any]{}, transactionAPIError(err)
			}
			page := input.Page
			if page == 0 {
				page = 1
			}
			entries, err := s.List(ctx, ex.Actor, ex.WorkspaceID, ListFilter{
				Page: page, ClientID: clientID, CategoryID: categoryID,
				Direction: input.Direction, From: input.From, To: input.To,
				PaymentMethod: input.PaymentMethod,
			})
			if err != nil {
				return usecases.Reply[any]{}, transactionAPIError(err)
			}
			if entries == nil {
				entries = []Entry{}
			}
			return usecases.Reply[any]{
				Data:    entries,
				Summary: fmt.Sprintf("Listed %d transaction entr(y/ies).", len(entries)),
			}, nil
		}
		if ex.Surface == usecases.SurfaceMCP {
			// Legacy MCP list is page-based without the assistant limit cap.
			page := input.Page
			if page == 0 {
				page = 1
			}
			filter := ListFilter{Page: page, PaymentMethod: input.PaymentMethod, Direction: input.Direction, From: input.From, To: input.To}
			if strings.TrimSpace(input.ClientID) != "" {
				clientID, parseErr := clients.ParseClientID(input.ClientID)
				if parseErr != nil {
					return usecases.Reply[any]{}, transactionUseCaseError(ErrInvalidInput)
				}
				filter.ClientID = clientID
			}
			if strings.TrimSpace(input.CategoryID) != "" {
				categoryID, parseErr := ParseCategoryID(input.CategoryID)
				if parseErr != nil {
					return usecases.Reply[any]{}, transactionUseCaseError(ErrInvalidInput)
				}
				filter.CategoryID = categoryID
			}
			entries, err := s.List(ctx, ex.Actor, ex.WorkspaceID, filter)
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			if entries == nil {
				entries = []Entry{}
			}
			return usecases.Reply[any]{
				Data:    transactionListPageView{Entries: entries, Page: page},
				Summary: fmt.Sprintf("Listed %d transaction entr(y/ies).", len(entries)),
			}, nil
		}
		entries, total, page, err := s.listTransactionsFromArgs(ctx, ex.Actor, ex.WorkspaceID, input)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[any]{
			Data:    transactionListView{Entries: entries, Total: total, Page: page},
			Summary: fmt.Sprintf("Listed %d of %d transaction entr(y/ies).", len(entries), total),
		}, nil
	}, withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "GET",
			Path:          apiPrefix + "/transactions/entries",
			SuccessStatus: 200,
			DecodeRequest: decodeAPIListTransactions,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "GET",
			Path:          uiPrefix + "/transactions",
			SuccessStatus: 200,
			DecodeRequest: decodeUITransactionList,
		}))
	if err != nil {
		return nil, err
	}
	totals, err := usecases.Define(readMeta(
		"transactions_totals_v1", "Transaction totals",
		"Calculate authorized workspace transaction totals for this month, last month, or a custom date range.",
		"transaction_totals:read",
	), func(ctx context.Context, ex usecases.Execution, input transactionTotalsUseCaseInput) (usecases.Reply[any], error) {
		value, err := s.Totals(ctx, ex.Actor, ex.WorkspaceID, input.Period, input.Start, input.End)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		if ex.Surface == usecases.SurfaceMCP {
			// Legacy MCP totals flatten currencies, methods, and categories
			// into one cursor-paged item list.
			limit := input.Limit
			if limit == 0 {
				limit = 50
			}
			output := mcpTotalsOutput{Period: value.Period, Start: value.Start, End: value.End, Items: make([]mcpTotalsItem, 0, limit)}
			sort.Slice(value.Currencies, func(i, j int) bool { return value.Currencies[i].Currency < value.Currencies[j].Currency })
			lastKey := ""
			full := false
			add := func(key string, item mcpTotalsItem) bool {
				if key <= input.Cursor {
					return true
				}
				if len(output.Items) == limit {
					output.NextCursor = lastKey
					full = true
					return false
				}
				output.Items = append(output.Items, item)
				lastKey = key
				return true
			}
			for _, currency := range value.Currencies {
				prefix := currency.Currency + ":"
				if !add(prefix+"0:", mcpTotalsItem{Kind: "currency", Currency: currency.Currency, MoneyIn: currency.MoneyIn, MoneyOut: currency.MoneyOut, Net: currency.Net}) {
					break
				}
				sort.Slice(currency.Methods, func(i, j int) bool { return currency.Methods[i].ID < currency.Methods[j].ID })
				for _, method := range currency.Methods {
					if !add(prefix+"1:"+method.ID, mcpTotalsItem{Kind: "method", Currency: currency.Currency, ID: method.ID, Name: method.Name, MoneyIn: method.MoneyIn, MoneyOut: method.MoneyOut, Net: method.Net}) {
						break
					}
				}
				if full {
					break
				}
				categoryKey := func(category CategoryTotal) string {
					if category.ID == nil {
						return ""
					}
					return category.ID.String()
				}
				sort.Slice(currency.Categories, func(i, j int) bool { return categoryKey(currency.Categories[i]) < categoryKey(currency.Categories[j]) })
				for _, category := range currency.Categories {
					key := categoryKey(category)
					if !add(prefix+"2:"+key, mcpTotalsItem{Kind: "category", Currency: currency.Currency, ID: key, Name: category.Name, Archived: category.Archived, Uncategorized: category.Uncategorized, MoneyOut: category.MoneyOut}) {
						break
					}
				}
				if full {
					break
				}
			}
			return usecases.Reply[any]{
				Data:    output,
				Summary: fmt.Sprintf("Calculated totals for %d curr(ency/ies).", len(value.Currencies)),
			}, nil
		}
		return usecases.Reply[any]{
			Data:    value,
			Summary: fmt.Sprintf("Calculated totals for %d curr(ency/ies).", len(value.Currencies)),
		}, nil
	}, withTransactionSurfaces(true, false),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "GET",
			Path:          apiPrefix + "/transactions/totals",
			SuccessStatus: 200,
			DecodeRequest: decodeAPITotals,
		}))
	if err != nil {
		return nil, err
	}
	methods, err := usecases.Define(readMeta(
		"transactions_methods_v1", "List payment methods",
		"List the workspace's authorized payment methods and their enabled state.",
		"payment_methods:read",
	), func(ctx context.Context, ex usecases.Execution, input transactionMethodsUseCaseInput) (usecases.Reply[any], error) {
		if ex.Surface == usecases.SurfaceMCP {
			// Legacy MCP methods returns enabled method names one cursor
			// page at a time.
			page, err := s.ListMethodPage(ctx, ex.Actor, ex.WorkspaceID, input.Cursor, true)
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			output := mcpMethodsOutput{Methods: make([]string, 0, 100)}
			for _, method := range page {
				if len(output.Methods) == 100 {
					output.NextCursor = output.Methods[len(output.Methods)-1]
					break
				}
				output.Methods = append(output.Methods, method.ID)
			}
			return usecases.Reply[any]{
				Data:    output,
				Summary: fmt.Sprintf("Listed %d payment method(s).", len(output.Methods)),
			}, nil
		}
		items, err := s.ListMethods(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		if items == nil {
			items = []Method{}
		}
		summary := fmt.Sprintf("Listed %d payment method(s).", len(items))
		switch ex.Surface {
		case usecases.SurfaceAPI:
			return usecases.Reply[any]{Data: items, Summary: summary}, nil
		case usecases.SurfacePrivateUI:
			canCreate, err := s.permissionAllowed(ctx, ex.Actor, ex.WorkspaceID, "payment_methods:create")
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			canUpdate, err := s.permissionAllowed(ctx, ex.Actor, ex.WorkspaceID, "payment_methods:update")
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			return usecases.Reply[any]{
				Data: uiMethodContext{
					WorkspaceID: int64(ex.WorkspaceID), CanRead: true,
					CanCreate: canCreate, CanUpdate: canUpdate, Methods: items,
				},
				Summary: summary,
			}, nil
		default:
			return usecases.Reply[any]{Data: transactionMethodsView{Methods: items}, Summary: summary}, nil
		}
	}, withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "GET",
			Path:          apiPrefix + "/transactions/methods",
			SuccessStatus: 200,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "GET",
			Path:          uiPrefix + "/settings/transactions/payment-methods",
			SuccessStatus: 200,
			DecodeRequest: usecases.DefaultJSONRoute,
		}))
	if err != nil {
		return nil, err
	}
	categories, err := usecases.Define(readMeta(
		"transactions_categories_v1", "List expense categories",
		"List the workspace's authorized expense categories and their archived state.",
		"expense_categories:read",
	), func(ctx context.Context, ex usecases.Execution, input transactionCategoriesUseCaseInput) (usecases.Reply[any], error) {
		if ex.Surface == usecases.SurfaceMCP {
			// Legacy MCP categories pages by 100 within the full list.
			page := input.Page
			if page == 0 {
				page = 1
			}
			items, err := s.Categories(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			if page < 1 || page > 1000000 {
				return usecases.Reply[any]{}, transactionUseCaseError(ErrInvalidInput)
			}
			output := mcpCategoriesOutput{Categories: []Category{}, Page: page}
			start := (page - 1) * 100
			for i := start; i < len(items) && i < start+100; i++ {
				output.Categories = append(output.Categories, items[i])
			}
			return usecases.Reply[any]{
				Data:    output,
				Summary: fmt.Sprintf("Listed %d expense categor(y/ies).", len(output.Categories)),
			}, nil
		}
		items, err := s.Categories(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		if items == nil {
			items = []Category{}
		}
		summary := fmt.Sprintf("Listed %d expense categor(y/ies).", len(items))
		switch ex.Surface {
		case usecases.SurfaceAPI:
			return usecases.Reply[any]{Data: items, Summary: summary}, nil
		case usecases.SurfacePrivateUI:
			canCreate, err := s.permissionAllowed(ctx, ex.Actor, ex.WorkspaceID, "expense_categories:create")
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			canUpdate, err := s.permissionAllowed(ctx, ex.Actor, ex.WorkspaceID, "expense_categories:update")
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			canArchive, err := s.permissionAllowed(ctx, ex.Actor, ex.WorkspaceID, "expense_categories:archive")
			if err != nil {
				return usecases.Reply[any]{}, transactionUseCaseError(err)
			}
			views := make([]uiExpenseCategory, 0, len(items))
			for _, category := range items {
				views = append(views, uiExpenseCategory{ID: category.ID.String(), Name: category.Name, Archived: category.Archived})
			}
			return usecases.Reply[any]{
				Data: uiCategoryContext{
					WorkspaceID: int64(ex.WorkspaceID), CanRead: true,
					CanCreate: canCreate, CanUpdate: canUpdate, CanArchive: canArchive,
					Categories: views,
				},
				Summary: summary,
			}, nil
		default:
			return usecases.Reply[any]{Data: transactionCategoriesView{Categories: items}, Summary: summary}, nil
		}
	}, withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "GET",
			Path:          apiPrefix + "/transactions/categories",
			SuccessStatus: 200,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "GET",
			Path:          uiPrefix + "/settings/transactions/categories",
			SuccessStatus: 200,
			DecodeRequest: usecases.DefaultJSONRoute,
		}))
	if err != nil {
		return nil, err
	}
	methodCheck, err := usecases.Define(readMeta(
		"payment_methods_check_v1", "Check payment method name",
		"Report whether a payment method name is available in the workspace without creating, seeding, or changing anything.",
		"payment_methods:read",
	), func(ctx context.Context, ex usecases.Execution, input transactionMethodCheckUseCaseInput) (usecases.Reply[transactionNameCheckView], error) {
		name := strings.TrimSpace(input.Name)
		available, err := s.PaymentMethodNameAvailable(ctx, ex.Actor, ex.WorkspaceID, name, input.ID)
		if err != nil {
			return usecases.Reply[transactionNameCheckView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[transactionNameCheckView]{
			Data:    transactionNameCheckView{Name: name, Available: available},
			Summary: fmt.Sprintf("Checked payment method name %q.", name),
		}, nil
	}, withTransactionSurfaces(false, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/settings/transactions/payment-methods/check",
			SuccessStatus: 200,
			DecodeRequest: decodeUICheckMethod,
		}))
	if err != nil {
		return nil, err
	}
	categoryCheck, err := usecases.Define(readMeta(
		"expense_category_check_v1", "Check expense category name",
		"Report whether an active expense category name is available in the workspace without creating or changing anything.",
		"expense_categories:read",
	), func(ctx context.Context, ex usecases.Execution, input transactionCategoryCheckUseCaseInput) (usecases.Reply[transactionNameCheckView], error) {
		name := strings.TrimSpace(input.Name)
		var excludeID CategoryID
		if strings.TrimSpace(input.CategoryID) != "" {
			parsed, err := ParseCategoryID(input.CategoryID)
			if err != nil || parsed <= 0 {
				return usecases.Reply[transactionNameCheckView]{}, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
			}
			excludeID = parsed
		}
		available, err := s.CategoryNameAvailable(ctx, ex.Actor, ex.WorkspaceID, name, excludeID)
		if err != nil {
			return usecases.Reply[transactionNameCheckView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[transactionNameCheckView]{
			Data:    transactionNameCheckView{Name: name, Available: available},
			Summary: fmt.Sprintf("Checked expense category name %q.", name),
		}, nil
	}, withTransactionSurfaces(false, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/settings/transactions/categories/check",
			SuccessStatus: 200,
			DecodeRequest: decodeUICheckCategory,
		}))
	if err != nil {
		return nil, err
	}
	update, err := usecases.Define(meta(
		"transactions_update_v1", "Update transaction",
		"Propose a change to one field of an authorized transaction entry. The change does not run until a member approves this exact proposal.",
		"transactions.entry.updated", "Point-in-time restore from an operator-encrypted backup; no in-app undo.",
		"transactions:update", usecases.HighRiskAction(usecases.ActionCategoryFinancial),
	), func(ctx context.Context, ex usecases.Execution, input transactionUpdateUseCaseInput) (usecases.Reply[any], error) {
		if ex.Surface == usecases.SurfacePrivateUI {
			entryID, err := ParseEntryID(input.EntryID)
			if err != nil || entryID <= 0 {
				return usecases.Reply[any]{}, transactionUIError(usecases.ErrInvalidInput)
			}
			updated, err := s.Update(ctx, ex.Actor, ex.WorkspaceID, entryID, UpdateInput{
				ExpectedRevision: input.ExpectedRevision, Field: input.Field, Value: input.Value,
				Kind: input.Kind, Locale: input.Locale,
			})
			if err != nil {
				return usecases.Reply[any]{}, transactionUIError(err)
			}
			return usecases.Reply[any]{
				Data:      uiTransactionActionResult{OK: true, Entry: uiTransactionEntryOf(updated, "en")},
				Summary:   "Updated transaction " + shortTransactionDescription(updated.Description) + ".",
				Reference: &usecases.Reference{Type: "transactions_entry", ID: updated.ID.String()},
			}, nil
		}
		entry, kind, err := s.prepareTransactionUpdate(ctx, ex, input)
		if err != nil {
			return usecases.Reply[any]{}, err
		}
		updated, err := s.Update(ctx, ex.Actor, ex.WorkspaceID, entry.ID, UpdateInput{
			ExpectedRevision: input.ExpectedRevision, Field: input.Field, Value: input.Value, Kind: kind, Locale: input.Locale,
		})
		if err != nil {
			return usecases.Reply[any]{}, transactionMutationUseCaseError(err)
		}
		return usecases.Reply[any]{
			Data:      updated,
			Summary:   "Updated transaction " + shortTransactionDescription(updated.Description) + ".",
			Reference: &usecases.Reference{Type: "transactions_entry", ID: updated.ID.String()},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(transactionUpdateUseCaseInput)
		entry, kind, err := s.prepareTransactionUpdate(ctx, ex, input)
		if err != nil {
			return nil, err
		}
		hash, summary := transactionPrecondition(entry)
		description := shortTransactionDescription(entry.Description)
		canonical, err := json.Marshal(map[string]any{
			"entryId": entry.ID.String(), "expectedRevision": entry.Revision,
			"field": input.Field, "value": input.Value, "kind": kind,
		})
		if err != nil {
			return nil, err
		}
		return workspacetools.Proposal{
			TargetType: "transactions_entry", TargetKey: int64(entry.ID),
			TargetSummary:       fmt.Sprintf("Transaction %s (%s %d %s on %s)", description, entry.Direction, entry.AmountMinor, entry.Currency, entry.OccurredOn),
			Consequences:        fmt.Sprintf("Changes %s on transaction %s. No other fields change. The entry must still be at revision %d.", input.Field, description, entry.Revision),
			PreconditionHash:    hash,
			PreconditionSummary: summary,
			Arguments:           canonical,
		}, nil
	}), withTransactionSurfaces(false, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/transactions/{entryId}/update-field",
			SuccessStatus: 200,
			DecodeRequest: decodeUIUpdateTransactionField,
		}))
	if err != nil {
		return nil, err
	}
	void, err := usecases.Define(meta(
		"transactions_void_v1", "Void a transaction",
		"Propose voiding one authorized transaction entry with a reason. Voiding preserves the original entry and records the correction. The change does not run until a member approves this exact proposal unless a security-approved Unrestricted exception applies.",
		"transactions.entry.voided", "Voids the entry while preserving the original row. Restoration requires point-in-time restore from an operator-encrypted backup; no in-app unvoid.",
		"transactions:void", usecases.HighRiskAction(usecases.ActionCategoryFinancial),
	), func(ctx context.Context, ex usecases.Execution, input transactionVoidUseCaseInput) (usecases.Reply[any], error) {
		if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI || ex.Surface == usecases.SurfaceMCP {
			entryID, err := ParseEntryID(input.EntryID)
			if err != nil || entryID <= 0 {
				if ex.Surface == usecases.SurfaceAPI {
					return usecases.Reply[any]{}, transactionAPIError(identity.ErrNotFound)
				}
				if ex.Surface == usecases.SurfaceMCP {
					return usecases.Reply[any]{}, transactionUseCaseError(usecases.ErrInvalidInput)
				}
				return usecases.Reply[any]{}, transactionUIError(usecases.ErrInvalidInput)
			}
			updated, err := s.Void(ctx, ex.Actor, ex.WorkspaceID, entryID, strings.TrimSpace(input.Reason), input.Kind)
			if err != nil {
				if ex.Surface == usecases.SurfaceAPI {
					return usecases.Reply[any]{}, transactionAPIError(err)
				}
				if ex.Surface == usecases.SurfaceMCP {
					return usecases.Reply[any]{}, transactionUseCaseError(err)
				}
				return usecases.Reply[any]{}, transactionUIError(err)
			}
			reference := &usecases.Reference{Type: "transactions_entry", ID: updated.ID.String()}
			summary := "Voided transaction " + shortTransactionDescription(updated.Description) + "."
			if ex.Surface == usecases.SurfaceMCP {
				return usecases.Reply[any]{Data: updated, Summary: summary, Reference: reference}, nil
			}
			if ex.Surface == usecases.SurfaceAPI {
				if updated.ID == 0 {
					return usecases.Reply[any]{Data: apiNoContent{}, Summary: summary, Reference: reference}, nil
				}
				return usecases.Reply[any]{Data: updated, Summary: summary, Reference: reference}, nil
			}
			return usecases.Reply[any]{
				Data:      uiTransactionActionResult{OK: true, Entry: uiTransactionEntryOf(updated, "en")},
				Summary:   summary,
				Reference: reference,
			}, nil
		}
		entry, kind, err := s.prepareTransactionVoid(ctx, ex, input)
		if err != nil {
			return usecases.Reply[any]{}, err
		}
		updated, err := s.Void(ctx, ex.Actor, ex.WorkspaceID, entry.ID, strings.TrimSpace(input.Reason), kind)
		if err != nil {
			return usecases.Reply[any]{}, transactionVoidUseCaseError(err)
		}
		return usecases.Reply[any]{
			Data:      updated,
			Summary:   "Voided transaction " + shortTransactionDescription(updated.Description) + ".",
			Reference: &usecases.Reference{Type: "transactions_entry", ID: updated.ID.String()},
		}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(transactionVoidUseCaseInput)
		entry, kind, err := s.prepareTransactionVoid(ctx, ex, input)
		if err != nil {
			return nil, err
		}
		hash, summary := transactionVoidPrecondition(entry)
		description := shortTransactionDescription(entry.Description)
		encoded, err := json.Marshal(map[string]any{
			"entryId": entry.ID.String(), "reason": strings.TrimSpace(input.Reason), "kind": kind,
		})
		if err != nil {
			return nil, err
		}
		return workspacetools.Proposal{
			TargetType: "transactions_entry", TargetKey: int64(entry.ID),
			TargetSummary:       fmt.Sprintf("Transaction %s (%s %d %s on %s)", description, entry.Direction, entry.AmountMinor, entry.Currency, entry.OccurredOn),
			Consequences:        fmt.Sprintf("Voids transaction %s with reason %q. The original entry is preserved and excluded from active totals; no in-app unvoid exists. The entry must still be at revision %d and not voided.", description, strings.TrimSpace(input.Reason), entry.Revision),
			PreconditionHash:    hash,
			PreconditionSummary: summary,
			Arguments:           encoded,
		}, nil
	}), withTransactionSurfaces(true, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: "POST",
			Path:          apiPrefix + "/transactions/entries/{entryId}/void",
			SuccessStatus: 200,
			DecodeRequest: decodeAPIVoidTransaction,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "POST",
			Path:          uiPrefix + "/transactions/{entryId}/void",
			SuccessStatus: 200,
			DecodeRequest: decodeUIVoidTransaction,
		}))
	if err != nil {
		return nil, err
	}
	void.ExceptionCandidate = true
	settings, err := usecases.Define(readMeta(
		"transaction_settings_get_v1", "Read transaction settings",
		"Read the workspace transaction feature state and the member's payment-method and expense-category permissions.",
		identity.Permission("transactions:read"),
	), func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[TransactionSettingsView], error) {
		value, err := s.TransactionSettings(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[TransactionSettingsView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[TransactionSettingsView]{
			Data:    value,
			Summary: "Read transaction settings.",
		}, nil
	}, withTransactionSurfaces(false, true),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: "GET",
			Path:          uiPrefix + "/settings/transactions",
			SuccessStatus: 200,
			DecodeRequest: usecases.DefaultJSONRoute,
		}))
	if err != nil {
		return nil, err
	}
	methodList, err := usecases.Define(readMeta(
		"transactions_method_list_v1", "List payment methods with state",
		"Page through payment method IDs, names, and enabled states.",
		"payment_methods:read",
	), func(ctx context.Context, ex usecases.Execution, input transactionMethodsUseCaseInput) (usecases.Reply[any], error) {
		page, err := s.ListMethodPage(ctx, ex.Actor, ex.WorkspaceID, input.Cursor, false)
		if err != nil {
			return usecases.Reply[any]{}, transactionUseCaseError(err)
		}
		output := mcpMethodListOutput{Methods: make([]Method, 0, 100)}
		for _, method := range page {
			if len(output.Methods) == 100 {
				output.NextCursor = output.Methods[len(output.Methods)-1].ID
				break
			}
			output.Methods = append(output.Methods, method)
		}
		return usecases.Reply[any]{
			Data:    output,
			Summary: fmt.Sprintf("Listed %d payment method(s).", len(output.Methods)),
		}, nil
	}, withMCPOnly())
	if err != nil {
		return nil, err
	}
	descriptors := []*usecases.Descriptor{
		methodCreate, methodUpdate, methodCheck, categoryCreate, categoryRename, categoryArchive, categoryCheck,
		list, totals, methods, methodList, categories, create, update, void, settings,
	}
	// Descriptors whose IDs carry a legacy MCP tool also expose the MCP
	// surface; the rest keep their assistant/API/UI surfaces only.
	mcpIDs := map[string]bool{
		"transactions_list_v1": true, "transactions_totals_v1": true,
		"transactions_methods_v1": true, "transactions_method_create_v1": true,
		"transactions_method_update_v1": true, "transactions_create_v1": true,
		"transactions_categories_v1": true, "transactions_category_create_v1": true,
		"transactions_category_rename_v1": true, "transactions_category_archive_v1": true,
		"transactions_void_v1": true,
	}
	for _, descriptor := range descriptors {
		if mcpIDs[descriptor.ID] {
			withMCP()(descriptor)
		}
	}
	return descriptors, nil
}

// prepareTransactionUpdate validates the update input and resolves the entry
// kind so a proposal and execution agree on which entry class is targeted.
func (s *Service) prepareTransactionUpdate(ctx context.Context, ex usecases.Execution, input transactionUpdateUseCaseInput) (Entry, string, error) {
	if input.ExpectedRevision < 1 || strings.TrimSpace(input.Field) == "" || (input.Value == "" && input.Field != "note") {
		return Entry{}, "", fmt.Errorf("%w: entryId, expectedRevision, field, and value are required", usecases.ErrInvalidInput)
	}
	switch input.Field {
	case "description", "direction", "amount", "currency", "payment_method", "occurred_on", "client_id", "category_id", "note":
	default:
		return Entry{}, "", fmt.Errorf("%w: field is not supported", usecases.ErrInvalidInput)
	}
	entryID, err := ParseEntryID(input.EntryID)
	if err != nil || entryID <= 0 {
		return Entry{}, "", fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
	}
	entry, err := s.transactionEntryForUseCase(ctx, ex.Actor, ex.WorkspaceID, entryID)
	if err != nil {
		return Entry{}, "", err
	}
	kind := transactionEntryKind(entry)
	if input.Kind != "" && input.Kind != kind {
		return Entry{}, "", fmt.Errorf("%w: kind does not match the entry", usecases.ErrInvalidInput)
	}
	return entry, kind, nil
}

func (s *Service) prepareTransactionVoid(ctx context.Context, ex usecases.Execution, input transactionVoidUseCaseInput) (Entry, string, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || strings.TrimSpace(input.EntryID) == "" {
		return Entry{}, "", fmt.Errorf("%w: entryId and reason are required", usecases.ErrInvalidInput)
	}
	if input.Kind != "" && input.Kind != "refund" && input.Kind != "non_refund" {
		return Entry{}, "", fmt.Errorf("%w: kind is invalid", usecases.ErrInvalidInput)
	}
	entryID, err := ParseEntryID(input.EntryID)
	if err != nil || entryID <= 0 {
		return Entry{}, "", fmt.Errorf("%w: entryId is invalid", usecases.ErrInvalidInput)
	}
	entry, err := s.transactionEntryForUseCase(ctx, ex.Actor, ex.WorkspaceID, entryID)
	if err != nil {
		return Entry{}, "", err
	}
	if entry.VoidedAt != "" {
		return Entry{}, "", workspacetools.ErrPreconditionFailed
	}
	kind := transactionVoidKind(entry)
	if input.Kind != "" && input.Kind != kind {
		return Entry{}, "", fmt.Errorf("%w: kind does not match the entry", usecases.ErrInvalidInput)
	}
	return entry, kind, nil
}

func (s *Service) transactionEntryForUseCase(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID) (Entry, error) {
	entries, total, err := s.ListPage(ctx, actor, workspaceID, ListFilter{Page: 1, Limit: 1, EntryID: entryID})
	if err != nil {
		return Entry{}, transactionUseCaseError(err)
	}
	if total == 0 || len(entries) == 0 {
		return Entry{}, identity.ErrForbidden
	}
	return entries[0], nil
}

func transactionEntryKind(entry Entry) string {
	if entry.RefundOfEntryID != 0 {
		return "refund"
	}
	return "non_refund"
}

func shortTransactionDescription(description string) string {
	description = strings.TrimSpace(description)
	if runes := []rune(description); len(runes) > 80 {
		return string(runes[:80])
	}
	return description
}

func transactionMethodProposal(summary, consequences, hash string) func(context.Context, usecases.Execution, any) (any, error) {
	return func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		return transactionProposal("transactions", 0, summary, consequences, value, hash)
	}
}

func transactionProposal(targetType string, targetKey int64, summary, consequences string, input any, hash string) (workspacetools.Proposal, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: targetType, TargetKey: targetKey, TargetSummary: summary,
		Consequences: consequences, PreconditionHash: hash, PreconditionSummary: summary, Arguments: raw,
	}, nil
}

func hashValues(values ...any) string {
	raw, _ := json.Marshal(values)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func transactionUseCaseError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: %w", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrLastMethod), errors.Is(err, ErrDuplicateCategory), errors.Is(err, ErrActiveRefunds):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func transactionMutationUseCaseError(err error) error {
	switch {
	case errors.Is(err, ErrConflict):
		return fmt.Errorf("%w: %v", workspacetools.ErrPreconditionFailed, err)
	case errors.Is(err, identity.ErrNotFound):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	default:
		return transactionUseCaseError(err)
	}
}

func transactionVoidUseCaseError(err error) error {
	switch {
	case errors.Is(err, ErrActiveRefunds), errors.Is(err, ErrInvalidInput):
		return fmt.Errorf("%w: %v", workspacetools.ErrPreconditionFailed, err)
	case errors.Is(err, identity.ErrNotFound):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	default:
		return transactionUseCaseError(err)
	}
}
