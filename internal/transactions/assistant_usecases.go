package transactions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	Description   string `json:"description"`
	Direction     string `json:"direction"`
	AmountMinor   int64  `json:"amountMinor"`
	Currency      string `json:"currency"`
	PaymentMethod string `json:"paymentMethod"`
	OccurredOn    string `json:"occurredOn"`
	ClientID      string `json:"clientId,omitempty"`
	CategoryID    string `json:"categoryId,omitempty"`
	Note          string `json:"note,omitempty"`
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

// AssistantUseCases registers transaction mutations available to the assistant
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
	methodCreate, err := usecases.Define(meta(
		"transactions_method_create_v1", "Create payment method",
		"Create an enabled payment method in the workspace.",
		"payment_method.create", "Disable or rename the method if it is no longer used.",
		"payment_methods:create", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionMethodUseCaseInput) (usecases.Reply[transactionMethodView], error) {
		method, err := s.SaveMethod(ctx, ex.Actor, ex.WorkspaceID, "", input.Name, input.Enabled)
		if err != nil {
			return usecases.Reply[transactionMethodView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[transactionMethodView]{
			Data:      transactionMethodView{ID: method.ID, Name: method.Name, Enabled: method.Enabled},
			Summary:   "Created payment method " + method.Name + ".",
			Reference: &usecases.Reference{Type: "payment_method", ID: method.ID},
		}, nil
	}, usecases.WithPropose(transactionMethodProposal("Create payment method", "Creates one enabled payment method.", "2026-12-16-method-create-v1")))
	if err != nil {
		return nil, err
	}
	methodUpdate, err := usecases.Define(meta(
		"transactions_method_update_v1", "Update payment method",
		"Rename or enable or disable an existing payment method.",
		"payment_method.update", "Rename it again or change its enabled state.",
		"payment_methods:update", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionMethodUseCaseInput) (usecases.Reply[transactionMethodView], error) {
		if strings.TrimSpace(input.ID) == "" {
			return usecases.Reply[transactionMethodView]{}, fmt.Errorf("%w: id is required", usecases.ErrInvalidInput)
		}
		method, err := s.SaveMethod(ctx, ex.Actor, ex.WorkspaceID, input.ID, input.Name, input.Enabled)
		if err != nil {
			return usecases.Reply[transactionMethodView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[transactionMethodView]{
			Data:      transactionMethodView{ID: method.ID, Name: method.Name, Enabled: method.Enabled},
			Summary:   "Updated payment method " + method.Name + ".",
			Reference: &usecases.Reference{Type: "payment_method", ID: method.ID},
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
	}))
	if err != nil {
		return nil, err
	}
	categoryCreate, err := usecases.Define(meta(
		"transactions_category_create_v1", "Create expense category",
		"Create a workspace expense category.",
		"expense_category.create", "Rename or archive the category if it is no longer used.",
		"expense_categories:create", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionCategoryUseCaseInput) (usecases.Reply[transactionCategoryView], error) {
		category, err := s.ChangeCategory(ctx, ex.Actor, ex.WorkspaceID, 0, input.Name, false)
		if err != nil {
			return usecases.Reply[transactionCategoryView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[transactionCategoryView]{
			Data:      transactionCategoryView{ID: category.ID.String(), Name: category.Name, Archived: category.Archived},
			Summary:   "Created expense category " + category.Name + ".",
			Reference: &usecases.Reference{Type: "expense_category", ID: category.ID.String()},
		}, nil
	}, usecases.WithPropose(transactionMethodProposal("Create expense category", "Creates one workspace expense category.", "2026-12-16-category-create-v1")))
	if err != nil {
		return nil, err
	}
	categoryRename, err := usecases.Define(meta(
		"transactions_category_rename_v1", "Rename expense category",
		"Rename an existing workspace expense category.",
		"expense_category.rename", "Rename the category back if the prior name is known.",
		"expense_categories:update", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionCategoryUseCaseInput) (usecases.Reply[transactionCategoryView], error) {
		categoryID, err := ParseCategoryID(input.CategoryID)
		if err != nil || categoryID <= 0 {
			return usecases.Reply[transactionCategoryView]{}, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
		}
		category, err := s.ChangeCategory(ctx, ex.Actor, ex.WorkspaceID, categoryID, input.Name, false)
		if err != nil {
			return usecases.Reply[transactionCategoryView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[transactionCategoryView]{
			Data:      transactionCategoryView{ID: category.ID.String(), Name: category.Name, Archived: category.Archived},
			Summary:   "Renamed expense category to " + category.Name + ".",
			Reference: &usecases.Reference{Type: "expense_category", ID: category.ID.String()},
		}, nil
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
	}))
	if err != nil {
		return nil, err
	}
	categoryArchive, err := usecases.Define(meta(
		"transactions_category_archive_v1", "Archive expense category",
		"Archive one workspace expense category while preserving its transaction history.",
		"expense_category.archive", "Restore is not exposed by an assistant tool; owner approval or database recovery may be required.",
		"expense_categories:archive", usecases.OrdinaryAction(),
	), func(ctx context.Context, ex usecases.Execution, input transactionCategoryUseCaseInput) (usecases.Reply[transactionCategoryView], error) {
		categoryID, err := ParseCategoryID(input.CategoryID)
		if err != nil || categoryID <= 0 {
			return usecases.Reply[transactionCategoryView]{}, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
		}
		category, err := s.ChangeCategory(ctx, ex.Actor, ex.WorkspaceID, categoryID, "", true)
		if err != nil {
			return usecases.Reply[transactionCategoryView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[transactionCategoryView]{
			Data:      transactionCategoryView{ID: category.ID.String(), Name: category.Name, Archived: category.Archived},
			Summary:   "Archived expense category " + category.Name + ".",
			Reference: &usecases.Reference{Type: "expense_category", ID: category.ID.String()},
		}, nil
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
	}))
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(meta(
		"transactions_create_v1", "Create transaction",
		"Create an immutable workspace transaction entry for an incoming or outgoing amount.",
		"transaction.create", "Void the entry after member approval if a correction is required.",
		"transactions:create", usecases.HighRiskAction(usecases.ActionCategoryFinancial),
	), func(ctx context.Context, ex usecases.Execution, input transactionCreateUseCaseInput) (usecases.Reply[transactionCreateView], error) {
		var clientID *clients.ClientID
		if input.ClientID != "" {
			parsed, err := clients.ParseClientID(input.ClientID)
			if err != nil {
				return usecases.Reply[transactionCreateView]{}, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
			}
			clientID = &parsed
		}
		var categoryID *CategoryID
		if input.CategoryID != "" {
			parsed, err := ParseCategoryID(input.CategoryID)
			if err != nil {
				return usecases.Reply[transactionCreateView]{}, fmt.Errorf("%w: categoryId is invalid", usecases.ErrInvalidInput)
			}
			categoryID = &parsed
		}
		entry, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, Input{
			Description: input.Description, Direction: input.Direction, AmountMinor: input.AmountMinor,
			Currency: input.Currency, PaymentMethod: input.PaymentMethod, OccurredOn: input.OccurredOn,
			ClientID: clientID, CategoryID: categoryID, Note: input.Note,
		})
		if err != nil {
			return usecases.Reply[transactionCreateView]{}, transactionUseCaseError(err)
		}
		return usecases.Reply[transactionCreateView]{
			Data:      transactionCreateView{EntryID: entry.ID.String(), Description: entry.Description, AmountMinor: entry.AmountMinor, Currency: entry.Currency},
			Summary:   "Created transaction entry " + entry.ID.String() + ".",
			Reference: &usecases.Reference{Type: "transaction", ID: entry.ID.String()},
		}, nil
	}, usecases.WithPropose(transactionMethodProposal("Create transaction", "Creates one immutable transaction entry.", "2026-12-16-transaction-create-v1")))
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{methodCreate, methodUpdate, categoryCreate, categoryRename, categoryArchive, create}, nil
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
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrLastMethod), errors.Is(err, ErrDuplicateCategory), errors.Is(err, ErrActiveRefunds):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}
