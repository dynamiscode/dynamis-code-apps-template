package sourceaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func loadIngressAuditFixture(t *testing.T) (string, map[string]*packages.Package) {
	t.Helper()
	const module = "example.test/fixture"
	root := t.TempDir()
	entries := map[string]string{
		"go.mod": "module " + module + "\n\ngo 1.25\n",
		"internal/httpapi/router.go": `package httpapi

import "net/http"

type Config struct{ Address string }

type Router struct{}

func NewRouter() *Router { return &Router{} }

func (r *Router) Handle(path string, handler http.Handler) error { return nil }

func (r *Router) Handler() http.Handler { return http.NotFoundHandler() }

func LimitPublicIntake(next http.Handler, perMinute int) http.Handler { return next }

func BuildHTTPServer(cfg Config, handler http.Handler) *http.Server {
	return &http.Server{Addr: cfg.Address, Handler: handler}
}
`,
		"internal/appmodules/base/services.go": `package base

import "example.test/fixture/internal/httpapi"

type Services struct{ Router *httpapi.Router }

func NewServices() *Services { return &Services{Router: httpapi.NewRouter()} }
`,
		"internal/platform/telemetry/telemetry.go": `package telemetry

import "net/http"

func HTTPHandler(next http.Handler) http.Handler { return next }
`,
		"internal/bootstrap/app.go": `package bootstrap

import (
	"net"
	"net/http"

	"example.test/fixture/internal/appmodules/base"
	"example.test/fixture/internal/httpapi"
	"example.test/fixture/internal/platform/telemetry"
)

type Plan struct{ RootHandler http.Handler }

type App struct{ Handler http.Handler }

func loopbackGuard(next http.Handler, secure bool) http.Handler { return next }

func assemble(cfg httpapi.Config, plan Plan) (*App, error) {
	shared := base.NewServices()
	if err := shared.Router.Handle("/", plan.RootHandler); err != nil {
		return nil, err
	}
	handler := shared.Router.Handler()
	limited := httpapi.LimitPublicIntake(handler, 10)
	guarded := loopbackGuard(limited, true)
	return &App{Handler: telemetry.HTTPHandler(guarded)}, nil
}

func launch(cfg httpapi.Config, plan Plan, listener net.Listener) error {
	app, err := assemble(cfg, plan)
	if err != nil {
		return err
	}
	server := httpapi.BuildHTTPServer(cfg, app.Handler)
	return server.Serve(listener)
}
`,
		"cmd/alt/main.go": `package main

import "net/http"

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {})
	server := &http.Server{Handler: http.DefaultServeMux}
	_ = server
	_ = http.ListenAndServe(":0", nil)
}
`,
		"cmd/mux/main.go": `package main

import "net/http"

func main() {
	http.HandleFunc("/alt", func(w http.ResponseWriter, r *http.Request) {})
}
`,
		"negative/direct/app.go": `package direct

import (
	"net"
	"net/http"
)

type Plan struct{ RootHandler http.Handler }

type App struct{ Handler http.Handler }

func run(handler http.Handler, listener net.Listener) error {
	server := &http.Server{Handler: handler}
	return server.Serve(listener)
}
`,
		"negative/guarded/app.go": `package guarded

import (
	"net/http"

	"example.test/fixture/internal/appmodules/base"
	"example.test/fixture/internal/httpapi"
)

type Plan struct{ RootHandler http.Handler }

type App struct{ Handler http.Handler }

func build(plan Plan) *App {
	shared := base.NewServices()
	_ = shared.Router.Handle("/other", plan.RootHandler)
	raw := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	return &App{Handler: raw}
}

var _ = httpapi.NewRouter
`,
		"negative/mount/app.go": `package mount

import (
	"net/http"

	"example.test/fixture/internal/appmodules/base"
)

type Plan struct{ RootHandler http.Handler }

func mount(plan Plan, raw http.Handler) error {
	shared := base.NewServices()
	return shared.Router.Handle("/", raw)
}
`,
	}
	for name, content := range entries {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := loadTestPackages(root, packages.LoadAllSyntax|packages.NeedModule, "./...")
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]*packages.Package{}
	for _, pkg := range loaded {
		if pkg == nil {
			continue
		}
		if len(pkg.Errors) != 0 {
			t.Fatalf("load fixture %s: %v", pkg.PkgPath, pkg.Errors)
		}
		byPath[pkg.PkgPath] = pkg
	}
	return module, byPath
}

