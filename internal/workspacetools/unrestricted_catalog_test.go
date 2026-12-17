package workspacetools

import (
	"context"
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func catalogTestWrite(name string, classification ActionClassification, configure func(*Tool)) Tool {
	tool := Tool{
		Name: name, Title: name, Description: name,
		Permission: identity.WorkspaceRead, Risk: RiskWrite, Classification: classification,
		AuditAction: "audit." + name, Recovery: "restore backup",
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{},"required":[]}`),
		Execute: func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (Result, error) {
			return Result{}, nil
		},
		Propose: func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (Proposal, error) {
			return Proposal{}, nil
		},
	}
	if configure != nil {
		configure(&tool)
	}
	return tool
}

func TestUnrestrictedCatalogExcludesReadsControlsAndIncompleteMetadata(t *testing.T) {
	tools := []Tool{
		{Name: "clients_list_v1", Title: "List", Risk: RiskRead, Schema: json.RawMessage(`{"type":"object"}`)},
		catalogTestWrite("clients_update_v1", OrdinaryAction(), nil),
		catalogTestWrite("clients_delete_v1", HighRiskAction(ActionCategoryDestructive), func(tool *Tool) {
			tool.ExceptionCandidate = true
		}),
		catalogTestWrite("credentials_rotate_v1", HighRiskAction(ActionCategoryCredentials), nil),
		catalogTestWrite("policy_change_v1", HighRiskAction(ActionCategoryAccessPolicy), func(tool *Tool) {
			tool.NonDelegable = true
		}),
		catalogTestWrite("missing_audit_v1", HighRiskAction(ActionCategoryDestructive), func(tool *Tool) {
			tool.AuditAction = ""
		}),
		catalogTestWrite("missing_recovery_v1", HighRiskAction(ActionCategoryDestructive), func(tool *Tool) {
			tool.Recovery = " "
		}),
		catalogTestWrite("stale_class_v1", ActionClassification{Class: ActionClassOrdinary, Version: "old"}, nil),
	}
	entries := BuildUnrestrictedCatalog(tools, false)
	seen := map[string]bool{}
	for _, entry := range entries {
		seen[entry.Action] = true
		if entry.Activation.Status != ActivationPendingSecurityReview {
			t.Fatalf("production activation for %s = %q, want pending", entry.Action, entry.Activation.Status)
		}
		if entry.AuditAction == "" || entry.Recovery == "" || entry.ClassificationVersion != ActionCatalogVersion {
			t.Fatalf("entry metadata incomplete: %+v", entry)
		}
	}
	for _, excluded := range []string{"clients_list_v1", "credentials_rotate_v1", "policy_change_v1", "missing_audit_v1", "missing_recovery_v1", "stale_class_v1"} {
		if seen[excluded] {
			t.Fatalf("catalog included excluded action %s", excluded)
		}
	}
	for _, included := range []string{"clients_update_v1", "clients_delete_v1"} {
		if !seen[included] {
			t.Fatalf("catalog missing eligible action %s", included)
		}
	}
}

func TestUnrestrictedActivationRequiresCompleteServerAcceptance(t *testing.T) {
	action := "clients_delete_v1"
	original := serverUnrestrictedAcceptances
	t.Cleanup(func() { serverUnrestrictedAcceptances = original })

	serverUnrestrictedAcceptances = []UnrestrictedAcceptance{{
		Action: action, CatalogVersion: UnrestrictedCatalogVersion,
		SecurityReviewRef: "security-review-1", RecoveryEvidenceRef: "",
		SecurityReviewedAt: "2026-12-16",
	}}
	if activation := UnrestrictedActivationFor(action, UnrestrictedCatalogVersion, false); activation.Status != ActivationPendingSecurityReview {
		t.Fatalf("partial acceptance activation = %+v, want pending", activation)
	}
	if activation := UnrestrictedActivationFor(action, "old-version", false); activation.Status != ActivationPendingSecurityReview {
		t.Fatalf("stale version acceptance activation = %+v, want pending", activation)
	}
	serverUnrestrictedAcceptances = []UnrestrictedAcceptance{{
		Action: action, CatalogVersion: UnrestrictedCatalogVersion,
		SecurityReviewRef: "security-review-1", RecoveryEvidenceRef: "dcs-504-evidence-1",
		SecurityReviewedAt: "2026-12-16",
	}}
	activation := UnrestrictedActivationFor(action, UnrestrictedCatalogVersion, false)
	if activation.Status != ActivationApproved || activation.SecurityReviewRef != "security-review-1" || activation.RecoveryEvidenceRef != "dcs-504-evidence-1" {
		t.Fatalf("complete acceptance activation = %+v", activation)
	}
	if activation := UnrestrictedActivationFor("other_action", UnrestrictedCatalogVersion, false); activation.Status != ActivationPendingSecurityReview {
		t.Fatalf("unaccepted action activation = %+v, want pending", activation)
	}
	if activation := UnrestrictedActivationFor(action, UnrestrictedCatalogVersion, true); activation.Status != ActivationApproved {
		t.Fatalf("fixture activation = %+v", activation)
	}
}
