package engagement

import "testing"

func TestAdditionalUseCasesRegisterReads(t *testing.T) {
	s := &Service{}
	descriptors, err := s.AdditionalUseCases()
	if err != nil {
		t.Fatalf("AdditionalUseCases() error = %v", err)
	}
	if len(descriptors) == 0 {
		t.Fatal("AdditionalUseCases() returned no descriptors")
	}
	for _, descriptor := range descriptors {
		if descriptor.Risk != "read" {
			t.Fatalf("%s risk = %q, want read", descriptor.ID, descriptor.Risk)
		}
		if len(descriptor.Permissions) == 0 {
			t.Fatalf("%s has no permissions", descriptor.ID)
		}
		if len(descriptor.InputSchema()) == 0 && descriptor.InputSchema() == nil {
			t.Fatalf("%s has no input schema", descriptor.ID)
		}
	}
}
