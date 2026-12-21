package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// Client detail contract (DCS-415): the browser returns only to
// /workspaces/$workspaceId/clients/$clientId. Go owns the read via
// GET /_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}
// (timeline_page query; short client id, numeric key also accepted) and the
// session + CSRF mutations POST on the same path (full common-field update),
// POST .../field (one common field), POST .../values/{fieldId} and
// POST .../values/{fieldId}/clear (custom values), POST .../timeline,
// POST .../archive and POST .../unarchive. The gate mirrors the legacy page:
// clients:read for the read (403 for a member without it, 404 concealing the
// workspace from a non-member); custom values only under client_fields:read
// (the service gates them, concealed otherwise); related engagements only
// under engagements:read with stage names under engagement_stages:read. The
// clients service rechecks the read/update plans and versions on every call.
// The BFF carries no permission rule.

type clientDetailService interface {
	ListReviewCases(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID, identity.UserID, bool, int, int) ([]appclients.ReviewCase, error)
	GetReviewCase(context.Context, identity.Principal, identity.WorkspaceID, appclients.ReviewCaseID) (appclients.ReviewCase, error)
	CreateReviewCase(context.Context, identity.Principal, identity.WorkspaceID, appclients.ReviewCaseInput, identity.AuditContext) (appclients.ReviewCase, error)
	ResolveReviewCase(context.Context, identity.Principal, identity.WorkspaceID, appclients.ReviewCaseID, string, string, identity.AuditContext) (appclients.ReviewCase, error)
	Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID) (appclients.Client, error)
	Update(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, version int64, input appclients.UpdateInput, audit identity.AuditContext) (appclients.Client, error)
	SetValue(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, version int64, fieldID appclients.FieldID, value string, audit identity.AuditContext) (appclients.Client, error)
	ClearValue(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, version int64, fieldID appclients.FieldID, audit identity.AuditContext) (appclients.Client, error)
	ListValues(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID) ([]appclients.FieldValue, error)
	ListOptions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, fieldID appclients.FieldID) ([]appclients.Option, error)
	ListTimelineEntriesNewestPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, limit, page int) ([]appclients.TimelineEntry, error)
	CurrentCommunicationPreferences(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID) (map[string]appclients.CommunicationPreference, bool, error)
	ListCommunicationPreferences(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, limit, page int) ([]appclients.CommunicationPreference, error)
	ListEmailDispatches(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, limit, page int) ([]appclients.EmailDispatch, error)
	OutboundMessageComposeContext(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID) (appclients.OutboundMessageComposeContext, error)
	ListOutboundMessages(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, limit, page int) ([]appclients.OutboundMessage, error)
	SendOutboundMessage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, input appclients.OutboundMessageInput, audit identity.AuditContext) (appclients.OutboundMessage, bool, error)
	ReconcileOutboundMessage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, messageID int64, input appclients.OutboundMessageReconcileInput, audit identity.AuditContext) (appclients.OutboundMessage, error)
	RecordCommunicationPreference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, input appclients.CommunicationPreferenceInput, audit identity.AuditContext) (appclients.CommunicationPreference, error)
	TimelineEntryNewestPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, entryID appclients.TimelineEntryID, limit int) (int, error)
	AddTimelineEntry(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, input appclients.TimelineInput, audit identity.AuditContext) (appclients.TimelineEntry, error)
	Archive(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, audit identity.AuditContext) (appclients.Client, error)
	Unarchive(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, audit identity.AuditContext) (appclients.Client, error)
}

// WithClientDetail enables the client-detail operations backed by the clients
// service. Without it the operations stay unavailable (404), matching the
// legacy page registration.
func WithClientDetail(service clientDetailService) Option {
	return func(h *Handler) { h.clientDetail = service }
}

type clientDetailClientJSON struct {
	ID                string  `json:"id"`
	DisplayName       string  `json:"displayName"`
	Email             string  `json:"email"`
	Phone             string  `json:"phone"`
	Notes             string  `json:"notes"`
	PossibleDuplicate bool    `json:"possibleDuplicate"`
	ArchivedAt        *string `json:"archivedAt"`
	Version           int64   `json:"version"`
	CreatedAt         string  `json:"createdAt"`
	UpdatedAt         string  `json:"updatedAt"`
}

