package verify

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/assistant/provider"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
	"go.temporal.io/api/workflowservice/v1"
	temporalclient "go.temporal.io/sdk/client"
)

// DefaultOptions wires the real live probes. Callers must still opt in with
// Options.Live or Options.ProviderSmoke; Collect never enables them by itself.
func DefaultOptions(lookup LookupEnv) Options {
	return Options{
		LookupEnv:        lookup,
		Now:              time.Now,
		Timeout:          10 * time.Second,
		HTTPClient:       &http.Client{},
		ProbeTemporal:    probeTemporalReal,
		ProbeDatabase:    probeDatabaseReal,
		ProbeSchemaTool:  probeSchemaToolReal,
		RunProviderSmoke: runProviderSmokeReal,
	}
}

func probeTemporalReal(ctx context.Context, address, namespace string) TemporalObservation {
	temporal, err := temporalclient.DialContext(ctx, temporalclient.Options{HostPort: address, Namespace: namespace})
	if err != nil {
		return TemporalObservation{Failure: "connect to Temporal failed: " + err.Error()}
	}
	defer temporal.Close()

	var observation TemporalObservation
	info, err := temporal.WorkflowService().GetSystemInfo(ctx, &workflowservice.GetSystemInfoRequest{})
	if err != nil {
		return TemporalObservation{Failure: "Temporal GetSystemInfo failed: " + err.Error()}
	}
	observation.ServerVersion = strings.TrimSpace(info.GetServerVersion())

	described, err := temporal.WorkflowService().DescribeNamespace(ctx, &workflowservice.DescribeNamespaceRequest{Namespace: namespace})
	if err != nil {
		return TemporalObservation{ServerVersion: observation.ServerVersion, Failure: "Temporal DescribeNamespace failed: " + err.Error()}
	}
	observation.NamespaceFound = true
	if namespaceInfo := described.GetNamespaceInfo(); namespaceInfo != nil {
		observation.NamespaceState = namespaceInfo.GetState().String()
	}
	if namespaceConfig := described.GetConfig(); namespaceConfig != nil && namespaceConfig.GetWorkflowExecutionRetentionTtl() != nil {
		observation.NamespaceRetention = namespaceConfig.GetWorkflowExecutionRetentionTtl().AsDuration().String()
	}
	return observation
}

