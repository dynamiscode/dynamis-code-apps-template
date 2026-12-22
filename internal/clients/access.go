package clients

import (
	"context"
	"database/sql"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const (
	clientRead        identity.Permission = "clients:read"
	clientCreate      identity.Permission = "clients:create"
	clientUpdate      identity.Permission = "clients:update"
	clientArchive     identity.Permission = "clients:archive"
	clientRestore     identity.Permission = "clients:restore"
	clientDelete      identity.Permission = "clients:delete"
	clientFieldsRead  identity.Permission = "client_fields:read"
	clientEmailVerify identity.Permission = "client_email_verification:manage"
)

func clientAttributes(client Client) identity.ResourceAttributes {
	var attrs identity.ResourceAttributes
	if client.CreatedByUserID != nil {
		attrs.CreatedBy = *client.CreatedByUserID
	}
	return attrs
}

func clientPredicate(plan identity.ResourceAccessPlan) (string, []any) {
	if plan.UserID == 0 {
		return "1 = 0", nil
	}
	var alternatives []string
	var args []any
	for _, grant := range plan.Grants {
		var conditions []string
		var values []any
		valid := true
		for _, condition := range grant {
			switch condition {
			case identity.RoleConditionCreatedByCurrentMember:
				conditions = append(conditions, "created_by_user_id = ?")
				values = append(values, plan.UserID)
			default:
				valid = false
			}
		}
		if !valid {
			continue
		}
		if len(conditions) == 0 {
			return "1 = 1", nil
		}
		alternatives = append(alternatives, "("+strings.Join(conditions, " AND ")+")")
		args = append(args, values...)
	}
	if len(alternatives) == 0 {
		return "1 = 0", nil
	}
	return "(" + strings.Join(alternatives, " OR ") + ")", args
}

func (s *Service) admitMutation(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) error {
	if err := s.auth.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
		return err
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "clients")
	if err != nil {
		return err
	}
	if !available {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) readableClient(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, client Client) bool {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	return err == nil && plan.Allows(clientAttributes(client))
}
func (s *Service) clientOutputAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID) (bool, bool) {
	members, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "members:read")
	readMembers := err == nil && members.Allows(identity.ResourceAttributes{})
	clients, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	readAll := false
	if err == nil {
		for _, grant := range clients.Grants {
			if len(grant) == 0 {
				readAll = true
				break
			}
		}
	}
	return readMembers, readAll
}

func maskClient(client Client, actor identity.Principal, readMembers, readAll bool) Client {
	if client.CreatedByUserID != nil && *client.CreatedByUserID != actor.UserID && !readMembers {
		client.CreatedByUserID = nil
	}
	if !readAll {
		client.PossibleDuplicate = false
	}
	return client
}

func (s *Service) authorizedClient(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, permission identity.Permission) (Client, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
	if err != nil {
		if permission == clientRead {
			// A managed feature restriction is a workspace-level denial, not
			// record concealment: surface it as forbidden (as mutations and
			// non-owner kernel denials already do) instead of masking the
			// client as missing. Other plan failures stay blind.
			if available, featureErr := s.auth.FeatureAvailableReadTx(ctx, tx, workspaceID, "clients"); featureErr == nil && !available {
				return Client{}, identity.ErrForbidden
			}
			return Client{}, ErrNotFound
		}
		return Client{}, identity.ErrForbidden
	}
	client, err := s.get(ctx, tx, workspaceID, clientID)
	if err != nil {
		return Client{}, err
	}
	if !plan.Allows(clientAttributes(client)) {
		if s.readableClient(ctx, tx, actor, workspaceID, client) {
			return Client{}, identity.ErrForbidden
		}
		return Client{}, ErrNotFound
	}
	return client, nil
}
