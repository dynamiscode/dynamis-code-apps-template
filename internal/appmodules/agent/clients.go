package agent

import (
	"fmt"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/mcpserver"
)

func ComposeClients(services *Services, clientService *clients.Service) error {
	if services == nil {
		return fmt.Errorf("compose Agent clients: nil services")
	}
	services.options = append(services.options, mcpserver.WithClients(clientService))
	return nil
}