type clientDetailChoiceJSON struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type clientDetailValueJSON struct {
	FieldID      string                   `json:"fieldId"`
	Label        string                   `json:"label"`
	Type         string                   `json:"type"`
	Value        *string                  `json:"value"`
	DisplayValue string                   `json:"displayValue"`
	Choices      []clientDetailChoiceJSON `json:"choices"`
}

type clientDetailTimelineJSON struct {
	ID           string  `json:"id"`
	Type         string  `json:"type"`
	Channel      string  `json:"channel"`
	Direction    string  `json:"direction"`
	Text         string  `json:"text"`
	CorrectsID   *string `json:"correctsId"`
	CorrectsPage int     `json:"correctsPage,omitempty"`
	AuthorEmail  string  `json:"authorEmail"`
	CreatedAt    string  `json:"createdAt"`
}

type clientDetailEngagementJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	StageID   string `json:"stageId"`
	StageName string `json:"stageName"`
}

type clientDetailContextJSON struct {
	WorkspaceID            int64                               `json:"workspaceId"`
	Locale                 string                              `json:"locale"`
	Client                 clientDetailClientJSON              `json:"client"`
	CanUpdate              bool                                `json:"canUpdate"`
	EmailVerification      *appclients.EmailVerificationStatus `json:"emailVerification"`
	CanVerifyEmail         bool                                `json:"canVerifyEmail"`
	CanArchive             bool                                `json:"canArchive"`
	CanRestore             bool                                `json:"canRestore"`
	CanManageFields        bool                                `json:"canManageFields"`
	CustomValuesVisible    bool                                `json:"customValuesVisible"`
	CustomValues           []clientDetailValueJSON             `json:"customValues"`
	Timeline               []clientDetailTimelineJSON          `json:"timeline"`
	TimelinePage           int                                 `json:"timelinePage"`
	TimelineHasMore        bool                                `json:"timelineHasMore"`
	EngagementsEnabled     bool                                `json:"engagementsEnabled"`
	Engagements            []clientDetailEngagementJSON        `json:"engagements"`
	HasOpenStage           bool                                `json:"hasOpenStage"`
	CanCreateEngagement    bool                                `json:"canCreateEngagement"`
	CanReadStages          bool                                `json:"canReadStages"`
	WorkItemLabelSingular  string                              `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural    string                              `json:"workItemLabelPlural,omitempty"`
	Onboarding             *appclients.OnboardingState         `json:"onboarding,omitempty"`
	CanUpdateOnboarding    bool                                `json:"canUpdateOnboarding"`
	OnboardingTransactions bool                                `json:"onboardingTransactions"`
}

type clientDetailResultJSON struct {
	Client clientDetailClientJSON `json:"client"`
}

type updateClientInput struct {
	Version     int64  `json:"version"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Notes       string `json:"notes"`
}

type updateClientFieldInput struct {
	Field   string `json:"field"`
	Value   string `json:"value"`
	Version int64  `json:"version"`
}

type setClientValueInput struct {
	Value   string `json:"value"`
	Version int64  `json:"version"`
}

type clearClientValueInput struct {
	Version int64 `json:"version"`
}

type addTimelineInput struct {
	Type       string  `json:"type"`
	Channel    string  `json:"channel"`
	Direction  string  `json:"direction"`
	RequestKey string  `json:"requestKey"`
	Text       string  `json:"text"`
	CorrectsID *string `json:"correctsId"`
}

func clientDetailID(r *http.Request) appclients.ClientID {
	raw := strings.TrimSpace(r.PathValue("clientId"))
	if id := appclients.ParseClientIDOrZero(raw); id != 0 {
		return id
	}
	// Workspace-home and other private-API links carry the numeric key.
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
		return appclients.ClientID(n)
	}
	return 0
}

