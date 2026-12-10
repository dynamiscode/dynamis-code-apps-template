package uiapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedWorkspaceSummaryJSON struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Locale string `json:"locale"`
}

type managedInvitationSummaryJSON struct {
	ID              int64     `json:"id"`
	Email           string    `json:"email"`
	Status          string    `json:"status"`
	ExpiresAt       time.Time `json:"expiresAt"`
	DeliveryFailed  bool      `json:"deliveryFailed"`
	DeliveryUnknown bool      `json:"deliveryUnknown"`
}

// managedWorkspacesOverview serves the managed-workspace overview for one
// managing workspace: direct managed workspaces, delegated descendants the
// caller may manage, and its creation invitations. The gate mirrors the
// legacy page — invitations:read plus the owner/admin managing role — and
// each list re-checks the manager in the identity service, so a role change
// takes effect on the next request.
func (h *Handler) managedWorkspacesOverview(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	ctx := r.Context()
	session, err := h.identity.AuthenticateSession(ctx, secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	workspaceID := identity.WorkspaceID(parsed)
	principal, err := h.identity.Authorize(ctx, session.UserID, workspaceID, "invitations:read")
	if err != nil || (principal.Role != identity.Owner && principal.Role != identity.Admin) {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	fail := func(err error) {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "managed-workspaces-failed", "Unable to load managed workspaces.", requestID(r))
	}
	workspaces, err := h.identity.ListManagedWorkspaces(ctx, principal)
	if err != nil {
		fail(err)
		return
	}
	invitations, err := h.identity.ListManagedWorkspaceInvitations(ctx, principal)
	if err != nil {
		fail(err)
		return
	}
	descendants, err := h.identity.ListManagedWorkspaceDescendants(ctx, principal)
	if err != nil {
		fail(err)
		return
	}
	workspaceJSON := func(items []identity.WorkspaceSummary) []managedWorkspaceSummaryJSON {
		listed := make([]managedWorkspaceSummaryJSON, 0, len(items))
		for _, item := range items {
			listed = append(listed, managedWorkspaceSummaryJSON{ID: int64(item.ID), Name: item.Name, Locale: item.Locale})
		}
		return listed
	}
	listedInvitations := make([]managedInvitationSummaryJSON, 0, len(invitations))
	for _, invitation := range invitations {
		listedInvitations = append(listedInvitations, managedInvitationSummaryJSON{
			ID: int64(invitation.ID), Email: invitation.Email, Status: invitation.Status,
			ExpiresAt: invitation.ExpiresAt, DeliveryFailed: invitation.DeliveryFailed,
			DeliveryUnknown: invitation.DeliveryUnknown,
		})
	}
	writeJSON(w, http.StatusOK, struct {
		WorkspaceID int64                          `json:"workspaceId"`
		Role        identity.Role                  `json:"role"`
		ModeEnabled bool                           `json:"modeEnabled"`
		Workspaces  []managedWorkspaceSummaryJSON  `json:"workspaces"`
		Descendants []managedWorkspaceSummaryJSON  `json:"descendants"`
		Invitations []managedInvitationSummaryJSON `json:"invitations"`
	}{
		WorkspaceID: parsed, Role: principal.Role, ModeEnabled: h.identity.WorkspaceCreationEnabled(),
		Workspaces: workspaceJSON(workspaces), Descendants: workspaceJSON(descendants), Invitations: listedInvitations,
	})
}
