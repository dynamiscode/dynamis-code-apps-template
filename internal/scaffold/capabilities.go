package scaffold

type CapabilityID string

const (
	CapabilityCore           CapabilityID = "Core"
	CapabilityIdentity       CapabilityID = "Identity"
	CapabilityAgent          CapabilityID = "Agent"
	CapabilityFiles          CapabilityID = "Files"
	CapabilityClients        CapabilityID = "Clients"
	CapabilityCustomerGrants CapabilityID = "CustomerGrants"
	CapabilityCatalog        CapabilityID = "Catalog"
	CapabilityGroupSessions  CapabilityID = "GroupSessions"
	CapabilityTransactions   CapabilityID = "Transactions"
	CapabilityOnboarding     CapabilityID = "Onboarding"
	CapabilityFinance        CapabilityID = "Finance"
	CapabilityInventory      CapabilityID = "Inventory"
	CapabilityAI             CapabilityID = "AI"
)

type capabilityDefinition struct {
	id        CapabilityID
	required  bool
	requires  []CapabilityID
	assetTree string
}

type capabilityComposition struct {
	requires  []CapabilityID
	assetTree string
}

var capabilityCatalog = []capabilityDefinition{
	{id: CapabilityCore, required: true},
	{id: CapabilityIdentity, required: true},
	{id: CapabilityAgent, requires: []CapabilityID{CapabilityIdentity}, assetTree: "starter/capabilities/agent/app"},
	{id: CapabilityFiles, requires: []CapabilityID{CapabilityIdentity}, assetTree: "starter/capabilities/files/app"},
	{id: CapabilityClients, requires: []CapabilityID{CapabilityIdentity, CapabilityAgent}, assetTree: "starter/capabilities/clients/app"},
	{id: CapabilityCustomerGrants, requires: []CapabilityID{CapabilityClients}, assetTree: "starter/capabilities/customer-grants/app"},
	{id: CapabilityCatalog, requires: []CapabilityID{CapabilityIdentity}, assetTree: "starter/capabilities/catalog/app"},
	{id: CapabilityGroupSessions, requires: []CapabilityID{CapabilityClients, CapabilityCatalog}, assetTree: "starter/capabilities/group-sessions/app"},
	{id: CapabilityTransactions, requires: []CapabilityID{CapabilityIdentity, CapabilityClients}, assetTree: "starter/capabilities/transactions/app"},
	{id: CapabilityOnboarding, requires: []CapabilityID{CapabilityClients}, assetTree: "starter/capabilities/onboarding/app"},
	{id: CapabilityFinance, requires: []CapabilityID{CapabilityTransactions}, assetTree: "starter/capabilities/finance/app"},
	{id: CapabilityInventory, requires: []CapabilityID{CapabilityCatalog, CapabilityFinance}, assetTree: "starter/capabilities/inventory/app"},
	{id: CapabilityAI, requires: []CapabilityID{CapabilityIdentity}, assetTree: "starter/capabilities/ai/app"},
}

var capabilityCompositions = []capabilityComposition{
	{
		requires:  []CapabilityID{CapabilityCustomerGrants, CapabilityGroupSessions},
		assetTree: "starter/compositions/customer-grants-group-sessions/app",
	},
	{
		requires:  []CapabilityID{CapabilityOnboarding, CapabilityTransactions},
		assetTree: "starter/compositions/onboarding-transactions/app",
	},
	{
		requires:  []CapabilityID{CapabilityClients, CapabilityFiles},
		assetTree: "starter/compositions/clients-files/app",
	},
	{
		requires:  []CapabilityID{CapabilityClients, CapabilityCatalog},
		assetTree: "starter/compositions/clients-catalog/app",
	},
	{
		requires:  []CapabilityID{CapabilityAgent, CapabilityClients},
		assetTree: "starter/compositions/agent-clients/app",
	},
	{
		requires:  []CapabilityID{CapabilityAgent, CapabilityTransactions},
		assetTree: "starter/compositions/agent-transactions/app",
	},
}

func knownCapability(id CapabilityID) bool {
	for _, definition := range capabilityCatalog {
		if definition.id == id {
			return true
		}
	}
	return false
}

func capabilityTreeFor(id CapabilityID) string {
	for _, definition := range capabilityCatalog {
		if definition.id == id {
			return definition.assetTree
		}
	}
	return ""
}

func selectionIncludes(selected selection, required []CapabilityID) bool {
	for _, id := range required {
		found := false
		for _, selectedID := range selected {
			if selectedID == id {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
