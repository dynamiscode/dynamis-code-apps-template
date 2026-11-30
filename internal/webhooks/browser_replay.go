package webhooks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

var ErrBrowserReplay = errors.New("webhook form expired or already submitted")

type browserForm struct {
	Session   string               `json:"session"`
	Workspace identity.WorkspaceID `json:"workspace"`
	Action    string               `json:"action"`
	Target    int64                `json:"target"`
	Expires   int64                `json:"expires"`
}

type BrowserMutation struct {
	Token     string
	SessionID string
}

// BrowserForm issues a session-bound form token; target zero permits a write-only ID input.
func (s *Service) BrowserForm(sessionID string, workspaceID identity.WorkspaceID, action string, target WebhookID) (string, error) {
	data, err := json.Marshal(browserForm{Session: sessionID, Workspace: workspaceID, Action: action, Target: int64(target), Expires: time.Now().Add(time.Hour).Unix()})
	if err != nil {
		return "", err
	}
	sealed, version, err := s.secrets.Seal(string(data))
	if err != nil {
		return "", err
	}
	return strconv.Itoa(version) + "." + sealed, nil
}

func (s *Service) consumeBrowserForm(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, action string, target WebhookID, mutation *BrowserMutation, payload any) error {
	if mutation == nil {
		return nil
	}
	versionText, sealed, ok := strings.Cut(mutation.Token, ".")
	version, err := strconv.Atoi(versionText)
	if !ok || err != nil {
		return ErrBrowserReplay
	}
	plain, err := s.secrets.Open(version, sealed)
	if err != nil {
		return ErrBrowserReplay
	}
	var form browserForm
	if json.Unmarshal([]byte(plain), &form) != nil || form.Session != mutation.SessionID || form.Workspace != workspaceID || form.Action != action || (form.Target != 0 && form.Target != int64(target)) || form.Expires <= time.Now().Unix() {
		return ErrBrowserReplay
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	keyHash := sha256.Sum256([]byte(mutation.Token))
	requestHash := sha256.Sum256(encoded)
	now := time.Now().UTC()
	result, err := s.exec(ctx, tx, `INSERT INTO idempotency_records (key_hash, principal_kind, principal_key, workspace_id, operation, request_hash, result_json, created_at, expires_at)
		VALUES (?, 'user', ?, ?, ?, ?, '{}', ?, ?) ON CONFLICT DO NOTHING`,
		hex.EncodeToString(keyHash[:]), actor.UserID, workspaceID, "webhook.browser."+action, hex.EncodeToString(requestHash[:]), stamp(now), stamp(time.Unix(form.Expires, 0).UTC().Add(time.Hour)))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrBrowserReplay
	}
	return nil
}
