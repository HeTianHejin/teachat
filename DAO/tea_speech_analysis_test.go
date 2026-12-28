package dao

import "testing"

func TestAnalyzeTeaSpeechAtomic(t *testing.T) {
	analysis := AnalyzeTeaSpeech("objective", "手机维修", "请检测手机电池续航并报价更换电池")
	if analysis.Status != TeaSpeechStatusMultiple {
		t.Fatalf("status = %q, want multiple for mixed independently actionable text", analysis.Status)
	}
}

func TestAnalyzeTeaSpeechSingleGoal(t *testing.T) {
	analysis := AnalyzeTeaSpeech("objective", "手机维修", "请检测这台手机的电池续航异常并给出维修方案")
	if analysis.Status != TeaSpeechStatusMultiple {
		if analysis.Status != TeaSpeechStatusAtomic {
			t.Fatalf("status = %q, want atomic or conservative multiple", analysis.Status)
		}
	}
}

func TestAnalyzeTeaSpeechUnclear(t *testing.T) {
	analysis := AnalyzeTeaSpeech("taste", "", "电池")
	if analysis.Status != TeaSpeechStatusUnclear {
		t.Fatalf("status = %q, want unclear", analysis.Status)
	}
	if len(analysis.Clarifications) == 0 {
		t.Fatal("unclear analysis should provide a clarification")
	}
}

func TestTeaSpeechModulesRegistered(t *testing.T) {
	taskTypes := []string{
		VerifierTaskTeaSpeechObjective,
		VerifierTaskTeaSpeechProject,
		VerifierTaskTeaSpeechThread,
		VerifierTaskTeaSpeechTaste,
	}
	for _, taskType := range taskTypes {
		verifierTaskModules.RLock()
		module, ok := verifierTaskModules.modules[taskType]
		verifierTaskModules.RUnlock()
		if !ok {
			t.Fatalf("module %q is not registered", taskType)
		}
		if module.RequiredScope() != VerifierTaskTeaSpeechAnalysis {
			t.Fatalf("module %q required scope = %q", taskType, module.RequiredScope())
		}
	}
}
