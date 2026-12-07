package managementinput

import "example.com/dynamis-code/apps-template/internal/identity"

type Right struct {
	Exercise *bool `json:"exercise"`
	Delegate *bool `json:"delegate"`
}

type Grants struct {
	Limits      *Right `json:"limits"`
	Features    *Right `json:"features"`
	Connections *Right `json:"connections"`
}

type Limit struct {
	Action identity.PresetAction `json:"action"`
	Value  *int64                `json:"value,omitempty"`
}

type Controls struct {
	PresetID      string                           `json:"preset_id,omitempty"`
	Grants        *Grants                          `json:"grants,omitempty"`
	Descendants   *Limit                           `json:"descendants,omitempty"`
	Memberships   *Limit                           `json:"memberships,omitempty"`
	Clients       *Limit                           `json:"clients,omitempty"`
	RetainedBytes *Limit                           `json:"retainedBytes,omitempty"`
	Features      map[string]identity.PresetAction `json:"features,omitempty"`
	Connection    identity.PresetAction            `json:"connection,omitempty"`
}

func (c Controls) Snapshot() (identity.ManagementPresetControls, bool) {
	out := identity.ManagementPresetControls{PresetID: c.PresetID, Features: c.Features, Connection: c.Connection}
	if c.Grants != nil {
		g := c.Grants
		if g.Limits == nil || g.Features == nil || g.Connections == nil || g.Limits.Exercise == nil || g.Limits.Delegate == nil || g.Features.Exercise == nil || g.Features.Delegate == nil || g.Connections.Exercise == nil || g.Connections.Delegate == nil {
			return out, false
		}
		out.Grants = &identity.ManagementGrants{
			Limits:      identity.ManagementRight{Exercise: *g.Limits.Exercise, Delegate: *g.Limits.Delegate},
			Features:    identity.ManagementRight{Exercise: *g.Features.Exercise, Delegate: *g.Features.Delegate},
			Connections: identity.ManagementRight{Exercise: *g.Connections.Exercise, Delegate: *g.Connections.Delegate},
		}
	}
	for _, pair := range []struct {
		input  *Limit
		output **identity.PresetLimit
	}{
		{c.Descendants, &out.Descendants}, {c.Memberships, &out.Memberships}, {c.Clients, &out.Clients}, {c.RetainedBytes, &out.RetainedBytes},
	} {
		if pair.input == nil {
			continue
		}
		if pair.input.Action == identity.PresetSet && pair.input.Value == nil {
			return out, false
		}
		limit := &identity.PresetLimit{Action: pair.input.Action}
		if pair.input.Value != nil {
			limit.Value = *pair.input.Value
		}
		*pair.output = limit
	}
	return out, true
}