func detailClientJSON(client appclients.Client) clientDetailClientJSON {
	out := clientDetailClientJSON{
		ID: client.ID.String(), DisplayName: client.DisplayName, Email: client.Email,
		Phone: client.Phone, Notes: client.Notes, PossibleDuplicate: client.PossibleDuplicate,
		Version: client.Version, CreatedAt: client.CreatedAt.Format(time.RFC3339),
		UpdatedAt: client.UpdatedAt.Format(time.RFC3339),
	}
	if client.ArchivedAt != nil {
		at := client.ArchivedAt.Format(time.RFC3339)
		out.ArchivedAt = &at
	}
	return out
}

func (h *Handler) clientDetailDenied(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) {
	status, code := http.StatusNotFound, "client-not-found"
	if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
		status, code = http.StatusForbidden, "client-detail-denied"
	}
	writeProblem(w, status, code, "The requested client is not available.", requestID(r))
}

func (h *Handler) clientDetailActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	secret, _ := sessionSecret(r)
	principal, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, permission)
	if err != nil {
		h.clientDetailDenied(w, r, session, workspaceID)
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) clientDetailContext(w http.ResponseWriter, r *http.Request) {
	if h.clientDetail == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	clientID := clientDetailID(r)
	if clientID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	ctx := r.Context()
	secret, _ := sessionSecret(r)
	principal, err := h.identity.AuthenticateSessionForWorkspace(ctx, secret, workspaceID, "clients:read")
	if err != nil {
		h.clientDetailDenied(w, r, session, workspaceID)
		return
	}
	page := 1
	if raw := r.URL.Query().Get("timeline_page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 1000000 {
			writeProblem(w, http.StatusBadRequest, "invalid-client-detail-query", "The client detail selection is invalid.", requestID(r))
			return
		}
		page = parsed
	}
	client, err := h.clientDetail.Get(ctx, principal, workspaceID, clientID)
	if errors.Is(err, appclients.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusForbidden, "client-detail-denied", "The requested client is not available.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
		return
	}
	result, ok := h.buildClientDetail(w, r, session, principal, workspaceID, client, page)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) buildClientDetail(w http.ResponseWriter, r *http.Request, session identity.Session, principal identity.Principal, workspaceID identity.WorkspaceID, client appclients.Client, page int) (clientDetailContextJSON, bool) {
	ctx := r.Context()
	result := clientDetailContextJSON{
		WorkspaceID: int64(workspaceID), Locale: txnLocale(h, r, session, workspaceID),
		Client: detailClientJSON(client), TimelinePage: page,
		CustomValues: []clientDetailValueJSON{}, Timeline: []clientDetailTimelineJSON{},
		Engagements: []clientDetailEngagementJSON{},
	}
	if labels, labelErr := h.workItemLabels(ctx, principal, workspaceID); labelErr == nil {
		result.WorkItemLabelSingular = labels.Singular
		result.WorkItemLabelPlural = labels.Plural
	} else if !errors.Is(labelErr, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
		return result, false
	}
	attributes := identity.ResourceAttributes{}
	if client.CreatedByUserID != nil {
		attributes.CreatedBy = *client.CreatedByUserID
	}
	if service, ok := h.clientDetail.(clientOnboardingService); ok {
		state, stateErr := service.Onboarding(ctx, principal, workspaceID, client.ID)
		if stateErr == nil {
			result.Onboarding = &state
			if plan, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, "onboarding:update"); err == nil && plan.Allows(attributes) {
				result.CanUpdateOnboarding = true
			}
			if available, ok := h.clientDetail.(interface{ OnboardingTransactionsAvailable() bool }); ok {
				result.OnboardingTransactions = available.OnboardingTransactionsAvailable()
			}
		} else if !errors.Is(stateErr, identity.ErrForbidden) && !errors.Is(stateErr, appclients.ErrNotFound) {
			writeProblem(w, http.StatusInternalServerError, "onboarding-failed", "Unable to load onboarding.", requestID(r))
			return result, false
		}
	}
	if verification, ok := h.clientDetail.(clientEmailVerificationService); ok {
		status, err := verification.EmailVerification(ctx, principal, workspaceID, client.ID)
		if err != nil {
			writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
			return result, false
		}
		result.EmailVerification = &status
		if plan, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, "client_email_verification:manage"); err == nil && plan.Allows(attributes) {
			result.CanVerifyEmail = true
		}
	}
	for permission, set := range map[identity.Permission]func(*clientDetailContextJSON){
		"clients:update":  func(c *clientDetailContextJSON) { c.CanUpdate = true },
		"clients:archive": func(c *clientDetailContextJSON) { c.CanArchive = true },
		"clients:restore": func(c *clientDetailContextJSON) { c.CanRestore = true },
	} {
		if plan, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, permission); err == nil && plan.Allows(attributes) {
			set(&result)
		}
	}
	for permission, set := range map[identity.Permission]func(*clientDetailContextJSON){
		"client_fields:create":  func(c *clientDetailContextJSON) { c.CanManageFields = true },
		"client_fields:archive": func(c *clientDetailContextJSON) { c.CanManageFields = true },
		"client_fields:restore": func(c *clientDetailContextJSON) { c.CanManageFields = true },
		"client_fields:delete":  func(c *clientDetailContextJSON) { c.CanManageFields = true },
	} {
		if _, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, permission); err == nil {
			set(&result)
		}
	}
	values, err := h.clientDetail.ListValues(ctx, principal, workspaceID, client.ID)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
		return result, false
	}
	if err == nil {
		result.CustomValuesVisible = true
		for _, value := range values {
			row := clientDetailValueJSON{
				FieldID: value.FieldID.String(), Label: value.Label, Type: value.Type,
				Value: value.Value, Choices: []clientDetailChoiceJSON{},
			}
			if value.Value != nil {
				row.DisplayValue = *value.Value
			}
			if value.Type == appclients.FieldTypeSingleChoice {
				options, optErr := h.clientDetail.ListOptions(ctx, principal, workspaceID, value.FieldID)
				if optErr != nil && !errors.Is(optErr, identity.ErrForbidden) {
					writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
					return result, false
				}
				for _, option := range options {
					row.Choices = append(row.Choices, clientDetailChoiceJSON{Value: option.ID.String(), Label: option.Label})
					if value.Value != nil && *value.Value == option.ID.String() {
						row.DisplayValue = option.Label
					}
				}
			}
			result.CustomValues = append(result.CustomValues, row)
		}
	}
	entries, err := h.clientDetail.ListTimelineEntriesNewestPage(ctx, principal, workspaceID, client.ID, 50, page)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
		return result, false
	}
	authors := map[identity.UserID]string{}
	if members, memErr := h.identity.ListMembers(ctx, principal); memErr == nil {
		for _, member := range members {
			authors[member.UserID] = member.Email
		}
	} else if !errors.Is(memErr, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
		return result, false
	}
	if result.Onboarding != nil {
		for i := range result.Onboarding.History {
			event := &result.Onboarding.History[i]
			if event.ActorID != nil {
				event.ActorName = authors[*event.ActorID]
			}
		}
	}
	result.TimelineHasMore = len(entries) == 50 && page < 1000000
	present := make(map[appclients.TimelineEntryID]bool, len(entries))
	for _, entry := range entries {
		present[entry.ID] = true
	}
	for _, entry := range entries {
		row := clientDetailTimelineJSON{
			ID: entry.ID.String(), Type: entry.Type, Channel: entry.Channel, Direction: entry.Direction, Text: entry.Text,
			CreatedAt: entry.CreatedAt.Format(time.RFC3339),
		}
		if entry.AuthorID != nil {
			row.AuthorEmail = authors[*entry.AuthorID]
		}
		if entry.CorrectsID != nil {
			corrects := entry.CorrectsID.String()
			row.CorrectsID = &corrects
			row.CorrectsPage = page
			if !present[*entry.CorrectsID] {
				var err error
				row.CorrectsPage, err = h.clientDetail.TimelineEntryNewestPage(ctx, principal, workspaceID, client.ID, *entry.CorrectsID, 50)
				if err != nil {
					writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
					return result, false
				}
			}
		}
		result.Timeline = append(result.Timeline, row)
	}
	result.CanCreateEngagement = principal.Permissions["engagements:create"]
	if h.home != nil && principal.Permissions["engagements:read"] {
		result.EngagementsEnabled = true
		stageNames := map[string]string{}
		if principal.Permissions["engagement_stages:read"] {
			result.CanReadStages = true
			stages, stageErr := h.home.ListStages(ctx, principal, workspaceID)
			if stageErr != nil && !errors.Is(stageErr, identity.ErrForbidden) {
				writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
				return result, false
			}
			for _, stage := range stages {
				stageNames[stage.ID.String()] = stage.Name
				if stage.Kind == "open" && !stage.Archived {
					result.HasOpenStage = true
				}
			}
		}
		engagements, engErr := h.home.ListForClient(ctx, principal, workspaceID, client.ID)
		if engErr != nil {
			writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", requestID(r))
			return result, false
		}
		for _, item := range engagements {
			stageID := item.StageID.String()
			result.Engagements = append(result.Engagements, clientDetailEngagementJSON{
				ID: item.ID.String(), Name: item.Name, StageID: stageID, StageName: stageNames[stageID],
			})
		}
	}
	return result, true
}

