package clients

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrListQueryInvalid reports an invalid clients list query. The private UI
// list handler and assistant tools/references share this parser.
var ErrListQueryInvalid = errors.New("client list query is invalid")

type ListQueryFilter struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

type ListQueryResult struct {
	Input   ListInput
	Filters []ListQueryFilter
}

const listQueryArchiveField = "archiveStatus"

var listQueryBuiltinKinds = map[string]string{
	FieldDisplayName: FieldTypeText,
	FieldEmail:       FieldTypeText,
	FieldPhone:       FieldTypeText,
	FieldNotes:       FieldTypeText,
	FieldCreatedAt:   FieldTypeDate,
	FieldUpdatedAt:   FieldTypeDate,
}

var listQueryKeys = map[string]bool{
	"q": true, "sort": true, "order": true, "archived": true,
	"page": true, "limit": true, "match": true, "filter": true,
}

func listQueryFieldKind(field string, fields []Field) (string, bool) {
	if kind, ok := listQueryBuiltinKinds[field]; ok {
		return kind, true
	}
	for _, custom := range fields {
		if custom.ID.String() == field {
			return custom.Type, true
		}
	}
	if field == listQueryArchiveField {
		return FieldTypeSingleChoice, true
	}
	return "", false
}

func listQueryOpsForKind(kind string) []string {
	ops := []string{OpEquals}
	switch kind {
	case FieldTypeNumber, FieldTypeDate:
		ops = append(ops, OpBefore, OpAfter, OpBetween)
	case FieldTypeText:
		ops = append(ops, OpContains)
	}
	return append(ops, OpIsEmpty)
}

func listQueryFilterValueValid(field, kind, value string, fields []Field, choices map[string][]Option) bool {
	if value == "" {
		return false
	}
	for _, custom := range fields {
		if custom.ID.String() != field {
			continue
		}
		switch custom.Type {
		case FieldTypeYesNo:
			return value == "true" || value == "false"
		case FieldTypeSingleChoice:
			valid := map[string]bool{}
			for _, option := range choices[field] {
				valid[option.ID.String()] = true
			}
			for _, part := range strings.Split(value, ",") {
				if !valid[part] {
					return false
				}
			}
			return true
		}
		return true
	}
	return true
}

// ParseListQuery validates a clients list query with the same semantics the
// clients screen relies on.
func ParseListQuery(values url.Values, fields []Field, choices map[string][]Option) (ListQueryResult, error) {
	fail := func() (ListQueryResult, error) { return ListQueryResult{}, ErrListQueryInvalid }
	for key, entries := range values {
		if !listQueryKeys[key] {
			return fail()
		}
		if key != "filter" && len(entries) > 1 {
			return fail()
		}
	}
	out := ListQueryResult{}
	sort := values.Get("sort")
	if sort != "" {
		if _, ok := listQueryFieldKind(sort, fields); !ok || sort == listQueryArchiveField {
			return fail()
		}
	}
	order := values.Get("order")
	if order != "" && order != "asc" && order != "desc" || order == "desc" && sort == "" {
		return fail()
	}
	archived := values.Get("archived")
	if !ValidArchivedSelector(archived) {
		return fail()
	}
	page := 1
	if raw := values.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > MaxListPage {
			return fail()
		}
		page = n
	}
	limit := 50
	if raw := values.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return fail()
		}
		limit = n
	}
	search := strings.TrimSpace(values.Get("q"))
	if utf8.RuneCountInString(search) > 200 {
		return fail()
	}
	match := values.Get("match")
	if match == "" {
		match = MatchAll
	}
	if match != MatchAll && match != MatchAny {
		return fail()
	}
	input := ListInput{Page: page, Limit: limit, Search: search, Match: match, Archived: archived}
	if sort != "" {
		input.Sort = SortInput{Field: sort, Descending: order == "desc"}
	}
	rawFilters := values["filter"]
	if len(rawFilters) > 20 {
		return fail()
	}
	for _, raw := range rawFilters {
		parts := strings.SplitN(raw, ":", 3)
		if len(parts) != 3 || utf8.RuneCountInString(raw) > 1024 {
			return fail()
		}
		field, op, value := parts[0], parts[1], parts[2]
		kind, known := listQueryFieldKind(field, fields)
		if !known {
			return fail()
		}
		allowed := false
		for _, candidate := range listQueryOpsForKind(kind) {
			if candidate == op {
				allowed = true
			}
		}
		if !allowed {
			return fail()
		}
		if field == listQueryArchiveField {
			if archived != "" || op != OpEquals ||
				(value != ArchivedActive && value != ArchivedOnly && value != ArchivedAll) {
				return fail()
			}
			archived = value
			input.Archived = value
		} else if op != OpIsEmpty {
			if !listQueryFilterValueValid(field, kind, value, fields, choices) {
				return fail()
			}
			if op == OpBetween {
				between := strings.Split(value, ",")
				if len(between) != 2 || between[0] == "" || between[1] == "" {
					return fail()
				}
			}
			input.Filters = append(input.Filters, FilterInput{Field: field, Op: op, Value: value})
			out.Filters = append(out.Filters, ListQueryFilter{Field: field, Op: op, Value: value})
		} else {
			input.Filters = append(input.Filters, FilterInput{Field: field, Op: op, Value: value})
			out.Filters = append(out.Filters, ListQueryFilter{Field: field, Op: op, Value: value})
		}
	}
	if input.Archived == "" {
		input.Archived = ArchivedActive
	}
	out.Input = input
	return out, nil
}

// EncodeListQuery returns a canonical filter query without page or limit so a
// list reference represents all matching authorized records.
func EncodeListQuery(input ListInput) string {
	values := url.Values{}
	if strings.TrimSpace(input.Search) != "" {
		values.Set("q", strings.TrimSpace(input.Search))
	}
	if input.Sort.Field != "" {
		values.Set("sort", input.Sort.Field)
		if input.Sort.Descending {
			values.Set("order", "desc")
		}
	}
	if input.Archived != "" {
		values.Set("archived", input.Archived)
	}
	if input.Match != "" {
		values.Set("match", input.Match)
	}
	for _, filter := range input.Filters {
		values.Add("filter", filter.Field+":"+filter.Op+":"+filter.Value)
	}
	return values.Encode()
}
