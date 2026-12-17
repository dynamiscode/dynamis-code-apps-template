// Command assistant-worker runs the optional separately deployed Temporal
// worker. It authenticates to the Go UI backend with a dedicated service
// credential plus backend-issued delegations and never accesses product tables.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant/provider"
	"example.com/dynamis-code/apps-template/internal/assistant/worker"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	temporalworker "go.temporal.io/sdk/worker"
)

type config struct {
	BackendURL    string
	WorkerSecret  string
	TemporalAddr  string
	Namespace     string
	TaskQueue     string
	ListenAddress string
}

func loadConfig() (config, error) {
	cfg := config{
		BackendURL:    strings.TrimRight(strings.TrimSpace(os.Getenv("ASSISTANT_BACKEND_URL")), "/"),
		WorkerSecret:  strings.TrimSpace(os.Getenv("ASSISTANT_WORKER_SERVICE_CREDENTIAL")),
		TemporalAddr:  strings.TrimSpace(os.Getenv("TEMPORAL_ADDRESS")),
		Namespace:     strings.TrimSpace(os.Getenv("TEMPORAL_NAMESPACE")),
		TaskQueue:     strings.TrimSpace(os.Getenv("TEMPORAL_TASK_QUEUE")),
		ListenAddress: strings.TrimSpace(os.Getenv("ASSISTANT_WORKER_LISTEN_ADDR")),
	}
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.TaskQueue == "" {
		cfg.TaskQueue = "assistant-runs"
	}
	if cfg.ListenAddress == "" {
		cfg.ListenAddress = "127.0.0.1:8090"
	}
	if cfg.BackendURL == "" || cfg.WorkerSecret == "" || cfg.TemporalAddr == "" {
		return config{}, errors.New("ASSISTANT_BACKEND_URL, ASSISTANT_WORKER_SERVICE_CREDENTIAL, and TEMPORAL_ADDRESS are required")
	}
	parsed, err := url.Parse(cfg.BackendURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return config{}, errors.New("ASSISTANT_BACKEND_URL must be an http(s) URL without credentials")
	}
	return cfg, nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := loadConfig()
	if err != nil {
		slog.Error("assistant worker configuration invalid", "error", err)
		os.Exit(1)
	}
	temporalClient, err := client.Dial(client.Options{HostPort: cfg.TemporalAddr, Namespace: cfg.Namespace})
	if err != nil {
		slog.Error("assistant worker cannot connect to Temporal", "error", err)
		os.Exit(1)
	}
	defer temporalClient.Close()

	backend := worker.NewHTTPBackend(cfg.BackendURL, cfg.WorkerSecret)
	delegations := worker.NewDelegationStore()
	activities := &worker.Activities{
		Backend:  backend,
		Provider: &provider.OpenAI{},
		Providers: map[string]provider.Provider{
			"openai":            &provider.OpenAI{},
			"openai_compatible": &provider.OpenAICompatible{},
			"openrouter":        &provider.OpenAICompatible{},
			"mistral":           &provider.OpenAICompatible{},
			"xai":               &provider.OpenAICompatible{},
			"azure_openai":      &provider.OpenAICompatible{},
			"anthropic":         &provider.Anthropic{},
			"gemini":            &provider.Gemini{},
			"bedrock":           &provider.Bedrock{},
		},
		Delegations: delegations,
	}
	temporalWorker := temporalworker.New(temporalClient, cfg.TaskQueue, temporalworker.Options{})
	temporalWorker.RegisterWorkflow(worker.ConversationRunWorkflow)
	temporalWorker.RegisterActivityWithOptions(activities.ExecuteRun, activity.RegisterOptions{Name: worker.ExecuteRunActivityName})
	if err := temporalWorker.Start(); err != nil {
		slog.Error("assistant worker cannot start Temporal worker", "error", err)
		os.Exit(1)
	}
	defer temporalWorker.Stop()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /runs", func(w http.ResponseWriter, r *http.Request) {
		if !workerAuthenticated(r, cfg.WorkerSecret) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var input struct {
			WorkspaceID      int64  `json:"workspaceId"`
			ConversationID   int64  `json:"conversationId"`
			RunID            int64  `json:"runId"`
			StartIntentID    string `json:"startIntentId"`
			DelegationSecret string `json:"delegationSecret"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&input); err != nil || input.WorkspaceID <= 0 || input.ConversationID <= 0 || input.RunID <= 0 || input.StartIntentID == "" || input.DelegationSecret == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		delegations.Set(input.RunID, input.DelegationSecret)
		_, err := temporalClient.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
			ID:                                       fmt.Sprintf("assistant-run-%d", input.RunID),
			TaskQueue:                                cfg.TaskQueue,
			WorkflowIDReusePolicy:                    enums.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE,
			WorkflowExecutionErrorWhenAlreadyStarted: true,
		}, worker.ConversationRunWorkflow, worker.RunWorkflowInput{
			WorkspaceID: input.WorkspaceID, ConversationID: input.ConversationID, RunID: input.RunID, StartIntentID: input.StartIntentID,
		})
		if err != nil {
			if _, ok := err.(*serviceerror.WorkflowExecutionAlreadyStarted); ok {
				http.Error(w, "already started", http.StatusConflict)
				return
			}
			slog.Error("assistant worker cannot start workflow", "error", err)
			http.Error(w, "start failed", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /runs/{runId}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if !workerAuthenticated(r, cfg.WorkerSecret) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		runID, err := strconv.ParseInt(r.PathValue("runId"), 10, 64)
		if err != nil || runID <= 0 {
			http.Error(w, "invalid run", http.StatusBadRequest)
			return
		}
		delegations.Delete(runID)
		workflowID := fmt.Sprintf("assistant-run-%d", runID)
		cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
		defer cancel()
		if err := temporalClient.CancelWorkflow(cancelCtx, workflowID, ""); err != nil {
			var notFound *serviceerror.NotFound
			if !errors.As(err, &notFound) {
				http.Error(w, "cancel failed", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := &http.Server{
		Addr:              cfg.ListenAddress,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("assistant worker HTTP server stopped", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}

func workerAuthenticated(r *http.Request, secret string) bool {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") || secret == "" {
		return false
	}
	value := strings.TrimPrefix(header, "Bearer ")
	return len(value) == len(secret) && subtle.ConstantTimeCompare([]byte(value), []byte(secret)) == 1
}
