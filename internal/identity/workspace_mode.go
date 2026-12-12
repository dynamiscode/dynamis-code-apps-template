package identity

import (
	"errors"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

var ErrWorkspaceCreationDisabled = errors.New("workspace creation is disabled in single-workspace mode")

func (s *Service) SetWorkspaceMode(mode config.WorkspaceMode) {
	s.singleWorkspace.Store(mode == config.WorkspaceModeSingle)
}

// WorkspaceCreationEnabled reports whether workspace creation is available
// (multi-workspace mode), mirroring the legacy page's mode fact.
func (s *Service) WorkspaceCreationEnabled() bool {
	return !s.singleWorkspace.Load()
}
