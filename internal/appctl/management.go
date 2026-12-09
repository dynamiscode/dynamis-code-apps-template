package appctl

import (
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/url"
	"time"
)

func runManagement(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	command := args[1]
	if command != "show" && command != "set" && command != "approve" && command != "reject" && command != "limits-show" && command != "limits-revision" && command != "limits-set" && command != "presets-list" && command != "presets-save" && command != "presets-delete" && command != "preset-preview" && command != "preset-apply" {
		return usage(stderr, "unknown management command")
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
	flags := flag.NewFlagSet("appctl management "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&common.baseURL, "base-url", common.baseURL, "remote server URL")
	flags.StringVar(&common.token, "token", common.token, "API bearer token")
	flags.DurationVar(&common.timeout, "timeout", common.timeout, "request timeout")
	workspace := flags.String("workspace", "", "workspace short ID")
	target := flags.String("target", "", "managed workspace short ID")
	proposal := flags.String("proposal", "", "proposal short ID")
	revision := flags.Int64("revision", -1, "current grant revision")
	expectedRevision := flags.Int64("expected-revision", -1, "reviewed limits revision")
	grants := flags.String("grants", "", "complete grant snapshot as JSON")
	limits := flags.String("limits", "", "all limit values as JSON, with null for unlimited")
	preset := flags.String("preset", "", "preset short ID")
	snapshot := flags.String("snapshot", "", "preset name, description and controls as JSON")
	controls := flags.String("controls", "", "customized preset controls as JSON")
	reviewToken := flags.String("review-token", "", "token from preset preview")
	confirm := flags.Bool("confirm", false, "confirm the change")
	if err := flags.Parse(args[2:]); err != nil || len(flags.Args()) != 0 {
		return usage(stderr, "flags are invalid")
	}
	allowed := map[string]bool{"base-url": true, "token": true, "timeout": true, "workspace": true}
	switch command {
	case "show":
		allowed["target"] = true
	case "set":
		allowed["target"], allowed["revision"], allowed["grants"], allowed["confirm"] = true, true, true, true
	case "approve", "reject":
		allowed["proposal"], allowed["confirm"] = true, true
	case "limits-show", "limits-revision":
		allowed["target"] = true
	case "limits-set":
		allowed["target"], allowed["limits"], allowed["expected-revision"], allowed["confirm"] = true, true, true, true
	case "presets-save":
		allowed["preset"], allowed["snapshot"], allowed["confirm"] = true, true, true
	case "presets-delete":
		allowed["preset"], allowed["confirm"] = true, true
	case "preset-preview":
		allowed["target"], allowed["controls"] = true, true
	case "preset-apply":
		allowed["target"], allowed["controls"], allowed["review-token"], allowed["confirm"] = true, true, true, true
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
	if !validShortID(*workspace) {
		return usage(stderr, "--workspace must be a workspace short ID")
	}
	path := "/api/v1/workspaces/" + *workspace
	method, body := http.MethodGet, any(nil)
	switch command {
	case "show":
		if *target == "" {
			path += "/management/grants"
		} else if validShortID(*target) {
			path += "/managed-workspaces/" + *target + "/grants"
		} else {
			return usage(stderr, "--target must be a workspace short ID")
		}
	case "set":
		if !validShortID(*target) || *revision < 0 || !json.Valid([]byte(*grants)) || !*confirm {
			return usage(stderr, "set requires --target, --revision, complete --grants JSON, and --confirm")
		}
		path += "/managed-workspaces/" + *target + "/grants"
		method, body = http.MethodPut, map[string]any{"revision": *revision, "grants": json.RawMessage(*grants)}
	case "approve", "reject":
		if !validShortID(*proposal) || !*confirm {
			return usage(stderr, "approval requires --proposal and --confirm")
		}
		path += "/management/grants/" + *proposal
		method, body = http.MethodPost, map[string]bool{"approve": command == "approve"}
	case "limits-show":
		if *target == "" {
			path += "/management/limits"
		} else if validShortID(*target) {
			path += "/managed-workspaces/" + *target + "/limits"
		} else {
			return usage(stderr, "--target must be a workspace short ID")
		}
	case "limits-revision":
		if !validShortID(*target) {
			return usage(stderr, "limits-revision requires --target")
		}
		path += "/managed-workspaces/" + *target + "/limits/revision"
	case "limits-set":
		var values map[string]json.RawMessage
		if !validShortID(*target) || *expectedRevision < 0 || json.Unmarshal([]byte(*limits), &values) != nil || values == nil || !*confirm {
			return usage(stderr, "limits-set requires --target, --expected-revision, complete --limits JSON, and --confirm")
		}
		path += "/managed-workspaces/" + *target + "/limits"
		values["expectedRevision"], _ = json.Marshal(*expectedRevision)
		method, body = http.MethodPut, values
	case "presets-list":
		path += "/management/presets"
	case "presets-save":
		if !json.Valid([]byte(*snapshot)) || !*confirm || (*preset != "" && !validShortID(*preset)) {
			return usage(stderr, "presets-save requires --snapshot JSON and --confirm; --preset selects an existing preset")
		}
		path += "/management/presets"
		method, body = http.MethodPost, json.RawMessage(*snapshot)
		if *preset != "" {
			path += "/" + *preset
			method = http.MethodPut
		}
	case "presets-delete":
		if !validShortID(*preset) || !*confirm {
			return usage(stderr, "presets-delete requires --preset and --confirm")
		}
		path += "/management/presets/" + *preset
		method = http.MethodDelete
	case "preset-preview", "preset-apply":
		if !validShortID(*target) || !json.Valid([]byte(*controls)) {
			return usage(stderr, "preset preview and apply require --target and --controls JSON")
		}
		path += "/managed-workspaces/" + *target + "/preset/"
		method = http.MethodPost
		if command == "preset-preview" {
			path += "preview"
			body = map[string]any{"controls": json.RawMessage(*controls)}
		} else {
			if *reviewToken == "" || !*confirm {
				return usage(stderr, "preset-apply requires --review-token and --confirm")
			}
			path += "apply"
			body = map[string]any{"controls": json.RawMessage(*controls), "reviewToken": *reviewToken}
		}
	}
	return execute(common, base.ResolveReference(&url.URL{Path: path}), method, body, nil, stdout, stderr)
}
