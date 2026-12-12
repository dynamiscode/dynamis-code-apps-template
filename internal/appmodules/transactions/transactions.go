package transactions

import (
	"fmt"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	httptransactions "example.com/dynamis-code/apps-template/internal/httpapi/transactions"
	apptransactions "example.com/dynamis-code/apps-template/internal/transactions"
)

type Services struct {
	Transactions *apptransactions.Service
}

func Compose(shared *base.Services) (*Services, error) {
	if shared == nil {
		return nil, fmt.Errorf("compose transactions: nil base services")
	}

	service := apptransactions.NewService(shared.DB, shared.Identity)
	if err := httptransactions.Register(shared.Router, service); err != nil {
		return nil, fmt.Errorf("compose transactions HTTP: %w", err)
	}
	return &Services{Transactions: service}, nil
}
