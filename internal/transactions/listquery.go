package transactions

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
)

// ErrListQueryInvalid reports an invalid transactions list query.
var ErrListQueryInvalid = errors.New("transaction list query is invalid")

var listQueryKeys = map[string]bool{
	"q": true, "direction": true, "payment_method": true, "category_id": true,
	"client_id": true, "entry_id": true, "refund_of_entry_id": true,
	"from": true, "to": true, "sort": true, "order": true, "page": true, "limit": true,
	"details": true, "client_q": true, "client_page": true,
}

type ListQueryResult struct {
	Filter     ListFilter
	Search     string
	DetailID   string
	ClientQ    string
	ClientPage int
}

// ParseListQuery validates a transactions list query with the same semantics
// the transactions screen relies on.
func ParseListQuery(values url.Values) (ListQueryResult, error) {
	fail := func() (ListQueryResult, error) { return ListQueryResult{}, ErrListQueryInvalid }
	for key, entries := range values {
		if !listQueryKeys[key] || len(entries) != 1 {
			return fail()
		}
	}
	out := ListQueryResult{ClientPage: 1}
	out.Filter = ListFilter{Page: 1, Limit: 100}
	out.Search = strings.TrimSpace(values.Get("q"))
	if utf8.RuneCountInString(out.Search) > 200 {
		return fail()
	}
	out.Filter.Search = out.Search
	out.Filter.Direction = values.Get("direction")
	if out.Filter.Direction != "" && out.Filter.Direction != "in" && out.Filter.Direction != "out" {
		return fail()
	}
	out.Filter.PaymentMethod = values.Get("payment_method")
	if len(out.Filter.PaymentMethod) > 128 {
		return fail()
	}
	out.Filter.From = values.Get("from")
	out.Filter.To = values.Get("to")
	for _, d := range []string{out.Filter.From, out.Filter.To} {
		if d != "" {
			parsed, err := time.Parse("2006-01-02", d)
			if err != nil || parsed.Format("2006-01-02") != d {
				return fail()
			}
		}
	}
	if out.Filter.From != "" && out.Filter.To != "" && out.Filter.From > out.Filter.To {
		return fail()
	}
	out.Filter.Sort = values.Get("sort")
	switch out.Filter.Sort {
	case "", "date", "direction", "amount", "method", "category", "client", "note", "status":
	default:
		return fail()
	}
	out.Filter.Order = values.Get("order")
	if out.Filter.Order != "" && out.Filter.Order != "asc" && out.Filter.Order != "desc" {
		return fail()
	}
	if raw := values.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 1000000 {
			return fail()
		}
		out.Filter.Page = n
	}
	if raw := values.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return fail()
		}
		out.Filter.Limit = n
	}
	if v := values.Get("category_id"); v != "" {
		id, err := ParseCategoryID(v)
		if err != nil {
			return fail()
		}
		out.Filter.CategoryID = id
	}
	if v := values.Get("client_id"); v != "" {
		id, err := clients.ParseClientID(v)
		if err != nil {
			return fail()
		}
		out.Filter.ClientID = id
	}
	if v := values.Get("entry_id"); v != "" {
		id, err := ParseEntryID(v)
		if err != nil {
			return fail()
		}
		out.Filter.EntryID = id
	}
	if v := values.Get("refund_of_entry_id"); v != "" {
		id, err := ParseEntryID(v)
		if err != nil {
			return fail()
		}
		out.Filter.RefundOfEntryID = id
	}
	out.DetailID = values.Get("details")
	out.ClientQ = strings.TrimSpace(values.Get("client_q"))
	if utf8.RuneCountInString(out.ClientQ) > 200 {
		return fail()
	}
	if raw := values.Get("client_page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > clients.MaxListPage {
			return fail()
		}
		out.ClientPage = n
	}
	return out, nil
}

// EncodeListQuery returns a canonical filter query without page or limit so a
// list reference represents all matching authorized records.
func EncodeListQuery(filter ListFilter) string {
	values := url.Values{}
	if strings.TrimSpace(filter.Search) != "" {
		values.Set("q", strings.TrimSpace(filter.Search))
	}
	if filter.Direction != "" {
		values.Set("direction", filter.Direction)
	}
	if filter.PaymentMethod != "" {
		values.Set("payment_method", filter.PaymentMethod)
	}
	if filter.CategoryID != 0 {
		values.Set("category_id", filter.CategoryID.String())
	}
	if filter.ClientID != 0 {
		values.Set("client_id", filter.ClientID.String())
	}
	if filter.EntryID != 0 {
		values.Set("entry_id", filter.EntryID.String())
	}
	if filter.RefundOfEntryID != 0 {
		values.Set("refund_of_entry_id", filter.RefundOfEntryID.String())
	}
	if filter.From != "" {
		values.Set("from", filter.From)
	}
	if filter.To != "" {
		values.Set("to", filter.To)
	}
	if filter.Sort != "" {
		values.Set("sort", filter.Sort)
	}
	if filter.Order != "" {
		values.Set("order", filter.Order)
	}
	return values.Encode()
}
