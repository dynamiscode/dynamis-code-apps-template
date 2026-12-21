package workspaceai

import (
	"context"
	"errors"
	"fmt"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type modelInputUseCase struct {
	Provider                    string   `json:"provider,omitempty"`
	Model                       string   `json:"model"`
	DisplayName                 string   `json:"displayName,omitempty"`
	ReasoningLevels             []string `json:"reasoningLevels,omitempty"`
	MaxInputTokens              int64    `json:"maxInputTokens,omitempty"`
	InputPriceMicrosPerMillion  int64    `json:"inputPriceMicrosPerMillion,omitempty"`
	OutputPriceMicrosPerMillion int64    `json:"outputPriceMicrosPerMillion,omitempty"`
	Tools                       bool     `json:"tools,omitempty"`
	Vision                      bool     `json:"vision,omitempty"`
	Streaming                   bool     `json:"streaming,omitempty"`
	StructuredOutput            bool     `json:"structuredOutput,omitempty"`
	Source                      string   `json:"source,omitempty"`
	Verified                    bool     `json:"verified,omitempty"`
}

type updateSettingsUseCaseInput struct {
	Revision                    int64               `json:"revision,omitempty"`
	Provider                    string              `json:"provider,omitempty"`
	Model                       string              `json:"model,omitempty"`
	ReasoningLevels             []string            `json:"reasoningLevels,omitempty"`
	Models                      []modelInputUseCase `json:"models,omitempty"`
	WorkspaceMonthlyBudgetCents int64               `json:"workspaceMonthlyBudgetCents,omitempty"`
	UserMonthlyBudgetCents      int64               `json:"userMonthlyBudgetCents,omitempty"`
	UserRequestsPerMinute       int64               `json:"userRequestsPerMinute,omitempty"`
	WorkspaceRequestsPerMinute  int64               `json:"workspaceRequestsPerMinute,omitempty"`
	MaxOutputTokens             int64               `json:"maxOutputTokens,omitempty"`
	APIKey                      string              `json:"apiKey,omitempty"`
	RoleGrants                  []RoleGrantInput    `json:"roleGrants,omitempty"`
	MemberGrants                []int64             `json:"memberGrants,omitempty"`
	ConfirmRevocation           bool                `json:"confirmRevocation,omitempty"`
	AutoRoleGrants              []RoleGrantInput    `json:"autoRoleGrants,omitempty"`
	AutoMemberGrants            []int64             `json:"autoMemberGrants,omitempty"`
	ConfirmAutoChange           bool                `json:"confirmAutoChange,omitempty"`
	UnrestrictedRoleGrants      []RoleGrantInput    `json:"unrestrictedRoleGrants,omitempty"`
	UnrestrictedMemberGrants    []int64             `json:"unrestrictedMemberGrants,omitempty"`
	ConfirmUnrestrictedChange   bool                `json:"confirmUnrestrictedChange,omitempty"`
}

type preferenceUseCaseInput struct {
	Revision  int64 `json:"revision"`
	Confirmed bool  `json:"confirmed,omitempty"`
}

type skillSelectionUseCaseInput struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

type updateSkillsUseCaseInput struct {
	Revision int64                        `json:"revision"`
	Skills   []skillSelectionUseCaseInput `json:"skills"`
}

type exceptionGrantUseCaseInput struct {
	UserID int64  `json:"userId"`
	Action string `json:"action"`
}

type saveExceptionsUseCaseInput struct {
	Revision       int64                        `json:"revision,omitempty"`
	CatalogVersion string                       `json:"catalogVersion"`
	EnabledActions []string                     `json:"enabledActions,omitempty"`
	Grants         []exceptionGrantUseCaseInput `json:"grants,omitempty"`
	Confirmed      bool                         `json:"confirmed,omitempty"`
}

type modelTargetUseCaseInput struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Enabled  bool   `json:"enabled,omitempty"`
}

type workspaceModelsUseCaseResult struct {
	Models          []ModelOption `json:"models"`
	DefaultProvider string        `json:"defaultProvider"`
	DefaultModel    string        `json:"defaultModel"`
}

