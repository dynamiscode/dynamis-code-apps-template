package config

import "testing"

func TestLoadPrivateUIFrom(t *testing.T) {
	tests := []struct {
		name   string
		token  string
		origin string
		valid  bool
	}{
		{name: "valid", token: "secret-token_123", origin: "https://example.com", valid: true},
		{name: "loopback", token: "secret", origin: "http://localhost:8080", valid: true},
		{name: "missing token", origin: "https://example.com"},
		{name: "spaces in token", token: "secret token", origin: "https://example.com"},
		{name: "newline in token", token: "secret\n", origin: "https://example.com"},
		{name: "missing origin", token: "secret"},
		{name: "origin with path", token: "secret", origin: "https://example.com/app"},
		{name: "insecure origin", token: "secret", origin: "http://example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			credential, err := LoadPrivateUIFrom(func(key string) (string, bool) {
				return tt.token, key == "GO_UI_SERVICE_TOKEN" && tt.token != ""
			}, tt.origin)
			if tt.valid {
				if err != nil || credential != tt.token {
					t.Fatalf("got credential %q, error %v", credential, err)
				}
			} else if err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}
