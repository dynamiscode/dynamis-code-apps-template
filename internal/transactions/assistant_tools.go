package transactions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func transactionPrecondition(entry Entry) (string, string) {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d|%d", entry.ID, entry.Revision)))
	return hex.EncodeToString(hash[:]), fmt.Sprintf("Transaction revision %d.", entry.Revision)
}

type transactionListArgs struct {
	Query         string `json:"query,omitempty"`
	Page          int    `json:"page,omitempty"`
	Limit         int    `json:"limit,omitempty"`
	ClientID      string `json:"clientId,omitempty"`
	CategoryID    string `json:"categoryId,omitempty"`
	Direction     string `json:"direction,omitempty"`
	From          string `json:"from,omitempty"`
	To            string `json:"to,omitempty"`
	PaymentMethod string `json:"paymentMethod,omitempty"`
	Search        string `json:"search,omitempty"`
}

// listTransactionsFromArgs applies the assistant list query contract and
// returns the bounded page plus its total. Both the legacy workspace tool and
// the registered use case share this path.
func (s *Service) listTransactionsFromArgs(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, args transactionListArgs) ([]Entry, int, int, error) {
	var filter ListFilter
	if strings.TrimSpace(args.Query) != "" {
		values, parseErr := url.ParseQuery(strings.TrimSpace(args.Query))
		if parseErr != nil {
			return nil, 0, 0, ErrInvalidInput
		}
		parsed, parseErr := ParseListQuery(values)
		if parseErr != nil {
			return nil, 0, 0, ErrInvalidInput
		}
		filter = parsed.Filter
		if filter.Limit > 20 {
			filter.Limit = 20
		}
	} else {
		page, limit := args.Page, args.Limit
		if page < 0 || limit < 0 || limit > 20 {
			return nil, 0, 0, ErrInvalidInput
		}
		if page == 0 {
			page = 1
		}
		if limit == 0 {
			limit = 20
		}
		var categoryID CategoryID
		if strings.TrimSpace(args.CategoryID) != "" {
			parsed, err := ParseCategoryID(args.CategoryID)
			if err != nil || parsed <= 0 {
				return nil, 0, 0, ErrInvalidInput
			}
			categoryID = parsed
		}
		filter = ListFilter{
			Page: page, Limit: limit,
			ClientID:      clients.ParseClientIDOrZero(args.ClientID),
			CategoryID:    categoryID,
			Direction:     args.Direction,
			From:          args.From,
			To:            args.To,
			PaymentMethod: args.PaymentMethod,
			Search:        strings.TrimSpace(args.Search),
		}
	}
	entries, total, err := s.ListPage(ctx, actor, workspaceID, filter)
	if err != nil {
		return nil, 0, 0, err
	}
	return entries, total, filter.Page, nil
}

func transactionVoidKind(entry Entry) string {
	if entry.RefundOfEntryID != 0 {
		return "refund"
	}
	return "non_refund"
}

func transactionVoidPrecondition(entry Entry) (string, string) {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d|%d|%s", entry.ID, entry.Revision, entry.VoidedAt)))
	return hex.EncodeToString(hash[:]), fmt.Sprintf("Transaction revision %d, voided state %q.", entry.Revision, entry.VoidedAt)
}
