package catalog

import (
	"errors"
	"testing"
	"time"
)

func TestGroupSessionStartDaylightSaving(t *testing.T) {
	for _, test := range []struct {
		name, local, offset string
		want                time.Time
		invalid             bool
	}{
		{"ordinary", "2026-01-15T10:00", "", time.Date(2026, 1, 15, 15, 0, 0, 0, time.UTC), false},
		{"gap", "2026-03-08T02:30", "", time.Time{}, true},
		{"gap with offset", "2026-03-08T02:30", "-05:00", time.Time{}, true},
		{"ambiguous", "2026-11-01T01:30", "", time.Time{}, true},
		{"first occurrence", "2026-11-01T01:30", "-04:00", time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC), false},
		{"second occurrence", "2026-11-01T01:30", "-05:00", time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC), false},
		{"wrong offset", "2026-11-01T01:30", "-06:00", time.Time{}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := GroupSessionStart(test.local, test.offset, "America/New_York")
			if test.invalid {
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("got %v, %v", got, err)
				}
				return
			}
			if err != nil || !got.Equal(test.want) {
				t.Fatalf("got %v, %v; want %v", got, err, test.want)
			}
		})
	}
}
