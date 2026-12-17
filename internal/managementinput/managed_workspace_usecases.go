package managementinput

import (
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

// ManagedWorkspaceUseCases registers managed-workspace overview, feature
// restrictions, management grants, limits, presets, and invitation actions.
// Every handler delegates to the identity service so management grant,
// owner/manager, review-token, and audit rules stay authoritative.
func ManagedWorkspaceUseCases(identityService *identity.Service) ([]*usecases.Descriptor, error) {
	if identityService == nil {
		return nil, errors.New("managed workspace use cases require the identity service")
	}
	reviewer := &managedLimitsReviewer{}
	builders := []func(*identity.Service) (*usecases.Descriptor, error){
		managedWorkspaceOverviewUseCase,
		managedFeaturesGetUseCase,
		managedFeatureSetUseCase,
		managedGrantsGetUseCase,
		managedGrantsUpdateUseCase,
		managedGrantsPreviewUseCase,
		managedGrantsApplyUseCase,
		managementGrantsGetUseCase,
		managementGrantsResolveUseCase,
		managedLimitsGetUseCase,
		managedLimitsRevisionUseCase,
		managedLimitsRevisionLegacyUseCase,
		managementPresetsSaveLegacyUseCase,
		managementPresetsDeleteLegacyUseCase,
		managedLimitsUpdateUseCase,
		managementLimitsGetUseCase,
		managementPresetsListUseCase,
		managementPresetCreateUseCase,
		managementPresetUpdateUseCase,
		managementPresetDeleteUseCase,
		managementPresetPreviewUseCase,
		managementPresetApplyUseCase,
		presetInvitationContextUseCase,
		presetInvitationReviewUseCase,
		presetInvitationSendUseCase,
		managedInvitationStartUseCase,
		managedInvitationProofCheckUseCase,
		managedInvitationProofCompleteUseCase,
		managedInvitationContinuationCheckUseCase,
		managedInvitationContinuationAcceptUseCase,
		managedInvitationContinuationDeclineUseCase,
	}
	descriptors := make([]*usecases.Descriptor, 0, len(builders)+2)
	for _, build := range builders {
		descriptor, err := build(identityService)
		if err != nil {
			return nil, err
		}
		descriptors = append(descriptors, descriptor)
	}
	preview, err := managedLimitsPreviewUseCase(identityService, reviewer)
	if err != nil {
		return nil, err
	}
	apply, err := managedLimitsApplyUseCase(identityService, reviewer)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, preview, apply)
	return descriptors, nil
}
