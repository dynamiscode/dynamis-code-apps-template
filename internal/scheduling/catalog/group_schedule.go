package catalog

import (
	"context"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type GroupSession struct {
	Booking
	Capacity  int   `json:"capacity"`
	Confirmed int   `json:"confirmed"`
	Version   int64 `json:"version"`
}

func (s *Service) GroupSchedule(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource ResourceID) ([]GroupSession, string, error) {
	bookings, zone, err := s.Schedule(ctx, actor, workspace, resource)
	if err != nil {
		return nil, "", err
	}
	available, err := s.auth.FeatureAvailable(ctx, workspace, "clients")
	if err != nil {
		return nil, "", err
	}
	if !available {
		return nil, "", identity.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT g.booking_id, g.capacity, g.version, COUNT(r.id) FROM scheduling_group_sessions g JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id LEFT JOIN scheduling_group_reservations r ON r.booking_id = g.booking_id AND r.workspace_id = g.workspace_id AND r.status = 'confirmed' WHERE g.workspace_id = $1 AND b.resource_id = $2 GROUP BY g.booking_id, g.capacity, g.version`, workspace, resource)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	capacity := make(map[BookingID]GroupSession)
	for rows.Next() {
		var id BookingID
		var session GroupSession
		if err := rows.Scan(&id, &session.Capacity, &session.Version, &session.Confirmed); err != nil {
			return nil, "", err
		}
		capacity[id] = session
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	sessions := []GroupSession{}
	for _, booking := range bookings {
		if session, ok := capacity[booking.ID]; ok {
			session.Booking = booking
			sessions = append(sessions, session)
		}
	}
	return sessions, zone, nil
}

// GroupSessionStart resolves a local wall time without silently selecting a DST occurrence.
func GroupSessionStart(local, offset, zone string) (time.Time, error) {
	location, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, ErrInvalidInput
	}
	wall, err := time.Parse("2006-01-02T15:04", local)
	if err != nil {
		return time.Time{}, ErrInvalidInput
	}
	var matches []time.Time
	limit := wall.Add(48 * time.Hour)
	for cursor := wall.Add(-48 * time.Hour); !cursor.After(limit); {
		_, seconds := cursor.In(location).Zone()
		candidate := wall.Add(-time.Duration(seconds) * time.Second)
		if candidate.In(location).Format("2006-01-02T15:04:05") == local+":00" {
			duplicate := false
			for _, match := range matches {
				duplicate = duplicate || match.Equal(candidate)
			}
			if !duplicate {
				matches = append(matches, candidate)
			}
		}
		_, end := cursor.In(location).ZoneBounds()
		if end.IsZero() || end.After(limit) {
			break
		}
		cursor = end
	}
	if len(matches) == 1 && offset == "" {
		return matches[0], nil
	}
	if offset != "" {
		parsed, err := time.Parse("2006-01-02T15:04-07:00", local+offset)
		if err == nil {
			for _, candidate := range matches {
				if candidate.Equal(parsed) {
					return candidate, nil
				}
			}
		}
	}
	return time.Time{}, ErrInvalidInput
}
