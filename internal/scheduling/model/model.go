package schedulingmodel

import (
	"encoding/json"
	"errors"

	"example.com/dynamis-code/apps-template/internal/platform/id"
)

var ErrInvalidInput = errors.New("invalid scheduling resource")
var ErrNotFound = errors.New("scheduling resource not found")

type ResourceID int64

func (v ResourceID) String() string               { return id.EncodeKey(id.TypeSchedulingResource, int64(v)) }
func (v ResourceID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseResourceID(value string) ResourceID {
	key, _ := id.DecodeKey(id.TypeSchedulingResource, value)
	return ResourceID(key)
}
