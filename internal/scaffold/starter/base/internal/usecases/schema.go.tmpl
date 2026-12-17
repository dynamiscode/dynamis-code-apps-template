package usecases

import (
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
)

func (d *Descriptor) resolvedInputSchema() (*jsonschema.Resolved, error) {
	d.inputSchemaOnce.Do(func() {
		var schema jsonschema.Schema
		if err := json.Unmarshal(d.inputSchema, &schema); err != nil {
			d.inputSchemaErr = err
			return
		}
		d.inputResolved, d.inputSchemaErr = schema.Resolve(nil)
	})
	return d.inputResolved, d.inputSchemaErr
}

func (d *Descriptor) validateInput(raw json.RawMessage) error {
	resolved, err := d.resolvedInputSchema()
	if err != nil {
		return err
	}
	var instance any
	if err := json.Unmarshal(raw, &instance); err != nil {
		return fmt.Errorf("decode input: %w", err)
	}
	return resolved.Validate(instance)
}
