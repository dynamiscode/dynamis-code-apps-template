package catalog

import (
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/api"
	appcatalog "example.com/dynamis-code/apps-template/internal/catalog"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type Services struct {
	Catalog      *appcatalog.Service
	Scheduling   *bookingcatalog.Service
	ScheduleList ScheduleList
}

type handler struct {
	httpapi.Core
	catalog      *appcatalog.Service
	scheduling   *bookingcatalog.Service
	scheduleList ScheduleList
}

func Register(router *httpapi.Router, services *Services) error {
	if services == nil || services.Catalog == nil || services.Scheduling == nil || services.ScheduleList == nil {
		return fmt.Errorf("register Catalog HTTP: Catalog, Scheduling, and ScheduleList services are required")
	}
	spec, err := api.Compose("catalog")
	if err != nil {
		return err
	}
	h := &handler{Core: router.Core(), catalog: services.Catalog, scheduling: services.Scheduling, scheduleList: services.ScheduleList}
	return router.RegisterExcept(spec, map[string]http.HandlerFunc{
		"listCatalog":                h.listCatalog,
		"createCatalog":              h.createCatalog,
		"createCatalogPrice":         h.createCatalogPrice,
		"updateCatalog":              h.updateCatalog,
		"updateCatalogPrice":         h.editCatalogPrice,
		"deleteCatalogPrice":         h.editCatalogPrice,
		"archiveCatalog":             h.archiveCatalog,
		"unarchiveCatalog":           h.unarchiveCatalog,
		"deleteCatalog":              h.deleteCatalog,
		"listSchedulingBookings":     h.schedulingBookings,
		"createSchedulingBooking":    h.schedulingBookings,
		"setSchedulingBookingStatus": h.setSchedulingBookingStatus,
		"moveSchedulingBooking":      h.moveSchedulingBooking,
		"schedulingBookingHistory":   h.schedulingBookingHistory,
	}, map[string]bool{
		"listCatalog": true, "createCatalog": true, "createCatalogPrice": true, "updateCatalog": true,
		"updateCatalogPrice": true, "deleteCatalogPrice": true, "archiveCatalog": true, "unarchiveCatalog": true,
		"deleteCatalog": true, "listSchedulingBookings": true, "createSchedulingBooking": true,
		"setSchedulingBookingStatus": true, "moveSchedulingBooking": true, "schedulingBookingHistory": true,
	})
}
