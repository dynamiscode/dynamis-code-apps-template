package files

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestNewStoreS3CapabilityWarning(t *testing.T) {
	for _, tc := range []struct {
		name      string
		confirmed bool
		versioned bool
		warn      bool
	}{
		{"neither capability", false, false, true},
		{"unconfirmed put", false, true, true},
		{"unversioned snapshots", true, false, true},
		{"both capabilities", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			_, err := NewStore(context.Background(), config.Storage{
				Driver:                  config.StorageS3,
				S3Region:                "us-east-1",
				S3ConfirmedPutSemantics: tc.confirmed,
				S3VersionedSnapshots:    tc.versioned,
			}, logger)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(logs.String(), "S3 file writes blocked"); got != tc.warn {
				t.Fatalf("capability warning present = %t, want %t; logs: %s", got, tc.warn, logs.String())
			}
		})
	}
}
