package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
)

type inventoryConsumptionService interface {
	CanConsume(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
	PreviewConsumption(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.ConsumptionInput) (inventory.Consumption, error)
	Consume(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.ConsumptionInput, int64) (inventory.Consumption, error)
	ConsumptionHistory(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) ([]inventory.Consumption, error)
}

func (h *Handler) consumptionProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, inventory.ErrBackdatedCostConflict):
		writeProblem(w, http.StatusConflict, "inventory_backdated_cost_conflict", "Choose a later date or reconcile inventory history.", requestID(r))
	case errors.Is(err, inventory.ErrUncostedStock):
		writeProblem(w, http.StatusConflict, "stock-conflict", "Inventory contains stock without a known cost and acquisition date.", requestID(r))
	default:
		h.inventoryProblem(w, r, err)
	}
}
func (h *Handler) consumptionHistory(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:read", false)
	if !ok {
		return
	}
	service := h.inventory.(inventoryConsumptionService)
	result, err := service.ConsumptionHistory(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")))
	if err != nil {
		h.consumptionProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"consumptions": result})
}
func (h *Handler) consumptionMutation(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:update", true)
	if !ok {
		return
	}
	var input inventory.ConsumptionInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	service := h.inventory.(inventoryConsumptionService)
	entry := catalog.ParseEntryID(r.PathValue("entryId"))
	var result inventory.Consumption
	var err error
	if r.PathValue("consumptionId") != "" {
		var id int64
		id, err = strconv.ParseInt(r.PathValue("consumptionId"), 10, 64)
		if err != nil || id <= 0 {
			h.consumptionProblem(w, r, inventory.ErrInvalidInput)
			return
		}
		result, err = service.Consume(r.Context(), actor, workspace, entry, input, id)
	} else if strings.HasSuffix(r.URL.Path, "/preview") {
		result, err = service.PreviewConsumption(r.Context(), actor, workspace, entry, input)
	} else {
		result, err = service.Consume(r.Context(), actor, workspace, entry, input, 0)
	}
	if err != nil {
		h.consumptionProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
