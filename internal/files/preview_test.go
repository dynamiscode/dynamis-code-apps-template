package files

import "testing"

func TestPreviewableMIME(t *testing.T) {
	for _, mimeType := range []string{"image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf", "text/plain"} {
		if !PreviewableMIME(mimeType) {
			t.Errorf("PreviewableMIME(%q) = false, want true", mimeType)
		}
	}
	for _, mimeType := range []string{"text/csv", "text/html", "image/svg+xml", "application/octet-stream", ""} {
		if PreviewableMIME(mimeType) {
			t.Errorf("PreviewableMIME(%q) = true, want false", mimeType)
		}
	}
}
