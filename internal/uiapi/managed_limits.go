package uiapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedLimitsJSON struct {
	Descendants   *int64 `json:"descendants"`
	Memberships   *int64 `json:"memberships"`
	Clients       *int64 `json:"clients"`
	RetainedBytes *int64 `json:"retainedBytes"`
}

type managedLimitSourceJSON struct {
	WorkspaceName string `json:"workspaceName"`
	managedLimitsJSON
}

type managedLimitsContextJSON struct {
	WorkspaceID    int64                    `json:"workspaceId"`
	TargetID       int64                    `json:"targetId"`
	TargetName     string                   `json:"targetName"`
	Direct         managedLimitsJSON        `json:"direct"`
	Inherited      []managedLimitSourceJSON `json:"inherited"`
	Editable       bool                     `json:"editable"`
	Revision       int64                    `json:"revision"`
	ClientsEnabled bool                     `json:"clientsEnabled"`
	FilesEnabled   bool                     `json:"filesEnabled"`
}

type managedLimitsSaveRequestJSON struct {
	Descendants   *string `json:"descendants,omitempty"`
	Memberships   *string `json:"memberships,omitempty"`
	Clients       *string `json:"clients,omitempty"`
	RetainedBytes *string `json:"retainedBytes,omitempty"`
	Revision      *int64  `json:"revision,omitempty"`
	ReviewToken   string  `json:"reviewToken,omitempty"`
}

type managedLimitsPreviewResultJSON struct {
	ReviewToken string            `json:"reviewToken"`
	Limits      managedLimitsJSON `json:"limits"`
	Revision    int64             `json:"revision"`
	ExpiresAt   string            `json:"expiresAt"`
}

// managedLimitsReviewClaims binds a limits review token to the actor, the
// managing workspace, the target, the resolved proposed limits, the
// revision they were previewed at, and an expiry. The token is
// HMAC-signed with the internal service credential, which only the
// server-side frontend and this service share.
type managedLimitsReviewClaims struct {
	ActorUserID int64             `json:"actorUserId"`
	WorkspaceID int64             `json:"workspaceId"`
	TargetID    int64             `json:"targetId"`
	Revision    int64             `json:"revision"`
	Limits      managedLimitsJSON `json:"limits"`
	ExpiresAt   int64             `json:"expiresAt"`
}

const managedLimitsReviewTTL = 15 * time.Minute

// managedLimitsActor authenticates a session in the managing workspace,
// mirroring the legacy page: WorkspaceRead there, then the identity service
// enforces the applicable ManagementLimits grant on the target.
func (h *Handler) managedLimitsActor(w http.ResponseWriter, r *http.Request) (identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Principal{}, 0, false
	}
	parsedTarget, err := strconv.ParseInt(r.PathValue("targetId"), 10, 64)
	if err != nil || parsedTarget <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", requestID(r))
		return identity.Principal{}, 0, false
	}
	actor, err := h.identity.Authorize(r.Context(), session.UserID, identity.WorkspaceID(parsedWorkspace), identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "limits-denied", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, 0, false
	}
	return actor, identity.WorkspaceID(parsedTarget), true
}

func limitsJSON(limits identity.ManagedWorkspaceLimits) managedLimitsJSON {
	return managedLimitsJSON{
		Descendants: limits.Descendants, Memberships: limits.Memberships,
		Clients: limits.Clients, RetainedBytes: limits.RetainedBytes,
	}
}

func (h *Handler) managedLimitsContext(w http.ResponseWriter, r *http.Request, actor identity.Principal, targetID identity.WorkspaceID) (managedLimitsContextJSON, bool) {
	view, err := h.identity.ManagedLimits(r.Context(), actor, targetID)
	if err != nil {
		writeManagedLimitsProblem(w, r, err)
		return managedLimitsContextJSON{}, false
	}
	features, err := h.identity.InstalledManagedFeatures(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "limits-failed", "Workspace settings could not be loaded.", requestID(r))
		return managedLimitsContextJSON{}, false
	}
	enabled := map[string]bool{}
	for _, feature := range features {
		enabled[feature] = true
	}
	result := managedLimitsContextJSON{
		WorkspaceID: int64(actor.WorkspaceID), TargetID: int64(targetID),
		TargetName: view.WorkspaceName, Direct: limitsJSON(view.Direct),
		Inherited: make([]managedLimitSourceJSON, 0, len(view.Inherited)),
		Editable:  view.Editable, Revision: view.Revision,
		ClientsEnabled: enabled["clients"], FilesEnabled: enabled["files"],
	}
	for _, source := range view.Inherited {
		result.Inherited = append(result.Inherited, managedLimitSourceJSON{
			WorkspaceName: source.WorkspaceName, managedLimitsJSON: limitsJSON(source.Limits),
		})
	}
	return result, true
}

