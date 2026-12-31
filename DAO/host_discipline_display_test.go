package dao

import (
	"context"
	"testing"
)

func TestGetHostDisciplineDisplayFallback(t *testing.T) {
	// 无 DB / 无处置记录时应回退为原文、无角标、未冻结。
	if DB != nil {
		t.Skip("DB 已初始化，跳过纯回退测试")
	}
	d := GetHostDisciplineDisplay(context.Background(), "thread", "", "原文内容")
	if d.IsFrozen || d.IsMasked {
		t.Fatalf("expected no discipline state, got %+v", d)
	}
	if d.DisplayBody != "原文内容" {
		t.Fatalf("DisplayBody = %q, want 原文内容", d.DisplayBody)
	}
	if d.PunishBadge != "none" {
		t.Fatalf("PunishBadge = %q, want none", d.PunishBadge)
	}
}

func TestLatestPunishBadgeNoDB(t *testing.T) {
	if DB != nil {
		t.Skip("DB 已初始化，跳过")
	}
	if got := latestPunishBadge(context.Background(), "any-uuid"); got != "none" {
		t.Fatalf("latestPunishBadge = %q, want none", got)
	}
}
