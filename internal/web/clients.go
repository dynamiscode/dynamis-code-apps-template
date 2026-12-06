package web

import (
	"context"
	"errors"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/transactions"
	atoms "example.com/dynamis-code/apps-template/internal/web/components/atoms"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type clientFilterOperator struct {
	Key      string
	LabelKey string
}

// EnableClients mounts the Clients pages. Handlers built without it have no
// Clients routes, so the navigation link and the routes stay absent together.
func (h *Handler) EnableClients(service *clients.Service, preferences *listprefs.Service) {
	h.clients = service
	h.clientsEnabled = service != nil
	h.listPreferences = preferences
	if service != nil {
		h.registerListColumns(listviews.ListClients, func(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID) ([]viewmodel.ListColumn, error) {
			fields, err := service.ListFields(ctx, principal, workspaceID, clients.ListFieldsInput{})
			if errors.Is(err, identity.ErrForbidden) {
				return clientColumns(nil), nil
			}
			return clientColumns(fields), err
		})
	}
}

func (h *Handler) clientsPath(workspaceID identity.WorkspaceID) string {
	return "/workspaces/" + workspaceID.String() + "/clients"
}

func clientTransactionsPageURL(data viewmodel.PageData, page int) string {
	query := url.Values{"transactions_page": {strconv.Itoa(page)}}
	if data.TimelinePage > 1 {
		query.Set("timeline_page", strconv.Itoa(data.TimelinePage))
	}
	if data.ClientReturnQuery != "" {
		query.Set("return", data.ClientReturnQuery)
	}
	return data.CurrentPath + "/" + data.Client.ID.String() + "?" + query.Encode() + "#client-transactions-heading"
}

func clientOptionalString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (h *Handler) clientList(writer http.ResponseWriter, request *http.Request) {
	h.renderClientList(writer, request, http.StatusOK, "", clients.Input{})
}

func (h *Handler) setClientColumn(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil || h.listPreferences == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientPreferencePrincipal(writer, request, "clients:read")
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	fields, err := h.clients.ListFields(request.Context(), principal, workspaceID, clients.ListFieldsInput{})
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.clientError(writer, request, err)
		return
	}
	defaults := make(map[string]bool)
	for _, column := range clientColumns(fields) {
		defaults[column.Key] = column.DefaultVisible
	}
	visible, err := strconv.ParseBool(listVisibleParam(request))
	if err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	if err := h.listPreferences.Set(request.Context(), principal, workspaceID, listprefs.ListClients,
		request.PathValue("column"), visible, defaults); err != nil {
		h.clientError(writer, request, err)
		return
	}
	h.afterListChange(writer, request, h.clientsPath(workspaceID)+clientQuerySuffix(request.URL.Query()), h.rerenderClients)
}

func (h *Handler) resetClientColumns(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil || h.listPreferences == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientPreferencePrincipal(writer, request, "clients:read")
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if err := h.listPreferences.Reset(request.Context(), principal, workspaceID, listprefs.ListClients); err != nil {
		h.clientError(writer, request, err)
		return
	}
	h.afterListChange(writer, request, h.clientsPath(workspaceID)+clientQuerySuffix(request.URL.Query()), h.rerenderClients)
}