func (h *Handler) managedLimits(w http.ResponseWriter, r *http.Request) {
	actor, targetID, ok := h.managedLimitsActor(w, r)
	if !ok {
		return
	}
	context, ok := h.managedLimitsContext(w, r, actor, targetID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, context)
}

func parseManagedLimitField(value string) (*int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 {
		return nil, identity.ErrInvalidProfile
	}
	return &n, nil
}

func writeManagedLimitsFields(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:limits-invalid", "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.", "instance": "urn:request:" + requestID(r),
		"code": "limits-invalid", "requestId": requestID(r), "fields": fields,
	})
}

// proposedManagedLimits loads the current context and resolves a
// save/preview/apply request into the final ceilings it would store:
// disabled features keep their stored values, matching the legacy page,
// which never submitted those fields. Invalid fields are a 422 and a
// missing or mismatched revision is the existing 409 limits-stale.
func (h *Handler) proposedManagedLimits(w http.ResponseWriter, r *http.Request, actor identity.Principal, targetID identity.WorkspaceID, input managedLimitsSaveRequestJSON) (identity.ManagedWorkspaceLimits, bool, bool, bool) {
	current, ok := h.managedLimitsContext(w, r, actor, targetID)
	if !ok {
		return identity.ManagedWorkspaceLimits{}, false, false, false
	}
	if !current.Editable {
		writeProblem(w, http.StatusForbidden, "limits-not-editable", "Only the direct managing workspace can change these limits.", requestID(r))
		return identity.ManagedWorkspaceLimits{}, false, false, false
	}
	keepClients := !current.ClientsEnabled
	keepRetained := !current.FilesEnabled
	fields := map[string]string{}
	parse := func(name string, value *string, keep bool) *int64 {
		if value == nil || keep {
			return nil
		}
		parsed, err := parseManagedLimitField(*value)
		if err != nil {
			fields[name] = "Enter a non-negative whole number or leave the field blank."
		}
		return parsed
	}
	limits := identity.ManagedWorkspaceLimits{
		Descendants:   parse("descendants", input.Descendants, false),
		Memberships:   parse("memberships", input.Memberships, false),
		Clients:       parse("clients", input.Clients, keepClients),
		RetainedBytes: parse("retainedBytes", input.RetainedBytes, keepRetained),
	}
	if keepClients {
		limits.Clients = current.Direct.Clients
	}
	if keepRetained {
		limits.RetainedBytes = current.Direct.RetainedBytes
	}
	if len(fields) > 0 {
		writeManagedLimitsFields(w, r, fields)
		return identity.ManagedWorkspaceLimits{}, false, false, false
	}
	if input.Revision == nil || *input.Revision < 0 || *input.Revision != current.Revision {
		writeProblem(w, http.StatusConflict, "limits-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", requestID(r))
		return identity.ManagedWorkspaceLimits{}, false, false, false
	}
	return limits, keepClients, keepRetained, true
}

func (h *Handler) issueManagedLimitsReviewToken(actor identity.Principal, targetID identity.WorkspaceID, limits identity.ManagedWorkspaceLimits, revision int64, now time.Time) string {
	claims := managedLimitsReviewClaims{
		ActorUserID: int64(actor.UserID), WorkspaceID: int64(actor.WorkspaceID), TargetID: int64(targetID),
		Revision: revision, Limits: limitsJSON(limits), ExpiresAt: now.Add(managedLimitsReviewTTL).Unix(),
	}
	payload, _ := json.Marshal(claims)
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(h.secret))
	mac.Write([]byte(encoded))
	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (h *Handler) verifyManagedLimitsReviewToken(token string, actor identity.Principal, targetID identity.WorkspaceID, limits identity.ManagedWorkspaceLimits, revision int64, now time.Time) bool {
	encoded, signature, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}
	mac := hmac.New(sha256.New, []byte(h.secret))
	mac.Write([]byte(encoded))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(signature), []byte(expected)) != 1 {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	var claims managedLimitsReviewClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return false
	}
	if claims.ActorUserID != int64(actor.UserID) || claims.WorkspaceID != int64(actor.WorkspaceID) || claims.TargetID != int64(targetID) || claims.Revision != revision || claims.ExpiresAt <= now.Unix() {
		return false
	}
	want, _ := json.Marshal(limitsJSON(limits))
	got, _ := json.Marshal(claims.Limits)
	return string(got) == string(want)
}

