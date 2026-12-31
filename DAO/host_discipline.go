package dao

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	util "teachat/Util"
)

// 主持人处罚与打码（HOST_PUNISHMENT_MASKING_SPEC）数据访问层。
// 规范见 GUIDE-FEATURES/HOST_PUNISHMENT_MASKING_SPEC.md。

// 违规等级
const (
	HostPunishLevelWarning = "warning" // 口头警告 0 分
	HostPunishLevelMinor   = "minor"   // 轻度违规 3 分
	HostPunishLevelYellow  = "yellow"  // 黄牌 6 分
	HostPunishLevelRed     = "red"     // 红牌 12 分
)

// 扣分分值
const (
	HostPointsWarning = 0
	HostPointsMinor   = 3
	HostPointsYellow  = 6
	HostPointsRed     = 12

	HostRedCardThreshold = 12 // 累计满 12 分红牌
)

// 触发方式
const (
	HostTriggerKindDirect      = "direct"      // 单条直接触发（特别严重）
	HostTriggerKindAccumulated = "accumulated" // 分值累计触发
)

// 处罚状态
const (
	HostPunishStatusActive         = "active"
	HostPunishStatusRevoked        = "revoked"
	HostPunishStatusPendingConfirm = "pending_confirm" // 红牌待人工确认
)

// 冻结状态
const (
	HostFreezeStatusActive   = "active"
	HostFreezeStatusReleased = "released"
)

// 打码状态
const (
	HostMaskStatusActive  = "active"
	HostMaskStatusRevoked = "revoked"
)

// 申诉类型与状态
const (
	HostAppealKindPunishment = "punishment"
	HostAppealKindMask       = "mask"
	HostAppealKindFreeze     = "freeze"

	HostAppealStatusPending  = "pending"
	HostAppealStatusAccepted = "accepted"
	HostAppealStatusRejected = "rejected"
)

// 金额无；此处是规范里的固定打码比例
const HostDefaultMaskRatio = 0.60

// HostPunishLevelPoints 返回违规等级对应的扣分分值。
func HostPunishLevelPoints(level string) int {
	switch level {
	case HostPunishLevelWarning:
		return HostPointsWarning
	case HostPunishLevelMinor:
		return HostPointsMinor
	case HostPunishLevelYellow:
		return HostPointsYellow
	case HostPunishLevelRed:
		return HostPointsRed
	default:
		return 0
	}
}

// ---------------------------------------------------------------------------
// 结构体
// ---------------------------------------------------------------------------

// HostFreezeState 是可撤销的冻结状态。
type HostFreezeState struct {
	Id                 int
	Uuid               string
	SubjectType        string
	SubjectUuid        string
	Status             string
	Reason             string
	TriggeredByUserId  int
	VerifierIdentityId int
	CreatedAt          time.Time
	ReleasedAt         *time.Time
	ReleasedByUserId   int
	ReleasedReason     string
}

// HostPunishment 是处罚记录。
type HostPunishment struct {
	Id                 int
	Uuid               string
	PunishedUserId     int
	SubjectType        string
	SubjectUuid        string
	Level              string
	Points             int
	TriggerKind        string
	Action             string
	RuleBasis          string
	Status             string
	HumanConfirmed     bool
	ConfirmedByUserId  int
	ExecutedByUserId   int
	VerifierIdentityId int
	Reason             string
	CreatedAt          time.Time
	RevokedAt          *time.Time
	RevokedByUserId    int
	RevokedReason      string
}

// HostMask 是局部打码记录（结果写入时固定一次，原文保留用于复核）。
type HostMask struct {
	Id                 int
	Uuid               string
	SubjectType        string
	SubjectUuid        string
	UserId             int
	OriginalText       string
	MaskedText         string
	MaskRatio          float64
	TriggeredByUserId  int
	VerifierIdentityId int
	RuleBasis          string
	Status             string
	Appealable         bool
	CreatedAt          time.Time
	RevokedAt          *time.Time
	RevokedByUserId    int
	RevokedReason      string
}

// HostAppeal 是对处罚/打码/冻结的申诉记录。
type HostAppeal struct {
	Id              int
	Uuid            string
	AppealKind      string
	TargetUuid      string
	AppellantUserId int
	Statement       string
	Status          string
	ReviewerUserId  int
	ReviewNote      string
	CreatedAt       time.Time
	ReviewedAt      *time.Time
}

