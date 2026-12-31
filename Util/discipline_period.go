package util

import "time"

// DisciplinePeriodDays 为积分周期长度（天）。
const DisciplinePeriodDays = 365

// DisciplinePeriodStart 计算用户当前积分周期的起点。
// 规则：以用户注册时间为起点，按日对齐（注册当日 00:00 起始），周期长度 365 天，
// 到期后从新的周期起点开始下一周期。
//
// 返回当前周期的起始时刻（已按日对齐）。
func DisciplinePeriodStart(registeredAt time.Time, now time.Time) time.Time {
	if registeredAt.IsZero() {
		registeredAt = now
	}

	// 对齐到注册当日的 00:00（保留原时区）。
	base := time.Date(
		registeredAt.Year(), registeredAt.Month(), registeredAt.Day(),
		0, 0, 0, 0, registeredAt.Location(),
	)

	// 计算从对齐起点到 now 经过了多少天。
	if now.Before(base) {
		// 异常情况（未来时间点）按起点处理，避免负数周期。
		return base
	}

	// 使用日历天差；用 UTC 日期计算避免夏令时导致的 23/25 小时偏移。
	days := calendarDaysBetween(base, now)
	if days <= 0 {
		return base
	}

	periods := days / DisciplinePeriodDays
	// 用 AddDate 按自然日推进，保持“按日对齐”不被夏令时破坏。
	return base.AddDate(0, 0, periods*DisciplinePeriodDays)
}

// DisciplinePeriodEnd 返回当前积分周期的结束时刻（不含），即下一个周期起点。
func DisciplinePeriodEnd(registeredAt time.Time, now time.Time) time.Time {
	start := DisciplinePeriodStart(registeredAt, now)
	return start.AddDate(0, 0, DisciplinePeriodDays)
}

// DisciplinePeriodExpired 判断当前时间是否已进入新的积分周期（即原周期已满 365 天）。
// before/after 为两次调用之间；当周期起点不一致时视为已过期（需要清零/重置）。
func DisciplinePeriodExpired(previousStart time.Time, registeredAt time.Time, now time.Time) bool {
	if previousStart.IsZero() {
		return false
	}
	current := DisciplinePeriodStart(registeredAt, now)
	return !current.Equal(previousStart)
}

// calendarDaysBetween 计算从 from 到 to 经过的自然日数（按 UTC 日对齐）。
// from 与 to 均视为“当日 00:00 已对齐”的时刻；这里仅比较日期差。
func calendarDaysBetween(from time.Time, to time.Time) int {
	f := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	t := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(t.Sub(f).Hours() / 24)
}
