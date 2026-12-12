package uiapi

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listviews"
)

// A view must be loadable by its owning list. Reuse that list's parser so
// saved filters obey the same rules as a direct list request.
func (h *Handler) validListViewQuery(w http.ResponseWriter, r *http.Request, actor identity.Principal, workspace identity.WorkspaceID, list, query string) bool {
	request := r.Clone(r.Context())
	uri := *r.URL
	uri.RawQuery = query
	request.URL = &uri
	switch list {
	case listviews.ListFiles:
		_, _, ok := parseFilesListQuery(w, request)
		return ok
	case listviews.ListMembers:
		_, _, _, _, _, _, ok := parseMembersQuery(w, request)
		return ok
	case listviews.ListTransactions:
		_, ok := parseTxnListQuery(w, request)
		return ok
	case listviews.ListClients:
		var fields []clients.Field
		choices := map[string][]clients.Option{}
		if h.clientsList != nil {
			var err error
			fields, err = h.clientsList.ListFields(r.Context(), actor, workspace, clients.ListFieldsInput{})
			if err != nil && !errors.Is(err, identity.ErrForbidden) {
				h.listViewProblem(w, r, err)
				return false
			}
			for _, field := range fields {
				if field.Type != clients.FieldTypeSingleChoice {
					continue
				}
				options, err := h.clientsList.ListOptions(r.Context(), actor, workspace, field.ID)
				if err != nil && !errors.Is(err, identity.ErrForbidden) {
					h.listViewProblem(w, r, err)
					return false
				}
				choices[field.ID.String()] = options
			}
		}
		_, ok := parseClientsListQuery(w, request, fields, choices)
		return ok
	default:
		h.listViewProblem(w, r, listviews.ErrInvalidInput)
		return false
	}
}
