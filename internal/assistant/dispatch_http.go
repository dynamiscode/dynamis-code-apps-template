package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"strconv"
	"strings"
	"time"
)

// HTTPDispatcher sends opaque run references and the one-time delegation
// secret to the separately deployed assistant worker over the private service
// boundary. It never sends prompts or provider credentials.
type HTTPDispatcher struct {
	BaseURL    string
	Credential string
	Client     *http.Client
}

func NewHTTPDispatcher(baseURL, credential string) *HTTPDispatcher {
	return &HTTPDispatcher{BaseURL: strings.TrimRight(baseURL, "/"), Credential: credential, Client: &http.Client{Timeout: 20 * time.Second}}
}

func (d *HTTPDispatcher) client() *http.Client {
	if d.Client != nil {
		return d.Client
	}
	return http.DefaultClient
}

func (d *HTTPDispatcher) Dispatch(ctx context.Context, request DispatchRequest) error {
	if d.BaseURL == "" || d.Credential == "" {
		return &DispatchError{Code: "dispatch_unavailable"}
	}
	body, err := json.Marshal(map[string]any{
		"workspaceId":      int64(request.WorkspaceID),
		"conversationId":   request.ConversationID,
		"runId":            request.RunID,
		"startIntentId":    request.StartIntentID,
		"delegationSecret": request.DelegationSecret,
	})
	if err != nil {
		return &DispatchError{Code: "dispatch_failed"}
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, d.BaseURL+"/runs", bytes.NewReader(body))
	if err != nil {
		return &DispatchError{Code: "dispatch_unavailable"}
	}
	httpRequest.Header.Set("Authorization", "Bearer "+d.Credential)
	httpRequest.Header.Set("Content-Type", "application/json")
	response, err := d.client().Do(httpRequest)
	if err != nil {
		// A network interruption after the worker may have accepted the start
		// is ambiguous and must be reconciled by run ID rather than retried as
		// a new run.
		return &DispatchError{Code: "dispatch_unknown", Ambiguous: true, Err: err}
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return nil
	}
	if response.StatusCode >= 500 || response.StatusCode == http.StatusTooManyRequests || response.StatusCode == http.StatusRequestTimeout {
		return &DispatchError{Code: "dispatch_unknown", Ambiguous: true}
	}
	if response.StatusCode == http.StatusConflict {
		// Deterministic workflow-ID reuse for the same run is not a new run.
		return nil
	}
	return &DispatchError{Code: "dispatch_rejected"}
}

func (d *HTTPDispatcher) Cancel(ctx context.Context, workspaceID identity.WorkspaceID, runID int64) error {
	if d.BaseURL == "" || d.Credential == "" {
		return errors.New("assistant worker is not configured")
	}
	body, _ := json.Marshal(map[string]any{"workspaceId": int64(workspaceID)})
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, d.BaseURL+"/runs/"+strconv.FormatInt(runID, 10)+"/cancel", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpRequest.Header.Set("Authorization", "Bearer "+d.Credential)
	httpRequest.Header.Set("Content-Type", "application/json")
	response, err := d.client().Do(httpRequest)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1024))
	if response.StatusCode >= 300 {
		return errors.New("assistant worker cancel failed")
	}
	return nil
}
