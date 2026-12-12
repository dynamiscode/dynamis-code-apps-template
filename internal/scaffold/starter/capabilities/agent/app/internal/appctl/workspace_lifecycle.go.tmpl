package appctl

import (
	"flag"
	"io"
	"net/http"
	"net/url"
	"time"
)

func runWorkspaceLifecycle(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	command := args[1]
	switch command {
	case "deletion-preview", "deletion-schedule", "deletion-cancel", "delete", "recoverable", "restore":
	default:
		return usage(stderr, "unknown workspace command")
	}
	timeout := 30 * time.Second
	if raw := getenv("APPCTL_TIMEOUT"); raw != "" {
		value, err := time.ParseDuration(raw)
		if err != nil {
			return usage(stderr, "APPCTL_TIMEOUT is invalid")
		}
		timeout = value
	}
	common := options{baseURL: envOr(getenv, "APPCTL_BASE_URL", "http://127.0.0.1:8080"), token: getenv("APPCTL_TOKEN"), timeout: timeout}
	flags := flag.NewFlagSet("appctl workspace "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&common.baseURL, "base-url", common.baseURL, "remote server URL")
	flags.StringVar(&common.token, "token", common.token, "API bearer token")
	flags.DurationVar(&common.timeout, "timeout", common.timeout, "request timeout")
	workspace := flags.String("workspace", "", "workspace short ID")
	at := flags.String("at", "", "scheduled time in RFC3339")
	preview := flags.String("preview-token", "", "consequence token from deletion preview")
	confirm := flags.Bool("confirm", false, "confirm the change")
	if err := flags.Parse(args[2:]); err != nil || len(flags.Args()) != 0 {
		return usage(stderr, "flags are invalid")
	}
	allowed := map[string]bool{"base-url": true, "token": true, "timeout": true}
	if command != "recoverable" {
		allowed["workspace"] = true
	}
	if command == "deletion-schedule" {
		allowed["at"] = true
	}
	if command == "deletion-schedule" || command == "delete" {
		allowed["preview-token"] = true
	}
	if command != "recoverable" && command != "deletion-preview" {
		allowed["confirm"] = true
	}
	invalid := false
	flags.Visit(func(f *flag.Flag) { invalid = invalid || !allowed[f.Name] })
	if invalid {
		return usage(stderr, "flag is not valid for this command")
	}
	base, err := validateOptions(common)
	if err != nil {
		return usage(stderr, err.Error())
	}
	if command != "recoverable" && !validShortID(*workspace) {
		return usage(stderr, "--workspace must be a workspace short ID")
	}
	if command != "recoverable" && command != "deletion-preview" && !*confirm {
		return usage(stderr, "--confirm is required")
	}
	path := "/api/v1/workspaces/" + *workspace + "/deletion"
	method, body := http.MethodGet, any(nil)
	switch command {
	case "deletion-schedule":
		when, err := time.Parse(time.RFC3339, *at)
		if err != nil || *preview == "" {
			return usage(stderr, "schedule requires --at and --preview-token")
		}
		method, body = http.MethodPut, map[string]any{"at": when, "consequenceToken": *preview}
	case "deletion-cancel":
		method = http.MethodDelete
	case "delete":
		if *preview == "" {
			return usage(stderr, "delete requires --preview-token")
		}
		method, body = http.MethodPost, map[string]string{"consequenceToken": *preview}
	case "recoverable":
		path = "/api/v1/recoverable-workspaces"
	case "restore":
		path = "/api/v1/recoverable-workspaces/" + *workspace + "/restore"
		method = http.MethodPost
	}
	return execute(common, base.ResolveReference(&url.URL{Path: path}), method, body, nil, stdout, stderr)
}
