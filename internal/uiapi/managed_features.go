package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedFeatureRestrictionJSON struct {
	ManagingWorkspaceID   int64  `json:"managingWorkspaceId"`
	ManagingWorkspaceName string `json:"managingWorkspaceName"`
	Direct                bool   `json:"direct"`
}

type managedFeatureJSON struct {
	Name         string                          `json:"name"`
	Restricted   bool                            `json:"restricted"`
	Direct       bool                            `json:"direct"`
	Revision     int64                           `json:"revision"`
	Restrictions []managedFeatureRestrictionJSON `json:"restrictions"`
}

type managedFeaturesContextJSON struct {
	WorkspaceID int64                `json:"workspaceId"`
	TargetID    int64                `json:"targetId"`
	TargetName  string               `json:"targetName"`
	Manager     bool                 `json:"manager"`
	Features    []managedFeatureJSON `json:"features"`
}

type managedFeatureToggleRequestJSON struct {
	Feature    string `json:"feature"`
	Restricted *bool  `json:"restricted"`
	Revision   *int64 `json:"revision"`
}

// managedFeaturesActor mirrors the legacy page gate: a WorkspaceRead session
// in the managing workspace, a readable management grant view for the
// target, and (for writes) direct-manager authority. The snapshot and
// mutation services recheck ManagementFeatures authority per request.
func (h *Handler) managedFeaturesActor(w http.ResponseWriter, r *http.Request) (identity.Principal, identity.Session, identity.WorkspaceID, identity.WorkspaceID, bool, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, identity.Session{}, 0, 0, false, false
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Principal{}, identity.Session{}, 0, 0, false, false
	}
	workspaceID := identity.WorkspaceID(parsedWorkspace)
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "managed-features-denied", "The feature restrictions are not available with your current permissions.", requestID(r))
		return identity.Principal{}, identity.Session{}, 0, 0, false, false
	}
	parsedTarget, err := strconv.ParseInt(r.PathValue("targetId"), 10, 64)
	if err != nil || parsedTarget <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", requestID(r))
		return identity.Principal{}, identity.Session{}, 0, 0, false, false
	}
	targetID := identity.WorkspaceID(parsedTarget)
	view, err := h.identity.ManagedWorkspaceGrants(r.Context(), principal, targetID)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "managed-features-denied", "The feature restrictions are not available with your current permissions.", requestID(r))
		} else {
			writeProblem(w, http.StatusInternalServerError, "managed-features-failed", "Unable to load feature restrictions.", requestID(r))
		}
		return identity.Principal{}, identity.Session{}, 0, 0, false, false
	}
	return principal, session, workspaceID, targetID, view.ManagingWorkspaceID == workspaceID, true
}

func (h *Handler) managedFeaturesContext(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID, targetID identity.WorkspaceID, manager bool) bool {
	ctx := r.Context()
	restrictions, revisions, err := h.identity.ManagedFeatureSnapshot(ctx, principal, targetID)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "managed-features-denied", "The feature restrictions are not available with your current permissions.", requestID(r))
		} else {
			writeProblem(w, http.StatusInternalServerError, "managed-features-failed", "Unable to load feature restrictions.", requestID(r))
		}
		return false
	}
	installed, err := h.identity.InstalledManagedFeatures(ctx)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "managed-features-failed", "Unable to load feature restrictions.", requestID(r))
		return false
	}
	var managed []identity.WorkspaceSummary
	if manager {
		managed, err = h.identity.ListManagedWorkspaces(ctx, principal)
	} else {
		managed, err = h.identity.ListManagedWorkspaceDescendants(ctx, principal)
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "managed-features-failed", "Unable to load feature restrictions.", requestID(r))
		return false
	}
	targetName := ""
	for _, workspace := range managed {
		if workspace.ID == targetID {
			targetName = workspace.Name
		}
	}
	result := managedFeaturesContextJSON{
		WorkspaceID: int64(workspaceID),
		TargetID:    int64(targetID),
		TargetName:  targetName,
		Manager:     manager,
		Features:    make([]managedFeatureJSON, 0, len(installed)),
	}
	for _, feature := range installed {
		entry := managedFeatureJSON{
			Name:         feature,
			Revision:     revisions[feature],
			Restrictions: make([]managedFeatureRestrictionJSON, 0),
		}
		for _, restriction := range restrictions {
			if restriction.Feature != feature {
				continue
			}
			entry.Restricted = true
			if restriction.Direct {
				entry.Direct = true
			}
			entry.Restrictions = append(entry.Restrictions, managedFeatureRestrictionJSON{
				ManagingWorkspaceID:   int64(restriction.ManagingWorkspaceID),
				ManagingWorkspaceName: restriction.ManagingWorkspaceName,
				Direct:                restriction.Direct,
			})
		}
		result.Features = append(result.Features, entry)
	}
	writeJSON(w, http.StatusOK, result)
	return true
}

func (h *Handler) managedFeatures(w http.ResponseWriter, r *http.Request) {
	principal, _, workspaceID, targetID, manager, ok := h.managedFeaturesActor(w, r)
	if !ok {
		return
	}
	h.managedFeaturesContext(w, r, principal, workspaceID, targetID, manager)
}

func (h *Handler) setManagedFeature(w http.ResponseWriter, r *http.Request) {
	principal, session, workspaceID, targetID, manager, ok := h.managedFeaturesActor(w, r)
	if !ok {
		return
	}
	if !manager {
		writeProblem(w, http.StatusForbidden, "managed-features-denied", "Only the direct manager can change feature restrictions.", requestID(r))
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input managedFeatureToggleRequestJSON
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input.Feature == "" || input.Restricted == nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The restriction change is invalid.", requestID(r))
		return
	}
	if input.Revision != nil && *input.Revision < 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The restriction change is invalid.", requestID(r))
		return
	}
	if input.Revision == nil {
		writeManagedFeatureStale(w, r)
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	err := h.identity.SetManagedFeatureRestrictionIfRevision(r.Context(), principal, targetID, input.Feature, *input.Restricted, *input.Revision, audit)
	if err != nil {
		switch {
		case managedFeatureStale(err):
			writeManagedFeatureStale(w, r)
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusConflict, "managed-feature-unavailable", "The restriction could not be changed. Check your current management rights and try again.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "managed-features-failed", "The restriction could not be changed. Check your current management rights and try again.", requestID(r))
		}
		return
	}
	h.managedFeaturesContext(w, r, principal, workspaceID, targetID, manager)
}

func writeManagedFeatureStale(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, http.StatusConflict, "managed-feature-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", requestID(r))
}

// managedFeatureStale mirrors the legacy page: the typed stale error plus
// serialization failures (SQLSTATE 40001/40P01, SQLite busy/locked).
func managedFeatureStale(err error) bool {
	if errors.Is(err, identity.ErrManagedFeatureStale) {
		return true
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "40001" || state.SQLState() == "40P01") {
		return true
	}
	var sqliteError interface{ Code() int }
	if errors.As(err, &sqliteError) && (sqliteError.Code()&255 == 5 || sqliteError.Code()&255 == 6) {
		return true
	}
	return false
}
