package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/aicatalog"
	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type aiCatalogService interface {
	Status(context.Context) (aicatalog.State, error)
	List(context.Context, aicatalog.Query) (aicatalog.Result, error)
	Snapshots(context.Context) ([]aicatalog.Snapshot, error)
	Sync(context.Context, string) (aicatalog.SyncResult, error)
	Pin(context.Context, int64) error
}

type aiProviderConnectionService interface {
	List(context.Context, int64) ([]aiproviders.Connection, error)
	Save(context.Context, int64, aiproviders.SaveInput) (aiproviders.Connection, error)
	Delete(context.Context, int64, int64, aiproviders.DeleteInput) (aiproviders.DeleteResult, error)
}

type aiProvidersResponse struct {
	Definitions []aiproviders.Definition `json:"definitions"`
	Connections []aiproviders.Connection `json:"connections"`
}

type aiModelsResponse struct {
	Models          []workspaceai.ModelOption `json:"models"`
	DefaultProvider string                    `json:"defaultProvider"`
	DefaultModel    string                    `json:"defaultModel"`
	Catalog         aicatalog.State           `json:"catalog"`
}

type aiWorkspaceModelRequest struct {
	Provider                    string   `json:"provider"`
	Model                       string   `json:"model"`
	DisplayName                 string   `json:"displayName"`
	ReasoningLevels             []string `json:"reasoningLevels"`
	MaxInputTokens              int64    `json:"maxInputTokens"`
	InputPriceMicrosPerMillion  int64    `json:"inputPriceMicrosPerMillion"`
	OutputPriceMicrosPerMillion int64    `json:"outputPriceMicrosPerMillion"`
	Tools                       bool     `json:"tools"`
	Vision                      bool     `json:"vision"`
	Streaming                   bool     `json:"streaming"`
	StructuredOutput            bool     `json:"structuredOutput"`
	Source                      string   `json:"source"`
	Verified                    bool     `json:"verified"`
	Enabled                     *bool    `json:"enabled"`
	MakeDefault                 bool     `json:"makeDefault"`
}

type aiModelTargetRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Enabled  bool   `json:"enabled"`
}

type aiCatalogResponse struct {
	aicatalog.Result
	Status    aicatalog.State      `json:"status"`
	Snapshots []aicatalog.Snapshot `json:"snapshots,omitempty"`
}

// WithAIManagement enables provider connections, catalog browsing, workspace
// model allowlist management and operator catalog controls.
func WithAIManagement(catalog aiCatalogService, providers aiProviderConnectionService) Option {
	return func(h *Handler) {
		h.aiCatalog = catalog
		h.aiProviders = providers
	}
}

func (h *Handler) authorizeAIConfigure(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.AIConfigure)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "ai-configure-denied", "You do not have permission to configure AI providers and models.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) workspaceAIProviders(w http.ResponseWriter, r *http.Request) {
	if h.aiProviders == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if _, ok := h.authorizeAIConfigure(w, r, session, workspaceID); !ok {
		return
	}
	connections, err := h.aiProviders.List(r.Context(), int64(workspaceID))
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "ai-providers-unavailable", "Provider connections could not be loaded.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, aiProvidersResponse{Definitions: aiproviders.Definitions(), Connections: connections})
}

func (h *Handler) saveWorkspaceAIProvider(w http.ResponseWriter, r *http.Request) {
	if h.aiProviders == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	if _, ok := h.authorizeAIConfigure(w, r, session, workspaceID); !ok {
		return
	}
	var input aiproviders.SaveInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	connection, err := h.aiProviders.Save(r.Context(), int64(workspaceID), input)
	if err != nil {
		h.writeAIProviderError(w, r, err)
		return
	}
	connections, listErr := h.aiProviders.List(r.Context(), int64(workspaceID))
	if listErr != nil {
		writeProblem(w, http.StatusInternalServerError, "ai-providers-unavailable", "Provider connections could not be loaded.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Saved       aiproviders.Connection   `json:"saved"`
		Definitions []aiproviders.Definition `json:"definitions"`
		Connections []aiproviders.Connection `json:"connections"`
	}{connection, aiproviders.Definitions(), connections})
}

