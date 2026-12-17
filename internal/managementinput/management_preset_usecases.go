package managementinput

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type presetInvitationDeliveryKey struct{}

type presetInvitationDeliveryEnv struct {
	publicURL       string
	catalog         *i18n.Catalog
	mailer          appmail.Sender
	deliveryEnabled bool
}

// WithPresetInvitationDelivery supplies the BFF delivery environment for the
// private UI preset invitation send operation.
func WithPresetInvitationDelivery(ctx context.Context, publicURL string, catalog *i18n.Catalog, mailer appmail.Sender) context.Context {
	return context.WithValue(ctx, presetInvitationDeliveryKey{}, presetInvitationDeliveryEnv{
		publicURL: publicURL, catalog: catalog, mailer: mailer, deliveryEnabled: appmail.Enabled(mailer),
	})
}

type managementPresetView struct {
	ID          string                            `json:"id"`
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Controls    identity.ManagementPresetControls `json:"controls"`
}

type managementPresetsListView struct {
	WorkspaceID       string                 `json:"workspaceId"`
	WorkspaceName     string                 `json:"workspaceName"`
	Role              identity.Role          `json:"role"`
	Presets           []managementPresetView `json:"presets"`
	SelectedPresetKey *string                `json:"selectedPresetKey"`
	PresetUnavailable bool                   `json:"presetUnavailable"`
}

// managementPresetUIView is the legacy private UI preset item: the encoded
// key is named "key" (no separate "id").
type managementPresetUIView struct {
	Key         string                            `json:"key"`
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Controls    identity.ManagementPresetControls `json:"controls"`
}

type managementPresetsListUIView struct {
	WorkspaceID       int64                    `json:"workspaceId"`
	WorkspaceName     string                   `json:"workspaceName"`
	Role              identity.Role            `json:"role"`
	Presets           []managementPresetUIView `json:"presets"`
	SelectedPresetKey *string                  `json:"selectedPresetKey"`
	PresetUnavailable bool                     `json:"presetUnavailable"`
}

// managementPresetPreviewUIView omits the internal revision field the
// public API schema carries and matches the legacy private UI preview shape.
type managementPresetPreviewUIView struct {
	ReviewToken      string                            `json:"reviewToken"`
	Controls         identity.ManagementPresetControls `json:"controls"`
	Connection       *identity.PresetConnectionSummary `json:"connection"`
	RequiresApproval bool                              `json:"requiresApproval"`
}

type managementPresetsListInput struct {
	Preset string `json:"preset,omitempty"`
}

