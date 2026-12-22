package scaffold

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	releaseassets "example.com/dynamis-code/apps-template"
)

//go:embed all:starter/**
var starter embed.FS

type Input struct {
	Destination, Name, Module, RepositoryURL string
	SecurityURL, Maintainer                  string
	SourceURL, Version, Commit               string
	Capabilities                             []CapabilityID
}

type templateData struct {
	Input
	ServiceName    string
	Agent          bool
	Files          bool
	Clients        bool
	CustomerGrants bool
	Catalog        bool
	GroupSessions  bool
	Transactions   bool
	Onboarding     bool
	Finance        bool
	Inventory      bool
	AI             bool
}

type templateLock struct {
	Template struct {
		Source  string `json:"source"`
		Version string `json:"version"`
		Commit  string `json:"commit"`
	} `json:"template"`
	GeneratedAt  time.Time `json:"generatedAt"`
	Capabilities []string  `json:"capabilities"`
}

var (
	commitPattern     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	modulePattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~/-]+$`)
	semverPattern     = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	maintainerPattern = regexp.MustCompile(`^@[A-Za-z0-9][A-Za-z0-9-]*(/[A-Za-z0-9][A-Za-z0-9-]*)?$`)
)

func Generate(ctx context.Context, input Input) error {
	selected, err := resolve(input.Capabilities)
	if err != nil {
		return err
	}
	if err := validateInput(input); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	destination, err := filepath.Abs(input.Destination)
	if err != nil || strings.TrimSpace(input.Destination) == "" {
		return errors.New("destination must name a new application directory")
	}
	if _, err := os.Lstat(destination); err == nil {
		return errors.New("destination already exists; generation never overwrites files")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Mkdir(destination, 0o750); err != nil {
		return err
	}
	completed := false
	defer func() {
		if !completed {
			_ = os.RemoveAll(destination)
		}
	}()
	if err := materialize(ctx, destination, input, selected); err != nil {
		return fmt.Errorf("generate application: %w", err)
	}
	completed = true
	return nil
}

func validateInput(input Input) error {
	if strings.TrimSpace(input.Name) == "" || len(input.Name) > 80 || strings.ContainsAny(input.Name, "\r\n\x00") {
		return errors.New("name must be 1 to 80 characters without control characters")
	}
	if !modulePattern.MatchString(input.Module) || !strings.Contains(input.Module, "/") || strings.Contains(input.Module, "//") || strings.Contains(input.Module, "..") {
		return errors.New("module must be a valid fully qualified Go module path")
	}
	if strings.TrimSpace(input.Destination) == "" {
		return errors.New("destination must name a new application directory")
	}
	for _, field := range []struct{ name, raw string }{
		{name: "repository", raw: input.RepositoryURL},
		{name: "security-url", raw: input.SecurityURL},
		{name: "source", raw: input.SourceURL},
	} {
		parsed, err := url.Parse(field.raw)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return fmt.Errorf("%s must be an HTTPS URL", field.name)
		}
	}
	if !maintainerPattern.MatchString(input.Maintainer) {
		return errors.New("maintainer must be a single @-prefixed repository owner")
	}
	if !semverPattern.MatchString(input.Version) {
		return errors.New("version must use semantic versioning without a v prefix")
	}
	if !commitPattern.MatchString(input.Commit) {
		return errors.New("commit must be a 40-character lowercase Git SHA")
	}
	return nil
}

func templateDataFor(input Input, selected selection) templateData {
	data := templateData{Input: input, ServiceName: serviceName(input.Name)}
	for _, id := range selected {
		switch id {
		case CapabilityAgent:
			data.Agent = true
		case CapabilityFiles:
			data.Files = true
		case CapabilityClients:
			data.Clients = true
		case CapabilityCustomerGrants:
			data.CustomerGrants = true
		case CapabilityCatalog:
			data.Catalog = true
		case CapabilityGroupSessions:
			data.GroupSessions = true
		case CapabilityTransactions:
			data.Transactions = true
		case CapabilityOnboarding:
			data.Onboarding = true
		case CapabilityFinance:
			data.Finance = true
		case CapabilityInventory:
			data.Inventory = true
		case CapabilityAI:
			data.AI = true
		}
	}
	return data
}

func serviceName(name string) string {
	var b strings.Builder
	separator := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			separator = false
		} else if !separator {
			b.WriteByte('-')
			separator = true
		}
	}
	slug := strings.TrimSuffix(b.String(), "-")
	if slug == "" {
		return "app"
	}
	return slug
}

func assetTreesFor(selected selection) []string {
	trees := make([]string, 0, len(selected))
	for _, id := range selected {
		if tree := capabilityTreeFor(id); tree != "" {
			trees = append(trees, tree)
		}
	}
	for _, composition := range capabilityCompositions {
		if selectionIncludes(selected, composition.requires) {
			trees = append(trees, composition.assetTree)
		}
	}
	return trees
}

func materialize(ctx context.Context, destination string, input Input, selected selection) error {
	data := templateDataFor(input, selected)
	if err := copyAssetTree(ctx, starter, destination, "starter/base", data, 0o640); err != nil {
		return err
	}
	if err := copyAssetTree(ctx, releaseassets.ReleaseAssets, destination, ".", data, 0o640); err != nil {
		return err
	}
	if data.AI {
		// Temporal containers mount static profile assets under a different UID.
		if err := copyAssetTree(ctx, releaseassets.AIDeploymentAssets, destination, ".", data, 0o644); err != nil {
			return err
		}
	}
	for _, sourceRoot := range assetTreesFor(selected) {
		if err := copyAssetTree(ctx, starter, destination, sourceRoot, data, 0o640); err != nil {
			return err
		}
	}
	manifest := make([]string, len(selected))
	for index, id := range selected {
		manifest[index] = string(id)
	}
	if err := writeJSON(filepath.Join(destination, "capabilities", "manifest.json"), manifest); err != nil {
		return err
	}
	lock := templateLock{GeneratedAt: time.Now().UTC(), Capabilities: manifest}
	lock.Template.Source = input.SourceURL
	lock.Template.Version = input.Version
	lock.Template.Commit = input.Commit
	return writeJSON(filepath.Join(destination, "template.lock"), lock)
}

func copyAssetTree(ctx context.Context, assets fs.FS, destination, sourceRoot string, data templateData, mode fs.FileMode) error {
	return fs.WalkDir(assets, sourceRoot, func(source string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		content, err := fs.ReadFile(assets, source)
		if err != nil {
			return err
		}
		target := strings.TrimPrefix(source, sourceRoot+"/")
		return writeAsset(destination, target, content, data, mode)
	})
}

func writeAsset(root, target string, content []byte, data templateData, mode fs.FileMode) error {
	text := string(content)
	if strings.HasSuffix(target, ".tmpl") {
		tmpl, err := template.New(filepath.Base(target)).Option("missingkey=error").Parse(text)
		if err != nil {
			return err
		}
		var rendered strings.Builder
		if err := tmpl.Execute(&rendered, data); err != nil {
			return err
		}
		text = rendered.String()
		target = strings.TrimSuffix(target, ".tmpl")
	}
	path := filepath.Join(root, target)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), mode)
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(content, '\n'), 0o640)
}
