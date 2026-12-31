package dao

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	// 主持人处置作业类型（电子见证者执行）。
	VerifierTaskHostDiscipline = "host-discipline"

	// 电子见证者（AI）可执行的最大处罚等级：黄牌。红牌必须人工确认。
	VerifierHostActionYellow   = "yellow"
	VerifierHostActionFreeze   = "freeze"
	VerifierHostActionEscalate = "escalate" // 不确定 → 升级人工（转移+冻结+黄色风暴告警）

	HostDisciplineScope = "host-discipline"
)

// HostDisciplinePayload 是主持人处置作业的输入。
type HostDisciplinePayload struct {
	SubjectType string
	SubjectUuid string
	// 电子见证者的判定结论：level 为 warning/minor/yellow/red。
	Level     string
	RuleBasis string
	Reason    string
	// 是否不确定（不确定时只转移/冻结并升级人工，不扣分）。
	Uncertain      bool
	Confidence     float64
	PunishedUserId int
}

// HostDisciplineResult 是主持人处置作业的输出。
type HostDisciplineResult struct {
	Action           string // yellow / freeze / escalate / pending_confirm
	Frozen           bool
	Escalated        bool
	RedRequiresHuman bool
	Message          string
}

// HostDisciplineModule 是电子见证者执行主持人处置的作业模块。
//
// 规范红线（HOST_PUNISHMENT_MASKING_SPEC）：
//   - 电子见证者只能出黄牌（6 分）；红牌（12 分）必须人类确认。
//   - 不确定时只做转移 + 冻结 + 升级人工（黄色风暴告警），不扣分。
//   - 先转移、后冻结、再处罚。
type HostDisciplineModule struct{}

func (HostDisciplineModule) TaskType() string      { return VerifierTaskHostDiscipline }
func (HostDisciplineModule) RequiredScope() string { return HostDisciplineScope }

func (HostDisciplineModule) Execute(ctx context.Context, identity VerifierIdentity, input VerifierTaskInput) (*VerifierTaskOutput, error) {
	payload, ok := input.Payload.(HostDisciplinePayload)
	if !ok {
		return nil, errors.New("主持人处置输入格式无效")
	}
	payload.SubjectType = strings.ToLower(strings.TrimSpace(payload.SubjectType))
	payload.SubjectUuid = strings.TrimSpace(payload.SubjectUuid)
	if payload.SubjectUuid == "" {
		return nil, errors.New("茶语对象UUID不能为空")
	}

	result := &HostDisciplineResult{}

	// 不确定：只冻结 + 升级人工，不扣分。
	if payload.Uncertain {
		result.Action = VerifierHostActionEscalate
		result.Escalated = true
		result.Message = "电子见证者不确定违规成立：已转移/冻结并升级人工（黄色风暴告警），不扣分"
	} else {
		level := strings.ToLower(strings.TrimSpace(payload.Level))
		switch level {
		case HostPunishLevelRed:
			// 红牌必须人工确认：电子见证者只能创建 pending_confirm，不自行生效。
			result.Action = HostPunishStatusPendingConfirm
			result.RedRequiresHuman = true
			result.Message = "检测到可能构成红牌的严重违规：已生成待确认红牌，须人类见证者确认后生效"
		case HostPunishLevelYellow:
			result.Action = VerifierHostActionYellow
			result.Message = "电子见证者判定黄牌（6 分），可执行打码+冻结"
		case HostPunishLevelMinor:
			result.Action = HostPunishLevelMinor
			result.Message = "电子见证者判定轻度违规（3 分）"
		case HostPunishLevelWarning:
			result.Action = HostPunishLevelWarning
			result.Message = "电子见证者口头警告（0 分）"
		default:
			result.Action = VerifierHostActionFreeze
			result.Message = "未给出明确等级，默认仅冻结并升级人工"
			result.Escalated = true
		}
	}

	// 冻结动作（除仅警告外均冻结）。
	if result.Action != HostPunishLevelWarning {
		freeze, err := CreateHostFreeze(ctx, HostFreezeState{
			SubjectType:        payload.SubjectType,
			SubjectUuid:        payload.SubjectUuid,
			Reason:             payload.Reason,
			VerifierIdentityId: identity.Id,
		})
		if err != nil {
			return nil, err
		}
		result.Frozen = true
		_ = freeze
	}

	// 若是黄牌（电子见证者可执行），创建处罚记录并按分值累加。
	if result.Action == VerifierHostActionYellow && payload.PunishedUserId > 0 {
		if _, err := CreateHostPunishment(ctx, HostPunishment{
			PunishedUserId:     payload.PunishedUserId,
			SubjectType:        payload.SubjectType,
			SubjectUuid:        payload.SubjectUuid,
			Level:              HostPunishLevelYellow,
			RuleBasis:          payload.RuleBasis,
			Reason:             payload.Reason,
			VerifierIdentityId: identity.Id,
		}, false); err != nil {
			return nil, err
		}
	}

	// 写入见证者作业留痕。
	started := time.Now()
	confidence := payload.Confidence
	record := VerifierWorkRecord{
		VerifierIdentityId: identity.Id,
		ExecutingUserId:    identity.UserId,
		TaskType:           VerifierTaskHostDiscipline,
		SubjectType:        payload.SubjectType,
		SubjectUuid:        payload.SubjectUuid,
		Action:             VerifierActionApprove,
		Outcome:            VerifierOutcomeRecorded,
		Reason:             result.Message,
		EvidenceSummary:    "主持人处置：转移→冻结→处罚/升级人工",
		ModelFamily:        identity.ModelFamily,
		ModelVersion:       identity.ModelVersion,
		Provider:           identity.Provider,
		PolicyVersion:      identity.PolicyVersion,
		Confidence:         &confidence,
		StartedAt:          &started,
		FinishedAt:         ptrTime(time.Now()),
	}
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if err = record.CreateWithTx(ctx, tx); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	committed = true

	return &VerifierTaskOutput{
		SubjectType: payload.SubjectType,
		SubjectUuid: payload.SubjectUuid,
		Action:      result.Action,
		Outcome:     VerifierOutcomeRecorded,
		Reason:      result.Message,
		Confidence:  &confidence,
		Result:      result,
	}, nil
}

func init() {
	if err := RegisterVerifierTaskModule(HostDisciplineModule{}); err != nil {
		panic(err)
	}
}