type managementPresetSaveInput struct {
	PresetID    string   `json:"presetId,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Controls    Controls `json:"controls"`
}

type managementPresetDeleteInput struct {
	PresetID string `json:"presetId"`
}

type managementPresetPreviewInput struct {
	TargetID string   `json:"targetId"`
	Controls Controls `json:"controls"`
}

type managementPresetPreviewView struct {
	ReviewToken      string                            `json:"reviewToken"`
	Revision         int64                             `json:"revision"`
	Controls         identity.ManagementPresetControls `json:"controls"`
	Connection       *identity.PresetConnectionSummary `json:"connection,omitempty"`
	RequiresApproval bool                              `json:"requiresApproval"`
}

type managementPresetApplyInput struct {
	TargetID    string   `json:"targetId"`
	Controls    Controls `json:"controls"`
	ReviewToken string   `json:"reviewToken"`
}

type managementPresetApplyView struct {
	Status    string `json:"status"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

type presetInvitationPresetView struct {
	ID          string                            `json:"id"`
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Controls    identity.ManagementPresetControls `json:"controls"`
}

type presetInvitationContextView struct {
	WorkspaceID   int64                        `json:"workspaceId"`
	WorkspaceName string                       `json:"workspaceName"`
	Role          identity.Role                `json:"role"`
	ModeEnabled   bool                         `json:"modeEnabled"`
	Presets       []presetInvitationPresetView `json:"presets"`
	Features      []string                     `json:"features"`
}

type presetInvitationInput struct {
	Email       string   `json:"email,omitempty"`
	Controls    Controls `json:"controls,omitempty"`
	ReviewToken string   `json:"reviewToken,omitempty"`
}

type presetInvitationReviewView struct {
	ReviewToken string                            `json:"reviewToken"`
	Connection  *identity.PresetConnectionSummary `json:"connection"`
}

type presetInvitationSendView struct {
	Link            string  `json:"link"`
	DeliveryWarning *string `json:"deliveryWarning"`
	Email           string  `json:"email"`
}

func presetInvitationFieldErrors(email string, controls Controls) map[string]string {
	fields := map[string]string{}
	value := strings.ToLower(strings.TrimSpace(email))
	if parsed, err := mail.ParseAddress(value); err != nil || parsed.Address != value || len(value) > 320 {
		fields["email"] = "Enter a valid email address."
	}
	limits := map[string]*Limit{
		"descendants": controls.Descendants, "memberships": controls.Memberships,
		"clients": controls.Clients, "retainedBytes": controls.RetainedBytes,
	}
	for name, limit := range limits {
		if limit != nil && ((limit.Action != identity.PresetSet && limit.Action != identity.PresetReset) || (limit.Action == identity.PresetSet && (limit.Value == nil || *limit.Value < 0))) {
			fields[name] = "Enter a whole number of 0 or more, or choose reset."
		}
	}
	if controls.Connection != "" && controls.Connection != identity.PresetSet && controls.Connection != identity.PresetReset {
		fields["connection"] = "Choose unchanged, set, or reset."
	}
	for feature, action := range controls.Features {
		if feature != "clients" && feature != "catalog" && feature != "transactions" && feature != "files" || action != identity.PresetSet && action != identity.PresetReset {
			fields["features"] = "Choose unchanged, set, or reset for each feature."
			break
		}
	}
	return fields
}

type presetInvitationFieldError struct {
	email    string
	controls Controls
}

func (e presetInvitationFieldError) Error() string { return "preset invitation fields are invalid" }

func checkPresetInvitationFields(email string, controls Controls) error {
	if fields := presetInvitationFieldErrors(email, controls); len(fields) > 0 {
		return privateUIUnprocessable("preset-invitation-invalid", "Check the highlighted fields, then try again.", fields, presetInvitationFieldError{email: email, controls: controls})
	}
	return nil
}

func presetInvitationDelivery(ctx context.Context, identityService *identity.Service, actor identity.Principal, recipient, secret string, invitationID int64, audit identity.AuditContext) (string, error) {
	env, _ := ctx.Value(presetInvitationDeliveryKey{}).(presetInvitationDeliveryEnv)
	locale := i18n.English
	if workspaceLocale, err := identityService.GetWorkspaceLocale(ctx, actor.WorkspaceID); err == nil {
		if parsed, ok := i18n.ParseLocale(workspaceLocale); ok {
			locale = parsed
		}
	}
	translate := func(key string, args map[string]any) string {
		if env.catalog == nil {
			return key
		}
		return env.catalog.Translate(locale, key, args)
	}
	link := strings.TrimRight(env.publicURL, "/") + "/managed-invitations/" + secret
	if strings.TrimSpace(env.publicURL) == "" {
		return link, errors.New(translate("managed.public_url_required", nil))
	}
	if !env.deliveryEnabled || !appmail.Enabled(env.mailer) {
		return link, errors.New(translate("managed.delivery_failed", nil))
	}
	subject := translate("managed.email_subject", nil)
	body := translate("managed.email_body", map[string]any{"link": link})
	tracker, supported, err := appmail.ResolveSubmissionTracker(ctx, env.mailer, actor.WorkspaceID.String())
	if err == nil && supported {
		err = tracker.SendTracked(ctx, recipient, subject, body, identity.ManagedInvitationDeliveryReference(secret))
	} else if err == nil {
		err = appmail.SendFor(ctx, env.mailer, actor.WorkspaceID.String(), recipient, subject, body)
	}
	if err != nil {
		return link, errors.New(translate("managed.delivery_failed", nil))
	}
	return link, nil
}

func managementPresetViewOf(preset identity.ManagementPreset) managementPresetView {
	return managementPresetView{
		ID: id.EncodeKey(id.TypeManagementPreset, preset.ID), Name: preset.Name,
		Description: preset.Description, Controls: preset.Controls,
	}
}

func workspaceNameOf(ctx context.Context, identityService *identity.Service, actor identity.Principal, workspaceID identity.WorkspaceID) string {
	workspaces, err := identityService.ListWorkspaces(ctx, actor.UserID)
	if err != nil {
		return ""
	}
	for _, workspace := range workspaces {
		if workspace.ID == workspaceID {
			return workspace.Name
		}
	}
	return ""
}

func requireManagingOwner(ctx context.Context, identityService *identity.Service, actor identity.Principal, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, error) {
	current, err := identityService.AuthorizePrincipal(ctx, actor, workspaceID, permission)
	if err != nil {
		return identity.Principal{}, err
	}
	if current.Role != identity.Owner && current.Role != identity.Admin {
		return identity.Principal{}, forbidden("managing owner or administrator access is required")
	}
	return current, nil
}

func managementPresetsListUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("management_presets_list_v1", "List management presets",
			"List saved management presets for a managing owner or administrator without credentials.",
			identity.Permission("invitations:read"), usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managementPresetsListInput) (usecases.Reply[any], error) {
			saved, err := identityService.ListManagementPresets(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			var selected *string
			unavailable := false
			if input.Preset != "" {
				key, decodeErr := id.DecodeKey(id.TypeManagementPreset, input.Preset)
				found := false
				if decodeErr == nil {
					for _, preset := range saved {
						if preset.ID == key {
							encoded := id.EncodeKey(id.TypeManagementPreset, preset.ID)
							selected = &encoded
							found = true
							break
						}
					}
				}
				unavailable = !found
			}
			workspaceName := workspaceNameOf(ctx, identityService, ex.Actor, ex.WorkspaceID)
			if ex.Surface == usecases.SurfacePrivateUI {
				uiPresets := make([]managementPresetUIView, 0, len(saved))
				for _, preset := range saved {
					uiPresets = append(uiPresets, managementPresetUIView{
						Key: id.EncodeKey(id.TypeManagementPreset, preset.ID), Name: preset.Name,
						Description: preset.Description, Controls: preset.Controls,
					})
				}
				return usecases.Reply[any]{
					Data: managementPresetsListUIView{
						WorkspaceID: int64(ex.WorkspaceID), WorkspaceName: workspaceName,
						Role: ex.Actor.Role, Presets: uiPresets,
						SelectedPresetKey: selected, PresetUnavailable: unavailable,
					},
					Summary:   "Listed saved management presets.",
					Reference: workspaceReference(ex.WorkspaceID, workspaceName),
				}, nil
			}
			presets := make([]managementPresetView, 0, len(saved))
			for _, preset := range saved {
				presets = append(presets, managementPresetViewOf(preset))
			}
			return usecases.Reply[any]{
				Data: managementPresetsListView{
					WorkspaceID: ex.WorkspaceID.String(), WorkspaceName: workspaceName,
					Role: ex.Actor.Role, Presets: presets,
					SelectedPresetKey: selected, PresetUnavailable: unavailable,
				},
				Summary:   "Listed saved management presets.",
				Reference: workspaceReference(ex.WorkspaceID, workspaceName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/presets",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body := map[string]string{}
				if preset := r.URL.Query().Get("preset"); preset != "" {
					body["preset"] = preset
				}
				return json.Marshal(body)
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          apiPrefix + "/workspaces/{workspaceId}/management/presets",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func managementPresetCreateUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("management_preset_create_v1", "Create management preset",
			"Create or replace a saved management preset. Changes affect future uses only.",
			identity.WorkspaceUpdate, usecases.OrdinaryAction(),
			"management_preset.saved", "Delete the saved preset; existing targets, proposals, and invitations do not change.",
			usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managementPresetSaveInput) (usecases.Reply[managementPresetView], error) {
			controls, valid := input.Controls.Snapshot()
			if !valid {
				return usecases.Reply[managementPresetView]{}, invalidInput("grants must be complete and set limits require a value")
			}
			var key int64
			if input.PresetID != "" {
				decoded, err := id.DecodeKey(id.TypeManagementPreset, input.PresetID)
				if err != nil {
					return usecases.Reply[managementPresetView]{}, invalidInput("presetId is invalid")
				}
				key = decoded
			}
			preset, err := identityService.SaveManagementPreset(ctx, ex.Actor, identity.ManagementPreset{
				ID: key, Name: input.Name, Description: input.Description, Controls: controls,
			}, auditOf(ex))
			if err != nil {
				return usecases.Reply[managementPresetView]{}, err
			}
			view := managementPresetViewOf(preset)
			return usecases.Reply[managementPresetView]{
				Data: view, Summary: "Saved management preset " + preset.Name + ".",
				Reference: &usecases.Reference{Type: "management_preset", ID: view.ID, Title: preset.Name},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          apiPrefix + "/workspaces/{workspaceId}/management/presets",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func managementPresetUpdateUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("management_preset_update_v1", "Update management preset",
			"Replace a saved management preset. Changes affect future uses only.",
			identity.WorkspaceUpdate, usecases.OrdinaryAction(),
			"management_preset.saved", "Restore the prior preset controls by saving them again.",
			usecases.SurfaceAPI),
		func(ctx context.Context, ex usecases.Execution, input managementPresetSaveInput) (usecases.Reply[managementPresetView], error) {
			if strings.TrimSpace(input.PresetID) == "" {
				return usecases.Reply[managementPresetView]{}, invalidInput("presetId is required")
			}
			key, err := id.DecodeKey(id.TypeManagementPreset, input.PresetID)
			if err != nil {
				return usecases.Reply[managementPresetView]{}, invalidInput("presetId is invalid")
			}
			controls, valid := input.Controls.Snapshot()
			if !valid {
				return usecases.Reply[managementPresetView]{}, invalidInput("grants must be complete and set limits require a value")
			}
			preset, err := identityService.SaveManagementPreset(ctx, ex.Actor, identity.ManagementPreset{
				ID: key, Name: input.Name, Description: input.Description, Controls: controls,
			}, auditOf(ex))
			if err != nil {
				return usecases.Reply[managementPresetView]{}, err
			}
			view := managementPresetViewOf(preset)
			return usecases.Reply[managementPresetView]{
				Data: view, Summary: "Updated management preset " + preset.Name + ".",
				Reference: &usecases.Reference{Type: "management_preset", ID: view.ID, Title: preset.Name},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path: apiPrefix + "/workspaces/{workspaceId}/management/presets/{presetId}",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "presetId")
			},
		}),
	)
}

func managementPresetDeleteUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("management_preset_delete_v1", "Delete management preset",
			"Delete a saved management preset without changing existing targets, proposals, or invitations.",
			identity.WorkspaceUpdate, usecases.OrdinaryAction(),
			"management_preset.deleted", "Recreate the preset controls if future uses still need them.",
			usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managementPresetDeleteInput) (usecases.Reply[managedGrantMutationView], error) {
			key, err := id.DecodeKey(id.TypeManagementPreset, input.PresetID)
			if err != nil {
				return usecases.Reply[managedGrantMutationView]{}, invalidInput("presetId is invalid")
			}
			if err := identityService.DeleteManagementPreset(ctx, ex.Actor, key, auditOf(ex)); err != nil {
				return usecases.Reply[managedGrantMutationView]{}, err
			}
			return usecases.Reply[managedGrantMutationView]{
				Data:      managedGrantMutationView{Status: "deleted"},
				Summary:   "Deleted management preset.",
				Reference: &usecases.Reference{Type: "management_preset", ID: input.PresetID},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path:          apiPrefix + "/workspaces/{workspaceId}/management/presets/{presetId}",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "presetId")
			},
		}),
	)
}

func managementPresetPreviewUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("management_preset_preview_v1", "Preview management preset",
			"Validate and review one customized preset snapshot for a managed target.",
			identity.WorkspaceRead, usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managementPresetPreviewInput) (usecases.Reply[any], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			controls, valid := input.Controls.Snapshot()
			if !valid {
				return usecases.Reply[any]{}, invalidInput("grants must be complete and set limits require a value")
			}
			preview, err := identityService.PreviewManagementPreset(ctx, ex.Actor, targetID, controls)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			if ex.Surface == usecases.SurfacePrivateUI {
				return usecases.Reply[any]{
					Data: managementPresetPreviewUIView{
						ReviewToken: preview.Token, Controls: preview.Controls,
						Connection: preview.Connection, RequiresApproval: preview.RequiresApproval,
					},
					Summary:   "Previewed management preset controls.",
					Reference: workspaceReference(targetID, ""),
				}, nil
			}
			return usecases.Reply[any]{
				Data: managementPresetPreviewView{
					ReviewToken: preview.Token, Revision: preview.Revision,
					Controls: preview.Controls, Connection: preview.Connection,
					RequiresApproval: preview.RequiresApproval,
				},
				Summary:   "Previewed management preset controls.",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}/preview",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/preset/preview",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func managementPresetApplyUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("management_preset_apply_v1", "Apply management preset",
			"Apply the exact reviewed preset snapshot, or request owner approval for the entire update.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy),
			"management_preset.applied", "Apply a reviewed snapshot restoring the prior grants and controls.",
			usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP),
		func(ctx context.Context, ex usecases.Execution, input managementPresetApplyInput) (usecases.Reply[managementPresetApplyView], error) {
			targetID, err := parseWorkspaceRefInput(input.TargetID, "targetId")
			if err != nil {
				return usecases.Reply[managementPresetApplyView]{}, err
			}
			if strings.TrimSpace(input.ReviewToken) == "" {
				return usecases.Reply[managementPresetApplyView]{}, invalidInput("reviewToken is required")
			}
			controls, valid := input.Controls.Snapshot()
			if !valid {
				return usecases.Reply[managementPresetApplyView]{}, invalidInput("grants must be complete and set limits require a value")
			}
			proposal, err := identityService.ApplyManagementPreset(ctx, ex.Actor, targetID, controls, input.ReviewToken, auditOf(ex))
			if err != nil {
				return usecases.Reply[managementPresetApplyView]{}, err
			}
			result := managementPresetApplyView{Status: "applied"}
			if proposal != nil {
				result.Status = "pending-approval"
				if ex.Surface == usecases.SurfaceAPI {
					result.Status = "approval_requested"
				}
				if !proposal.ExpiresAt.IsZero() {
					result.ExpiresAt = proposal.ExpiresAt.Format(time.RFC3339Nano)
				}
			}
			return usecases.Reply[managementPresetApplyView]{
				Data: result, Summary: "Applied reviewed management preset controls.",
				Reference: workspaceReference(targetID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}/apply",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: apiPrefix + "/workspaces/{workspaceId}/managed-workspaces/{targetId}/preset/apply",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return routeInput(r, "targetId")
			},
		}),
	)
}

func presetInvitationContextUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("preset_invitation_context_get_v1", "Read preset invitation context",
			"Read saved presets, installed features, and mode status for a managing owner or administrator.",
			identity.WorkspaceRead, usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[presetInvitationContextView], error) {
			current, err := requireManagingOwner(ctx, identityService, ex.Actor, ex.WorkspaceID, identity.WorkspaceRead)
			if err != nil {
				return usecases.Reply[presetInvitationContextView]{}, err
			}
			presets, err := identityService.ListManagementPresets(ctx, current)
			if err != nil {
				return usecases.Reply[presetInvitationContextView]{}, err
			}
			features, err := identityService.InstalledManagedFeatures(ctx)
			if err != nil {
				return usecases.Reply[presetInvitationContextView]{}, err
			}
			if features == nil {
				features = []string{}
			}
			listed := make([]presetInvitationPresetView, 0, len(presets))
			for _, preset := range presets {
				listed = append(listed, presetInvitationPresetView{
					ID: id.EncodeKey(id.TypeManagementPreset, preset.ID), Name: preset.Name,
					Description: preset.Description, Controls: preset.Controls,
				})
			}
			workspaceName := workspaceNameOf(ctx, identityService, current, ex.WorkspaceID)
			return usecases.Reply[presetInvitationContextView]{
				Data: presetInvitationContextView{
					WorkspaceID: int64(ex.WorkspaceID), WorkspaceName: workspaceName,
					Role: current.Role, ModeEnabled: identityService.WorkspaceCreationEnabled(),
					Presets: listed, Features: features,
				},
				Summary:   "Loaded preset invitation context.",
				Reference: workspaceReference(ex.WorkspaceID, workspaceName),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func presetInvitationReviewUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		readMeta("preset_invitation_review_v1", "Review preset invitation",
			"Validate an invited email and customized preset controls, returning the review token and connection summary.",
			identity.WorkspaceRead, usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input presetInvitationInput) (usecases.Reply[presetInvitationReviewView], error) {
			current, err := requireManagingOwner(ctx, identityService, ex.Actor, ex.WorkspaceID, identity.WorkspaceRead)
			if err != nil {
				return usecases.Reply[presetInvitationReviewView]{}, err
			}
			if err := checkPresetInvitationFields(input.Email, input.Controls); err != nil {
				return usecases.Reply[presetInvitationReviewView]{}, err
			}
			controls, valid := input.Controls.Snapshot()
			if !valid {
				return usecases.Reply[presetInvitationReviewView]{}, privateUIUnprocessable("preset-invitation-invalid", "Check the highlighted fields, then try again.", map[string]string{"controls": "Check the preset controls, then try again."}, invalidInput("grants must be complete and set limits require a value"))
			}
			preview, err := identityService.PreviewManagementPresetInvitation(ctx, current, input.Email, controls)
			if err != nil {
				if errors.Is(err, identity.ErrInvalidProfile) {
					return usecases.Reply[presetInvitationReviewView]{}, privateUIUnprocessable("preset-invitation-invalid", "Check the highlighted fields, then try again.", map[string]string{"controls": "Check the preset controls, then try again."}, err)
				}
				return usecases.Reply[presetInvitationReviewView]{}, err
			}
			return usecases.Reply[presetInvitationReviewView]{
				Data:      presetInvitationReviewView{ReviewToken: preview.Token, Connection: preview.Connection},
				Summary:   "Reviewed the preset invitation.",
				Reference: workspaceReference(ex.WorkspaceID, ""),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations/review",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func presetInvitationSendUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		writeMeta("preset_invitation_send_v1", "Send preset invitation",
			"Create a managed workspace invitation from a reviewed preset snapshot. Delivery of the returned secret link belongs to the BFF transport.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery),
			"managed_workspace_invitation.created", "Revoke the created invitation from the managed workspaces overview.",
			usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, input presetInvitationInput) (usecases.Reply[presetInvitationSendView], error) {
			current, err := requireManagingOwner(ctx, identityService, ex.Actor, ex.WorkspaceID, identity.WorkspaceUpdate)
			if err != nil {
				return usecases.Reply[presetInvitationSendView]{}, err
			}
			if err := checkPresetInvitationFields(input.Email, input.Controls); err != nil {
				return usecases.Reply[presetInvitationSendView]{}, err
			}
			controls, valid := input.Controls.Snapshot()
			if !valid {
				return usecases.Reply[presetInvitationSendView]{}, privateUIUnprocessable("preset-invitation-invalid", "Check the highlighted fields, then try again.", map[string]string{"controls": "Check the preset controls, then try again."}, invalidInput("grants must be complete and set limits require a value"))
			}
			invitation, err := identityService.CreateManagedWorkspaceInvitationWithPreset(ctx, current, input.Email, controls, input.ReviewToken, auditOf(ex))
			if err != nil {
				if errors.Is(err, identity.ErrInvalidProfile) {
					return usecases.Reply[presetInvitationSendView]{}, privateUIUnprocessable("preset-invitation-invalid", "Check the highlighted fields, then try again.", map[string]string{"controls": "Check the preset controls, then try again."}, err)
				}
				return usecases.Reply[presetInvitationSendView]{}, err
			}
			link, deliveryErr := presetInvitationDelivery(ctx, identityService, current, invitation.Email, invitation.Secret, invitation.ID, auditOf(ex))
			var warning string
			if deliveryErr != nil {
				warning = deliveryErr.Error()
			}
			_ = identityService.RecordManagedWorkspaceInvitationDelivery(ctx, current, invitation.ID, invitation.Secret, warning != "", auditOf(ex))
			var deliveryWarning *string
			if warning != "" {
				deliveryWarning = &warning
			}
			return usecases.Reply[presetInvitationSendView]{
				Data: presetInvitationSendView{
					Link: link, DeliveryWarning: deliveryWarning, Email: invitation.Email,
				},
				Summary: "Created managed workspace invitation for " + invitation.Email + ".",
				Reference: &usecases.Reference{
					Type: "managed_workspace_invitation", ID: formatInt64(invitation.ID), Title: invitation.Email,
					WorkspaceID: int64(current.WorkspaceID),
				},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations/send",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}
