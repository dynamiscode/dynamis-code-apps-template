package mail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPostmarkTrackedSend(t *testing.T) {
	ref := strings.Repeat("a", 64)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		data, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/email" || !strings.Contains(string(data), `"Metadata":{"invite_ref":"`+ref+`"}`) || strings.Contains(string(data), `"invite_ref":"secret-token"`) {
			t.Errorf("unexpected request: %s", data)
		}
		_, _ = io.WriteString(w, `{"ErrorCode":0}`)
	}))
	defer server.Close()
	sender, _ := NewPostmark(server.URL, "token", "from@example.com", "")
	if err := sender.SendTracked(context.Background(), "to@example.com", "subject", "secret-token", ref); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d", calls)
	}
	if err := sender.SendTracked(context.Background(), "to@example.com", "subject", "body", "secret-token"); err == nil {
		t.Fatal("accepted invalid reference")
	}
	if calls != 1 {
		t.Fatalf("invalid reference caused send")
	}
}

func TestPostmarkSubmissionAccepted(t *testing.T) {
	ref := strings.Repeat("a", 64)
	matching := fmt.Sprintf(`{"TotalCount":1,"Messages":[{"Recipients":["to@example.com"],"Metadata":{"invite_ref":%q}}]}`, ref)
	tests := []struct {
		name, body    string
		status        int
		want, wantErr bool
	}{
		{"hit", matching, 200, true, false},
		{"no match or expired", `{"TotalCount":0,"Messages":[]}`, 200, false, false},
		{"wrong metadata", strings.Replace(matching, ref, strings.Repeat("b", 64), 1), 200, false, false},
		{"wrong recipient", strings.Replace(matching, "to@example.com", "other@example.com", 1), 200, false, false},
		{"ambiguous", strings.Replace(matching, `"TotalCount":1`, `"TotalCount":2`, 1), 200, false, false},
		{"malformed", `{"TotalCount":1`, 200, false, true},
		{"missing fields", `{}`, 200, false, true},
		{"oversized", strings.Repeat(" ", 65537), 200, false, true},
		{"rate limit", "secret-token", 429, false, true},
		{"server error", "secret-token", 500, false, true},
		{"redirect", "secret-token", 302, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				q := r.URL.Query()
				if r.Method != http.MethodGet || r.URL.Path != "/messages/outbound" || q.Get("count") != "1" || q.Get("offset") != "0" || q.Get("metadata_invite_ref") != ref || q.Get("recipient") != "to@example.com" || r.Header.Get("X-Postmark-Server-Token") != "token" {
					t.Errorf("unexpected lookup: %s %s", r.Method, r.URL.String())
				}
				w.Header().Set("Location", "/redirected")
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()
			sender, _ := NewPostmark(server.URL, "token", "from@example.com", "")
			got, err := sender.SubmissionAccepted(context.Background(), "to@example.com", ref)
			if got != tt.want || (err != nil) != tt.wantErr || err != nil && strings.Contains(err.Error(), "secret-token") {
				t.Fatalf("got %v, %v", got, err)
			}
			if calls != 1 {
				t.Fatalf("calls = %d", calls)
			}
		})
	}
}

type trackingResolver struct {
	sender Sender
	err    error
	calls  int
}

func (r *trackingResolver) Send(context.Context, string, string, string) error { return nil }
func (r *trackingResolver) SenderFor(context.Context, string) (Sender, error) {
	r.calls++
	return r.sender, r.err
}

type plainSubmissionSender struct{}

func (plainSubmissionSender) Send(context.Context, string, string, string) error { return nil }

type unsupportedWorkspaceRouter struct{ calls int }

func (r *unsupportedWorkspaceRouter) Send(context.Context, string, string, string) error {
	return errors.New("unexpected direct send")
}
func (r *unsupportedWorkspaceRouter) SendFor(context.Context, string, string, string, string) error {
	r.calls++
	return nil
}
func (r *unsupportedWorkspaceRouter) Available() bool { return true }

func TestUnsupportedWorkspaceTrackingFallsBackToRouter(t *testing.T) {
	router := &unsupportedWorkspaceRouter{}
	tracker, supported, err := ResolveSubmissionTracker(context.Background(), router, "workspace")
	if err != nil || supported || tracker != nil || router.calls != 0 {
		t.Fatalf("tracker=%v supported=%v err=%v calls=%d", tracker, supported, err, router.calls)
	}
	if err := SendFor(context.Background(), router, "workspace", "to@example.com", "subject", "body"); err != nil || router.calls != 1 {
		t.Fatalf("fallback err=%v calls=%d", err, router.calls)
	}
}
func TestInvitationResolutionFailureIsRedacted(t *testing.T) {
	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	router := &trackingResolver{err: fmt.Errorf("private-provider-detail: %w", ErrNotConfigured)}
	err := SendInvitationFor(t.Context(), logger, router, "workspace", "private-recipient", "subject", "private-link", "private-reference")
	if !errors.Is(err, ErrNotConfigured) || router.calls != 1 {
		t.Fatalf("resolution calls=%d err=%v", router.calls, err)
	}
	if strings.Contains(log.String(), "private") || !strings.Contains(log.String(), "stage=resolve reason=not_configured") {
		t.Fatalf("unexpected log %q", log.String())
	}
}

func TestResolveSubmissionTracker(t *testing.T) {
	postmark, _ := NewPostmark("http://example.com", "token", "from@example.com", "")
	for _, tt := range []struct {
		name      string
		sender    Sender
		err       error
		supported bool
	}{
		{"postmark", postmark, nil, true}, {"unsupported", plainSubmissionSender{}, nil, false}, {"failure", nil, errors.New("resolution failed"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := &trackingResolver{sender: tt.sender, err: tt.err}
			tracker, supported, err := ResolveSubmissionTracker(context.Background(), r, "workspace")
			if supported != tt.supported || (err != nil) != (tt.err != nil) || (tracker != nil) != tt.supported || r.calls != 1 {
				t.Fatalf("tracker=%v supported=%v err=%v calls=%d", tracker, supported, err, r.calls)
			}
		})
	}
}