// ---------------------------------------------------------------------------
// 冻结：创建 / 查询 / 解除
// ---------------------------------------------------------------------------

// CreateHostFreeze 创建一条冻结状态（active）。
func CreateHostFreeze(ctx context.Context, state HostFreezeState) (*HostFreezeState, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	err := DB.QueryRowContext(ctx, `
		INSERT INTO host_freeze_states (
			subject_type, subject_uuid, status, reason,
			triggered_by_user_id, verifier_identity_id
		) VALUES ($1,$2,$3,$4,NULLIF($5,0),NULLIF($6,0))
		RETURNING id, uuid, created_at
	`, state.SubjectType, state.SubjectUuid,
		nullableStr(state.Status, HostFreezeStatusActive),
		state.Reason, state.TriggeredByUserId, state.VerifierIdentityId,
	).Scan(&state.Id, &state.Uuid, &state.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &state, nil
}

// IsHostSubjectFrozen 判断某茶语对象当前是否处于冻结状态（有 active 记录）。
func IsHostSubjectFrozen(ctx context.Context, subjectType, subjectUuid string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var exists bool
	err := DB.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM host_freeze_states
			WHERE subject_type = $1 AND subject_uuid = $2 AND status = $3
		)
	`, subjectType, subjectUuid, HostFreezeStatusActive).Scan(&exists)
	return exists, err
}

// GetActiveHostFreeze 获取某对象的 active 冻结记录，不存在时返回 ErrNoHostFreeze。
var ErrNoHostFreeze = errors.New("对象未处于冻结状态")

func GetActiveHostFreeze(ctx context.Context, subjectType, subjectUuid string) (*HostFreezeState, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var s HostFreezeState
	err := DB.QueryRowContext(ctx, `
		SELECT id, uuid, subject_type, subject_uuid, status, reason,
		       COALESCE(triggered_by_user_id,0), COALESCE(verifier_identity_id,0),
		       created_at, released_at, COALESCE(released_by_user_id,0), COALESCE(released_reason,'')
		FROM host_freeze_states
		WHERE subject_type = $1 AND subject_uuid = $2 AND status = $3
		ORDER BY created_at DESC LIMIT 1
	`, subjectType, subjectUuid, HostFreezeStatusActive).Scan(
		&s.Id, &s.Uuid, &s.SubjectType, &s.SubjectUuid, &s.Status, &s.Reason,
		&s.TriggeredByUserId, &s.VerifierIdentityId,
		&s.CreatedAt, &s.ReleasedAt, &s.ReleasedByUserId, &s.ReleasedReason,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoHostFreeze
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// ReleaseHostFreeze 解除一条冻结记录（置为 released）。
func ReleaseHostFreeze(ctx context.Context, freezeUuid string, releasedByUserId int, reason string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	result, err := DB.ExecContext(ctx, `
		UPDATE host_freeze_states
		SET status = $3, released_at = CURRENT_TIMESTAMP,
		    released_by_user_id = NULLIF($4,0), released_reason = $5
		WHERE uuid = $1 AND status = $2
	`, freezeUuid, HostFreezeStatusActive, HostFreezeStatusReleased, releasedByUserId, reason)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNoHostFreeze
	}
	return nil
}

// ---------------------------------------------------------------------------
// 处罚：创建 / 查询 / 红牌人工确认 / 撤销
// ---------------------------------------------------------------------------

// HostPunishmentGate 描述处罚在执行前的规则校验/归一化结果。
//   - 红牌（含累计满 12 分）必须 humanConfirmed 才生效，否则状态为 pending_confirm；
//   - 分值自动按等级补齐。
type HostPunishmentGate struct {
	EffectiveStatus string
	EffectivePoints int
	NeedsHuman      bool
}

// EvaluateHostPunishmentGate 根据等级与触发方式计算处罚是否生效需要的条件。
//   - AI（电子见证者）只能出黄牌，红牌须人类确认。
//   - 累计满 12 分或特别严重直接触发都走红牌，且须人类确认。
func EvaluateHostPunishmentGate(level string, triggerKind string, humanConfirmed bool) HostPunishmentGate {
	points := HostPunishLevelPoints(level)
	isRed := level == HostPunishLevelRed || points >= HostRedCardThreshold
	gate := HostPunishmentGate{
		EffectivePoints: points,
		EffectiveStatus: HostPunishStatusActive,
	}
	if isRed {
		gate.NeedsHuman = true
		if !humanConfirmed {
			gate.EffectiveStatus = HostPunishStatusPendingConfirm
		}
	}
	return gate
}

// CreateHostPunishment 创建处罚记录。
// 若为红牌且未人工确认，记录状态为 pending_confirm，不生效。
func CreateHostPunishment(ctx context.Context, p HostPunishment, humanConfirmed bool) (*HostPunishment, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	gate := EvaluateHostPunishmentGate(p.Level, nullableStr(p.TriggerKind, HostTriggerKindDirect), humanConfirmed)
	p.Points = gate.EffectivePoints
	p.Status = gate.EffectiveStatus
	p.HumanConfirmed = humanConfirmed

	err := DB.QueryRowContext(ctx, `
		INSERT INTO host_punishments (
			punished_user_id, subject_type, subject_uuid, level, points, trigger_kind,
			action, rule_basis, status, human_confirmed,
			confirmed_by_user_id, executed_by_user_id, verifier_identity_id, reason
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,0),NULLIF($12,0),NULLIF($13,0),$14)
		RETURNING id, uuid, created_at
	`, p.PunishedUserId, p.SubjectType, p.SubjectUuid, p.Level, p.Points,
		nullableStr(p.TriggerKind, HostTriggerKindDirect),
		p.Action, p.RuleBasis, p.Status, p.HumanConfirmed,
		p.ConfirmedByUserId, p.ExecutedByUserId, p.VerifierIdentityId, p.Reason,
	).Scan(&p.Id, &p.Uuid, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ConfirmHostPunishment 由人类见证者确认一条 pending_confirm 的处罚（红牌）。
func ConfirmHostPunishment(ctx context.Context, punishmentUuid string, confirmedByUserId int) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	result, err := DB.ExecContext(ctx, `
		UPDATE host_punishments
		SET status = $3, human_confirmed = true, confirmed_by_user_id = NULLIF($4,0)
		WHERE uuid = $1 AND status = $2
	`, punishmentUuid, HostPunishStatusPendingConfirm, HostPunishStatusActive, confirmedByUserId)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return errors.New("未找到待确认的处罚记录")
	}
	return nil
}

// RevokeHostPunishment 撤销一条处罚（申诉复核通过后）。
func RevokeHostPunishment(ctx context.Context, punishmentUuid string, revokedByUserId int, reason string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	result, err := DB.ExecContext(ctx, `
		UPDATE host_punishments
		SET status = $3, revoked_at = CURRENT_TIMESTAMP,
		    revoked_by_user_id = NULLIF($4,0), revoked_reason = $5
		WHERE uuid = $1 AND status <> $3
	`, punishmentUuid, "", HostPunishStatusRevoked, revokedByUserId, reason)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return errors.New("未找到可撤销的处罚记录")
	}
	return nil
}

// ListHostPunishmentsByUser 列出某用户的历史处罚（按时间倒序）。
func ListHostPunishmentsByUser(ctx context.Context, userId int, limit int) ([]HostPunishment, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if limit <= 0 {
		limit = 50
	}

	rows, err := DB.QueryContext(ctx, `
		SELECT id, uuid, punished_user_id, subject_type, subject_uuid, level, points,
		       trigger_kind, action, rule_basis, status, human_confirmed,
		       COALESCE(confirmed_by_user_id,0), COALESCE(executed_by_user_id,0),
		       COALESCE(verifier_identity_id,0), reason, created_at,
		       revoked_at, COALESCE(revoked_by_user_id,0), COALESCE(revoked_reason,'')
		FROM host_punishments
		WHERE punished_user_id = $1
		ORDER BY created_at DESC LIMIT $2
	`, userId, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []HostPunishment
	for rows.Next() {
		var p HostPunishment
		if err := rows.Scan(
			&p.Id, &p.Uuid, &p.PunishedUserId, &p.SubjectType, &p.SubjectUuid,
			&p.Level, &p.Points, &p.TriggerKind, &p.Action, &p.RuleBasis,
			&p.Status, &p.HumanConfirmed, &p.ConfirmedByUserId, &p.ExecutedByUserId,
			&p.VerifierIdentityId, &p.Reason, &p.CreatedAt,
			&p.RevokedAt, &p.RevokedByUserId, &p.RevokedReason,
		); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// ---------------------------------------------------------------------------
// 打码：创建 / 撤销
// ---------------------------------------------------------------------------

// CreateHostMask 创建打码记录。打码结果应在调用前用 util.MaskText 生成并固定，
// 此处原样落库，保证同一条目每次呈现一致。
func CreateHostMask(ctx context.Context, m HostMask) (*HostMask, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if m.MaskRatio <= 0 {
		m.MaskRatio = HostDefaultMaskRatio
	}
	if m.Status == "" {
		m.Status = HostMaskStatusActive
	}

	err := DB.QueryRowContext(ctx, `
		INSERT INTO host_masks (
			subject_type, subject_uuid, user_id, original_text, masked_text, mask_ratio,
			triggered_by_user_id, verifier_identity_id, rule_basis, status, appealable
		) VALUES ($1,$2,NULLIF($3,0),$4,$5,$6,NULLIF($7,0),NULLIF($8,0),$9,$10,$11)
		RETURNING id, uuid, created_at
	`, m.SubjectType, m.SubjectUuid, m.UserId, m.OriginalText, m.MaskedText,
		m.MaskRatio, m.TriggeredByUserId, m.VerifierIdentityId,
		m.RuleBasis, m.Status, m.Appealable,
	).Scan(&m.Id, &m.Uuid, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// GetActiveHostMask 获取某对象当前生效的打码记录（不存在返回 ErrNoHostMask）。
var ErrNoHostMask = errors.New("对象没有生效的打码记录")

func GetActiveHostMask(ctx context.Context, subjectType, subjectUuid string) (*HostMask, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var m HostMask
	err := DB.QueryRowContext(ctx, `
		SELECT id, uuid, subject_type, subject_uuid, COALESCE(user_id,0),
		       original_text, masked_text, mask_ratio,
		       COALESCE(triggered_by_user_id,0), COALESCE(verifier_identity_id,0),
		       rule_basis, status, appealable, created_at,
		       revoked_at, COALESCE(revoked_by_user_id,0), COALESCE(revoked_reason,'')
		FROM host_masks
		WHERE subject_type = $1 AND subject_uuid = $2 AND status = $3
		ORDER BY created_at DESC LIMIT 1
	`, subjectType, subjectUuid, HostMaskStatusActive).Scan(
		&m.Id, &m.Uuid, &m.SubjectType, &m.SubjectUuid, &m.UserId,
		&m.OriginalText, &m.MaskedText, &m.MaskRatio,
		&m.TriggeredByUserId, &m.VerifierIdentityId,
		&m.RuleBasis, &m.Status, &m.Appealable, &m.CreatedAt,
		&m.RevokedAt, &m.RevokedByUserId, &m.RevokedReason,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoHostMask
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// RevokeHostMask 撤销一条打码记录（申诉复核通过后）。
func RevokeHostMask(ctx context.Context, maskUuid string, revokedByUserId int, reason string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	result, err := DB.ExecContext(ctx, `
		UPDATE host_masks
		SET status = $3, revoked_at = CURRENT_TIMESTAMP,
		    revoked_by_user_id = NULLIF($4,0), revoked_reason = $5
		WHERE uuid = $1 AND status <> $3
	`, maskUuid, "", HostMaskStatusRevoked, revokedByUserId, reason)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return errors.New("未找到可撤销的打码记录")
	}
	return nil
}

// ---------------------------------------------------------------------------
// 申诉：创建 / 复核
// ---------------------------------------------------------------------------

// CreateHostAppeal 创建申诉记录。
func CreateHostAppeal(ctx context.Context, a HostAppeal) (*HostAppeal, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if a.Status == "" {
		a.Status = HostAppealStatusPending
	}
	err := DB.QueryRowContext(ctx, `
		INSERT INTO host_appeals (appeal_kind, target_uuid, appellant_user_id, statement, status)
		VALUES ($1,$2,$3,$4,$5)
		RETURNING id, uuid, created_at
	`, a.AppealKind, a.TargetUuid, a.AppellantUserId, a.Statement, a.Status,
	).Scan(&a.Id, &a.Uuid, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// ReviewHostAppeal 复核申诉，更新状态（accepted/rejected）、复核人与说明。
func ReviewHostAppeal(ctx context.Context, appealUuid string, reviewerUserId int, status string, note string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if status != HostAppealStatusAccepted && status != HostAppealStatusRejected {
		return fmt.Errorf("无效的申诉复核状态：%s", status)
	}
	result, err := DB.ExecContext(ctx, `
		UPDATE host_appeals
		SET status = $2, reviewer_user_id = NULLIF($3,0),
		    review_note = $4, reviewed_at = CURRENT_TIMESTAMP
		WHERE uuid = $1 AND status = $5
	`, appealUuid, status, reviewerUserId, note, HostAppealStatusPending)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return errors.New("未找到待复核的申诉记录")
	}
	return nil
}

// ---------------------------------------------------------------------------
// 用户积分与周期
// ---------------------------------------------------------------------------

// DisciplineState 是用户当前积分周期状态。
type DisciplineState struct {
	UserId            int
	Points            int
	PeriodStart       time.Time
	Blacklisted       bool
	BlacklistedAt     *time.Time
	BlacklistedReason string
}

// GetDisciplineState 读取用户当前积分状态（含周期到期自动清零）。
// 周期规则：以注册时间为起点、按日对齐、365 天滚动（util.DisciplinePeriodStart）。
func GetDisciplineState(ctx context.Context, userId int) (*DisciplineState, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var (
		state DisciplineState
		reg   time.Time
		start sql.NullTime
	)
	err := DB.QueryRowContext(ctx, `
		SELECT id, created_at, discipline_points, discipline_period_start,
		       discipline_blacklisted, discipline_blacklisted_at,
		       COALESCE(discipline_blacklisted_reason, '')
		FROM users WHERE id = $1
	`, userId).Scan(
		&state.UserId, &reg, &state.Points, &start,
		&state.Blacklisted, &state.BlacklistedAt, &state.BlacklistedReason,
	)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	if start.Valid {
		state.PeriodStart = start.Time
	} else {
		state.PeriodStart = util.DisciplinePeriodStart(reg, now)
	}

	// 周期到期：扣分清零并推进周期起点。
	if start.Valid && util.DisciplinePeriodExpired(start.Time, reg, now) {
		newStart := util.DisciplinePeriodStart(reg, now)
		if _, err := DB.ExecContext(ctx, `
			UPDATE users
			SET discipline_points = 0, discipline_period_start = $2
			WHERE id = $1
		`, userId, newStart); err != nil {
			return nil, err
		}
		state.Points = 0
		state.PeriodStart = newStart
	}

	return &state, nil
}

// AddDisciplinePoints 在用户当前周期内累加扣分，并返回新的总分。
// 若总分达到 HostRedCardThreshold（12），返回 redTriggered=true。
func AddDisciplinePoints(ctx context.Context, userId int, points int) (total int, redTriggered bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	state, err := GetDisciplineState(ctx, userId)
	if err != nil {
		return 0, false, err
	}

	total = state.Points + points
	if total < 0 {
		total = 0
	}
	if _, err = DB.ExecContext(ctx, `
		UPDATE users
		SET discipline_points = $2, discipline_period_start = $3
		WHERE id = $1
	`, userId, total, state.PeriodStart); err != nil {
		return 0, false, err
	}
	return total, total >= HostRedCardThreshold, nil
}

// MarkUserBlacklisted 设置用户永久黑名单（不随积分周期清除）。
func MarkUserBlacklisted(ctx context.Context, userId int, reason string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := DB.ExecContext(ctx, `
		UPDATE users
		SET discipline_blacklisted = true,
		    discipline_blacklisted_at = CURRENT_TIMESTAMP,
		    discipline_blacklisted_reason = $2
		WHERE id = $1
	`, userId, reason)
	return err
}

// ---------------------------------------------------------------------------
// 小工具
// ---------------------------------------------------------------------------

func nullableStr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
