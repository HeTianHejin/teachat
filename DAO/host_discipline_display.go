package dao

import (
	"context"
	"strings"
)

// HostDisciplineDisplay 是某个茶语对象的展示层处置状态。
// 供模板渲染使用：是否冻结、是否打码、展示正文、处罚角标。
type HostDisciplineDisplay struct {
	IsFrozen    bool
	IsMasked    bool
	DisplayBody string
	PunishBadge string // none / yellow / red
}

// GetHostDisciplineDisplay 根据 subjectType/subjectUuid 解析展示层处置状态。
//
// 展示原则（HOST_PUNISHMENT_MASKING_SPEC）：
//   - 冻结：展示不可继续讨论，但正文仍可见（已打码则展示打码结果）；
//   - 打码：展示层用打码结果替换原文，原文不对外返回；
//   - 角标：依据该对象最近一次生效处罚的等级（黄牌/红牌）显示。
//
// 该函数尽量容错：任何子查询失败都不阻断页面渲染，回退为“无处置”状态。
func GetHostDisciplineDisplay(ctx context.Context, subjectType, subjectUuid, originalBody string) HostDisciplineDisplay {
	result := HostDisciplineDisplay{
		DisplayBody: originalBody,
		PunishBadge: "none",
	}
	if DB == nil || strings.TrimSpace(subjectUuid) == "" {
		return result
	}

	// 冻结状态
	if frozen, err := IsHostSubjectFrozen(ctx, subjectType, subjectUuid); err == nil {
		result.IsFrozen = frozen
	}

	// 打码展示
	if mask, err := GetActiveHostMask(ctx, subjectType, subjectUuid); err == nil && mask != nil {
		result.IsMasked = true
		result.DisplayBody = mask.MaskedText
	}

	// 最近一次处罚角标
	result.PunishBadge = latestPunishBadge(ctx, subjectUuid)

	return result
}

// latestPunishBadge 返回该对象最近一次生效处罚的角标等级。
func latestPunishBadge(ctx context.Context, subjectUuid string) string {
	if DB == nil {
		return "none"
	}
	var level string
	err := DB.QueryRowContext(ctx, `
		SELECT level FROM host_punishments
		WHERE subject_uuid = $1 AND status = $2
		ORDER BY created_at DESC LIMIT 1
	`, subjectUuid, HostPunishStatusActive).Scan(&level)
	if err != nil {
		return "none"
	}
	switch level {
	case HostPunishLevelRed:
		return "red"
	case HostPunishLevelYellow:
		return "yellow"
	default:
		return "none"
	}
}