func (h *Handler) renderClientList(
	writer http.ResponseWriter,
	request *http.Request,
	status int,
	errorKey string,
	draft clients.Input,
) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, "clients:read")
	if !ok {
		return
	}
	query := request.URL.Query()
	if len(query["archived"]) == 1 && clients.ValidArchivedSelector(query.Get("archived")) && query.Get("archived") != "" {
		query.Add("filter", clientArchiveFilter+":equals:"+query.Get("archived"))
		query.Del("archived")
	}
	fields, err := h.clients.ListFields(request.Context(), principal, workspaceID, clients.ListFieldsInput{})
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.clientError(writer, request, err)
		return
	}
	choices, err := h.clientFilterChoices(request, principal, workspaceID, fields)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	form, valid := clientQueryFromValues(query, fields, choices)
	if !valid {
		status, errorKey = http.StatusBadRequest, "clients.query_invalid"
	}
	limit := h.cfg.DefaultPageSize
	if form.Limit > 0 {
		limit = form.Limit
	}
	pageNumber := listPageNumber(query)
	page, err := h.clients.List(request.Context(), principal, workspaceID,
		form.ListInput(limit, pageNumber))
	if errors.Is(err, clients.ErrInvalidQuery) || errors.Is(err, clients.ErrInvalidInput) {
		status, errorKey, page = http.StatusBadRequest, "clients.query_invalid", clients.Page{}
	} else if err != nil {
		h.clientError(writer, request, err)
		return
	}
	allClients, err := h.clients.List(request.Context(), principal, workspaceID, clients.ListInput{Page: 1, Limit: 1, Archived: clients.ArchivedAll})
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	archivedCount, err := h.clients.CountArchived(request.Context(), principal, workspaceID)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	columns := clientColumns(fields)
	var orderErr error
	columns, orderErr = h.orderListColumns(request, principal, workspaceID, listprefs.ListClients, columns)
	if orderErr != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	defaults := make(map[string]bool, len(columns))
	for _, column := range columns {
		defaults[column.Key] = column.DefaultVisible
	}
	visible := defaults
	if h.listPreferences != nil {
		visible, err = h.listPreferences.Get(request.Context(), principal, workspaceID, listprefs.ListClients, defaults)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	for i := range columns {
		columns[i].Visible = visible[columns[i].Key]
		columns[i].SortHref = clientSortHref(h.clientsPath(workspaceID), query, columns[i].Key, form)
		if form.Sort == columns[i].Key {
			columns[i].SortDirection = "ascending"
			if form.Order == "desc" {
				columns[i].SortDirection = "descending"
			}
		}
	}
	rows, err := h.clientListRows(request, principal, workspaceID, page.Clients, fields, visible)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	filterView := buildListFilterView(h.clientsPath(workspaceID), query, clientListFilterFields(fields, choices), form.Filter)
	if archivedCount == 0 {
		filterView.Fields = filterView.Fields[1:]
	}
	hiddenSort := ""
	hiddenSortLabelKey := ""
	for _, column := range columns {
		if column.Key == form.Sort && !column.Visible {
			hiddenSort = column.Label
			hiddenSortLabelKey = column.LabelKey
		}
	}
	pager := newListPager(request.URL.Path, query, pageNumber, limit, page.Total)
	clearFilters := clientClearFiltersPath(h.clientsPath(workspaceID), query)
	querySuffix := clientQuerySuffix(query)
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	component := clientsPage
	switch {
	case request.Header.Get("HX-History-Restore-Request") == "true":
	case listResultsFragment(request):
		component = clientResults
	case request.Header.Get("HX-Request") == "true":
		// A realtime refresh swaps only the list section, as the Items list does.
		component = clientList
	}
	if h.openDefaultListView(writer, request, listviews.ListClients, principal, workspaceID) {
		return
	}
	archived := form.Archived != "" && form.Archived != clients.ArchivedActive
	view := h.listViewState(request, principal, workspaceID, listviews.ListClients, archived)
	intakeEnabled := h.intake != nil && principal.Permissions[identity.WorkspaceUpdate]
	intakeActive, intakeReady, intakeUnavailable, intakeLink := false, false, false, ""
	if intakeEnabled {
		settings, err := h.intake.GetSettings(request.Context(), principal, workspaceID)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
		intakeActive, intakeReady = settings.Active, settings.HasOpenStage
		if intakeActive {
			token, err := h.intake.GetToken(request.Context(), principal, workspaceID)
			if err != nil {
				intakeUnavailable = true
			} else {
				intakeLink = strings.TrimRight(h.publicURL, "/") + "/intake/" + token
			}
		}
	}
	h.renderClientPage(writer, request, status, component, viewmodel.PageData{
		Title: "Clients", TopbarTitleKey: "clients.title", ErrorKey: errorKey, CSRF: csrf,
		Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
		NavPage: "clients", NavSection: "clients",
		CurrentPath: h.clientsPath(workspaceID),
		Clients:     page.Clients, ListPager: pager,
		HiddenClientSortLabelKey: hiddenSortLabelKey,
		ClientQuery:              form, ClientQueryFields: fields,
		ListColumns: columns, ListRows: rows, ListTotal: page.Total, ListStart: listStart(pageNumber, limit), Filter: filterView,
		ClientPreservedQuery: clientPreservedQuery(query), ListPreservedQuery: filterView.Preserved,
		ListLive: true, ListSearch: form.Search, ListFragment: listResultsFragment(request), ListViews: view.Views, ListViewQuery: view.Query, ListViewBase: view.Base, ListViewRoute: view.Route, ListViewCanShare: view.CanShare, ListViewSaveReason: view.SaveReason, ArchivedClientCount: archivedCount,
		ClientListEmpty:         allClients.Total == 0,
		HasVisibleClientColumns: hasVisibleClientColumns(visible), HasClientFilters: len(form.Filter.Filters) > 0,
		HiddenClientSort:       hiddenSort,
		ClearClientFiltersPath: clearFilters, ClientQuerySuffix: querySuffix, ClientReturnQuery: cloneClientQuery(query).Encode(),
		CanCreateClients:  h.canAttemptClientAction(request, principal, workspaceID, "clients:create"),
		CanUpdateClients:  h.canAttemptClientAction(request, principal, workspaceID, "clients:update"),
		CanArchiveClients: h.canAttemptClientAction(request, principal, workspaceID, "clients:archive"),
		CanRestoreClients: h.canAttemptClientAction(request, principal, workspaceID, "clients:restore"),
		CanDeleteClients:  h.canAttemptClientAction(request, principal, workspaceID, "clients:delete"),
		ListSelectable:    h.canAttemptClientAction(request, principal, workspaceID, "clients:archive") || h.canAttemptClientAction(request, principal, workspaceID, "clients:delete"),
		ClientDraft:       draft,
		FieldsPath:        h.clientFieldsPath(workspaceID),
		CanManageFields:   h.canAttemptClientAction(request, principal, workspaceID, "client_fields:create") || h.canAttemptClientAction(request, principal, workspaceID, "client_fields:archive") || h.canAttemptClientAction(request, principal, workspaceID, "client_fields:restore") || h.canAttemptClientAction(request, principal, workspaceID, "client_fields:delete"),
		IntakeEnabled:     intakeEnabled, IntakeActive: intakeActive, IntakeReady: intakeReady, IntakeUnavailable: intakeUnavailable, IntakeLink: intakeLink,
	})
}

