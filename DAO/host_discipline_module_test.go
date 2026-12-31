package dao

import "testing"

func TestHostDisciplineModuleRegistered(t *testing.T) {
	verifierTaskModules.RLock()
	_, ok := verifierTaskModules.modules[VerifierTaskHostDiscipline]
	verifierTaskModules.RUnlock()
	if !ok {
		t.Fatalf("host-discipline module not registered")
	}
}

func TestHostDisciplineModuleScope(t *testing.T) {
	var m HostDisciplineModule
	if m.TaskType() != VerifierTaskHostDiscipline {
		t.Fatalf("TaskType = %q", m.TaskType())
	}
	if m.RequiredScope() != HostDisciplineScope {
		t.Fatalf("RequiredScope = %q", m.RequiredScope())
	}
}