func (h *Handler) deleteWorkspaceAIProvider(w http.ResponseWriter, r *http.Request) {
	if h.aiProviders == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	connectionID, err := strconv.ParseInt(r.PathValue("connectionId"), 10, 64)
	if err != nil || connectionID <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The provider connection id is invalid.", requestID(r))
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	if _, ok := h.authorizeAIConfigure(w, r, session, workspaceID); !ok {
		return
	}
	var body struct {
		Confirmed bool `json:"confirmed"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	result, err := h.aiProviders.Delete(r.Context(), int64(workspaceID), connectionID, aiproviders.DeleteInput{Confirmed: body.Confirmed})
	if err != nil {
		if errors.Is(err, aiproviders.ErrConfirmationRequired) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"code": "ai-provider-delete-confirmation", "detail": "Removing this provider disables its workspace models. Confirm to continue.",
				"affectedModels": result.AffectedModels,
			})
			return
		}
		h.writeAIProviderError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) writeAIProviderError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, aiproviders.ErrInvalidInput):
		writeProblem(w, http.StatusBadRequest, "ai-provider-invalid", "Check the provider connection fields and try again.", requestID(r))
	case errors.Is(err, aiproviders.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "ai-provider-not-found", "The provider connection was not found.", requestID(r))
	case errors.Is(err, aiproviders.ErrConfirmationRequired):
		writeProblem(w, http.StatusConflict, "ai-provider-delete-confirmation", "Removing this provider requires confirmation.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "ai-provider-unavailable", "The provider connection could not be saved.", requestID(r))
	}
}

func (h *Handler) aiModelsPayload(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID) (aiModelsResponse, error) {
	models, err := h.ai.ListWorkspaceModels(ctx, principal, workspaceID)
	if err != nil {
		return aiModelsResponse{}, err
	}
	defaults, err := h.ai.WorkspaceModelDefaults(ctx, workspaceID)
	if err != nil {
		return aiModelsResponse{}, err
	}
	status := aicatalog.State{Status: aicatalog.StatusFailed, Sources: map[string]any{}}
	if h.aiCatalog != nil {
		if catalogStatus, statusErr := h.aiCatalog.Status(ctx); statusErr == nil {
			status = catalogStatus
		}
	}
	if models == nil {
		models = []workspaceai.ModelOption{}
	}
	return aiModelsResponse{Models: models, DefaultProvider: defaults.Provider, DefaultModel: defaults.Model, Catalog: status}, nil
}

func (h *Handler) workspaceAIModels(w http.ResponseWriter, r *http.Request) {
	if h.ai == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.authorizeAIConfigure(w, r, session, workspaceID)
	if !ok {
		return
	}
	payload, err := h.aiModelsPayload(r.Context(), principal, workspaceID)
	if err != nil {
		writeAIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (h *Handler) saveWorkspaceAIModel(w http.ResponseWriter, r *http.Request) {
	if h.ai == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.authorizeAIConfigure(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input aiWorkspaceModelRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	_, err := h.ai.SaveWorkspaceModel(r.Context(), principal, workspaceID, workspaceai.WorkspaceModelInput{
		Provider: input.Provider, Model: input.Model, DisplayName: input.DisplayName,
		ReasoningLevels: input.ReasoningLevels, MaxInputTokens: input.MaxInputTokens,
		InputPriceMicrosPerMillion: input.InputPriceMicrosPerMillion, OutputPriceMicrosPerMillion: input.OutputPriceMicrosPerMillion,
		Tools: input.Tools, Vision: input.Vision, Streaming: input.Streaming, StructuredOutput: input.StructuredOutput,
		Source: input.Source, Verified: input.Verified, Enabled: enabled, MakeDefault: input.MakeDefault,
	})
	if err != nil {
		writeAIError(w, r, err)
		return
	}
	payload, payloadErr := h.aiModelsPayload(r.Context(), principal, workspaceID)
	if payloadErr != nil {
		writeAIError(w, r, payloadErr)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (h *Handler) setWorkspaceAIModelDefault(w http.ResponseWriter, r *http.Request) {
	h.workspaceAIModelTarget(w, r, func(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID, body aiModelTargetRequest) error {
		return h.ai.SetWorkspaceModelDefault(ctx, principal, workspaceID, body.Provider, body.Model)
	})
}

func (h *Handler) setWorkspaceAIModelEnabled(w http.ResponseWriter, r *http.Request) {
	h.workspaceAIModelTarget(w, r, func(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID, body aiModelTargetRequest) error {
		return h.ai.SetWorkspaceModelEnabled(ctx, principal, workspaceID, body.Provider, body.Model, body.Enabled)
	})
}

func (h *Handler) deleteWorkspaceAIModel(w http.ResponseWriter, r *http.Request) {
	h.workspaceAIModelTarget(w, r, func(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID, body aiModelTargetRequest) error {
		return h.ai.DeleteWorkspaceModel(ctx, principal, workspaceID, body.Provider, body.Model)
	})
}

func (h *Handler) workspaceAIModelTarget(w http.ResponseWriter, r *http.Request, apply func(context.Context, identity.Principal, identity.WorkspaceID, aiModelTargetRequest) error) {
	if h.ai == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.authorizeAIConfigure(w, r, session, workspaceID)
	if !ok {
		return
	}
	var body aiModelTargetRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if err := apply(r.Context(), principal, workspaceID, body); err != nil {
		writeAIError(w, r, err)
		return
	}
	payload, err := h.aiModelsPayload(r.Context(), principal, workspaceID)
	if err != nil {
		writeAIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func queryBool(r *http.Request, name string) bool {
	value := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(name)))
	return value == "1" || value == "true" || value == "yes"
}

func (h *Handler) workspaceAICatalog(w http.ResponseWriter, r *http.Request) {
	if h.aiCatalog == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if _, ok := h.authorizeAIConfigure(w, r, session, workspaceID); !ok {
		return
	}
	query := r.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	minContext, _ := strconv.ParseInt(query.Get("minContext"), 10, 64)
	result, err := h.aiCatalog.List(r.Context(), aicatalog.Query{
		Provider: strings.TrimSpace(query.Get("provider")), Q: strings.TrimSpace(query.Get("q")),
		Lifecycle: strings.TrimSpace(query.Get("lifecycle")), Tools: queryBool(r, "tools"),
		Vision: queryBool(r, "vision"), Reasoning: queryBool(r, "reasoning"),
		Streaming: queryBool(r, "streaming"), StructuredOutput: queryBool(r, "structuredOutput"),
		MinContext: minContext, Sort: strings.TrimSpace(query.Get("sort")), Offset: offset, Limit: limit,
	})
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "ai-catalog-unavailable", "The model catalog could not be queried.", requestID(r))
		return
	}
	status, _ := h.aiCatalog.Status(r.Context())
	snapshots, _ := h.aiCatalog.Snapshots(r.Context())
	writeJSON(w, http.StatusOK, aiCatalogResponse{Result: result, Status: status, Snapshots: snapshots})
}

func (h *Handler) operatorAICatalog(w http.ResponseWriter, r *http.Request) {
	if h.aiCatalog == nil || h.secret == "" || !bearerMatches(r.Header.Get("Authorization"), h.secret) {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "A valid service credential is required.", requestID(r))
		return
	}
	switch r.PathValue("action") {
	case "sync":
		result, err := h.aiCatalog.Sync(r.Context(), "operator")
		if err != nil {
			writeProblem(w, http.StatusBadGateway, "ai-catalog-sync-failed", err.Error(), requestID(r))
			return
		}
		writeJSON(w, http.StatusOK, result)
	case "rollback":
		var body struct {
			SnapshotID int64 `json:"snapshotId"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.SnapshotID < 0 {
			writeProblem(w, http.StatusBadRequest, "invalid-request", "The snapshotId is invalid.", requestID(r))
			return
		}
		if err := h.aiCatalog.Pin(r.Context(), body.SnapshotID); err != nil {
			writeProblem(w, http.StatusBadRequest, "ai-catalog-rollback-failed", "The catalog snapshot could not be selected.", requestID(r))
			return
		}
		status, _ := h.aiCatalog.Status(r.Context())
		writeJSON(w, http.StatusOK, status)
	default:
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
	}
}