func probeDatabaseReal(ctx context.Context, input Input) DatabaseProbeResult {
	databaseConfig := config.Database{
		Driver:       config.DatabaseDriver(input.DatabaseDriver),
		SQLitePath:   input.SQLitePath,
		URL:          input.DatabaseURL,
		MaxOpenConns: 1,
		MaxIdleConns: 1,
	}
	if databaseConfig.Driver == config.SQLite {
		info, err := os.Stat(databaseConfig.SQLitePath)
		if err != nil {
			failure := "SQLite database file is unavailable: " + err.Error()
			return DatabaseProbeResult{
				Database: DatabaseObservation{Driver: input.DatabaseDriver, Failure: failure},
				Recovery: RecoveryObservation{Failure: failure},
			}
		}
		if !info.Mode().IsRegular() {
			failure := "SQLite database path is not a regular file"
			return DatabaseProbeResult{
				Database: DatabaseObservation{Driver: input.DatabaseDriver, Failure: failure},
				Recovery: RecoveryObservation{Failure: failure},
			}
		}
	}
	db, err := database.Open(ctx, databaseConfig)
	if err != nil {
		failure := "open deployment database failed: " + err.Error()
		return DatabaseProbeResult{
			Database: DatabaseObservation{Driver: input.DatabaseDriver, Failure: failure},
			Recovery: RecoveryObservation{Failure: failure},
		}
	}
	defer db.Close()

	observation := DatabaseObservation{Driver: input.DatabaseDriver}
	versionQuery := "SELECT sqlite_version()"
	if databaseConfig.Driver == config.Postgres {
		versionQuery = "SHOW server_version"
	}
	if err := db.QueryRowContext(ctx, versionQuery).Scan(&observation.EngineVersion); err != nil {
		observation.Failure = "read database engine version failed: " + err.Error()
	}
	if observation.Failure == "" {
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations_streamed").Scan(&observation.SchemaMigrations); err != nil {
			observation.Failure = "read schema migration history failed: " + err.Error()
		} else {
			var stream, migrationID string
			var position int
			headQuery := database.Rebind(databaseConfig.Driver,
				"SELECT stream, position, migration_id FROM schema_migrations_streamed ORDER BY CASE WHEN stream = ? THEN 0 ELSE 1 END, position DESC LIMIT 1")
			if err := db.QueryRowContext(ctx, headQuery, "template").Scan(&stream, &position, &migrationID); err == nil {
				observation.SchemaHead = fmt.Sprintf("%s:%d:%s", stream, position, migrationID)
			}
		}
	}

	recovery := RecoveryObservation{}
	if observation.Failure != "" {
		recovery.Failure = observation.Failure
		return DatabaseProbeResult{Database: observation, Recovery: recovery}
	}
	auth, err := identity.NewService(db, databaseConfig.Driver)
	if err == nil {
		settings := workspaceai.NewService(db, databaseConfig.Driver, auth, secretbox.New(nil, 0), input.ActivationGateOpen)
		service := assistant.NewService(db, databaseConfig.Driver, auth, settings,
			assistant.WithRestoreReplay(input.RestoreReplayRequired, input.RestoreReplayToken))
		state, stateErr := service.RecoveryState(ctx)
		if stateErr != nil {
			recovery.Failure = "read assistant recovery state failed: " + stateErr.Error()
		} else {
			recovery.RestoreReplayRequired = state.RestoreReplayRequired
			recovery.RestoreReplayProven = state.ReplayProven
			recovery.Unresolved = state.Unresolved
			recovery.PendingDeletions = state.PendingDeletions
			recovery.Tombstones = state.Tombstones
			if state.LastReplayedAt != nil {
				recovery.LastReplayedAt = *state.LastReplayedAt
			}
		}
	} else {
		recovery.Failure = "initialize assistant recovery probe failed: " + err.Error()
	}
	return DatabaseProbeResult{Database: observation, Recovery: recovery}
}

func probeSchemaToolReal(ctx context.Context) VersionObservation {
	var candidates []string
	if configured := strings.TrimSpace(os.Getenv("AI_VERIFY_TEMPORAL_SCHEMA_BIN")); configured != "" {
		candidates = append(candidates, configured)
	}
	candidates = append(candidates, "temporal-schema", "temporal")
	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate)
		if err != nil {
			continue
		}
		output, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
		if err != nil {
			return VersionObservation{Source: "unavailable", Error: "failed to run " + candidate + " --version"}
		}
		version := ExtractVersion(string(output))
		if version == "" {
			return VersionObservation{Source: "unavailable", Error: "could not parse version from " + candidate + " --version"}
		}
		return VersionObservation{Value: version, Source: "observed"}
	}
	return VersionObservation{Source: "unavailable", Error: "temporal-schema or temporal CLI not found in PATH"}
}

var versionPattern = regexp.MustCompile(`v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?`)

// ExtractVersion returns the first semantic version token in command output.
func ExtractVersion(output string) string {
	return versionPattern.FindString(output)
}

func runProviderSmokeReal(ctx context.Context, input Input, client *http.Client) ProviderSmokeObservation {
	if client == nil {
		client = http.DefaultClient
	}
	adapter := &provider.OpenAI{Client: client}
	prompt := provider.Message{Role: "user", Content: "Reply with OK."}
	result, err := adapter.Stream(ctx, provider.Request{
		Model:           input.ProviderModel,
		Messages:        []provider.Message{prompt},
		MaxOutputTokens: 16,
		Credential:      input.ProviderAPIKey,
	}, func(provider.Event) error { return nil })
	if err != nil {
		return ProviderSmokeObservation{
			Executed: true,
			Model:    input.ProviderModel,
			Failure:  "provider smoke request failed: " + err.Error(),
		}
	}
	return ProviderSmokeObservation{
		Executed:   true,
		Succeeded:  true,
		Model:      input.ProviderModel,
		StopReason: result.StopReason,
	}
}
