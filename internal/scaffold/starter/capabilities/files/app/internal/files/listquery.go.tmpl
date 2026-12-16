package files

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// ErrListQueryInvalid reports an invalid files list query.
var ErrListQueryInvalid = errors.New("file list query is invalid")

var listQueryKeys = map[string]bool{
	"q": true, "search": true, "mime": true, "min_size": true, "max_size": true,
	"sort": true, "page": true, "limit": true, "match": true,
}

type ListQueryResult struct {
	Input ListInput
	Sort  string
}

// ParseListQuery validates a files list query with the same semantics the
// files screen relies on.
func ParseListQuery(values url.Values) (ListQueryResult, error) {
	fail := func() (ListQueryResult, error) { return ListQueryResult{}, ErrListQueryInvalid }
	for key, entries := range values {
		if !listQueryKeys[key] || len(entries) > 1 {
			return fail()
		}
	}
	search := strings.TrimSpace(values.Get("q"))
	if search == "" {
		search = strings.TrimSpace(values.Get("search"))
	}
	mimeType := strings.TrimSpace(values.Get("mime"))
	if len(search) > 200 || len(mimeType) > 128 {
		return fail()
	}
	sort := values.Get("sort")
	if sort == "" {
		sort = "-created_at"
	}
	field := strings.TrimPrefix(sort, "-")
	if field != "original_name" && field != "size" && field != "created_at" {
		return fail()
	}
	page := 1
	if raw := values.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 1000000 {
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
	match := values.Get("match")
	if match == "" {
		match = "all"
	}
	if match != "all" && match != "any" {
		return fail()
	}
	input := ListInput{
		Limit: limit, Page: page, Search: search, MIME: mimeType,
		Sort: field, Match: match, Descending: strings.HasPrefix(sort, "-"),
	}
	parseSize := func(raw string) (*int64, bool) {
		if raw == "" {
			return nil, true
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			return nil, false
		}
		return &n, true
	}
	minSize, okMin := parseSize(values.Get("min_size"))
	maxSize, okMax := parseSize(values.Get("max_size"))
	if !okMin || !okMax || minSize != nil && maxSize != nil && *minSize > *maxSize {
		return fail()
	}
	input.MinSize, input.MaxSize = minSize, maxSize
	return ListQueryResult{Input: input, Sort: sort}, nil
}

// EncodeListQuery returns a canonical filter query without page or limit so a
// list reference represents all matching authorized records.
func EncodeListQuery(input ListInput) string {
	values := url.Values{}
	if strings.TrimSpace(input.Search) != "" {
		values.Set("q", strings.TrimSpace(input.Search))
	}
	if input.MIME != "" {
		values.Set("mime", input.MIME)
	}
	if input.MinSize != nil {
		values.Set("min_size", strconv.FormatInt(*input.MinSize, 10))
	}
	if input.MaxSize != nil {
		values.Set("max_size", strconv.FormatInt(*input.MaxSize, 10))
	}
	sort := input.Sort
	if input.Descending {
		sort = "-" + sort
	}
	if sort != "" {
		values.Set("sort", sort)
	}
	if input.Match != "" {
		values.Set("match", input.Match)
	}
	return values.Encode()
}
