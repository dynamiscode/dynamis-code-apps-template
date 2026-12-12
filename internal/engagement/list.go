package engagement

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// ListInput selects a 1-based page. A nil assignee includes all assignees;
// a pointer to zero selects unassigned engagements.
type ListInput struct {
	Search     string
	StageID    StageID
	AssigneeID *identity.UserID
	Page       int
	Limit      int
	Sort       string
	Direction  string
}

type ListItem struct {
	ID         ID
	Name       string
	ClientID   clients.ClientID
	ClientName string
	StageID    StageID
	AssigneeID identity.UserID
}

type Page struct {
	Engagements []ListItem
	Total       int
	Page        int
	// Facets holds per-dimension counts over the full filtered set under the
	// same read plans (UNBLOCK-A8). The "stage" dimension excludes only the
	// stage filter; "assignee" excludes only the assignee filter and is
	// omitted entirely when the caller cannot read members (degraded-empty).
	// json:"-" keeps the public API shape unchanged; the private UI handler
	// maps facets explicitly.
	Facets map[string][]FacetCount `json:"-"`
}

// FacetCount is one value's count within a facet dimension. Stage values are
// stage short IDs; assignee values are member short IDs, or "unassigned".
type FacetCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// List returns engagements in descending ID order by default, including archived stages.
// Search matches literal substrings in engagement and client names, folding ASCII letters only.
func (s *Service) List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input ListInput) (Page, error) {
	if input.Page < 1 || input.Page > clients.MaxListPage || input.Limit < 1 || input.Limit > 100 || input.StageID < 0 || (input.AssigneeID != nil && *input.AssigneeID < 0) || !utf8.ValidString(input.Search) || utf8.RuneCountInString(input.Search) > 200 {
		return Page{}, ErrInvalidInput
	}
	var column string
	order := "e.id DESC"
	if input.Sort != "" {
		switch input.Sort {
		case "name":
			column = "e.name"
		case "client":
			column = "c.display_name"
		case "stage":
			column = "s.name"
		case "assignee":
			column = "COALESCE(u.email, '')"
		default:
			return Page{}, ErrInvalidInput
		}
		switch input.Direction {
		case "asc":
			order = column + " ASC, e.id ASC"
		case "desc":
			order = column + " DESC, e.id DESC"
		default:
			return Page{}, ErrInvalidInput
		}
	} else if input.Direction != "" {
		return Page{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "engagements:read")
	if err != nil {
		return Page{}, identity.ErrForbidden
	}
	clientPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "clients:read")
	if err != nil {
		return Page{}, identity.ErrForbidden
	}
	if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "engagement_stages:read"); err != nil {
		return Page{}, identity.ErrForbidden
	}
	memberPlan, memberErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "members:read")
	readMembers := memberErr == nil && memberPlan.Allows(identity.ResourceAttributes{})
	if !readMembers && (input.Sort == "assignee" || (input.AssigneeID != nil && *input.AssigneeID != actor.UserID)) {
		return Page{}, identity.ErrForbidden
	}
	baseWhere := ` FROM engagements e JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id JOIN engagement_stages s ON s.workspace_id = e.workspace_id AND s.id = e.stage_id LEFT JOIN users u ON u.id = e.assignee_id WHERE e.workspace_id = ?`
	baseArgs := []any{workspaceID}
	predicate, predicateArgs := engagementPredicate(plan, "e")
	baseWhere += ` AND ` + predicate
	baseArgs = append(baseArgs, predicateArgs...)
	predicate, predicateArgs = clientPredicate(clientPlan, "c")
	baseWhere += ` AND ` + predicate
	baseArgs = append(baseArgs, predicateArgs...)
	if search := strings.TrimSpace(input.Search); search != "" {
		needle := database.ASCIILowerExpr(s.driver, "?")
		baseWhere += ` AND (` + database.ContainsExpr(s.driver, database.ASCIILowerExpr(s.driver, "e.name"), needle) + ` OR ` + database.ContainsExpr(s.driver, database.ASCIILowerExpr(s.driver, "c.display_name"), needle) + `)`
		baseArgs = append(baseArgs, search, search)
	}
	// withFilters builds the filtered set, optionally dropping one facet
	// dimension's own filter (exclude-self-filter semantics for facets).
	withFilters := func(exclude string) (string, []any) {
		where, args := baseWhere, append([]any(nil), baseArgs...)
		if exclude != "stage" && input.StageID != 0 {
			where += ` AND e.stage_id = ?`
			args = append(args, input.StageID)
		}
		if exclude != "assignee" && input.AssigneeID != nil {
			if *input.AssigneeID == 0 {
				where += ` AND e.assignee_id IS NULL`
			} else {
				where += ` AND e.assignee_id = ?`
				args = append(args, *input.AssigneeID)
			}
		}
		return where, args
	}
	where, args := withFilters("")
	var result Page
	result.Page = input.Page
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT COUNT(*)`+where), args...).Scan(&result.Total); err != nil {
		return Page{}, err
	}
	query := `SELECT e.id, e.name, e.client_id, c.display_name, e.stage_id, COALESCE(e.assignee_id, 0)` + where + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), append(args, input.Limit, (input.Page-1)*input.Limit)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	result.Engagements = make([]ListItem, 0, input.Limit)
	for rows.Next() {
		var item ListItem
		if err := rows.Scan(&item.ID, &item.Name, &item.ClientID, &item.ClientName, &item.StageID, &item.AssigneeID); err != nil {
			return Page{}, err
		}
		if !readMembers && item.AssigneeID != actor.UserID {
			item.AssigneeID = 0
		}
		result.Engagements = append(result.Engagements, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	if err := rows.Close(); err != nil {
		return Page{}, err
	}
	facets, err := s.listFacets(ctx, tx, withFilters, readMembers)
	if err != nil {
		return Page{}, err
	}
	result.Facets = facets
	if err := tx.Commit(); err != nil {
		return Page{}, err
	}
	return result, nil
}

// listFacets counts stage and assignee values over the caller's full filtered
// set inside the list transaction's read plans, so a conditional-grant reader
// never counts rows they cannot see. Each dimension excludes only its own
// filter, so its counts sum to the total with that filter removed. The
// assignee dimension is omitted when the caller cannot read members, matching
// the list's assignee masking (degraded-empty, never guessed counts).
func (s *Service) listFacets(ctx context.Context, tx *sql.Tx, withFilters func(string) (string, []any), readMembers bool) (map[string][]FacetCount, error) {
	facets := map[string][]FacetCount{"stage": {}}
	stageWhere, stageArgs := withFilters("stage")
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT e.stage_id, COUNT(*)`+stageWhere+` GROUP BY e.stage_id ORDER BY e.stage_id`), stageArgs...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var stageID StageID
		var count int
		if err := rows.Scan(&stageID, &count); err != nil {
			rows.Close()
			return nil, err
		}
		facets["stage"] = append(facets["stage"], FacetCount{Value: stageID.String(), Count: count})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if !readMembers {
		return facets, nil
	}
	facets["assignee"] = []FacetCount{}
	assigneeWhere, assigneeArgs := withFilters("assignee")
	rows, err = tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT COALESCE(e.assignee_id, 0), COUNT(*)`+assigneeWhere+` GROUP BY e.assignee_id`), assigneeArgs...)
	if err != nil {
		return nil, err
	}
	type assigneeCount struct {
		id    identity.UserID
		count int
	}
	var counts []assigneeCount
	for rows.Next() {
		var entry assigneeCount
		if err := rows.Scan(&entry.id, &entry.count); err != nil {
			rows.Close()
			return nil, err
		}
		counts = append(counts, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	slices.SortFunc(counts, func(a, b assigneeCount) int {
		switch {
		case a.id == b.id:
			return 0
		case a.id == 0:
			return -1
		case b.id == 0:
			return 1
		default:
			if a.id < b.id {
				return -1
			}
			return 1
		}
	})
	for _, entry := range counts {
		value := "unassigned"
		if entry.id != 0 {
			value = entry.id.String()
		}
		facets["assignee"] = append(facets["assignee"], FacetCount{Value: value, Count: entry.count})
	}
	return facets, nil
}
