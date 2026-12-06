package httpapi

import (
	"context"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type managedEmailService interface {
	Managed(context.Context, identity.Principal, identity.WorkspaceID) (workspaceemail.ManagedView, error)
	ApplyManaged(context.Context, identity.Principal, identity.WorkspaceID, string, identity.AuditContext) error
	RemoveManaged(context.Context, identity.Principal, identity.WorkspaceID, string, identity.AuditContext) error
}

type connectionSummary struct {
	Configured      bool   `json:"configured"`
	Provider        string `json:"provider"`
	SenderAddress   string `json:"senderAddress"`
	SenderName      string `json:"senderName"`
	ManagerID       string `json:"managerId"`
	ManagerName     string `json:"managerName"`
	Locked          bool   `json:"locked"`
	InstanceDefault bool   `json:"instanceDefault"`
}

func connectionDTO(s workspaceemail.ConnectionSummary) connectionSummary {
	managerID := ""
	if s.ManagerID != 0 {
		managerID = s.ManagerID.String()
	}
	return connectionSummary{s.Configured, s.Provider, s.SenderAddress, s.SenderName, managerID, s.ManagerName, s.Locked, s.InstanceDefault}
}

func (h *handler) managedConnection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	target := identity.ParseWorkspaceIDOrZero(r.PathValue("targetId"))
	if target == 0 || len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The target is invalid.")
		return
	}
	actor, ok := h.workspaceBearer(w, r, workspace, identity.WorkspaceUpdate)
	if !ok {
		return
	}
	service, ok := h.mailer.(managedEmailService)
	if !ok {
		h.internal(w, r)
		return
	}
	if r.Method == http.MethodGet {
		view, err := service.Managed(r.Context(), actor, target)
		if err != nil {
			h.managedConnectionProblem(w, r, err)
			return
		}
		var applied *connectionSummary
		if view.Applied != nil {
			value := connectionDTO(*view.Applied)
			applied = &value
		}
		writeJSON(w, http.StatusOK, map[string]any{"targetId": view.Target.String(), "targetName": view.TargetName, "reviewToken": view.ReviewToken, "source": connectionDTO(view.Source), "effective": connectionDTO(view.Effective), "local": connectionDTO(view.Local), "applied": applied, "afterApply": connectionDTO(view.AfterApply), "afterRemoval": connectionDTO(view.AfterRemoval), "appliedOutdated": view.AppliedOutdated, "deliveryFailed": view.DeliveryFailed})
		return
	}
	var input struct {
		ReviewToken string `json:"reviewToken"`
	}
	if err := decodeJSON(r, &input); err != nil || input.ReviewToken == "" || len(input.ReviewToken) > 4096 {
		h.badJSON(w, r, errors.New("review token is required"))
		return
	}
	var err error
	if r.Method == http.MethodPut {
		err = service.ApplyManaged(r.Context(), actor, target, input.ReviewToken, h.auditContext(r))
	} else {
		err = service.RemoveManaged(r.Context(), actor, target, input.ReviewToken, h.auditContext(r))
	}
	if err != nil {
		h.managedConnectionProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) managedConnectionProblem(w http.ResponseWriter, r *http.Request, err error) {
	var login *workspaceemail.LoginError
	switch {
	case errors.Is(err, workspaceemail.ErrManagedReviewStale):
		writeProblem(w, r, http.StatusConflict, "connection-review-stale", "The connection or authority changed. Review the current state.")
	case errors.Is(err, identity.ErrForbidden):
		h.identityProblem(w, r, err)
	case errors.Is(err, workspaceemail.ErrInvalidInput), errors.Is(err, appmail.ErrNotConfigured), errors.As(err, &login):
		writeProblem(w, r, http.StatusUnprocessableEntity, "connection-invalid", "The connection could not be validated or is not configured.")
	default:
		h.internal(w, r)
	}
}