func writeClientDetailFields(w http.ResponseWriter, r *http.Request, code, detail string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	body := map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": detail,
		"instance": "urn:request:" + requestID(r), "code": code, "requestId": requestID(r),
	}
	if fields != nil {
		body["fields"] = fields
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (h *Handler) clientDetailProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, appclients.ErrPreconditionFailed):
		writeProblem(w, http.StatusPreconditionFailed, "client-changed", "This client changed.", requestID(r))
	case errors.Is(err, appclients.ErrFieldArchived):
		writeProblem(w, http.StatusConflict, "client-field-archived", "That custom field is archived.", requestID(r))
	case errors.Is(err, appclients.ErrDisplayNameRequired):
		writeClientDetailFields(w, r, "client-invalid", "Check the highlighted fields, then try again.", map[string]string{"displayName": "The display name is required."})
	case errors.Is(err, appclients.ErrInvalidEmail):
		writeClientDetailFields(w, r, "client-invalid", "Check the highlighted fields, then try again.", map[string]string{"email": "The email address is invalid."})
	case errors.Is(err, appclients.ErrInvalidOption):
		writeClientDetailFields(w, r, "client-invalid", "Check the highlighted fields, then try again.", map[string]string{"value": "Choose one of the listed options."})
	case errors.Is(err, appclients.ErrValueRequired):
		writeClientDetailFields(w, r, "client-invalid", "Check the highlighted fields, then try again.", map[string]string{"value": "A value is required; clear the field to remove it."})
	case errors.Is(err, appclients.ErrTimelineTextRequired):
		writeClientDetailFields(w, r, "client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"text": "The timeline text is required."})
	case errors.Is(err, appclients.ErrTimelineTextTooLong):
		writeClientDetailFields(w, r, "client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"text": "The timeline text exceeds 2000 characters."})
	case errors.Is(err, appclients.ErrTimelineType):
		writeClientDetailFields(w, r, "client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"type": "Choose a timeline type."})
	case errors.Is(err, appclients.ErrTimelineChannel):
		writeClientDetailFields(w, r, "client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"channel": "Choose a timeline channel."})
	case errors.Is(err, appclients.ErrTimelineCorrection):
		writeClientDetailFields(w, r, "client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"correctsId": "Choose a timeline entry of this client."})
	case errors.Is(err, appclients.ErrInvalidInput):
		writeClientDetailFields(w, r, "client-invalid", "The client values are invalid.", nil)
	case errors.Is(err, identity.ErrManagedClientCapacity):
		writeClientDetailFields(w, r, "client-capacity", "The managed workspace client limit is reached.", nil)
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		writeClientDetailFields(w, r, "client-capacity-uncertain", "The managed workspace client limit cannot be checked right now.", nil)
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "client-detail-denied", "The requested client action is not available.", requestID(r))
	case errors.Is(err, appclients.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "client-detail-failed", "Unable to save the client.", requestID(r))
	}
}

func (h *Handler) clientDetailMutation(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Principal, identity.WorkspaceID, appclients.ClientID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, 0, false
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, 0, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, 0, false
	}
	clientID := clientDetailID(r)
	if clientID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return identity.Principal{}, 0, 0, false
	}
	principal, ok := h.clientDetailActor(w, r, session, workspaceID, permission)
	if !ok {
		return identity.Principal{}, 0, 0, false
	}
	return principal, workspaceID, clientID, true
}

