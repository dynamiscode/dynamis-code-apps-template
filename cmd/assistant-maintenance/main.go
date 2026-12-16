// Command assistant-maintenance runs conversation retention reconciliation,
// exports deletion tombstones, and replays them after an old backup restore.
// It never prints conversation content or credentials.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: assistant-maintenance <reconcile|recovery-state|export-tombstones|replay-tombstones> [flags]")
	}
	mode := strings.TrimSpace(args[0])
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	shared, err := config.LoadSharedFrom(os.LookupEnv)
	if err != nil {
		return err
	}
	aiCfg, err := config.LoadAIFrom(os.LookupEnv)
	if err != nil {
		return err
	}
	db, err := database.Open(ctx, shared.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, shared.Database.Driver); err != nil {
		return err
	}
	auth, err := identity.NewService(db, shared.Database.Driver)
	if err != nil {
		return err
	}
	settings := workspaceai.NewService(
		db, shared.Database.Driver, auth,
		secretbox.New(shared.Encryption.Keys, shared.Encryption.Primary),
		aiCfg.ActivationVerified,
	)
	var dispatcher assistant.Dispatcher
	if aiCfg.AssistantWorkerURL != "" && aiCfg.WorkerServiceCredential != "" {
		dispatcher = assistant.NewHTTPDispatcher(aiCfg.AssistantWorkerURL, aiCfg.WorkerServiceCredential)
	}
	service := assistant.NewService(
		db, shared.Database.Driver, auth, settings,
		assistant.WithDispatcher(dispatcher),
		assistant.WithRestoreReplay(aiCfg.RestoreReplayRequired, aiCfg.RestoreReplayToken),
	)
	settings.SetPolicyEffects(service)
	switch mode {
	case "reconcile":
		result, err := service.ReconcileRetention(ctx)
		if err != nil {
			return err
		}
		return writeJSON(result)
	case "recovery-state":
		state, err := service.RecoveryState(ctx)
		if err != nil {
			return err
		}
		return writeJSON(state)
	case "export-tombstones":
		flags := flag.NewFlagSet("export-tombstones", flag.ContinueOnError)
		file := flags.String("file", "", "output path for the tombstone journal")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if strings.TrimSpace(*file) == "" {
			return errors.New("export-tombstones requires -file")
		}
		export, err := service.ExportTombstones(ctx)
		if err != nil {
			return err
		}
		encoded, err := json.MarshalIndent(export, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*file, append(encoded, '\n'), 0o600); err != nil {
			return err
		}
		return writeJSON(map[string]any{
			"formatVersion": export.FormatVersion,
			"tombstones":    len(export.Tombstones),
		})
	case "replay-tombstones":
		flags := flag.NewFlagSet("replay-tombstones", flag.ContinueOnError)
		file := flags.String("file", "", "tombstone journal path")
		token := flags.String("token", os.Getenv("AI_RESTORE_REPLAY_TOKEN"), "restore replay token (never logged)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if strings.TrimSpace(*file) == "" {
			return errors.New("replay-tombstones requires -file")
		}
		if strings.TrimSpace(*token) == "" {
			*token = aiCfg.RestoreReplayToken
		}
		info, err := os.Stat(*file)
		if err != nil {
			return err
		}
		if info.Size() > 16<<20 {
			return errors.New("tombstone journal is too large")
		}
		raw, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		var export assistant.TombstoneExport
		if err := json.Unmarshal(raw, &export); err != nil {
			return errors.New("tombstone journal is invalid")
		}
		if export.FormatVersion != assistant.TombstoneExportFormat {
			return errors.New("tombstone journal format is unsupported")
		}
		result, err := service.ReplayTombstones(ctx, *token, export.Tombstones)
		if err != nil {
			return err
		}
		return writeJSON(result)
	default:
		return fmt.Errorf("unknown mode %q", mode)
	}
}

func writeJSON(value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	return nil
}
