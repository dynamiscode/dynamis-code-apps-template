package scaffold

import "strings"

type CapabilityID string

const (
	CapabilityCore         CapabilityID = "Core"
	CapabilityIdentity     CapabilityID = "Identity"
	CapabilityAgent        CapabilityID = "Agent"
	CapabilityFiles        CapabilityID = "Files"
	CapabilityClients      CapabilityID = "Clients"
	CapabilityCatalog      CapabilityID = "Catalog"
	CapabilityTransactions CapabilityID = "Transactions"
)

type starterAsset struct {
	source string
	target string
}

type capabilityDefinition struct {
	id       CapabilityID
	required bool
	requires []CapabilityID
	assets   []starterAsset
}

var capabilityCatalog = []capabilityDefinition{
	{id: CapabilityCore, required: true, assets: capabilityAssetsFor(CapabilityCore)},
	{id: CapabilityIdentity, required: true, assets: capabilityAssetsFor(CapabilityIdentity)},
	{id: CapabilityAgent, requires: []CapabilityID{CapabilityIdentity}, assets: capabilityAssetsFor(CapabilityAgent)},
	{id: CapabilityFiles, requires: []CapabilityID{CapabilityIdentity}, assets: capabilityAssetsFor(CapabilityFiles)},
	{id: CapabilityClients, requires: []CapabilityID{CapabilityIdentity, CapabilityAgent}, assets: capabilityAssetsFor(CapabilityClients)},
	{id: CapabilityCatalog, requires: []CapabilityID{CapabilityIdentity}, assets: capabilityAssetsFor(CapabilityCatalog)},
	{id: CapabilityTransactions, requires: []CapabilityID{CapabilityIdentity, CapabilityClients}, assets: capabilityAssetsFor(CapabilityTransactions)},
}

func knownCapability(id CapabilityID) bool {
	for _, definition := range capabilityCatalog {
		if definition.id == id {
			return true
		}
	}
	return false
}

func capabilityAssetsFor(id CapabilityID) []starterAsset {
	name := strings.ToLower(string(id))
	base := "starter/capabilities/" + name + "/"
	output := "capabilities/" + name + "/"
	return []starterAsset{
		{source: base + "capability.go.tmpl", target: "internal/capabilities/" + name + "/capability.go"},
		{source: base + "routes.json", target: output + "routes.json"},
		{source: base + "schema.json", target: output + "schema.json"},
		{source: base + "config.json", target: output + "config.json"},
	}
}
