package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

type managementPresetsPageData struct {
	Page     viewmodel.PageData
	Path     string
	Presets  []identity.ManagementPreset
	Features []string
	Values   url.Values
	Error    bool
	Dirty    bool
	Saved    bool
}

func presetFormValues(p identity.ManagementPreset) url.Values {
	v := url.Values{"name": {p.Name}, "description": {p.Description}}
	if p.ID != 0 {
		v.Set("preset_id", id.EncodeKey(id.TypeManagementPreset, p.ID))
	}
	if p.Controls.Grants != nil {
		v.Set("grants_action", "set")
		g := p.Controls.Grants
		for key, enabled := range map[string]bool{"limits_exercise": g.Limits.Exercise, "limits_delegate": g.Limits.Delegate, "features_exercise": g.Features.Exercise, "features_delegate": g.Features.Delegate, "connections_exercise": g.Connections.Exercise, "connections_delegate": g.Connections.Delegate} {
			if enabled {
				v.Set(key, "yes")
			}
		}
	}
	for name, limit := range map[string]*identity.PresetLimit{"descendants": p.Controls.Descendants, "memberships": p.Controls.Memberships, "clients": p.Controls.Clients, "file_bytes": p.Controls.RetainedBytes} {
		if limit != nil {
			v.Set(name+"_action", string(limit.Action))
			v.Set(name+"_value", strconv.FormatInt(limit.Value, 10))
		}
	}
	for feature, action := range p.Controls.Features {
		v.Set("feature_"+feature, string(action))
	}
	v.Set("connection_action", string(p.Controls.Connection))
	return v
}

func presetControlsFromForm(r *http.Request, features []string) (identity.ManagementPresetControls, bool) {
	var controls identity.ManagementPresetControls
	switch r.FormValue("grants_action") {
	case "":
	case "set":
		grants := managedGrantsFromForm(r)
		controls.Grants = &grants
	default:
		return controls, false
	}
	limits := []*identity.PresetLimit{nil, nil, nil, nil}
	for i, name := range []string{"descendants", "memberships", "clients", "file_bytes"} {
		action := identity.PresetAction(r.FormValue(name + "_action"))
		switch action {
		case "":
		case identity.PresetReset:
			limits[i] = &identity.PresetLimit{Action: action}
		case identity.PresetSet:
			value, err := strconv.ParseInt(r.FormValue(name+"_value"), 10, 64)
			if err != nil || value < 0 {
				return controls, false
			}
			limits[i] = &identity.PresetLimit{Action: action, Value: value}
		default:
			return controls, false
		}
	}
	controls.Descendants, controls.Memberships, controls.Clients, controls.RetainedBytes = limits[0], limits[1], limits[2], limits[3]
	controls.Features = make(map[string]identity.PresetAction)
	for _, feature := range features {
		action := identity.PresetAction(r.FormValue("feature_" + feature))
		if action != "" && action != identity.PresetSet && action != identity.PresetReset {
			return controls, false
		}
		if action != "" {
			controls.Features[feature] = action
		}
	}
	controls.Connection = identity.PresetAction(r.FormValue("connection_action"))
	if controls.Connection != "" && controls.Connection != identity.PresetSet && controls.Connection != identity.PresetReset {
		return controls, false
	}
	return controls, true
}

func presetFeatureNames(features []string, values url.Values) []string {
	for key := range values {
		if !strings.HasPrefix(key, "feature_") {
			continue
		}
		name := strings.TrimPrefix(key, "feature_")
		found := false
		for _, feature := range features {
			if feature == name {
				found = true
				break
			}
		}
		if !found {
			features = append(features, name)
		}
	}
	return features
}

func (h *Handler) managementPresetsPage(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	actor, session, csrf, ok := h.workspaceSession(w, r, workspace, "invitations:read")
	if !ok {
		return
	}
	if actor.Role != identity.Owner && actor.Role != identity.Admin {
		h.renderError(w, http.StatusForbidden)
		return
	}
	data := managementPresetsPageData{Path: r.URL.Path, Values: make(url.Values)}
	var err error
	data.Features, err = h.identity.InstalledManagedFeatures(r.Context())
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	if r.Method == http.MethodPost {
		if r.ParseForm() != nil || !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		data.Values = r.PostForm
		data.Features = presetFeatureNames(data.Features, data.Values)
		var key int64
		if raw := r.FormValue("preset_id"); raw != "" {
			key, err = id.DecodeKey(id.TypeManagementPreset, raw)
			if err != nil {
				h.renderError(w, http.StatusBadRequest)
				return
			}
		}
		switch r.FormValue("action") {
		case "save":
			controls, valid := presetControlsFromForm(r, data.Features)
			if !valid {
				data.Error = true
				break
			}
			_, err = h.identity.SaveManagementPreset(r.Context(), actor, identity.ManagementPreset{ID: key, Name: r.FormValue("name"), Description: r.FormValue("description"), Controls: controls}, auditContext(r))
			if err != nil {
				data.Error = true
			} else {
				data.Saved = true
				data.Values = make(url.Values)
			}
		case "delete":
			if key == 0 || r.FormValue("confirm_delete") != "yes" {
				data.Error = true
				break
			}
			if err = h.identity.DeleteManagementPreset(r.Context(), actor, key, auditContext(r)); err != nil {
				data.Error = true
			} else {
				data.Saved = true
				data.Values = make(url.Values)
			}
		default:
			h.renderError(w, http.StatusBadRequest)
			return
		}
	}
	data.Presets, err = h.identity.ListManagementPresets(r.Context(), actor)
	if err != nil {
		h.renderError(w, http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet && r.URL.Query().Get("preset") != "" {
		key, err := id.DecodeKey(id.TypeManagementPreset, r.URL.Query().Get("preset"))
		if err != nil {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		found := false
		for _, preset := range data.Presets {
			if preset.ID == key {
				data.Values = presetFormValues(preset)
				found = true
				break
			}
		}
		if !found {
			h.renderError(w, http.StatusNotFound)
			return
		}
	}
	data.Features = presetFeatureNames(data.Features, data.Values)
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: "Management presets", NavPage: "managed-workspaces", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspace), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component { data.Page = page; return managementPresetsPage(data) })
}