func (h *Handler) updateClientDetail(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:update")
	if !ok {
		return
	}
	var input updateClientInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	client, err := h.clientDetail.Update(r.Context(), principal, workspaceID, clientID, input.Version, appclients.UpdateInput{
		DisplayName: &input.DisplayName, Email: &input.Email, Phone: &input.Phone, Notes: &input.Notes,
	}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, clientDetailResultJSON{Client: detailClientJSON(client)})
}

func (h *Handler) updateClientField(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:update")
	if !ok {
		return
	}
	var input updateClientFieldInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	if input.Version < 1 {
		writeProblem(w, http.StatusBadRequest, "invalid-client-detail-query", "The client version is invalid.", requestID(r))
		return
	}
	var update appclients.UpdateInput
	switch input.Field {
	case "display_name":
		update.DisplayName = &input.Value
	case appclients.FieldEmail:
		update.Email = &input.Value
	case appclients.FieldPhone:
		update.Phone = &input.Value
	case appclients.FieldNotes:
		update.Notes = &input.Value
	default:
		writeProblem(w, http.StatusBadRequest, "invalid-client-detail-query", "The client field is invalid.", requestID(r))
		return
	}
	client, err := h.clientDetail.Update(r.Context(), principal, workspaceID, clientID, input.Version, update, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, clientDetailResultJSON{Client: detailClientJSON(client)})
}

