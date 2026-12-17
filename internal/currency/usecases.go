package currency

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

const (
	permissionCurrenciesRead   identity.Permission = "currencies:read"
	permissionCurrenciesUpdate identity.Permission = "currencies:update"
)

type currencySettingView struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
	Default  bool   `json:"default"`
}

type currencyAvailableView struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
}

type currencySettingRowView struct {
	Code          string `json:"code"`
	Decimals      int    `json:"decimals"`
	Default       bool   `json:"default"`
	Legacy        bool   `json:"legacy"`
	LegacyDefault bool   `json:"legacyDefault"`
}

type currencySettingsView struct {
	WorkspaceID      int64                    `json:"workspaceId"`
	CanRead          bool                     `json:"canRead"`
	CanWrite         bool                     `json:"canWrite"`
	CanReadWorkspace bool                     `json:"canReadWorkspace"`
	Revision         int64                    `json:"revision"`
	Currencies       []currencySettingRowView `json:"currencies"`
	Available        []currencyAvailableView  `json:"available"`
}

type currencySaveInput struct {
	Revision    *int64                `json:"revision,omitempty"`
	Current     []currencySettingView `json:"current,omitempty"`
	DefaultCode string                `json:"defaultCode,omitempty"`
	RemoveCodes []string              `json:"removeCodes,omitempty"`
	NewCode     string                `json:"newCode,omitempty"`
}

// AssistantUseCases registers currency settings reads and saves on the shared
// registry. Permission checks and optimistic revision checks stay in the
// currency service; the handlers only mirror the legacy settings workflow.
func (s *Service) AssistantUseCases() ([]*usecases.Descriptor, error) {
	if s == nil || s.auth == nil {
		return nil, errors.New("currency use cases require currency service")
	}
	currencySurfaces := []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant}
	get, err := usecases.Define(usecases.Meta{
		ID: "currency_settings_get_v1", Version: "v1", Title: "Read currency settings",
		Description: "Read the workspace currency configuration, revision, and available currencies for an authorized member.",
		Permissions: []identity.Permission{permissionCurrenciesRead}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: currencySurfaces,
		DefaultSurfaces:   currencySurfaces,
	}, func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[currencySettingsView], error) {
		view, err := s.settingsView(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[currencySettingsView]{}, currencyUseCaseError(err)
		}
		return usecases.Reply[currencySettingsView]{Data: view, Summary: "Read currency settings."}, nil
	}, privateUICurrencyRoutes()[0])
	if err != nil {
		return nil, err
	}
	save, err := usecases.Define(usecases.Meta{
		ID: "currency_settings_save_v1", Version: "v1", Title: "Save currency settings",
		Description: "Replace or add workspace currencies and choose the single enabled default, requiring the current settings revision.",
		Permissions: []identity.Permission{permissionCurrenciesUpdate}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		AuditAction: "workspace.currencies.update", Recovery: "Save the previous currency list and default at the current revision.",
		SupportedSurfaces: currencySurfaces,
		DefaultSurfaces:   currencySurfaces,
	}, func(ctx context.Context, ex usecases.Execution, input currencySaveInput) (usecases.Reply[currencySettingsView], error) {
		if err := s.applyCurrencySave(ctx, ex.Actor, ex.WorkspaceID, input); err != nil {
			return usecases.Reply[currencySettingsView]{}, currencyUseCaseError(err)
		}
		view, err := s.settingsView(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[currencySettingsView]{}, currencyUseCaseError(err)
		}
		return usecases.Reply[currencySettingsView]{Data: view, Summary: "Saved currency settings."}, nil
	}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
		input := value.(currencySaveInput)
		view, err := s.settingsView(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return nil, currencyUseCaseError(err)
		}
		raw, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		state, err := json.Marshal(struct {
			Revision   int64                    `json:"revision"`
			Currencies []currencySettingRowView `json:"currencies"`
		}{view.Revision, view.Currencies})
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(state)
		return workspacetools.Proposal{
			TargetType: "currency_settings", TargetSummary: "Save currency settings",
			Consequences:        "Replaces the enabled workspace currencies and chooses one default; currencies used by existing records cannot be removed.",
			PreconditionHash:    hex.EncodeToString(sum[:]),
			PreconditionSummary: fmt.Sprintf("Currency settings revision %d.", view.Revision),
			Arguments:           raw,
		}, nil
	}), privateUICurrencyRoutes()[1])
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{get, save}, nil
}

