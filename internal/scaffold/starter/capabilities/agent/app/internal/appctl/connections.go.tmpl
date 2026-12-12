package appctl

import (
	"flag"
	"io"
	"net/http"
	"net/url"
	"time"
)

func runConnections(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	command := args[1]
	if command != "review" && command != "apply" && command != "remove" {
		return usage(stderr, "unknown connections command")
	}
	timeout := 30 * time.Second
	if raw := getenv("APPCTL_TIMEOUT"); raw != "" {
		var err error
		timeout, err = time.ParseDuration(raw)
		if err != nil {
			return usage(stderr, "APPCTL_TIMEOUT is invalid")
		}
	}
	common := options{baseURL: envOr(getenv, "APPCTL_BASE_URL", "http://127.0.0.1:8080"), token: getenv("APPCTL_TOKEN"), timeout: timeout}
	flags := flag.NewFlagSet("appctl connections "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&common.baseURL, "base-url", common.baseURL, "remote server URL")
	flags.StringVar(&common.token, "token", common.token, "API bearer token")
	flags.DurationVar(&common.timeout, "timeout", common.timeout, "request timeout")
	workspace := flags.String("workspace", "", "workspace short ID")
	target := flags.String("target", "", "managed workspace short ID")
	review := flags.String("review-token", "", "opaque review token")
	confirm := flags.Bool("confirm", false, "confirm the change")
	if err := flags.Parse(args[2:]); err != nil || len(flags.Args()) != 0 {
		return usage(stderr, "flags are invalid")
	}
	invalid := false
	flags.Visit(func(f *flag.Flag) {
		if command == "review" && (f.Name == "review-token" || f.Name == "confirm") {
			invalid = true
		}
	})
	if invalid || !validShortID(*workspace) || !validShortID(*target) {
		return usage(stderr, "valid --workspace and --target are required")
	}
	base, err := validateOptions(common)
	if err != nil {
		return usage(stderr, err.Error())
	}
	path := "/api/v1/workspaces/" + *workspace + "/managed-workspaces/" + *target + "/connection"
	method, body := http.MethodGet, any(nil)
	if command != "review" {
		if !*confirm || len(*review) == 0 || len(*review) > 4096 {
			return usage(stderr, "change requires --review-token and --confirm")
		}
		method, body = http.MethodPut, map[string]string{"reviewToken": *review}
		if command == "remove" {
			method = http.MethodDelete
		}
	}
	return execute(common, base.ResolveReference(&url.URL{Path: path}), method, body, nil, stdout, stderr)
}