func (h *Handler) renderClientPage(writer http.ResponseWriter, request *http.Request, status int, component func(viewmodel.PageData) templ.Component, data viewmodel.PageData) {
	data.FilesEnabled = h.filesEnabled
	data.ClientsEnabled = h.clientsEnabled
	data.SingleWorkspace = h.workspaceMode == config.WorkspaceModeSingle
	h.localizePage(writer, &data)
	if request.PathValue("engagementId") != "" && data.Title != "" {
		data.Title += " — " + data.T("engagement.list")
	} else {
		data.Title = data.T("clients.title")
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_ = component(data).Render(request.Context(), writer)
}

func clientDraftHasInput(draft clients.Input) bool {
	return draft.DisplayName != "" || draft.Email != "" || draft.Phone != "" || draft.Notes != ""
}

func clientValueDisplay(data viewmodel.PageData, value viewmodel.ClientValueRow) string {
	if value.Value == nil {
		return data.T("clients.value_none")
	}
	switch value.Type {
	case "yes_no":
		if *value.Value == "true" {
			return data.T("clients.yes")
		}
		return data.T("clients.no")
	case "single_choice":
		return value.ValueLabel
	default:
		return *value.Value
	}
}

func clientValueDisplayValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func clientValueYesNoOptions(data viewmodel.PageData, value viewmodel.ClientValueRow) []atoms.SelectOption {
	current := clientValueDisplayValue(value.Value)
	return []atoms.SelectOption{
		{Label: data.T("clients.value_choose"), Disabled: true, Selected: value.Value == nil},
		{Label: data.T("clients.yes"), Value: "true", Selected: current == "true"},
		{Label: data.T("clients.no"), Value: "false", Selected: current == "false"},
	}
}

func clientValueChoiceOptions(data viewmodel.PageData, value viewmodel.ClientValueRow) []atoms.SelectOption {
	options := make([]atoms.SelectOption, 0, len(value.Choices)+1)
	options = append(options, atoms.SelectOption{Label: data.T("clients.value_choose"), Disabled: true, Selected: value.Value == nil})
	for _, choice := range value.Choices {
		options = append(options, atoms.SelectOption{Label: choice.Label, Value: choice.ID, Selected: choice.Selected})
	}
	return options
}

func (h *Handler) createClient(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	draft := clients.Input{
		DisplayName: request.FormValue("display_name"), Email: request.FormValue("email"),
		Phone: request.FormValue("phone"), Notes: request.FormValue("notes"),
	}
	client, err := h.clients.Create(request.Context(), principal, workspaceID, draft, auditContext(request))
	if err != nil {
		if errors.Is(err, clients.ErrInvalidInput) || errors.Is(err, identity.ErrManagedClientCapacity) || errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
			// Modal submissions receive the same form and draft without replacing the page.
			h.renderClientNew(writer, request, http.StatusUnprocessableEntity, clientErrorKey(err), &draft)
			return
		}
		h.clientError(writer, request, err)
		return
	}
	destination := h.clientsPath(workspaceID) + "/result"
	if client.ID != 0 {
		destination = h.clientsPath(workspaceID) + "/" + client.ID.String()
	}
	if request.Header.Get("HX-Request") == "true" && request.FormValue("client_modal") == "1" {
		writer.Header().Set("X-Client-Location", destination)
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	h.redirect(writer, request, destination)
}

func (h *Handler) clientNew(writer http.ResponseWriter, request *http.Request) {
	h.renderClientNew(writer, request, http.StatusOK, "", nil)
}

// renderClientNew renders the full-page fallback or the modal's validation response.
func (h *Handler) renderClientNew(
	writer http.ResponseWriter,
	request *http.Request,
	status int,
	errorKey string,
	draft *clients.Input,
) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, "clients:create")
	if !ok {
		return
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	data := viewmodel.PageData{
		Title: "clients.new_client", ErrorKey: errorKey, CSRF: csrf,
		Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
		NavPage: "clients", NavSection: "clients",
		CurrentPath:     h.clientsPath(workspaceID),
		FieldsPath:      h.clientFieldsPath(workspaceID),
		CanManageFields: principal.Permissions[identity.WorkspaceUpdate],
		CanReadClients:  h.canAttemptClientAction(request, principal, workspaceID, "clients:read"),
		CanEditClients:  true,
	}
	if draft != nil {
		data.ClientDraft = *draft
	}
	if request.Header.Get("HX-Request") == "true" && request.FormValue("client_modal") == "1" {
		h.renderClientPage(writer, request, status, func(data viewmodel.PageData) templ.Component {
			return clientCreateContent(data, true)
		}, data)
		return
	}
	h.renderClientPage(writer, request, status, clientNewPage, data)
}

func (h *Handler) clientDetail(writer http.ResponseWriter, request *http.Request) {
	h.renderClientDetail(writer, request, http.StatusOK, "", nil)
}

// renderClientDetail shows the stored client. A refused edit passes its draft,
// so the form keeps what the user typed instead of the stored values.
func (h *Handler) renderClientDetail(
	writer http.ResponseWriter,
	request *http.Request,
	status int,
	errorKey string,
	draft *clients.Input,
) {
	h.renderClientDetailWithTimeline(writer, request, status, errorKey, draft, viewmodel.TimelineDraft{})
}

