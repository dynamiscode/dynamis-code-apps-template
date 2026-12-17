package clients

import "testing"

func TestAssistantUseCasesDeclareApprovalProposals(t *testing.T) {
	s := &Service{}
	descriptors, err := s.AssistantUseCases()
	if err != nil {
		t.Fatalf("AssistantUseCases() error = %v", err)
	}
	if len(descriptors) == 0 {
		t.Fatal("AssistantUseCases() returned no descriptors")
	}
	for _, descriptor := range descriptors {
		if descriptor.Risk != "write" {
			t.Fatalf("%s risk = %q, want write", descriptor.ID, descriptor.Risk)
		}
		if descriptor.Propose() == nil {
			t.Fatalf("%s has no Propose handler", descriptor.ID)
		}
		if len(descriptor.Permissions) == 0 {
			t.Fatalf("%s has no permissions", descriptor.ID)
		}
		if len(descriptor.InputSchema()) == 0 {
			t.Fatalf("%s has no input schema", descriptor.ID)
		}
	}
}