func workspaceAIUseCaseError(err error) error {
	var invalid *InvalidError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrProviderPrivacyReview):
		return err
	case errors.As(err, &invalid):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, ErrAccessNotGranted), errors.Is(err, ErrDisabled), errors.Is(err, ErrActivationBlocked):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrSettingsStale), errors.Is(err, ErrSkillsStale),
		errors.Is(err, ErrExceptionStale), errors.Is(err, ErrExceptionCatalogStale), errors.Is(err, ErrExceptionConfirmation),
		errors.Is(err, ErrExceptionNotApproved), errors.Is(err, ErrExceptionNotEnabled), errors.Is(err, ErrModelUnavailable),
		errors.Is(err, ErrModelSelectionRequired), errors.Is(err, ErrConfirmationRequired), errors.Is(err, ErrRevocationConfirmation),
		errors.Is(err, ErrAutoConfirmation), errors.Is(err, ErrUnrestrictedConfirmation), errors.Is(err, ErrNotConfigured),
		errors.Is(err, ErrIncomplete):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func workspaceAIReadMeta(id, title, description string, permission identity.Permission) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
	}
}

func workspaceAIProviderPrivacyReadMeta(id, title, description string) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{identity.WorkspaceRead}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI},
	}
}

func workspaceAIWriteMeta(id, title, description string, permission identity.Permission, classification usecases.ActionClassification) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: classification,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI},
	}
}

