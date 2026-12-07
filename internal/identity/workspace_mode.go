package identity

import (
	"errors"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

var ErrWorkspaceCreationDisabled = errors.New("workspace creation is disabled in single-workspace mode")

func (s *Service) SetWorkspaceMode(mode config.WorkspaceMode) {
	s.singleWorkspace.Store(mode == config.WorkspaceModeSingle)
}