func (h *Handler) renderClientDetailWithTimeline(writer http.ResponseWriter, request *http.Request, status int, errorKey string, draft *clients.Input, timelineDraft viewmodel.TimelineDraft) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	permission := identity.Permission("clients:read")
	if request.Method == http.MethodPost && status >= http.StatusBadRequest {
		permission = ""
	}
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	if request.Method == http.MethodGet && request.PathValue("engagementId") != "" {
		if h.engagement == nil {
			h.renderError(writer, http.StatusNotFound)
			return
		}
		if !h.engagementMatchesClient(writer, request, principal, workspaceID) {
			return
		}
	}
	client, err := h.clients.Get(request.Context(), principal, workspaceID, clientID)
	if err != nil {
		if permission == "" && (errors.Is(err, clients.ErrNotFound) || errors.Is(err, identity.ErrForbidden)) {
			h.renderError(writer, status)
			return
		}
		h.clientError(writer, request, err)
		return
	}
	var transactionsEntries []transactions.Entry
	transactionsPage := 1
	canReadTransactions := h.transactions != nil && h.canAttemptClientAction(request, principal, workspaceID, "transactions:read") && request.PathValue("engagementId") == ""
	if canReadTransactions {
		if raw := request.URL.Query().Get("transactions_page"); raw != "" {
			transactionsPage, err = strconv.Atoi(raw)
			if err != nil || transactionsPage < 1 || transactionsPage > 1000000 {
				h.renderError(writer, http.StatusBadRequest)
				return
			}
		}
		transactionsEntries, err = h.transactions.List(request.Context(), principal, workspaceID, transactions.ListFilter{Page: transactionsPage, ClientID: clientID})
		if err != nil {
			h.transactionsError(writer, err)
			return
		}
	}
	editDraft := clients.Input{DisplayName: client.DisplayName, Email: client.Email, Phone: client.Phone, Notes: client.Notes}
	if draft != nil {
		editDraft = *draft
	}
	page := 1
	if raw := request.URL.Query().Get("timeline_page"); raw != "" {
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 || page > 1000000 {
			h.renderError(writer, http.StatusBadRequest)
			return
		}
	}
	entries, err := h.clients.ListTimelineEntriesNewestPage(request.Context(), principal, workspaceID, clientID, 50, page)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	correctionPages := make(map[clients.TimelineEntryID]int)
	for _, entry := range entries {
		if entry.CorrectsID == nil || timelineContains(entries, *entry.CorrectsID) {
			continue
		}
		if _, found := correctionPages[*entry.CorrectsID]; found {
			continue
		}
		targetPage, lookupErr := h.clients.TimelineEntryNewestPage(request.Context(), principal, workspaceID, clientID, *entry.CorrectsID, 50)
		if lookupErr != nil {
			if errors.Is(lookupErr, clients.ErrNotFound) || errors.Is(lookupErr, clients.ErrInvalidInput) {
				continue
			}
			h.clientError(writer, request, lookupErr)
			return
		}
		correctionPages[*entry.CorrectsID] = targetPage
	}
	correctionQuery := request.FormValue("timeline_search")
	correctionPage := 1
	if rawPage := request.FormValue("timeline_browse"); rawPage != "" {
		correctionPage, err = strconv.Atoi(rawPage)
		if err != nil || correctionPage < 1 || correctionPage > 1000000 {
			h.renderError(writer, http.StatusBadRequest)
			return
		}
	}
	correctionResults, correctionHasMore, err := h.clients.SearchTimelineEntries(request.Context(), principal, workspaceID, clientID, correctionQuery, correctionPage)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	values, err := h.clients.ListValues(request.Context(), principal, workspaceID, clientID)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.clientError(writer, request, err)
		return
	}
	rows, err := h.clientValueRows(request, principal, workspaceID, values)
	if err != nil {
		h.clientError(writer, request, err)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	var engagements []engagement.Engagement
	engagementBookings := make(map[engagement.ID][]scheduling.Booking)
	var stages []engagement.Stage
	var openStages []engagement.Stage
	var members []identity.MemberSummary
	var engagementNotes string
	if strings.HasPrefix(errorKey, "engagement.") {
		engagementNotes = request.FormValue("notes")
	}
	members, err = h.identity.ListMembers(request.Context(), principal)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	if h.engagement != nil && principal.Permissions["engagements:read"] {
		engagements, err = h.engagement.ListForClient(request.Context(), principal, workspaceID, clientID)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	if h.engagement != nil && principal.Permissions["engagement_stages:read"] {
		stages, err = h.engagement.ListStages(request.Context(), principal, workspaceID)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
		for _, stage := range stages {
			if stage.Kind == "open" && !stage.Archived {
				openStages = append(openStages, stage)
			}
		}
	}
	if h.scheduling != nil && principal.Permissions["scheduling_resources:read"] && principal.Permissions["bookings:read"] && request.PathValue("engagementId") != "" && len(engagements) > 0 {
		engagementID := engagement.ParseID(request.PathValue("engagementId"))
		resources, _, err := h.scheduling.List(request.Context(), principal, workspaceID)
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
		for _, resource := range resources {
			bookings, _, err := h.scheduling.Schedule(request.Context(), principal, workspaceID, resource.ID)
			if err != nil && !errors.Is(err, identity.ErrForbidden) {
				h.renderError(writer, http.StatusInternalServerError)
				return
			}
			for _, booking := range bookings {
				if booking.EngagementID != nil && *booking.EngagementID == engagementID {
					engagementBookings[*booking.EngagementID] = append(engagementBookings[*booking.EngagementID], booking)
				}
			}
		}
	}
	ownerError := false
	ownerUnavailable := false
	var quoteStatusError, quoteAmountError, quoteDateError, actionTextError, actionDateError bool
	if errorKey == "engagement.invalid_quote" {
		quoteStatusError, quoteAmountError, quoteDateError = engagement.InvalidQuoteFields(engagement.Quote{Status: request.FormValue("status"), Amount: request.FormValue("amount"), DateSent: request.FormValue("date_sent")})
	}
	if errorKey == "engagement.invalid_next_action" || errorKey == "engagement.action_conflict" {
		owner := request.FormValue("owner_id")
		ownerFound := false
		for _, member := range members {
			if member.UserID.String() == owner {
				ownerFound = true
				break
			}
		}
		ownerUnavailable = owner != "" && !ownerFound
		_, ownerPresent := request.PostForm["owner_id"]
		ownerID, _ := identity.ParseUserID(owner)
		var missingOwner bool
		actionTextError, actionDateError, missingOwner = engagement.InvalidNextActionFields(engagement.NextAction{Text: request.FormValue("text"), DueDate: request.FormValue("due_date"), OwnerID: ownerID})
		ownerError = errorKey == "engagement.invalid_next_action" && (!ownerPresent || ownerUnavailable || missingOwner)
	}
	component := clientDetailPage
	title := client.DisplayName
	var agreementFiles appfiles.Page
	var agreementFilesAvailable bool
	var activity []engagement.ActivityEntry
	var historyPrevious, historyNext string
	canUpdateEngagement := false
	if request.PathValue("engagementId") != "" && (request.Method == http.MethodGet || errorKey == "engagement.invalid_notes" || errorKey == "engagement.notes_conflict" || errorKey == "engagement.invalid_name" || errorKey == "engagement.invalid_assignee" || errorKey == "engagement.invalid_quote" || errorKey == "engagement.invalid_agreement_file" || errorKey == "engagement.agreement_page" || errorKey == "engagement.invalid_next_action" || errorKey == "engagement.action_conflict" || (errorKey == "engagement.invalid_move" && request.FormValue("return_to") == "detail")) {
		component = engagementDetailPage
		id := engagement.ParseID(request.PathValue("engagementId"))
		var selected []engagement.Engagement
		for _, item := range engagements {
			if item.ID == id {
				selected = []engagement.Engagement{item}
				break
			}
		}
		if len(selected) == 0 {
			h.renderError(writer, http.StatusNotFound)
			return
		}
		engagements = selected
		canUpdateEngagement = h.engagement.AuthorizeClientEngagementUpdate(request.Context(), principal, workspaceID, clientID, id) == nil
		title = selected[0].Name
		historyPage := 1
		if raw := request.URL.Query().Get("action_history_page"); raw != "" {
			historyPage, err = strconv.Atoi(raw)
			if err != nil || historyPage < 1 || historyPage > 1000000 {
				h.renderError(writer, http.StatusBadRequest)
				return
			}
		}
		var hasMore bool
		activity, hasMore, err = h.engagement.ListActivity(request.Context(), principal, workspaceID, id, historyPage)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
		historyPath := h.clientsPath(workspaceID) + "/" + clientID.String() + "/engagements/" + id.String()
		if historyPage > 1 {
			historyPrevious = engagementContextURL(clientContextURL(historyPath+"?action_history_page="+strconv.Itoa(historyPage-1), request.URL.Query().Get("return")), engagementReturnPath(workspaceID, request.URL.Query().Get("engagement_return"))) + "#action-history"
		}
		if hasMore {
			historyNext = engagementContextURL(clientContextURL(historyPath+"?action_history_page="+strconv.Itoa(historyPage+1), request.URL.Query().Get("return")), engagementReturnPath(workspaceID, request.URL.Query().Get("engagement_return"))) + "#action-history"
		}
		if canUpdateEngagement {
			filePage := listPageNumber(request.URL.Query())
			if filePage > 1000000 {
				filePage = 1
			}
			agreementFiles, agreementFilesAvailable, err = h.agreementFileChoices(request.Context(), principal, workspaceID, filePage)
			if err != nil {
				h.renderError(writer, http.StatusInternalServerError)
				return
			}
		}
	}
	h.renderClientPage(writer, request, status, component, viewmodel.PageData{
		Title: title, ErrorKey: errorKey, CSRF: csrf,
		Saved:     request.Method == http.MethodGet && request.URL.Query().Get("saved") == "1",
		Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
		NavPage: "clients", NavSection: "clients",
		CurrentPath:         h.clientsPath(workspaceID),
		ClientReturnQuery:   request.URL.Query().Get("return"),
		EngagementReturn:    engagementReturnPath(workspaceID, request.URL.Query().Get("engagement_return")),
		FieldsPath:          h.clientFieldsPath(workspaceID),
		CanManageFields:     h.canAttemptClientAction(request, principal, workspaceID, "client_fields:create") || h.canAttemptClientAction(request, principal, workspaceID, "client_fields:archive") || h.canAttemptClientAction(request, principal, workspaceID, "client_fields:restore") || h.canAttemptClientAction(request, principal, workspaceID, "client_fields:delete"),
		CanArchiveClients:   h.canAttemptClientAction(request, principal, workspaceID, "clients:archive"),
		CanRestoreClients:   h.canAttemptClientAction(request, principal, workspaceID, "clients:restore"),
		CanCreateEngagement: principal.Permissions["engagements:create"], CanUpdateEngagement: canUpdateEngagement,
		CanReadEngagementStages: principal.Permissions["engagement_stages:read"],
		Client:                  client, ClientValues: rows, ClientTimeline: entries, TimelineCorrectionPages: correctionPages, TimelinePage: page, TimelineDraft: timelineDraft, CanUpdateClients: h.canAttemptClientAction(request, principal, workspaceID, "clients:update"), CanEditClients: principal.Permissions[identity.ResourcesWrite],
		TimelineCorrectionResults: correctionResults, TimelineCorrectionQuery: correctionQuery, TimelineCorrectionPage: correctionPage, TimelineCorrectionHasMore: correctionHasMore,
		ClientTransactions: transactionsEntries, ClientTransactionsPage: transactionsPage, CanReadClientTransactions: canReadTransactions,
		ClientDraft: editDraft, ClientEditRejected: draft != nil,
		ClientInlineField: func() string {
			if errorKey != "" && request.Method == http.MethodPost && strings.HasSuffix(request.URL.Path, "/field") {
				return request.FormValue("field")
			}
			return ""
		}(),
		ClientInlineValue:   request.FormValue("value"),
		ClientInlineVersion: request.FormValue("version"),
		ClientValueDraftField: func() string {
			if errorKey != "" && request.Method == http.MethodPost && !strings.HasSuffix(request.URL.Path, "/clear") {
				return request.PathValue("fieldId")
			}
			return ""
		}(),
		ClientValueDraft: request.FormValue("value"),
		CanDeleteClients: h.canAttemptClientAction(request, principal, workspaceID, "clients:delete"),
		Engagements:      engagements, EngagementBookings: engagementBookings, EngagementStages: stages, EngagementMembers: members, EngagementEnabled: h.engagement != nil && principal.Permissions["engagements:read"],
		Activity: activity, ActivityPrevious: historyPrevious, ActivityNext: historyNext,
		AgreementFiles: agreementFiles.Files, AgreementFilesTotal: agreementFiles.Total, AgreementFilesAvailable: agreementFilesAvailable,
		AgreementSelectedFile: request.FormValue("selected_file_id"), AgreementDraftFile: request.FormValue("file_id"), AgreementDraftRecorded: request.FormValue("recorded") == "1",
		AgreementFilesPager: newListPager(h.clientsPath(workspaceID)+"/"+clientID.String()+"/engagements/"+request.PathValue("engagementId"), nil, agreementFiles.Page, 100, agreementFiles.Total),
		EngagementNotes:     engagementNotes, EngagementNotesRevision: request.FormValue("notes_revision"), OpenEngagementStages: openStages,
		EngagementName: request.FormValue("name"), EngagementStage: request.FormValue("stage"),
		EngagementAssignee: request.FormValue("assignee_id"), EngagementOwner: request.FormValue("owner_id"), EngagementOwnerError: ownerError, EngagementOwnerUnavailable: ownerUnavailable,
		ActionDraftVersion:   request.FormValue("version"),
		EngagementQuoteDraft: engagement.Quote{Status: request.FormValue("status"), Amount: request.FormValue("amount"), DateSent: request.FormValue("date_sent")},
		ActionConflictText:   request.FormValue("text"), ActionConflictDueDate: request.FormValue("due_date"), ActionConflictClear: errorKey == "engagement.action_conflict" && request.FormValue("clear") == "1",
		EngagementQuoteStatusError: quoteStatusError, EngagementQuoteAmountError: quoteAmountError, EngagementQuoteDateError: quoteDateError,
		EngagementActionTextError: actionTextError, EngagementActionDateError: actionDateError,
	})
}

func (h *Handler) agreementFileChoices(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID, pageNumber int) (appfiles.Page, bool, error) {
	if !h.filesEnabled || h.files == nil {
		return appfiles.Page{}, false, nil
	}
	page, err := h.files.ListPage(ctx, principal, workspaceID, appfiles.ListInput{Limit: 100, Page: pageNumber, Sort: "original_name"})
	if errors.Is(err, identity.ErrForbidden) {
		return appfiles.Page{}, false, nil
	}
	if err == nil && page.Page > max(1, (page.Total+99)/100) {
		page, err = h.files.ListPage(ctx, principal, workspaceID, appfiles.ListInput{Limit: 100, Page: max(1, (page.Total+99)/100), Sort: "original_name"})
		if errors.Is(err, identity.ErrForbidden) {
			return appfiles.Page{}, false, nil
		}
	}
	return page, err == nil, err
}

func (h *Handler) setClientValue(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	fieldID := clients.ParseFieldIDOrZero(request.PathValue("fieldId"))
	version, _ := strconv.ParseInt(request.FormValue("version"), 10, 64)
	client, err := h.clients.SetValue(request.Context(), principal, workspaceID, clientID, version, fieldID,
		request.FormValue("value"), auditContext(request))
	if err != nil {
		if h.concealClientWriteError(writer, request, principal, workspaceID, clientID, "clients:update", err) {
			return
		}
		h.clientValueError(writer, request, err)
		return
	}
	h.redirectClientWrite(writer, request, workspaceID, clientID.String(), client.ID != 0)
}

func (h *Handler) clearClientValue(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	fieldID := clients.ParseFieldIDOrZero(request.PathValue("fieldId"))
	version, _ := strconv.ParseInt(request.FormValue("version"), 10, 64)
	client, err := h.clients.ClearValue(request.Context(), principal, workspaceID, clientID, version, fieldID,
		auditContext(request))
	if err != nil {
		if h.concealClientWriteError(writer, request, principal, workspaceID, clientID, "clients:update", err) {
			return
		}
		h.clientValueError(writer, request, err)
		return
	}
	h.redirectClientWrite(writer, request, workspaceID, clientID.String(), client.ID != 0)
}

// clientValueError re-renders the detail page with the message for a refused
// value write. Other errors take the same path as the rest of the Clients pages.
func (h *Handler) clientValueError(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, clients.ErrPreconditionFailed):
		h.renderClientDetail(writer, request, http.StatusPreconditionFailed, "clients.error_changed", nil)
	case errors.Is(err, clients.ErrFieldArchived):
		h.renderClientDetail(writer, request, http.StatusConflict, "clients.error_field_archived", nil)
	case errors.Is(err, clients.ErrInvalidOption):
		h.renderClientDetail(writer, request, http.StatusUnprocessableEntity, "clients.error_value_option", nil)
	case errors.Is(err, clients.ErrValueRequired):
		h.renderClientDetail(writer, request, http.StatusUnprocessableEntity, "clients.error_value_required", nil)
	case errors.Is(err, clients.ErrInvalidInput):
		h.renderClientDetail(writer, request, http.StatusUnprocessableEntity, "clients.error_value_invalid", nil)
	default:
		h.clientError(writer, request, err)
	}
}

