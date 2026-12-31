package util

import (
	"testing"
	"time"
)

func TestDisciplinePeriodStartAlignedToDay(t *testing.T) {
	loc := time.UTC
	reg := time.Date(2024, 3, 15, 10, 30, 0, 0, loc)
	now := time.Date(2024, 6, 1, 8, 0, 0, 0, loc)

	start := DisciplinePeriodStart(reg, now)
	want := time.Date(2024, 3, 15, 0, 0, 0, 0, loc)
	if !start.Equal(want) {
		t.Fatalf("period start = %v, want %v", start, want)
	}
}

func TestDisciplinePeriodStartRollsAfter365Days(t *testing.T) {
	loc := time.UTC
	reg := time.Date(2024, 1, 1, 12, 0, 0, 0, loc)

	// 第 365 天内部（2024-12-30）仍属首个周期。
	within := time.Date(2024, 12, 30, 23, 0, 0, 0, loc)
	if s := DisciplinePeriodStart(reg, within); !s.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, loc)) {
		t.Fatalf("within first period: start = %v", s)
	}

	// 基准日对齐到 2024-01-01 00:00，经过 365 个自然日（2024 是闰年，
	// 1/1 + 365 天 = 2024-12-31 00:00）即进入下一个周期。
	rolled := time.Date(2024, 12, 31, 0, 0, 0, 0, loc)
	if s := DisciplinePeriodStart(reg, rolled); !s.Equal(rolled) {
		t.Fatalf("at 365 days: start = %v, want %v", s, rolled)
	}
}

func TestDisciplinePeriodExpired(t *testing.T) {
	loc := time.UTC
	reg := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	prev := DisciplinePeriodStart(reg, time.Date(2024, 6, 1, 0, 0, 0, 0, loc))

	if DisciplinePeriodExpired(prev, reg, time.Date(2024, 7, 1, 0, 0, 0, 0, loc)) {
		t.Fatal("should not be expired within same period")
	}
	if !DisciplinePeriodExpired(prev, reg, time.Date(2025, 6, 1, 0, 0, 0, 0, loc)) {
		t.Fatal("should be expired after rolling into a new period")
	}
}

func TestDisciplinePeriodEnd(t *testing.T) {
	loc := time.UTC
	reg := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	now := time.Date(2024, 3, 1, 0, 0, 0, 0, loc)

	end := DisciplinePeriodEnd(reg, now)
	// 起点 2024-01-01，加 365 天。
	if !end.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, loc).AddDate(0, 0, 365)) {
		t.Fatalf("period end = %v", end)
	}
}
