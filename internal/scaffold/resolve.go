package scaffold

import (
	"fmt"
	"strings"
)

type selection []CapabilityID

func resolve(requested []CapabilityID) (selection, error) {
	selected := make(map[CapabilityID]bool, len(requested))
	for _, id := range requested {
		if !knownCapability(id) {
			return nil, fmt.Errorf("unknown capability %q", id)
		}
		if selected[id] {
			return nil, fmt.Errorf("duplicate capability %q", id)
		}
		selected[id] = true
	}
	for _, definition := range capabilityCatalog {
		if definition.required && !selected[definition.id] {
			return nil, fmt.Errorf("required capability %q is missing", definition.id)
		}
		if !selected[definition.id] {
			continue
		}
		for _, dependency := range definition.requires {
			if !selected[dependency] {
				return nil, fmt.Errorf("capability %q requires %q", definition.id, dependency)
			}
		}
	}
	ordered := make(selection, 0, len(selected))
	for _, definition := range capabilityCatalog {
		if selected[definition.id] {
			ordered = append(ordered, definition.id)
		}
	}
	return ordered, nil
}

func supportedSelections() []selection {
	optional := make([]CapabilityID, 0, len(capabilityCatalog)-2)
	for _, definition := range capabilityCatalog {
		if !definition.required {
			optional = append(optional, definition.id)
		}
	}
	selections := make([]selection, 0, 1<<len(optional))
	for mask := 0; mask < 1<<len(optional); mask++ {
		requested := []CapabilityID{CapabilityCore, CapabilityIdentity}
		for index, id := range optional {
			if mask&(1<<index) != 0 {
				requested = append(requested, id)
			}
		}
		if resolved, err := resolve(requested); err == nil {
			selections = append(selections, resolved)
		}
	}
	return selections
}

func (s selection) String() string {
	values := make([]string, len(s))
	for i, id := range s {
		values[i] = string(id)
	}
	return strings.Join(values, ",")
}
