package config

import (
	"fmt"
	"net/url"
	"strings"
)

// AIConfig is the installation-level activation gate and optional assistant
// worker/service configuration for the optional AI capability. The default is
// closed until deployment release verification (DCS-504) accepts the provider
// and deployment evidence.
type AIConfig struct {
	ActivationVerified      bool
	AssistantWorkerURL      string
	WorkerServiceCredential string
	TemporalAddress         string
	TemporalNamespace       string
	TemporalTaskQueue       string
	RestoreReplayRequired   bool
	RestoreReplayToken      string
}

func LoadAIFrom(lookup LookupEnv) (AIConfig, error) {
	verified, err := boolValue(lookup, "AI_ACTIVATION_VERIFIED", false)
	if err != nil {
		return AIConfig{}, err
	}
	workerURL := strings.TrimSpace(valueOrDefault(lookup, "ASSISTANT_WORKER_URL", ""))
	if workerURL != "" {
		parsed, parseErr := url.Parse(workerURL)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
			return AIConfig{}, fmt.Errorf("ASSISTANT_WORKER_URL must be an http(s) URL without credentials")
		}
		workerURL = strings.TrimRight(workerURL, "/")
	}
	credential := strings.TrimSpace(valueOrDefault(lookup, "ASSISTANT_WORKER_SERVICE_CREDENTIAL", ""))
	if strings.ContainsAny(credential, "\r\n") {
		return AIConfig{}, fmt.Errorf("ASSISTANT_WORKER_SERVICE_CREDENTIAL is invalid")
	}
	if workerURL != "" && credential == "" {
		return AIConfig{}, fmt.Errorf("ASSISTANT_WORKER_URL requires ASSISTANT_WORKER_SERVICE_CREDENTIAL")
	}
	restoreRequired, err := boolValue(lookup, "AI_RESTORE_REPLAY_REQUIRED", false)
	if err != nil {
		return AIConfig{}, err
	}
	restoreToken := strings.TrimSpace(valueOrDefault(lookup, "AI_RESTORE_REPLAY_TOKEN", ""))
	if strings.ContainsAny(restoreToken, "\r\n") || len(restoreToken) > 256 {
		return AIConfig{}, fmt.Errorf("AI_RESTORE_REPLAY_TOKEN is invalid")
	}
	if restoreRequired && restoreToken == "" {
		return AIConfig{}, fmt.Errorf("AI_RESTORE_REPLAY_REQUIRED requires AI_RESTORE_REPLAY_TOKEN")
	}
	namespace := strings.TrimSpace(valueOrDefault(lookup, "TEMPORAL_NAMESPACE", "default"))
	taskQueue := strings.TrimSpace(valueOrDefault(lookup, "TEMPORAL_TASK_QUEUE", "assistant-runs"))
	if namespace == "" {
		namespace = "default"
	}
	if taskQueue == "" {
		taskQueue = "assistant-runs"
	}
	return AIConfig{
		ActivationVerified:      verified,
		AssistantWorkerURL:      workerURL,
		WorkerServiceCredential: credential,
		TemporalAddress:         strings.TrimSpace(valueOrDefault(lookup, "TEMPORAL_ADDRESS", "")),
		TemporalNamespace:       namespace,
		TemporalTaskQueue:       taskQueue,
		RestoreReplayRequired:   restoreRequired,
		RestoreReplayToken:      restoreToken,
	}, nil
}
