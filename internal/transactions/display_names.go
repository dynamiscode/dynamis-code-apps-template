package transactions

import (
	"context"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// UserDisplayNames returns non-empty display names for existing users by ID.
// Missing users and users without a display name are omitted. A request can
// contain at most 100 IDs.
func (s *Service) UserDisplayNames(ctx context.Context, ids []identity.UserID) (map[identity.UserID]string, error) {
	if len(ids) > 100 {
		return nil, ErrInvalidInput
	}
	names := make(map[identity.UserID]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	args := make([]any, 0, len(ids))
	placeholders := make([]string, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, ErrInvalidInput
		}
		args = append(args, id)
		placeholders = append(placeholders, "$"+strconv.Itoa(len(args)))
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, display_name FROM users WHERE id IN (`+strings.Join(placeholders, ",")+`) AND display_name <> ''`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id identity.UserID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = name
	}
	return names, rows.Err()
}
