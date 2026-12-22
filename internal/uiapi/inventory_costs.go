package uiapi

import (
	"context"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
)

type inventoryCostService interface {
	GetCostLots(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) (inventory.CostLots, error)
	RecordCostLot(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.CostLotInput) (inventory.CostLot, error)
	CorrectCostLot(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, int64, inventory.CostLotCorrectionInput) (inventory.CostLot, error)
}

type inventoryCostLotJSON struct {
	inventory.CostLot
	EvidenceFileID string `json:"evidenceFileId"`
}

func inventoryCostLotView(lot inventory.CostLot) inventoryCostLotJSON {
	return inventoryCostLotJSON{CostLot: lot, EvidenceFileID: files.FileID(lot.EvidenceFileID).String()}
}

func (h *Handler) costEvidenceID(w http.ResponseWriter, r *http.Request, value string) (int64, bool) {
	if value == "" {
		return 0, true
	}
	id, err := files.ParseFileID(value)
	if err != nil {
		h.inventoryProblem(w, r, identity.ErrNotFound)
		return 0, false
	}
	return int64(id), true
}

func (h *Handler) inventoryCostLots(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:read", false)
	if !ok {
		return
	}
	lots, err := h.inventory.(inventoryCostService).GetCostLots(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")))
	if err != nil {
		h.inventoryProblem(w, r, err)
		return
	}
	views := make([]inventoryCostLotJSON, 0, len(lots.Lots))
	for _, lot := range lots.Lots {
		views = append(views, inventoryCostLotView(lot))
	}
	type costCurrencyJSON struct {
		Code     string `json:"code"`
		Decimals int    `json:"decimals"`
	}
	currencies := make([]costCurrencyJSON, 0, len(lots.Currencies))
	for _, configured := range lots.Currencies {
		currencies = append(currencies, costCurrencyJSON{Code: configured.Code, Decimals: configured.Decimals})
	}
	writeJSON(w, http.StatusOK, struct {
		UncostedQuantity int64                  `json:"uncostedQuantity"`
		Stock            inventory.Stock        `json:"stock"`
		Lots             []inventoryCostLotJSON `json:"lots"`
		Sources          []inventory.CostSource `json:"sources"`
		Currencies       []costCurrencyJSON     `json:"currencies"`
	}{lots.UncostedQuantity, lots.Stock, views, lots.Sources, currencies})
}

func (h *Handler) recordInventoryCostLot(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:update", true)
	if !ok {
		return
	}
	var body struct {
		inventory.CostLotInput
		EvidenceFileID string `json:"evidenceFileId"`
	}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	id, ok := h.costEvidenceID(w, r, body.EvidenceFileID)
	if !ok {
		return
	}
	body.CostLotInput.EvidenceFileID = id
	lot, err := h.inventory.(inventoryCostService).RecordCostLot(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), body.CostLotInput)
	if err != nil {
		h.inventoryProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inventoryCostLotView(lot))
}

func (h *Handler) correctInventoryCostLot(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:update", true)
	if !ok {
		return
	}
	lotID, err := strconv.ParseInt(r.PathValue("lotId"), 10, 64)
	if err != nil || lotID <= 0 {
		h.inventoryProblem(w, r, inventory.ErrInvalidInput)
		return
	}
	var body struct {
		inventory.CostLotCorrectionInput
		EvidenceFileID string `json:"evidenceFileId"`
	}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	id, ok := h.costEvidenceID(w, r, body.EvidenceFileID)
	if !ok {
		return
	}
	body.CostLotCorrectionInput.EvidenceFileID = id
	lot, err := h.inventory.(inventoryCostService).CorrectCostLot(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), lotID, body.CostLotCorrectionInput)
	if err != nil {
		h.inventoryProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inventoryCostLotView(lot))
}
