package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	appcatalog "example.com/dynamis-code/apps-template/internal/catalog"
	httpcatalog "example.com/dynamis-code/apps-template/internal/httpapi/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
	"example.com/dynamis-code/apps-template/internal/portability"
	schedulingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type Services struct {
	Catalog    *appcatalog.Service
	Scheduling *schedulingcatalog.Service
}

func Compose(shared *base.Services) (*Services, error) {
	if shared == nil {
		return nil, fmt.Errorf("compose Catalog: nil base services")
	}

	schedulingService := schedulingcatalog.NewService(shared.DB, shared.Identity)
	catalogService := appcatalog.NewService(shared.DB, shared.Identity, func(
		ctx context.Context,
		tx *sql.Tx,
		workspace identity.WorkspaceID,
		entry appcatalog.EntryID,
	) (bool, error) {
		used, err := schedulingcatalog.EntryInUse(ctx, tx, workspace, int64(entry))
		if err != nil || used {
			return used, err
		}
		return inventory.InUse(ctx, tx, workspace, entry)
	})
	services := &Services{Catalog: catalogService, Scheduling: schedulingService}
	return services, nil
}

func AttachPortability(services *Services, exporter *portability.Service) {
	exporter.AddSource(services.Catalog)
}

func Register(shared *base.Services, services *Services, scheduleList httpcatalog.ScheduleList) error {
	if shared == nil || services == nil {
		return fmt.Errorf("register Catalog HTTP: missing module services")
	}
	if scheduleList == nil {
		return fmt.Errorf("register Catalog HTTP: schedule list service is required")
	}
	if err := httpcatalog.Register(shared.Router, &httpcatalog.Services{
		Catalog:      services.Catalog,
		Scheduling:   services.Scheduling,
		ScheduleList: scheduleList,
	}); err != nil {
		return fmt.Errorf("compose Catalog HTTP: %w", err)
	}
	return nil
}
