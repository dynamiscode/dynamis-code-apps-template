package base

import (
	"context"
	"database/sql"
	"log/slog"
	"reflect"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestServicesPreserveWorkerAndCleanupRegistrationOrder(t *testing.T) {
	services := &Services{}
	var got []string
	workers := []Worker{
		func(context.Context) { got = append(got, "worker one") },
		func(context.Context) { got = append(got, "worker two") },
	}
	cleanups := []Cleanup{
		func() { got = append(got, "cleanup one") },
		func() { got = append(got, "cleanup two") },
	}
	for _, worker := range workers {
		if err := services.RegisterWorker(worker); err != nil {
			t.Fatal(err)
		}
	}
	for _, cleanup := range cleanups {
		if err := services.RegisterCleanup(cleanup); err != nil {
			t.Fatal(err)
		}
	}

	gotWorkers := services.Workers()
	gotWorkers[0] = nil
	for _, worker := range services.Workers() {
		worker(context.Background())
	}
	gotCleanups := services.Cleanups()
	gotCleanups[0] = nil
	for _, cleanup := range services.Cleanups() {
		cleanup()
	}

	want := []string{"worker one", "worker two", "cleanup one", "cleanup two"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("execution order = %v, want %v", got, want)
	}
}

func TestServicesRejectNilLifecycleRegistrations(t *testing.T) {
	services := &Services{}
	if err := services.RegisterWorker(nil); err == nil {
		t.Fatal("RegisterWorker(nil) succeeded; want error")
	}
	if err := services.RegisterCleanup(nil); err == nil {
		t.Fatal("RegisterCleanup(nil) succeeded; want error")
	}
	if len(services.Workers()) != 0 || len(services.Cleanups()) != 0 {
		t.Fatal("nil lifecycle registrations were retained")
	}
}

func TestNewServicesBuildsRouterFromSharedCore(t *testing.T) {
	db := &sql.DB{}
	logger := slog.Default()
	cfg := config.Config{
		HTTP:      config.HTTP{Address: "127.0.0.1:8080"},
		PublicURL: "https://example.test",
	}
	identityService := &identity.Service{}
	oidcRegistry := &identity.OIDCRegistry{}
	jobQueue := &jobs.Queue{}
	mailer := testMailer{}

	services := NewServices(db, logger, cfg, identityService, oidcRegistry, jobQueue, mailer)
	if services.Context != nil {
		t.Fatal("NewServices must leave startup context unset for bootstrap")
	}
	if services.DB != db || services.Logger != logger || services.Identity != identityService ||
		services.OIDC != oidcRegistry || services.Jobs != jobQueue || services.Mailer != mailer {
		t.Fatal("NewServices did not retain shared runtime dependencies")
	}
	core := services.Router.Core()
	if core.DB != db || core.Identity != identityService || core.OIDC != oidcRegistry ||
		core.Config != cfg.HTTP || core.Logger != logger || core.PublicURL != cfg.PublicURL || core.Mailer != mailer {
		t.Fatalf("router core = %#v", core)
	}
}

type testMailer struct{}

func (testMailer) Send(context.Context, string, string, string) error { return nil }
