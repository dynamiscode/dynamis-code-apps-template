package clients

import (
	"fmt"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/appmodules/core"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	httpapiclients "example.com/dynamis-code/apps-template/internal/httpapi/clients"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/replysources"
)

type Services struct {
	Clients      *appclients.Service
	Engagement   *engagement.Service
	Intake       *intake.Service
	ReplySources *replysources.Service
}

func Compose(shared *base.Services, coreServices *core.Services, cfg config.ClientsConfig) (*Services, error) {
	if shared == nil {
		return nil, fmt.Errorf("compose clients: nil base services")
	}
	if coreServices == nil {
		return nil, fmt.Errorf("compose clients: nil core services")
	}

	clientService := appclients.NewService(
		shared.DB, shared.Config.Database.Driver, shared.Identity,
		cfg.ClientFieldsMaxPerWorkspace, coreServices.Webhooks,
	)
	coreServices.Portability.SetClientSource(clientService)
	coreServices.Portability.AddSource(clientService)
	coreServices.Portability.AddSource(appclients.ReviewCasesExportSource{Service: clientService})
	coreServices.Portability.AddSource(appclients.OnboardingExportSource{Service: clientService})
	clientService.ConfigureEmailVerification(coreServices.Mailer, shared.Config.PublicURL)
	clientService.ConfigureEmailDispatch(coreServices.Mailer, shared.Config.PublicURL, secretbox.New(shared.Config.Encryption.Keys, shared.Config.Encryption.Primary), shared.Jobs)
	coreServices.Mailer.SetResendWebhookSink(clientService.RecordResendWebhookEvent)
	if err := shared.Jobs.Register(appclients.EmailDispatchJobKind, clientService.EmailDispatchHandler()); err != nil {
		return nil, fmt.Errorf("register client email dispatch handler: %w", err)
	}
	if err := shared.Jobs.RegisterExhausted(appclients.EmailDispatchJobKind, clientService.EmailDispatchExhaustedHandler()); err != nil {
		return nil, fmt.Errorf("register exhausted client email dispatch handler: %w", err)
	}

	engagementService := engagement.NewService(shared.DB, shared.Config.Database.Driver, shared.Identity)
	clientService.SetClientDetailHome(engagementService)
	intakeService := intake.NewService(shared.DB, shared.Config.Database.Driver, shared.Identity, clientService)
	intakeService.ConfigureEncryption(secretbox.New(shared.Config.Encryption.Keys, shared.Config.Encryption.Primary))
	intakeService.ConfigureNotifications(shared.Jobs, shared.Config.PublicURL)

	replySources := replysources.NewService(shared.DB, shared.Identity)
	coreServices.Portability.AddSource(replysources.ReplySourceExport{Service: replySources})
	services := &Services{Clients: clientService, Engagement: engagementService, Intake: intakeService, ReplySources: replySources}
	if err := httpapiclients.Register(shared.Router, httpapiclients.Services{
		Clients: clientService, Engagement: engagementService, Intake: intakeService,
	}); err != nil {
		return nil, fmt.Errorf("compose clients HTTP: %w", err)
	}
	return services, nil
}
