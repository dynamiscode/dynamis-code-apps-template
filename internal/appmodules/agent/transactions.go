package agent

import (
	"fmt"

	"example.com/dynamis-code/apps-template/internal/mcpserver"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func ComposeTransactions(services *Services, transactionsService *transactions.Service) error {
	if services == nil {
		return fmt.Errorf("compose Agent transactions: nil services")
	}
	services.options = append(services.options, mcpserver.WithTransactions(transactionsService))
	return nil
}
