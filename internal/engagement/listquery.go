package engagement

import (
	"errors"
	"net/url"
	"strconv"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// ErrListQueryInvalid reports an invalid engagements list query.
var ErrListQueryInvalid = errors.New("engagement list query is invalid")

var listQueryKeys = map[string]bool{
	"q": true, "stage": true, "assignee": true, "sort": true, "direction": true, "page": true,
}

// ParseListQuery validates an engagements list query with the same semantics
// the engagements screen relies on.
func ParseListQuery(values url.Values) (ListInput, error) {
	fail := func() (ListInput, error) { return ListInput{}, ErrListQueryInvalid }
	for key, entries := range values {
		if !listQueryKeys[key] || len(entries) != 1 {
			return fail()
		}
	}
	input := ListInput{Page: 1, Limit: 25, Search: values.Get("q"), Sort: values.Get("sort"), Direction: values.Get("direction")}
	if utf8.RuneCountInString(input.Search) > 200 {
		return fail()
	}
	if raw := values.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > clients.MaxListPage {
			return fail()
		}
		input.Page = n
	}
	if raw := values.Get("stage"); raw != "" {
		input.StageID = ParseStageID(raw)
		if input.StageID == 0 {
			return fail()
		}
	}
	if raw := values.Get("assignee"); raw != "" {
		var user identity.UserID
		if raw != "unassigned" {
			parsed, err := identity.ParseUserID(raw)
			if err != nil {
				return fail()
			}
			user = parsed
		}
		input.AssigneeID = &user
	}
	return input, nil
}

// EncodeListQuery returns a canonical filter query without page so a list
// reference represents all matching authorized records.
func EncodeListQuery(input ListInput) string {
	values := url.Values{}
	if input.Search != "" {
		values.Set("q", input.Search)
	}
	if input.StageID != 0 {
		values.Set("stage", input.StageID.String())
	}
	if input.AssigneeID != nil {
		if *input.AssigneeID == 0 {
			values.Set("assignee", "unassigned")
		} else {
			values.Set("assignee", input.AssigneeID.String())
		}
	}
	if input.Sort != "" {
		values.Set("sort", input.Sort)
	}
	if input.Direction != "" {
		values.Set("direction", input.Direction)
	}
	return values.Encode()
}