func TestIngressAuditAcceptsRefactorAndRejectsAlternateServer(t *testing.T) {
	module, packagesByPath := loadIngressAuditFixture(t)
	packageAt := func(t *testing.T, suffix string) *packages.Package {
		t.Helper()
		pkg := packagesByPath[module+"/"+suffix]
		if pkg == nil {
			t.Fatalf("fixture package %s not loaded", suffix)
		}
		return pkg
	}
	t.Run("approved refactored server constructor passes", func(t *testing.T) {
		literals, serves, findings := auditServerIngressPackage(packageAt(t, "internal/httpapi"), module)
		if len(findings) != 0 {
			t.Fatalf("unexpected findings: %v", findings)
		}
		if literals != 1 || serves != 0 {
			t.Fatalf("got %d server literals and %d serve calls", literals, serves)
		}
	})
	t.Run("approved refactored bootstrap passes", func(t *testing.T) {
		stats, findings := auditBootstrapIngressPackage(packageAt(t, "internal/bootstrap"), module)
		if len(findings) != 0 {
			t.Fatalf("unexpected findings: %v", findings)
		}
		if stats.serveCalls != 1 || stats.rootMounts != 1 || stats.handlerBindings != 1 {
			t.Fatalf("unexpected bootstrap stats %+v", stats)
		}
	})
	t.Run("alternate server outside allowlist fails", func(t *testing.T) {
		literals, _, findings := auditServerIngressPackage(packageAt(t, "cmd/alt"), module)
		joined := strings.Join(findings, "\n")
		if literals == 0 || !strings.Contains(joined, "unapproved HTTP server construction") {
			t.Fatalf("expected unapproved server construction finding, got %q", joined)
		}
		for _, want := range []string{"unsupported HTTP ingress ListenAndServe", "unsupported default mux registration"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("missing %q in %q", want, joined)
			}
		}
	})
	t.Run("default mux registration fails", func(t *testing.T) {
		_, _, findings := auditServerIngressPackage(packageAt(t, "cmd/mux"), module)
		if joined := strings.Join(findings, "\n"); !strings.Contains(joined, "unsupported default mux registration") {
			t.Fatalf("expected default mux finding, got %q", joined)
		}
	})
	t.Run("bootstrap alternate server fails", func(t *testing.T) {
		stats, findings := auditBootstrapIngressPackage(packageAt(t, "negative/direct"), module)
		if stats.serveCalls != 1 {
			t.Fatalf("got %d serve calls, want 1", stats.serveCalls)
		}
		if joined := strings.Join(findings, "\n"); !strings.Contains(joined, "approved HTTP server constructor") {
			t.Fatalf("expected constructor finding, got %q", joined)
		}
	})
	t.Run("bootstrap unguarded handler fails", func(t *testing.T) {
		_, findings := auditBootstrapIngressPackage(packageAt(t, "negative/guarded"), module)
		joined := strings.Join(findings, "\n")
		for _, want := range []string{"mounts", "guard pipeline"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("missing %q in %q", want, joined)
			}
		}
	})
	t.Run("bootstrap wrong root handler fails", func(t *testing.T) {
		_, findings := auditBootstrapIngressPackage(packageAt(t, "negative/mount"), module)
		if joined := strings.Join(findings, "\n"); !strings.Contains(joined, "does not mount Plan.RootHandler") {
			t.Fatalf("expected root handler finding, got %q", joined)
		}
	})
}
