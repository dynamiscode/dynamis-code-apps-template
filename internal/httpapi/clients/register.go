package clients

import (
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/api"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/intake"
)

type Services struct {
	Clients    *appclients.Service
	Engagement *engagement.Service
	Intake     *intake.Service
}

type handler struct {
	httpapi.Core
	clients    *appclients.Service
	engagement *engagement.Service
	intake     *intake.Service
}

func Register(router *httpapi.Router, services Services) error {
	if router == nil || services.Clients == nil || services.Engagement == nil || services.Intake == nil {
		return fmt.Errorf("register Clients HTTP: router and Clients services are required")
	}
	spec, err := api.Compose("clients")
	if err != nil {
		return err
	}
	h := &handler{Core: router.Core(), clients: services.Clients, engagement: services.Engagement, intake: services.Intake}
	excluded := map[string]bool{}
	for _, operation := range []string{
		"discoverPublicIntake", "submitPublicIntake",
		"listClientFields", "createClientField", "deleteClientField", "archiveClientField",
		"listClientFieldOptions", "createClientFieldOption", "deleteClientFieldOption", "restoreClientField",
		"listClients", "createClient", "getClient", "updateClient", "deleteClient", "archiveClient",
		"listClientTimeline", "addClientTimelineEntry", "unarchiveClient", "listClientValues",
		"setClientValue", "clearClientValue",
		"getEngagementLabel", "setEngagementLabel", "listEngagementStages", "createEngagementStage",
		"reorderEngagementStages", "archiveEngagementStage", "stageEngagementCount", "createEngagement",
		"listDueEngagements", "getEngagement", "setEngagementAgreement", "setEngagementAssignee",
		"setEngagementName", "setEngagementNextAction", "setEngagementQuote", "moveEngagement",
	} {
		excluded[operation] = true
	}
	return router.RegisterExcept(spec, map[string]http.HandlerFunc{
		"listClientFields": h.listClientFields, "createClientField": h.createClientField,
		"deleteClientField": h.deleteClientField, "archiveClientField": h.archiveClientField,
		"listClientFieldOptions": h.listClientFieldOptions, "createClientFieldOption": h.createClientFieldOption,
		"deleteClientFieldOption": h.deleteClientFieldOption, "restoreClientField": h.restoreClientField,
		"listClients": h.listClients, "createClient": h.createClient, "getClient": h.getClient,
		"updateClient": h.updateClient, "deleteClient": h.deleteClient, "archiveClient": h.archiveClient,
		"listClientTimeline": h.listClientTimeline, "addClientTimelineEntry": h.addClientTimelineEntry,
		"unarchiveClient":  h.unarchiveClient,
		"listClientValues": h.listClientValues, "setClientValue": h.setClientValue, "clearClientValue": h.clearClientValue,
		"getEngagementLabel": h.getEngagementLabel, "setEngagementLabel": h.setEngagementLabel,
		"listEngagementStages": h.listEngagementStages, "createEngagementStage": h.createEngagementStage,
		"reorderEngagementStages": h.reorderEngagementStages, "archiveEngagementStage": h.archiveEngagementStage,
		"stageEngagementCount": h.stageEngagementCount, "createEngagement": h.createEngagement,
		"listDueEngagements": h.listDueEngagements, "getEngagement": h.getEngagement,
		"setEngagementAgreement": h.setEngagementAgreement, "setEngagementAssignee": h.setEngagementAssignee,
		"setEngagementName": h.setEngagementName, "setEngagementNextAction": h.setEngagementNextAction,
		"setEngagementQuote": h.setEngagementQuote, "moveEngagement": h.moveEngagement,
	}, excluded)
}