func (h *Handler) setClientValueDetail(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:update")
	if !ok {
		return
	}
	fieldID := appclients.ParseFieldIDOrZero(r.PathValue("fieldId"))
	if fieldID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	var input setClientValueInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	client, err := h.clientDetail.SetValue(r.Context(), principal, workspaceID, clientID, input.Version, fieldID, input.Value, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, clientDetailResultJSON{Client: detailClientJSON(client)})
}

func (h *Handler) clearClientValueDetail(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:update")
	if !ok {
		return
	}
	fieldID := appclients.ParseFieldIDOrZero(r.PathValue("fieldId"))
	if fieldID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	var input clearClientValueInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	client, err := h.clientDetail.ClearValue(r.Context(), principal, workspaceID, clientID, input.Version, fieldID, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, clientDetailResultJSON{Client: detailClientJSON(client)})
}

func (h *Handler) addClientTimelineEntryDetail(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:update")
	if !ok {
		return
	}
	var input addTimelineInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	timeline := appclients.TimelineInput{Type: input.Type, Channel: input.Channel, Direction: input.Direction, RequestKey: input.RequestKey, Text: input.Text}
	if input.CorrectsID != nil && strings.TrimSpace(*input.CorrectsID) != "" {
		id, err := appclients.ParseTimelineEntryID(strings.TrimSpace(*input.CorrectsID))
		if err != nil {
			h.clientDetailProblem(w, r, appclients.ErrTimelineCorrection)
			return
		}
		timeline.CorrectsID = &id
	}
	entry, err := h.clientDetail.AddTimelineEntry(r.Context(), principal, workspaceID, clientID, timeline, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"timelineEntry": clientDetailTimelineJSON{
		ID: entry.ID.String(), Type: entry.Type, Channel: entry.Channel, Direction: entry.Direction, Text: entry.Text,
		CreatedAt: entry.CreatedAt.Format(time.RFC3339),
	}})
}

func (h *Handler) archiveClientDetail(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:archive")
	if !ok {
		return
	}
	client, err := h.clientDetail.Archive(r.Context(), principal, workspaceID, clientID, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, clientDetailResultJSON{Client: detailClientJSON(client)})
}

func (h *Handler) unarchiveClientDetail(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:restore")
	if !ok {
		return
	}
	client, err := h.clientDetail.Unarchive(r.Context(), principal, workspaceID, clientID, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, clientDetailResultJSON{Client: detailClientJSON(client)})
}
