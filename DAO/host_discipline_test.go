package dao

import "testing"

func TestHostPunishLevelPoints(t *testing.T) {
	cases := map[string]int{
		HostPunishLevelWarning: 0,
		HostPunishLevelMinor:   3,
		HostPunishLevelYellow:  6,
		HostPunishLevelRed:     12,
		"unknown":              0,
	}
	for level, want := range cases {
		if got := HostPunishLevelPoints(level); got != want {
			t.Fatalf("HostPunishLevelPoints(%q) = %d, want %d", level, got, want)
		}
	}
}

func TestEvaluateHostPunishmentGateYellow(t *testing.T) {
	gate := EvaluateHostPunishmentGate(HostPunishLevelYellow, HostTriggerKindDirect, false)
	if gate.NeedsHuman {
		t.Fatal("yellow card should not require human confirmation")
	}
	if gate.EffectiveStatus != HostPunishStatusActive {
		t.Fatalf("yellow status = %q, want active", gate.EffectiveStatus)
	}
	if gate.EffectivePoints != HostPointsYellow {
		t.Fatalf("yellow points = %d, want %d", gate.EffectivePoints, HostPointsYellow)
	}
}

func TestEvaluateHostPunishmentGateRedNeedsHuman(t *testing.T) {
	// 红牌未人工确认：待确认，不生效。
	gate := EvaluateHostPunishmentGate(HostPunishLevelRed, HostTriggerKindAccumulated, false)
	if !gate.NeedsHuman {
		t.Fatal("red card must require human confirmation")
	}
	if gate.EffectiveStatus != HostPunishStatusPendingConfirm {
		t.Fatalf("red unconfirmed status = %q, want pending_confirm", gate.EffectiveStatus)
	}

	// 红牌已人工确认：生效。
	confirmed := EvaluateHostPunishmentGate(HostPunishLevelRed, HostTriggerKindAccumulated, true)
	if confirmed.EffectiveStatus != HostPunishStatusActive {
		t.Fatalf("red confirmed status = %q, want active", confirmed.EffectiveStatus)
	}
	if confirmed.EffectivePoints != HostPointsRed {
		t.Fatalf("red points = %d, want %d", confirmed.EffectivePoints, HostPointsRed)
	}
}

func TestEvaluateHostPunishmentGateAccumulatedRedThreshold(t *testing.T) {
	// 累计满 12 分视同红牌，须人工确认。
	gate := EvaluateHostPunishmentGate(HostPunishLevelYellow, HostTriggerKindAccumulated, false)
	if gate.NeedsHuman {
		t.Fatal("yellow card itself should not require human confirmation")
	}
}

func TestHostRedThresholdConstant(t *testing.T) {
	if HostRedCardThreshold != 12 {
		t.Fatalf("red card threshold = %d, want 12", HostRedCardThreshold)
	}
}
