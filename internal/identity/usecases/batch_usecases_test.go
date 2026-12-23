package identityusecases

import (
	"testing"

	ident "example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestIdentityBatchUseCasesRegister(t *testing.T) {
	parents, err := UseCases(&ident.Service{})
	if err != nil {
		t.Fatal(err)
	}
	batches, err := BatchUseCases(parents)
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range append(parents, batches...) {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"workspace_invitation_bulk_create", "workspace_invitation_bulk_resend",
		"workspace_invitation_bulk_revoke", "workspace_member_token_bulk_create",
		"workspace_member_token_bulk_update", "workspace_member_token_bulk_revoke",
		"workspace_token_bulk_create", "workspace_token_bulk_update",
		"workspace_token_bulk_revoke", "provisioning_credential_bulk_create",
		"provisioning_credential_bulk_revoke", "scim_token_bulk_create",
		"scim_token_bulk_revoke",
	} {
		descriptor, ok := registry.Get(id)
		if !ok {
			t.Fatalf("missing batch %q", id)
		}
		parent, _ := registry.Get(descriptor.Batch.Action)
		if parent == nil || descriptor.Risk != parent.Risk || descriptor.Classification != parent.Classification {
			t.Fatalf("batch %q does not inherit parent metadata", id)
		}
	}
}