func (s *Service) settingsView(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (currencySettingsView, error) {
	readPlan, readErr := s.auth.PlanResourceAccess(ctx, actor, workspaceID, permissionCurrenciesRead)
	updatePlan, updateErr := s.auth.PlanResourceAccess(ctx, actor, workspaceID, permissionCurrenciesUpdate)
	canRead := readErr == nil && len(readPlan.Grants) > 0
	canWrite := updateErr == nil && len(updatePlan.Grants) > 0
	if !canRead && !canWrite {
		if readErr != nil && !errors.Is(readErr, identity.ErrForbidden) {
			return currencySettingsView{}, readErr
		}
		return currencySettingsView{}, identity.ErrForbidden
	}
	workspaceRead := false
	if _, err := s.auth.PlanResourceAccess(ctx, actor, workspaceID, identity.WorkspaceRead); err == nil {
		workspaceRead = true
	}
	available := make([]currencyAvailableView, 0)
	for _, c := range Available() {
		available = append(available, currencyAvailableView{Code: c.Code, Decimals: c.Decimals})
	}
	out := currencySettingsView{
		WorkspaceID: int64(workspaceID), CanRead: canRead, CanWrite: canWrite,
		CanReadWorkspace: workspaceRead, Currencies: []currencySettingRowView{}, Available: available,
	}
	if canRead {
		stored, revision, err := s.ListCurrenciesSnapshot(ctx, actor, workspaceID)
		if err != nil {
			return currencySettingsView{}, err
		}
		out.Revision = revision
		for _, c := range stored {
			canonical, ok := Canonical(c.Code)
			legacy := !ok || canonical.Decimals != c.Decimals
			out.Currencies = append(out.Currencies, currencySettingRowView{
				Code: c.Code, Decimals: c.Decimals, Default: c.Default,
				Legacy: legacy, LegacyDefault: legacy && c.Default,
			})
		}
		return out, nil
	}
	revision, err := s.Revision(ctx, actor, workspaceID)
	if err != nil {
		return currencySettingsView{}, err
	}
	out.Revision = revision
	return out, nil
}

func (s *Service) applyCurrencySave(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input currencySaveInput) error {
	readPlan, readErr := s.auth.PlanResourceAccess(ctx, actor, workspaceID, permissionCurrenciesRead)
	if readErr != nil && !errors.Is(readErr, identity.ErrForbidden) {
		return readErr
	}
	if readErr != nil || len(readPlan.Grants) == 0 {
		// Update-only branch, as on the legacy page: only a blank or "__new"
		// default may add a currency; anything else is invalid, and a
		// missing/invalid revision is a conflict.
		if input.DefaultCode != "" && input.DefaultCode != "__new" {
			return ErrInvalidInput
		}
		if input.Revision == nil || *input.Revision < 0 {
			return ErrConflict
		}
		return s.AddCurrencyAtRevision(ctx, actor, workspaceID, input.NewCode, input.DefaultCode == "__new", *input.Revision)
	}
	if len(input.Current) == 0 || input.Revision == nil {
		return ErrConflict
	}
	remove := make(map[string]bool, len(input.RemoveCodes))
	for _, code := range input.RemoveCodes {
		remove[code] = true
	}
	current := make([]Currency, 0, len(input.Current))
	values := make([]Currency, 0, len(input.Current)+1)
	for _, saved := range input.Current {
		c := Currency{Code: saved.Code, Decimals: saved.Decimals, Default: saved.Default}
		current = append(current, c)
		if !remove[c.Code] {
			c.Default = input.DefaultCode == c.Code
			values = append(values, c)
		}
	}
	found := input.NewCode == ""
	for _, c := range Available() {
		if c.Code == input.NewCode {
			c.Default = input.DefaultCode == "__new"
			values = append(values, c)
			found = true
			break
		}
	}
	if !found || (input.NewCode == "" && input.DefaultCode == "__new") {
		return ErrInvalidInput
	}
	return s.SetCurrenciesAtRevision(ctx, actor, workspaceID, values, current, *input.Revision)
}

func currencyUseCaseError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrInUse):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	case errors.Is(err, ErrConflict):
		return fmt.Errorf("%w: %v", workspacetools.ErrPreconditionFailed, err)
	default:
		return err
	}
}
