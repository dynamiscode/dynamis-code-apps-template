package identity

import (
	"errors"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

var ErrWorkspaceCreationDisabled = errors.New("workspace creation is disabled in single-workspace mode")

func (s *Service) SetWorkspaceMode(mode config.WorkspaceMode) {
	s.singleWorkspace.Store(mode == config.WorkspaceModeSingle)
}

// WorkspaceCreationEnabled reports whether this instance creates new workspaces.
func (s *Service) WorkspaceCreationEnabled() bool {
	return !s.singleWorkspace.Load()
}
