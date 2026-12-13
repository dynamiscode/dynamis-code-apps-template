package transactions

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

var ErrRefundReadRequired = errors.Join(identity.ErrForbidden, errors.New("unrestricted transaction read access required"))

func (s *Service) requireAllRefundsReadable(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
	if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
		return ErrRefundReadRequired
	}
	return nil
}

func (s *Service) requireRelatedRead(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permission identity.Permission) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
	if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) requireClientRead(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, clientID clients.ClientID) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if err != nil {
		return identity.ErrForbidden
	}
	var creator sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT created_by_user_id FROM clients WHERE workspace_id = $1 AND id = $2`, workspace, clientID).Scan(&creator); errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidInput
	} else if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(creator.Int64)}) {
		return ErrInvalidInput
	}
	return nil
}

func (s *Service) requireEntryAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, entryID EntryID, permission identity.Permission) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
	if err != nil {
		return identity.ErrForbidden
	}
	var creator identity.UserID
	if err := tx.QueryRowContext(ctx, `SELECT created_by FROM transactions_entries WHERE workspace_id = $1 AND id = $2`, workspace, entryID).Scan(&creator); errors.Is(err, sql.ErrNoRows) {
		return errors.Join(identity.ErrNotFound, ErrInvalidInput)
	} else if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
		if permission != "transactions:read" {
			readPlan, readErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "transactions:read")
			if readErr == nil && readPlan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
				return identity.ErrForbidden
			}
		}
		return errors.Join(identity.ErrNotFound, ErrInvalidInput)
	}
	return nil
}

// entryPredicate compiles supported transaction conditions before pagination.
func entryPredicate(plan identity.ResourceAccessPlan, alias string, args *[]any) string {
	return creatorPredicate(plan, alias+".created_by", args)
}

func creatorPredicate(plan identity.ResourceAccessPlan, column string, args *[]any) string {
	for _, grant := range plan.Grants {
		if len(grant) == 0 {
			return "1 = 1"
		}
	}
	var alternatives []string
	for _, grant := range plan.Grants {
		var conditions []string
		for _, condition := range grant {
			switch condition {
			case identity.RoleConditionCreatedByCurrentMember:
				*args = append(*args, plan.UserID)
				conditions = append(conditions, column+" = $"+strconv.Itoa(len(*args)))
			default:
				conditions = append(conditions, "1 = 0")
			}
		}
		alternatives = append(alternatives, "("+strings.Join(conditions, " AND ")+")")
	}
	if len(alternatives) == 0 {
		return "1 = 0"
	}
	return "(" + strings.Join(alternatives, " OR ") + ")"
}

type outputAccess struct {
	transactions, clients                  identity.ResourceAccessPlan
	currency, methods, categories, members bool
}

func (s *Service) outputAccess(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, transactions identity.ResourceAccessPlan) outputAccess {
	result := outputAccess{transactions: transactions}
	result.clients, _ = s.auth.PlanResourceAccess(ctx, actor, workspace, "clients:read")
	allowed := func(permission identity.Permission) bool {
		plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, permission)
		return err == nil && plan.Allows(identity.ResourceAttributes{})
	}
	result.currency = allowed("currencies:read")
	result.methods = allowed("payment_methods:read")
	result.categories = allowed("expense_categories:read")
	result.members = allowed("members:read")
	return result
}

func (s *Service) maskEntries(ctx context.Context, workspace identity.WorkspaceID, access outputAccess, entries []Entry) error {
	for i := range entries {
		entry := &entries[i]
		entry.OwnEntry = entry.CreatedBy != 0 && entry.CreatedBy == access.transactions.UserID
		if !access.currency {
			entry.Currency = ""
		}
		if !access.methods {
			entry.PaymentMethod, entry.PaymentMethodName = "", ""
		}
		if !access.categories {
			entry.CategoryID, entry.CategoryName = nil, ""
		}
		if !access.members {
			entry.CreatedBy, entry.VoidedBy = 0, 0
		}
		if entry.ClientID != nil {
			var creator sql.NullInt64
			err := s.db.QueryRowContext(ctx, `SELECT created_by_user_id FROM clients WHERE workspace_id = $1 AND id = $2`, workspace, *entry.ClientID).Scan(&creator)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err != nil || !access.clients.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(creator.Int64)}) {
				entry.ClientID = nil
			}
		}
		for _, linked := range []*EntryID{&entry.ReplacesEntryID, &entry.RefundOfEntryID} {
			if *linked == 0 {
				continue
			}
			var creator identity.UserID
			err := s.db.QueryRowContext(ctx, `SELECT created_by FROM transactions_entries WHERE workspace_id = $1 AND id = $2`, workspace, *linked).Scan(&creator)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err != nil || !access.transactions.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
				*linked = 0
			}
		}
	}
	return nil
}

func (s *Service) visibleEntry(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, plan identity.ResourceAccessPlan, entry Entry) (Entry, error) {
	plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "transactions:read")
	if errors.Is(err, identity.ErrForbidden) || (err == nil && !plan.Allows(identity.ResourceAttributes{CreatedBy: entry.CreatedBy})) {
		return Entry{}, nil
	}
	if err != nil {
		return Entry{}, err
	}
	entries := []Entry{entry}
	if err := s.maskEntries(ctx, workspace, s.outputAccess(ctx, actor, workspace, plan), entries); err != nil {
		return Entry{}, err
	}
	return entries[0], nil
}
