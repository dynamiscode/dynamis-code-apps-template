package finance

import (
	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	appfinance "example.com/dynamis-code/apps-template/internal/finance"
)

func Compose(shared *base.Services) *appfinance.Service {
	return appfinance.NewService(shared.DB, shared.Identity)
}
