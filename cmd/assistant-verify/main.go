// Command assistant-verify prepares and collects non-secret deployment and
// provider evidence for DCS-504. It never accepts release evidence, never opens
// the real-user AI activation gate, and never prints or persists credentials,
// tokens, connection strings, signed URLs, or provider secrets.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant/verify"
)

var errUsage = errors.New("usage")

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, errUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("assistant-verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	format := flags.String("format", "json", "output format: json or markdown")
	output := flags.String("output", "", "optional file path for the non-secret report")
	live := flags.Bool("live", false, "opt in to read-only live probes (app/worker health, Temporal, database, schema tool)")
	providerSmoke := flags.Bool("provider-smoke", false, "opt in to one synthetic OpenAI request against a separate disposable project")
	timeout := flags.Duration("timeout", 10*time.Second, "per-probe timeout")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("%w: unexpected positional arguments", errUsage)
	}
	if *timeout <= 0 {
		return fmt.Errorf("%w: -timeout must be positive", errUsage)
	}
	switch strings.ToLower(*format) {
	case "json", "markdown", "md":
	default:
		return fmt.Errorf("%w: -format must be json or markdown", errUsage)
	}

	options := verify.DefaultOptions(os.LookupEnv)
	options.Environ = os.Environ()
	options.Live = *live
	options.ProviderSmoke = *providerSmoke
	options.Timeout = *timeout
	report, err := verify.Collect(context.Background(), options)
	if err != nil {
		return err
	}
	var rendered []byte
	if strings.EqualFold(*format, "markdown") || strings.EqualFold(*format, "md") {
		rendered = verify.RenderMarkdown(report)
	} else {
		rendered, err = verify.RenderJSON(report)
		if err != nil {
			return errors.New("render verification report failed")
		}
	}
	if strings.TrimSpace(*output) == "" {
		if _, err := stdout.Write(rendered); err != nil {
			return err
		}
	} else if err := os.WriteFile(*output, rendered, 0o600); err != nil {
		return fmt.Errorf("write report: %w", err)
	} else {
		fmt.Fprintf(stdout, "report written to %s\n", *output)
	}
	if report.HasFailures() {
		return errors.New("verification report contains failed checks; review the report next steps")
	}
	return nil
}
