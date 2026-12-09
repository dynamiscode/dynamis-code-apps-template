package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

type managementPresetApplyData struct {
	Editor           managementPresetsPageData
	Target           identity.WorkspaceID
	TargetName       string
	Invitation       bool
	ModeEnabled      bool
	Review           bool
	RequiresApproval bool
	Controls         identity.ManagementPresetControls
	Connection       *identity.PresetConnectionSummary
	ReviewToken      string
	Link             string
	Warning          string
	Notice           string
	Unavailable      string
	SelectedPreset   string
	Stale            bool
}

func (h *Handler) managementPresetApplyPage(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	actor, session, csrf, ok := h.workspaceSession(w, r, workspace, "invitations:create")
	if !ok {
		return
	}
	if actor.Role != identity.Owner && actor.Role != identity.Admin {
		h.renderError(w, http.StatusForbidden)
		return
	}
	data := managementPresetApplyData{Invitation: r.PathValue("targetId") == "", ModeEnabled: h.workspaceCreationEnabled(), Editor: managementPresetsPageData{Path: r.URL.Path, Values: make(url.Values)}}
	if !data.Invitation {
		data.Target = identity.ParseWorkspaceIDOrZero(r.PathValue("targetId"))
		if data.Target == 0 {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		targets, err := h.identity.ListManagedWorkspaces(r.Context(), actor)
		if err != nil {
			h.renderError(w, http.StatusForbidden)
			return
		}
		for _, target := range targets {
			if target.ID == data.Target {
				data.TargetName = target.Name
				break
			}
		}
		if data.TargetName == "" {
			h.renderError(w, http.StatusForbidden)
			return
		}
	}
	var err error
	data.Editor.Presets, err = h.identity.ListManagementPresets(r.Context(), actor)
	if err != nil {
		h.renderError(w, http.StatusForbidden)
		return
	}
	data.Editor.Features, err = h.identity.InstalledManagedFeatures(r.Context())
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	if r.Method == http.MethodPost {
		if r.ParseForm() != nil || !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		data.Editor.Values = r.PostForm
		data.Editor.Features = presetFeatureNames(data.Editor.Features, data.Editor.Values)
		switch r.FormValue("action") {
		case "load":
			if r.FormValue("confirm_replace") != "yes" {
				data.Editor.Error = true
				break
			}
			key, err := id.DecodeKey(id.TypeManagementPreset, r.FormValue("selected_preset"))
			if err != nil {
				data.Editor.Error = true
				break
			}
			found := false
			for _, preset := range data.Editor.Presets {
				if preset.ID == key {
					email := r.FormValue("email")
					data.Editor.Values = presetFormValues(preset)
					data.Editor.Values.Set("email", email)
					found = true
					break
				}
			}
			if !found {
				data.Editor.Error = true
			}
		case "detach":
			data.Editor.Values.Del("preset_id")
			data.Editor.Values.Del("selected_preset")
			data.Editor.Values.Del("review_token")
			data.Editor.Dirty = true
		case "edit":
		case "review", "apply", "send":
			controls, valid := presetControlsFromForm(r, data.Editor.Features)
			if !valid {
				data.Editor.Error = true
				break
			}
			controls.PresetID = r.FormValue("preset_id")
			data.Controls = controls
			if r.FormValue("action") == "review" {
				if data.Invitation {
					preview, err := h.identity.PreviewManagementPresetInvitation(r.Context(), actor, r.FormValue("email"), controls)
					if err != nil {
						data.Editor.Error = true
						if errors.Is(err, identity.ErrManagementPresetUnavailable) {
							data.Unavailable = strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
						}
						break
					}
					data.Connection, data.ReviewToken = preview.Connection, preview.Token
					data.Review = true
					break
				}
				preview, err := h.identity.PreviewManagementPreset(r.Context(), actor, data.Target, controls)
				if err != nil {
					data.Editor.Error = true
					if errors.Is(err, identity.ErrManagementPresetUnavailable) {
						data.Unavailable = strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
					}
					break
				}
				data.Controls, data.ReviewToken, data.RequiresApproval, data.Review = preview.Controls, preview.Token, preview.RequiresApproval, true
				data.Connection = preview.Connection
			} else if r.FormValue("action") == "apply" && !data.Invitation {
				proposal, err := h.identity.ApplyManagementPreset(r.Context(), actor, data.Target, controls, r.FormValue("review_token"), auditContext(r))
				if err != nil {
					data.Editor.Error = true
					data.Stale = errors.Is(err, identity.ErrManagedGrantStale)
					if errors.Is(err, identity.ErrManagementPresetUnavailable) {
						data.Unavailable = strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
					}
					break
				}
				data.Notice = "preset.applied"
				if proposal != nil {
					data.Notice = "preset.pending"
				}
				data.Editor.Values = make(url.Values)
			} else if r.FormValue("action") == "send" && data.Invitation {
				inv, err := h.identity.CreateManagedWorkspaceInvitationWithPreset(r.Context(), actor, r.FormValue("email"), controls, r.FormValue("review_token"), auditContext(r))
				if err != nil {
					data.Editor.Error = true
					data.Stale = errors.Is(err, identity.ErrManagedGrantStale)
					if errors.Is(err, identity.ErrManagementPresetUnavailable) {
						data.Unavailable = strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
					}
					break
				}
				data.Link = accountURL(h.publicURL, "/managed-invitations/", inv.Secret)
				data.Warning = h.deliverManagedWorkspaceInvitation(r, workspace, inv.Email, data.Link, inv.Secret)
				if err := h.identity.RecordManagedWorkspaceInvitationDelivery(r.Context(), actor, inv.ID, inv.Secret, data.Warning != "", auditContext(r)); err != nil {
					h.logger.ErrorContext(r.Context(), "record managed invitation delivery", "error", err)
				}
				data.Editor.Values = make(url.Values)
			} else {
				h.renderError(w, http.StatusBadRequest)
				return
			}
		default:
			h.renderError(w, http.StatusBadRequest)
			return
		}
	}
	data.SelectedPreset = data.Editor.Values.Get("selected_preset")
	if _, present := data.Editor.Values["selected_preset"]; !present {
		data.SelectedPreset = data.Editor.Values.Get("preset_id")
	}
	data.Editor.Features = presetFeatureNames(data.Editor.Features, data.Editor.Values)
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: "Apply a preset", NavPage: "managed-workspaces", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspace), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		data.Editor.Page = page
		return managementPresetApplyPage(data)
	})
}