func (s *Service) workspaceModelsResult(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (workspaceModelsUseCaseResult, error) {
	models, err := s.ListWorkspaceModels(ctx, actor, workspaceID)
	if err != nil {
		return workspaceModelsUseCaseResult{}, err
	}
	defaults, err := s.WorkspaceModelDefaults(ctx, workspaceID)
	if err != nil {
		return workspaceModelsUseCaseResult{}, err
	}
	if models == nil {
		models = []ModelOption{}
	}
	return workspaceModelsUseCaseResult{Models: models, DefaultProvider: defaults.Provider, DefaultModel: defaults.Model}, nil
}

// UseCases registers the owner-only workspace AI settings, skills, exceptions,
// and model allowlist actions on the shared use-case registry. Secret fields
// remain write-only and masked responses never echo credentials.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("workspace AI use cases require the workspace AI service")
	}
	descriptors := make([]*usecases.Descriptor, 0, 9)
	add := func(descriptor *usecases.Descriptor, err error) error {
		if err != nil {
			return err
		}
		descriptors = append(descriptors, descriptor)
		return nil
	}

	listPrivacy, err := usecases.Define(
		workspaceAIProviderPrivacyReadMeta("workspace_ai_provider_privacy_list_v1", "Read provider privacy reviews",
			"Read owner-reviewed provider privacy status and non-secret evidence references."),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[providerPrivacyReviews], error) {
			reviews, err := s.ListProviderPrivacy(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[providerPrivacyReviews]{}, workspaceAIUseCaseError(err)
			}
			if reviews == nil {
				reviews = []ProviderPrivacyReview{}
			}
			return usecases.Reply[providerPrivacyReviews]{Data: providerPrivacyReviews{Reviews: reviews}, Summary: "Read provider privacy reviews."}, nil
		},
		privateUIRoute("GET", privateUIWorkspaceAIPrefix+"/provider-privacy", usecases.DefaultJSONRoute),
	)
	if err := add(listPrivacy, err); err != nil {
		return nil, err
	}
	savePrivacy, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_provider_privacy_save_v1", "Review provider privacy",
			"Record an owner review of account-specific provider privacy controls and non-secret evidence.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryCredentials)),
		func(ctx context.Context, ex usecases.Execution, input ProviderPrivacyInput) (usecases.Reply[providerPrivacyReviews], error) {
			if err := s.SaveProviderPrivacy(ctx, ex.Actor, ex.WorkspaceID, input); err != nil {
				return usecases.Reply[providerPrivacyReviews]{}, workspaceAIUseCaseError(err)
			}
			reviews, err := s.ListProviderPrivacy(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[providerPrivacyReviews]{}, workspaceAIUseCaseError(err)
			}
			if reviews == nil {
				reviews = []ProviderPrivacyReview{}
			}
			return usecases.Reply[providerPrivacyReviews]{Data: providerPrivacyReviews{Reviews: reviews}, Summary: "Saved provider privacy review."}, nil
		},
		privateUIRoute("POST", privateUIWorkspaceAIPrefix+"/provider-privacy", usecases.DefaultJSONRoute),
	)
	if err := add(savePrivacy, err); err != nil {
		return nil, err
	}

	getSettings, err := usecases.Define(
		workspaceAIReadMeta("workspace_ai_settings_get_v1", "Read workspace AI settings",
			"Read the owner-only workspace AI configuration summary with credentials masked.", identity.WorkspaceRead),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[Settings], error) {
			settings, err := s.Get(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[Settings]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[Settings]{Data: settings, Summary: "Read workspace AI settings."}, nil
		},
		privateUIRoute("GET", privateUIWorkspaceAIPrefix, usecases.DefaultJSONRoute),
	)
	if err := add(getSettings, err); err != nil {
		return nil, err
	}

	updateSettings, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_settings_update_v1", "Update workspace AI settings",
			"Update owner-only workspace AI provider, model, budget, access grants, and write-only API credential settings.",
			identity.WorkspaceUpdate, usecases.HighRiskAction(usecases.ActionCategoryCredentials)),
		func(ctx context.Context, ex usecases.Execution, input updateSettingsUseCaseInput) (usecases.Reply[Settings], error) {
			models := make([]ModelInput, 0, len(input.Models))
			for _, model := range input.Models {
				models = append(models, ModelInput{
					Provider: model.Provider, Model: model.Model, DisplayName: model.DisplayName,
					ReasoningLevels: model.ReasoningLevels, MaxInputTokens: model.MaxInputTokens,
					InputPriceMicrosPerMillion:  model.InputPriceMicrosPerMillion,
					OutputPriceMicrosPerMillion: model.OutputPriceMicrosPerMillion,
					Tools:                       model.Tools, Vision: model.Vision, Streaming: model.Streaming,
					StructuredOutput: model.StructuredOutput, Source: model.Source, Verified: model.Verified,
				})
			}
			if input.Models == nil {
				models = nil
			}
			settings, err := s.Save(ctx, ex.Actor, ex.WorkspaceID, SaveInput{
				Revision: input.Revision, Provider: input.Provider, Model: input.Model,
				ReasoningLevels: input.ReasoningLevels, Models: models,
				WorkspaceMonthlyBudgetCents: input.WorkspaceMonthlyBudgetCents,
				UserMonthlyBudgetCents:      input.UserMonthlyBudgetCents,
				UserRequestsPerMinute:       input.UserRequestsPerMinute,
				WorkspaceRequestsPerMinute:  input.WorkspaceRequestsPerMinute,
				MaxOutputTokens:             input.MaxOutputTokens, APIKey: input.APIKey,
				RoleGrants: input.RoleGrants, MemberGrants: input.MemberGrants,
				ConfirmRevocation: input.ConfirmRevocation,
				AutoRoleGrants:    input.AutoRoleGrants, AutoMemberGrants: input.AutoMemberGrants,
				ConfirmAutoChange:      input.ConfirmAutoChange,
				UnrestrictedRoleGrants: input.UnrestrictedRoleGrants, UnrestrictedMemberGrants: input.UnrestrictedMemberGrants,
				ConfirmUnrestrictedChange: input.ConfirmUnrestrictedChange,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[Settings]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[Settings]{Data: settings, Summary: "Updated workspace AI settings."}, nil
		},
		privateUIRoute("PATCH", privateUIWorkspaceAIPrefix, usecases.DefaultJSONRoute),
	)
	if err := add(updateSettings, err); err != nil {
		return nil, err
	}

	enable, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_enable_v1", "Enable workspace AI",
			"Enable workspace AI at the current configuration revision.", identity.WorkspaceUpdate, usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input preferenceUseCaseInput) (usecases.Reply[Settings], error) {
			settings, err := s.Enable(ctx, ex.Actor, ex.WorkspaceID, input.Revision, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[Settings]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[Settings]{Data: settings, Summary: "Enabled workspace AI."}, nil
		},
		privateUIRoute("POST", privateUIWorkspaceAIPrefix+"/enable", usecases.DefaultJSONRoute),
	)
	if err := add(enable, err); err != nil {
		return nil, err
	}

	disable, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_disable_v1", "Disable workspace AI",
			"Disable workspace AI at the current configuration revision; requires explicit confirmation.", identity.WorkspaceUpdate, usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input preferenceUseCaseInput) (usecases.Reply[Settings], error) {
			settings, err := s.Disable(ctx, ex.Actor, ex.WorkspaceID, input.Revision, input.Confirmed, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[Settings]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[Settings]{Data: settings, Summary: "Disabled workspace AI."}, nil
		},
		privateUIRoute("POST", privateUIWorkspaceAIPrefix+"/disable", usecases.DefaultJSONRoute),
	)
	if err := add(disable, err); err != nil {
		return nil, err
	}

	skillsGet, err := usecases.Define(
		workspaceAIReadMeta("workspace_ai_skills_get_v1", "Read workspace AI skills",
			"Read the platform-maintained AI skill catalog and owner enablement choices.", identity.WorkspaceRead),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[SkillsView], error) {
			view, err := s.Skills(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[SkillsView]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[SkillsView]{Data: view, Summary: "Read workspace AI skills."}, nil
		},
		privateUIRoute("GET", privateUIWorkspaceAIPrefix+"/skills", usecases.DefaultJSONRoute),
	)
	if err := add(skillsGet, err); err != nil {
		return nil, err
	}

	skillsUpdate, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_skills_update_v1", "Update workspace AI skills",
			"Save explicit owner enablement choices for platform-maintained AI skills.", identity.WorkspaceUpdate,
			usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy)),
		func(ctx context.Context, ex usecases.Execution, input updateSkillsUseCaseInput) (usecases.Reply[SkillsView], error) {
			selections := make([]SkillSelection, 0, len(input.Skills))
			for _, selection := range input.Skills {
				selections = append(selections, SkillSelection{ID: selection.ID, Enabled: selection.Enabled})
			}
			view, err := s.UpdateSkills(ctx, ex.Actor, ex.WorkspaceID, input.Revision, selections, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[SkillsView]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[SkillsView]{Data: view, Summary: "Updated workspace AI skills."}, nil
		},
		privateUIRoute("PATCH", privateUIWorkspaceAIPrefix+"/skills", usecases.DefaultJSONRoute),
	)
	if err := add(skillsUpdate, err); err != nil {
		return nil, err
	}

	exceptionsGet, err := usecases.Define(
		workspaceAIReadMeta("workspace_ai_exceptions_get_v1", "Read workspace AI exceptions",
			"Read the owner-only approval exception catalog, enablements, and member grants.", identity.WorkspaceRead),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[ExceptionsView], error) {
			view, err := s.Exceptions(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[ExceptionsView]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[ExceptionsView]{Data: view, Summary: "Read workspace AI approval exceptions."}, nil
		},
		privateUIRoute("GET", privateUIWorkspaceAIPrefix+"/exceptions", usecases.DefaultJSONRoute),
	)
	if err := add(exceptionsGet, err); err != nil {
		return nil, err
	}

	exceptionsUpdate, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_exceptions_update_v1", "Update workspace AI exceptions",
			"Save owner-confirmed approval exception enablements and named member grants.", identity.WorkspaceUpdate,
			usecases.HighRiskAction(usecases.ActionCategorySecurityControls)),
		func(ctx context.Context, ex usecases.Execution, input saveExceptionsUseCaseInput) (usecases.Reply[ExceptionsView], error) {
			grants := make([]ExceptionGrantInput, 0, len(input.Grants))
			for _, grant := range input.Grants {
				grants = append(grants, ExceptionGrantInput{UserID: grant.UserID, Action: grant.Action})
			}
			view, err := s.SaveExceptions(ctx, ex.Actor, ex.WorkspaceID, SaveExceptionsInput{
				Revision: input.Revision, CatalogVersion: input.CatalogVersion,
				EnabledActions: input.EnabledActions, Grants: grants, Confirmed: input.Confirmed,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ExceptionsView]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[ExceptionsView]{Data: view, Summary: "Updated workspace AI approval exceptions."}, nil
		},
		privateUIRoute("PATCH", privateUIWorkspaceAIPrefix+"/exceptions", usecases.DefaultJSONRoute),
	)
	if err := add(exceptionsUpdate, err); err != nil {
		return nil, err
	}

	modelsList, err := usecases.Define(
		workspaceAIReadMeta("workspace_ai_models_list_v1", "List workspace AI models",
			"List the workspace-model allowlist and defaults for an AI configurer.", identity.AIConfigure),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[workspaceModelsUseCaseResult], error) {
			result, err := s.workspaceModelsResult(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceModelsUseCaseResult]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[workspaceModelsUseCaseResult]{Data: result, Summary: "Read workspace AI models."}, nil
		},
		privateUIRoute("GET", privateUIWorkspaceAIPrefix+"/models", usecases.DefaultJSONRoute),
	)
	if err := add(modelsList, err); err != nil {
		return nil, err
	}

	modelDefault, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_model_default_set_v1", "Set default workspace AI model",
			"Make an enabled workspace model the default.", identity.AIConfigure, usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input modelTargetUseCaseInput) (usecases.Reply[workspaceModelsUseCaseResult], error) {
			if err := s.SetWorkspaceModelDefault(ctx, ex.Actor, ex.WorkspaceID, input.Provider, input.Model); err != nil {
				return usecases.Reply[workspaceModelsUseCaseResult]{}, workspaceAIUseCaseError(err)
			}
			result, err := s.workspaceModelsResult(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceModelsUseCaseResult]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[workspaceModelsUseCaseResult]{Data: result, Summary: "Set the default workspace AI model."}, nil
		},
		privateUIRoute("POST", privateUIWorkspaceAIPrefix+"/models/default", usecases.DefaultJSONRoute),
	)
	if err := add(modelDefault, err); err != nil {
		return nil, err
	}

	modelEnabled, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_model_enabled_set_v1", "Enable or disable workspace AI model",
			"Enable or disable one model in the workspace allowlist.", identity.AIConfigure, usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input modelTargetUseCaseInput) (usecases.Reply[workspaceModelsUseCaseResult], error) {
			if err := s.SetWorkspaceModelEnabled(ctx, ex.Actor, ex.WorkspaceID, input.Provider, input.Model, input.Enabled); err != nil {
				return usecases.Reply[workspaceModelsUseCaseResult]{}, workspaceAIUseCaseError(err)
			}
			result, err := s.workspaceModelsResult(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceModelsUseCaseResult]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[workspaceModelsUseCaseResult]{Data: result, Summary: "Updated the workspace AI model allowlist."}, nil
		},
		privateUIRoute("POST", privateUIWorkspaceAIPrefix+"/models/enabled", usecases.DefaultJSONRoute),
	)
	if err := add(modelEnabled, err); err != nil {
		return nil, err
	}

	modelDelete, err := usecases.Define(
		workspaceAIWriteMeta("workspace_ai_model_delete_v1", "Remove workspace AI model",
			"Remove one model from the workspace allowlist.", identity.AIConfigure, usecases.OrdinaryAction()),
		func(ctx context.Context, ex usecases.Execution, input modelTargetUseCaseInput) (usecases.Reply[workspaceModelsUseCaseResult], error) {
			if err := s.DeleteWorkspaceModel(ctx, ex.Actor, ex.WorkspaceID, input.Provider, input.Model); err != nil {
				return usecases.Reply[workspaceModelsUseCaseResult]{}, workspaceAIUseCaseError(err)
			}
			result, err := s.workspaceModelsResult(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceModelsUseCaseResult]{}, workspaceAIUseCaseError(err)
			}
			return usecases.Reply[workspaceModelsUseCaseResult]{Data: result, Summary: "Removed the workspace AI model."}, nil
		},
		privateUIRoute("POST", privateUIWorkspaceAIPrefix+"/models/delete", usecases.DefaultJSONRoute),
	)
	if err := add(modelDelete, err); err != nil {
		return nil, err
	}
	return descriptors, nil
}
