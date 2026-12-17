package workspacetools

import (
	"sort"
	"strings"
)

// UnrestrictedCatalogVersion pins the server-owned catalog of assistant
// modification actions. A stored workspace enablement or member grant from a
// different catalog version is stale and never authorizes an exception.
const UnrestrictedCatalogVersion = "2026-12-16.1"

const (
	ActivationApproved              = "approved"
	ActivationPendingSecurityReview = "pending_security_review"
)

// UnrestrictedAcceptance records one server-owned security-owner acceptance.
// The table is compiled into the server. No workspace API, owner payload, model
// output, or database row can add an entry.
type UnrestrictedAcceptance struct {
	Action              string
	CatalogVersion      string
	SecurityReviewRef   string
	RecoveryEvidenceRef string
	SecurityReviewedAt  string
}

// serverUnrestrictedAcceptances stays empty in this implementation. Real-user
// activation remains closed until the security owner accepts per-action
// deterministic security/recovery evidence and DCS-504 encrypted
// backup/restore/no-revival evidence. Record later acceptance only through a
// reviewed server code change that adds a pinned entry here.
var serverUnrestrictedAcceptances = []UnrestrictedAcceptance{}

// UnrestrictedActivation is the server-owned activation state of one catalog
// entry. Fixture approval exists only for deterministic tests and disposable
// synthetic browser stacks; production leaves it false.
type UnrestrictedActivation struct {
	Status              string `json:"status"`
	CatalogVersion      string `json:"catalogVersion"`
	SecurityReviewRef   string `json:"securityReviewRef,omitempty"`
	RecoveryEvidenceRef string `json:"recoveryEvidenceRef,omitempty"`
	SecurityReviewedAt  string `json:"securityReviewedAt,omitempty"`
}

// CatalogEntry is one server-owned assistant modification action with its
// classification, audit, recovery and activation metadata.
type CatalogEntry struct {
	Action                string                 `json:"action"`
	Title                 string                 `json:"title"`
	Description           string                 `json:"description"`
	RiskClass             string                 `json:"riskClass"`
	RiskCategory          string                 `json:"riskCategory,omitempty"`
	ClassificationVersion string                 `json:"classificationVersion"`
	Candidate             bool                   `json:"candidate"`
	AuditAction           string                 `json:"auditAction"`
	Recovery              string                 `json:"recovery"`
	Activation            UnrestrictedActivation `json:"activation"`
}

// UnrestrictedActivationFor resolves activation for one action and catalog
// version. A missing, partial, or mismatched acceptance fails closed as pending
// security review.
func UnrestrictedActivationFor(action, catalogVersion string, fixtureApproved bool) UnrestrictedActivation {
	for _, accepted := range serverUnrestrictedAcceptances {
		if accepted.Action != action || accepted.CatalogVersion != catalogVersion {
			continue
		}
		if strings.TrimSpace(accepted.SecurityReviewRef) == "" ||
			strings.TrimSpace(accepted.RecoveryEvidenceRef) == "" ||
			strings.TrimSpace(accepted.SecurityReviewedAt) == "" {
			continue
		}
		return UnrestrictedActivation{
			Status:              ActivationApproved,
			CatalogVersion:      catalogVersion,
			SecurityReviewRef:   accepted.SecurityReviewRef,
			RecoveryEvidenceRef: accepted.RecoveryEvidenceRef,
			SecurityReviewedAt:  accepted.SecurityReviewedAt,
		}
	}
	if fixtureApproved {
		return UnrestrictedActivation{
			Status:              ActivationApproved,
			CatalogVersion:      catalogVersion,
			SecurityReviewRef:   "fixture:dcs-496-security-review",
			RecoveryEvidenceRef: "fixture:dcs-504-recovery",
			SecurityReviewedAt:  "fixture",
		}
	}
	return UnrestrictedActivation{
		Status:         ActivationPendingSecurityReview,
		CatalogVersion: catalogVersion,
	}
}

// IsNonDelegable reports whether ADR 0030 forbids delegating an exception for
// this action. Credentials, access policy and security controls are
// permanently non-delegable in addition to the explicit boundary flag.
func (t Tool) IsNonDelegable() bool {
	if t.NonDelegable {
		return true
	}
	switch t.Classify().Category {
	case ActionCategoryCredentials, ActionCategoryAccessPolicy, ActionCategorySecurityControls:
		return true
	default:
		return false
	}
}

// ExceptionCatalogEligible reports whether a write tool has complete
// server-owned classification, audit and recovery metadata and is not an ADR
// 0030 non-delegable control. Incomplete or unclassified tools are excluded.
func (t Tool) ExceptionCatalogEligible() bool {
	if !t.Writable() {
		return false
	}
	if t.Classify().Class == ActionClassUnclassified {
		return false
	}
	if strings.TrimSpace(t.AuditAction) == "" || strings.TrimSpace(t.Recovery) == "" {
		return false
	}
	if t.IsNonDelegable() {
		return false
	}
	return true
}

// BuildUnrestrictedCatalog derives the server-owned versioned catalog from the
// registered tools. Only supported write tools with complete metadata appear;
// reads, non-delegable controls and incomplete actions are excluded.
func BuildUnrestrictedCatalog(tools []Tool, fixtureApproved bool) []CatalogEntry {
	entries := make([]CatalogEntry, 0, len(tools))
	seen := make(map[string]bool, len(tools))
	for _, tool := range tools {
		if seen[tool.Name] || !tool.ExceptionCatalogEligible() {
			continue
		}
		seen[tool.Name] = true
		classification := tool.Classify()
		entries = append(entries, CatalogEntry{
			Action:                tool.Name,
			Title:                 tool.Title,
			Description:           tool.Description,
			RiskClass:             classification.Class,
			RiskCategory:          classification.Category,
			ClassificationVersion: classification.Version,
			Candidate:             tool.ExceptionCandidate,
			AuditAction:           tool.AuditAction,
			Recovery:              tool.Recovery,
			Activation:            UnrestrictedActivationFor(tool.Name, UnrestrictedCatalogVersion, fixtureApproved),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Title == entries[j].Title {
			return entries[i].Action < entries[j].Action
		}
		return entries[i].Title < entries[j].Title
	})
	return entries
}
