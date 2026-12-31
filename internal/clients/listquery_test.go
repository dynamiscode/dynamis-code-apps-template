package clients

import (
	"errors"
	"net/url"
	"strconv"
	"testing"
)

func TestClientListFilterLimit(t *testing.T) {
	query := url.Values{"archived": {"all"}}
	for count := 1; count <= 21; count++ {
		query.Add("filter", "displayName:contains:client:"+strconv.Itoa(count))
		if count < 19 {
			continue
		}
		result, err := ParseListQuery(query, nil, nil)
		if count == 21 {
			if !errors.Is(err, ErrListQueryInvalid) || len(result.Filters) != 0 {
				t.Fatalf("expected rejection without partial results, got %+v, %v", result, err)
			}
			continue
		}
		if err != nil || len(result.Filters) != count || len(result.Input.Filters) != count || result.Input.Archived != ArchivedAll {
			t.Fatalf("%d filters with archive scope: got %+v, %v", count, result, err)
		}
	}
}
