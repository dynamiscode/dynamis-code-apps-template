package replysources

import (
	"encoding/json"

	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type CatalogEntryID int64
type CatalogPriceID int64

func (value CatalogEntryID) MarshalJSON() ([]byte, error) {
	return json.Marshal(id.EncodeKey(id.TypeCatalogEntry, int64(value)))
}
func (value CatalogPriceID) MarshalJSON() ([]byte, error) {
	return json.Marshal(id.EncodeKey(id.TypeCatalogPrice, int64(value)))
}