func (h *Handler) changeClientProperty(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	version, err := strconv.ParseInt(request.FormValue("version"), 10, 64)
	if err != nil || version < 1 {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	if _, ok := request.PostForm["value"]; !ok {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	value := request.FormValue("value")
	var input clients.UpdateInput
	switch request.FormValue("field") {
	case "display_name":
		input.DisplayName = &value
	case clients.FieldEmail:
		input.Email = &value
	case clients.FieldPhone:
		input.Phone = &value
	case clients.FieldNotes:
		input.Notes = &value
	default:
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	client, err := h.clients.Update(request.Context(), principal, workspaceID, clientID, version, input, auditContext(request))
	if h.concealClientWriteError(writer, request, principal, workspaceID, clientID, "clients:update", err) {
		return
	}
	switch {
	case errors.Is(err, clients.ErrPreconditionFailed):
		h.renderClientDetail(writer, request, http.StatusConflict, "clients.error_changed", nil)
	case errors.Is(err, clients.ErrInvalidInput):
		h.renderClientDetail(writer, request, http.StatusUnprocessableEntity, clientErrorKey(err), nil)
	case err != nil:
		h.clientError(writer, request, err)
	default:
		h.redirectClientWrite(writer, request, workspaceID, clientID.String(), client.ID != 0)
	}
}

func (h *Handler) changeClient(writer http.ResponseWriter, request *http.Request) {
	if h.clients == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	principal, ok := h.clientMutationPrincipal(writer, request)
	if !ok {
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	clientID := clients.ParseClientIDOrZero(request.PathValue("clientId"))
	version, _ := strconv.ParseInt(request.FormValue("version"), 10, 64)
	displayName := request.FormValue("display_name")
	email := request.FormValue("email")
	phone := request.FormValue("phone")
	notes := request.FormValue("notes")
	client, err := h.clients.Update(request.Context(), principal, workspaceID, clientID, version,
		clients.UpdateInput{DisplayName: &displayName, Email: &email, Phone: &phone, Notes: &notes},
		auditContext(request))
	if err != nil {
		if h.concealClientWriteError(writer, request, principal, workspaceID, clientID, "clients:update", err) {
			return
		}
		draft := clients.Input{DisplayName: displayName, Email: email, Phone: phone, Notes: notes}
		if errors.Is(err, clients.ErrPreconditionFailed) {
			h.renderClientDetail(writer, request, http.StatusPreconditionFailed, "clients.error_changed", &draft)
			return
		}
		if errors.Is(err, clients.ErrInvalidInput) {
			h.renderClientDetail(writer, request, http.StatusUnprocessableEntity, clientErrorKey(err), &draft)
			return
		}
		h.clientError(writer, request, err)
		return
	}
	h.redirectClientWrite(writer, request, workspaceID, clientID.String(), client.ID != 0)
}

// clientErrorKey names the catalog message for a rejected client value.
func clientErrorKey(err error) string {
	switch {
	case errors.Is(err, identity.ErrManagedClientCapacity):
		return "clients.error_capacity"
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		return "clients.error_capacity_uncertain"
	case errors.Is(err, clients.ErrDisplayNameRequired):
		return "clients.error_name_required"
	case errors.Is(err, clients.ErrInvalidEmail):
		return "clients.error_email_invalid"
	default:
		return "clients.error_invalid"
	}
}

func (h *Handler) clientError(writer http.ResponseWriter, _ *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		h.renderError(writer, http.StatusForbidden)
	case errors.Is(err, listprefs.ErrInvalidInput):
		h.renderError(writer, http.StatusBadRequest)
	case errors.Is(err, clients.ErrNotFound), errors.Is(err, clients.ErrFieldNotFound), errors.Is(err, clients.ErrOptionNotFound):
		h.renderError(writer, http.StatusNotFound)
	default:
		h.renderError(writer, http.StatusInternalServerError)
	}
}

func clientColumns(fields []clients.Field) []viewmodel.ListColumn {
	columns := []viewmodel.ListColumn{
		{Key: clients.FieldDisplayName, LabelKey: "clients.display_name", DefaultVisible: true},
		{Key: "id", LabelKey: "ui.id"},
		{Key: clients.FieldEmail, LabelKey: "common.email", DefaultVisible: true},
		{Key: clients.FieldPhone, LabelKey: "clients.phone"},
		{Key: clients.FieldNotes, LabelKey: "clients.notes"},
		{Key: clients.FieldCreatedAt, LabelKey: "clients.created_at"},
		{Key: clients.FieldUpdatedAt, LabelKey: "clients.updated_at"},
	}
	for _, field := range fields {
		columns = append(columns, viewmodel.ListColumn{Key: field.ID.String(), Label: field.Label})
	}
	return columns
}

func (h *Handler) clientListRows(
	request *http.Request,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientsPage []clients.Client,
	fields []clients.Field,
	visible map[string]bool,
) ([]viewmodel.ListRow, error) {
	clientIDs := make([]clients.ClientID, len(clientsPage))
	for i, client := range clientsPage {
		clientIDs[i] = client.ID
	}
	customValues := map[clients.ClientID]map[string]string{}
	if hasVisibleCustomColumn(fields, visible) {
		var err error
		customValues, err = h.clients.ListValuesForClients(request.Context(), actor, workspaceID, clientIDs)
		if err != nil {
			return nil, err
		}
	}
	choiceLabels := map[string]map[string]string{}
	for _, field := range fields {
		if !visible[field.ID.String()] || field.Type != clients.FieldTypeSingleChoice {
			continue
		}
		options, err := h.clients.ListOptions(request.Context(), actor, workspaceID, field.ID)
		if err != nil {
			return nil, err
		}
		choiceLabels[field.ID.String()] = make(map[string]string, len(options))
		for _, option := range options {
			choiceLabels[field.ID.String()][option.ID.String()] = option.Label
		}
	}
	rows := make([]viewmodel.ListRow, 0, len(clientsPage))
	for i, client := range clientsPage {
		cells := map[string]viewmodel.ListCell{
			clients.FieldDisplayName: viewmodel.TextCell(client.DisplayName),
			clients.FieldEmail:       viewmodel.TextCell(blankDash(client.Email)),
			clients.FieldPhone:       viewmodel.TextCell(blankDash(client.Phone)),
			clients.FieldNotes:       viewmodel.TextCell(blankDash(client.Notes)),
			clients.FieldCreatedAt:   viewmodel.TimeCell(client.CreatedAt),
			clients.FieldUpdatedAt:   viewmodel.TimeCell(client.UpdatedAt),
		}
		for _, field := range fields {
			if !visible[field.ID.String()] {
				continue
			}
			value := customValues[client.ID][field.ID.String()]
			if label := choiceLabels[field.ID.String()][value]; label != "" {
				value = label
			}
			cells[field.ID.String()] = clientFieldCell(field.Type, value)
		}
		row := viewmodel.ListRow{ID: client.ID.String(), Cells: cells, ActionPosition: i + 1, Archived: client.ArchivedAt != nil}
		if visible[clients.FieldDisplayName] {
			row.ActionContext = client.DisplayName
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// clientFieldCell types a custom field's stored value. A yes/no field shows yes or no; an empty value shows a dash.
func clientFieldCell(fieldType, value string) viewmodel.ListCell {
	if fieldType == clients.FieldTypeYesNo {
		switch value {
		case "true":
			return viewmodel.YesNoCell(true)
		case "false":
			return viewmodel.YesNoCell(false)
		}
	}
	return viewmodel.TextCell(blankDash(value))
}

func hasVisibleCustomColumn(fields []clients.Field, visible map[string]bool) bool {
	for _, field := range fields {
		if visible[field.ID.String()] {
			return true
		}
	}
	return false
}

func blankDash(value string) string {
	if value == "" {
		return "—"
	}
	return value
}

func clientClearFiltersPath(path string, query url.Values) string {
	copy := cloneClientQuery(query)
	for _, key := range []string{"q", "filter", "filter_field", "filter_op", "filter_value", "filter_value_to", "page"} {
		copy.Del(key)
	}
	if encoded := copy.Encode(); encoded != "" {
		return path + "?" + encoded
	}
	return path
}

func clientSortHref(path string, query url.Values, field string, form viewmodel.ClientQueryForm) string {
	copy := cloneClientQuery(query)
	copy.Del("page")
	copy.Del("sort")
	copy.Del("order")
	switch {
	case form.Sort != field:
		copy.Set("sort", field)
		copy.Set("order", "asc")
	case form.Order != "desc":
		copy.Set("sort", field)
		copy.Set("order", "desc")
	}
	if encoded := copy.Encode(); encoded != "" {
		return path + "?" + encoded
	}
	return path
}

func clientListOpenLabel(data viewmodel.PageData, row viewmodel.ListRow) string {
	label := data.T("clients.open")
	if row.ActionContext != "" {
		return label + " " + row.ActionContext
	}
	return label + " " + data.T("clients.row_number") + " " + strconv.Itoa(row.ActionPosition)
}

// clientPageLimit is the effective page size: the default of 50 when none is set.
func clientPageLimit(limit int) int {
	if limit == 0 {
		return 50
	}
	return limit
}

func clientFilterOperators(field string, fields []clients.Field) []clientFilterOperator {
	operators := []clientFilterOperator{{Key: clients.OpEquals, LabelKey: "clients.op_equals"}}
	typeName := "text"
	for _, custom := range fields {
		if custom.ID.String() == field {
			typeName = custom.Type
			break
		}
	}
	if field == clients.FieldCreatedAt || field == clients.FieldUpdatedAt || typeName == clients.FieldTypeNumber || typeName == clients.FieldTypeDate {
		operators = append(operators,
			clientFilterOperator{Key: clients.OpBefore, LabelKey: "clients.op_before"},
			clientFilterOperator{Key: clients.OpAfter, LabelKey: "clients.op_after"},
			clientFilterOperator{Key: clients.OpBetween, LabelKey: "clients.op_between"},
		)
	} else if typeName == "text" {
		operators = append(operators, clientFilterOperator{Key: clients.OpContains, LabelKey: "clients.op_contains"})
	}
	return append(operators, clientFilterOperator{Key: clients.OpIsEmpty, LabelKey: "clients.op_is_empty"})
}