func (h *Handler) managedLimitsPreview(w http.ResponseWriter, r *http.Request) {
	actor, targetID, ok := h.managedLimitsActor(w, r)
	if !ok {
		return
	}
	session, sessionOK := h.accountSession(w, r)
	if !sessionOK || !h.accountCSRF(w, r, session) {
		return
	}
	var input managedLimitsSaveRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeManagedLimitsFields(w, r, map[string]string{"limits": "Check the limit values, then try again."})
		return
	}
	limits, _, _, ok := h.proposedManagedLimits(w, r, actor, targetID, input)
	if !ok {
		return
	}
	now := time.Now().UTC()
	writeJSON(w, http.StatusOK, managedLimitsPreviewResultJSON{
		ReviewToken: h.issueManagedLimitsReviewToken(actor, targetID, limits, *input.Revision, now),
		Limits:      limitsJSON(limits), Revision: *input.Revision,
		ExpiresAt: now.Add(managedLimitsReviewTTL).Format(time.RFC3339Nano),
	})
}

func (h *Handler) managedLimitsApply(w http.ResponseWriter, r *http.Request) {
	actor, targetID, ok := h.managedLimitsActor(w, r)
	if !ok {
		return
	}
	session, sessionOK := h.accountSession(w, r)
	if !sessionOK || !h.accountCSRF(w, r, session) {
		return
	}
	var input managedLimitsSaveRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeManagedLimitsFields(w, r, map[string]string{"limits": "Check the limit values, then try again."})
		return
	}
	if input.ReviewToken == "" {
		writeProblem(w, http.StatusBadRequest, "limits-invalid", "Review the limits before applying them.", requestID(r))
		return
	}
	limits, keepClients, keepRetained, ok := h.proposedManagedLimits(w, r, actor, targetID, input)
	if !ok {
		return
	}
	if !h.verifyManagedLimitsReviewToken(input.ReviewToken, actor, targetID, limits, *input.Revision, time.Now().UTC()) {
		writeProblem(w, http.StatusConflict, "limits-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", requestID(r))
		return
	}
	h.applyManagedLimits(w, r, actor, targetID, limits, *input.Revision, keepClients, keepRetained)
}

func (h *Handler) saveManagedLimits(w http.ResponseWriter, r *http.Request) {
	actor, targetID, ok := h.managedLimitsActor(w, r)
	if !ok {
		return
	}
	session, sessionOK := h.accountSession(w, r)
	if !sessionOK || !h.accountCSRF(w, r, session) {
		return
	}
	var input managedLimitsSaveRequestJSON
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeManagedLimitsFields(w, r, map[string]string{"limits": "Check the limit values, then try again."})
		return
	}
	limits, keepClients, keepRetained, ok := h.proposedManagedLimits(w, r, actor, targetID, input)
	if !ok {
		return
	}
	h.applyManagedLimits(w, r, actor, targetID, limits, *input.Revision, keepClients, keepRetained)
}

func (h *Handler) applyManagedLimits(w http.ResponseWriter, r *http.Request, actor identity.Principal, targetID identity.WorkspaceID, limits identity.ManagedWorkspaceLimits, revision int64, keepClients, keepRetained bool) {
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.identity.SetManagedLimitsIfUnchanged(r.Context(), actor, targetID, limits, revision, audit, keepClients, keepRetained); err != nil {
		switch {
		case errors.Is(err, identity.ErrManagedLimitsStale):
			writeProblem(w, http.StatusConflict, "limits-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", requestID(r))
		case errors.Is(err, identity.ErrInvalidProfile):
			writeManagedLimitsFields(w, r, map[string]string{"limits": "Enter a non-negative whole number or leave the field blank."})
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusForbidden, "limits-denied", "Limits could not be saved. Your management authority may have changed; contact the manager and try again.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "limits-failed", "Limits could not be saved. Try again.", requestID(r))
		}
		return
	}
	context, ok := h.managedLimitsContext(w, r, actor, targetID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, context)
}

func writeManagedLimitsProblem(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusForbidden, "limits-denied", "This workspace's limits are not available with your current permissions.", requestID(r))
		return
	}
	writeProblem(w, http.StatusInternalServerError, "limits-failed", "Workspace settings could not be loaded.", requestID(r))
}
