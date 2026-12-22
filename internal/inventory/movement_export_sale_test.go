package inventory

import "testing"

func TestPurchaseAllocationRequiresExportedLot(t *testing.T) {
	a := allocationExport{EntryID: 7, MovementID: 9, SourceMovementID: 11, LotSource: "purchase", LotID: 4, Quantity: 1, UnitCostMinor: 125, Currency: "USD", EffectiveOn: "2020-02-01", RecordedOrder: 8}
	purchase := purchaseExport{ID: 4, EntryID: 7, MovementID: 11, Quantity: 2, UnitCostMinor: 125, Currency: "USD", EffectiveOn: "2020-01-01"}
	lot := purchaseLotExport{PurchaseID: 4, EntryID: 7, Quantity: 2, UnitCostMinor: 125, Currency: "USD", EffectiveOn: "2020-01-01", RecordedOrder: 8}
	sections := map[string]any{"inventoryPurchases": []purchaseExport{purchase}}
	if exportedAllocationLot(sections, a) {
		t.Fatal("missing lot was accepted")
	}
	sections["inventoryPurchaseLots"] = []purchaseLotExport{lot}
	if !exportedAllocationLot(sections, a) {
		t.Fatal("matching purchase lot was rejected")
	}
	lot.RecordedOrder++
	sections["inventoryPurchaseLots"] = []purchaseLotExport{lot}
	if exportedAllocationLot(sections, a) {
		t.Fatal("mismatched lot was accepted")
	}
}
