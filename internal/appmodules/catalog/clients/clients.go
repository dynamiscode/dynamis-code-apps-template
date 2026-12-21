package clients

import (
	"fmt"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	catalogmodule "example.com/dynamis-code/apps-template/internal/appmodules/catalog"
	clientmodule "example.com/dynamis-code/apps-template/internal/appmodules/clients"
	coremodule "example.com/dynamis-code/apps-template/internal/appmodules/core"
	httpclients "example.com/dynamis-code/apps-template/internal/httpapi/catalog/clients"
	"example.com/dynamis-code/apps-template/internal/notifications"
	schedulingclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

func Compose(shared *base.Services, core *coremodule.Services, catalog *catalogmodule.Services, clients *clientmodule.Services) (*schedulingclients.Service, error) {
	if shared == nil || core == nil || catalog == nil || clients == nil {
		return nil, fmt.Errorf("compose Clients+Catalog scheduling: missing module services")
	}
	if shared.Context == nil {
		return nil, fmt.Errorf("compose Clients+Catalog scheduling: missing startup context")
	}
	if err := shared.Context.Err(); err != nil {
		return nil, fmt.Errorf("compose Clients+Catalog scheduling: %w", err)
	}

	clients.ReplySources.SetCatalogFacts(replyFacts{})
	service := schedulingclients.NewService(shared.DB, shared.Identity, catalog.Scheduling)
	clients.Engagement.SetQueueBookings(service.QueueBookings)
	clients.Intake.ConfigureCatalog()
	clients.Clients.SetEmailChangeHook(service.RefreshClientRemindersTx)
	service.SetEmailDispatch(clients.Clients)
	clients.Clients.SetFollowUpSourceChecker(service.CheckFollowUpSourceTx)
	if err := service.ReconcileReminders(shared.Context); err != nil {
		return nil, fmt.Errorf("reconcile booking reminders: %w", err)
	}
	if err := shared.Jobs.Register(notifications.BookingReminderKind, service.ReminderHandler(core.Mailer)); err != nil {
		return nil, fmt.Errorf("register booking reminder handler: %w", err)
	}
	if err := shared.Jobs.Register(notifications.GroupReservationReminderKind, service.GroupReservationReminderHandler(core.Mailer)); err != nil {
		return nil, fmt.Errorf("register group reservation reminder handler: %w", err)
	}
	if err := httpclients.Register(shared.Router, service); err != nil {
		return nil, fmt.Errorf("register Clients+Catalog HTTP routes: %w", err)
	}
	return service, nil
}
