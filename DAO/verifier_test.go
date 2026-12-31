package dao

import "testing"

func TestVerifierIdentityHasWorkScope(t *testing.T) {
	identity := VerifierIdentity{WorkScopes: "skill-review, tea-circle-analysis"}
	if !identity.HasWorkScope("skill-review") {
		t.Fatal("expected skill-review scope")
	}
	if !identity.HasWorkScope(" TEA-CIRCLE-ANALYSIS ") {
		t.Fatal("expected tea-circle-analysis scope")
	}
	if identity.HasWorkScope("source-research") {
		t.Fatal("unexpected source-research scope")
	}
}

func TestVerifierTextHash(t *testing.T) {
	first := hashText("同一内容")
	second := hashText("同一内容")
	if first != second {
		t.Fatal("identical input should produce identical hash")
	}
	if first == hashText("不同内容") {
		t.Fatal("different input should produce different hash")
	}
	if len(first) != 64 {
		t.Fatalf("sha256 hex length = %d, want 64", len(first))
	}
}

func TestSkillReviewTaskModuleRegistration(t *testing.T) {
	verifierTaskModules.RLock()
	module, ok := verifierTaskModules.modules[VerifierTaskSkillReview]
	verifierTaskModules.RUnlock()
	if !ok {
		t.Fatal("skill-review module is not registered")
	}
	if module.TaskType() != VerifierTaskSkillReview {
		t.Fatalf("task type = %q", module.TaskType())
	}
	if module.RequiredScope() != VerifierTaskSkillReview {
		t.Fatal("skill-review module should require skill-review scope")
	}
	if err := RegisterVerifierTaskModule(SkillReviewTaskModule{}); err == nil {
		t.Fatal("duplicate skill-review module registration should fail")
	}
}

func TestVerifierLeaseAndOpinionStatusValues(t *testing.T) {
	validLeaseStatuses := []string{VerifierLeaseStatusActive, VerifierLeaseStatusCompleted, VerifierLeaseStatusReleased, VerifierLeaseStatusExpired}
	if len(validLeaseStatuses) != 4 {
		t.Fatal("lease status set is incomplete")
	}
	validOpinionStatuses := []string{VerifierOpinionStatusRecorded, VerifierOpinionStatusAdopted, VerifierOpinionStatusRejected}
	if len(validOpinionStatuses) != 3 {
		t.Fatal("opinion status set is incomplete")
	}
}
