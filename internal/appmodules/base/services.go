package base

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

type Worker func(context.Context)

type Cleanup func()

type Services struct {
	Context  context.Context
	DB       *sql.DB
	Logger   *slog.Logger
	Config   config.Config
	Identity *identity.Service
	OIDC     *identity.OIDCRegistry
	Jobs     *jobs.Queue
	Mailer   appmail.Sender
	Router   *httpapi.Router

	workers  []Worker
	cleanups []Cleanup
}

func NewServices(
	db *sql.DB,
	logger *slog.Logger,
	cfg config.Config,
	identityService *identity.Service,
	oidcRegistry *identity.OIDCRegistry,
	jobQueue *jobs.Queue,
	mailer appmail.Sender,
) *Services {
	return &Services{
		DB: db, Logger: logger, Config: cfg, Identity: identityService, OIDC: oidcRegistry, Jobs: jobQueue, Mailer: mailer,
		Router: httpapi.NewRouter(httpapi.Core{
			DB: db, Identity: identityService, OIDC: oidcRegistry, Config: cfg.HTTP,
			Logger: logger, PublicURL: cfg.PublicURL, Mailer: mailer,
		}),
	}
}

func (s *Services) RegisterWorker(worker Worker) error {
	if s == nil {
		return errors.New("register worker: nil services")
	}
	if worker == nil {
		return errors.New("register worker: nil worker")
	}
	s.workers = append(s.workers, worker)
	return nil
}

func (s *Services) Workers() []Worker {
	if s == nil {
		return nil
	}
	return append([]Worker(nil), s.workers...)
}

func (s *Services) RegisterCleanup(cleanup Cleanup) error {
	if s == nil {
		return errors.New("register cleanup: nil services")
	}
	if cleanup == nil {
		return errors.New("register cleanup: nil cleanup")
	}
	s.cleanups = append(s.cleanups, cleanup)
	return nil
}

func (s *Services) Cleanups() []Cleanup {
	if s == nil {
		return nil
	}
	return append([]Cleanup(nil), s.cleanups...)
}
