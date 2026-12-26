package dao

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	VerifierStatusActive  = 1
	VerifierStatusPaused  = 2
	VerifierStatusRetired = 3

	VerifierTaskSkillReview       = "skill-review"
	VerifierTaskTeaCircleAnalysis = "tea-circle-analysis"

	VerifierActionApprove = "approve"
	VerifierActionReject  = "reject"

	VerifierOutcomeSubmitted = "submitted"
	VerifierOutcomeDeferred  = "deferred"
	VerifierOutcomeFailed    = "failed"
)

// VerifierIdentity 是永久不可复用的见证者身份。
// member_no 对应角色编号（1号、2号等）；模型和提示词配置应按版本记录在作业记录中。
type VerifierIdentity struct {
	Id             int
	Uuid           string
	MemberNo       int
	DisplayName    string
	IdentityKind   string
	UserId         int
	AgentProfileId int
	Status         int
	WorkScopes     string
	ModelFamily    string
	ModelVersion   string
	Provider       string
	PolicyVersion  string
	CreatedAt      time.Time
	ActivatedAt    *time.Time
	RetiredAt      *time.Time
	RetiredReason  string
	UpdatedAt      *time.Time
}

func (identity VerifierIdentity) HasWorkScope(scope string) bool {
	wanted := strings.ToLower(strings.TrimSpace(scope))
	for _, item := range strings.Split(identity.WorkScopes, ",") {
		if strings.ToLower(strings.TrimSpace(item)) == wanted {
			return true
		}
	}
	return false
}

// VerifierWorkRecord 保存见证者作业的可追溯执行事实。
// 敏感正文只保存哈希，不保存正文原文。
type VerifierWorkRecord struct {
	Id                 int
	Uuid               string
	VerifierIdentityId int
	ExecutingUserId    int
	TaskType           string
	SubjectType        string
	SubjectUuid        string
	Action             string
	Outcome            string
	Reason             string
	EvidenceSummary    string
	ModelFamily        string
	ModelVersion       string
	Provider           string
	PolicyVersion      string
	Confidence         *float64
	InputHash          string
	OutputHash         string
	StartedAt          *time.Time
	FinishedAt         *time.Time
	CreatedAt          time.Time
}

func GetVerifierIdentityByUserID(ctx context.Context, userId int) (VerifierIdentity, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var identity VerifierIdentity
	err := DB.QueryRowContext(ctx, `
		SELECT id, uuid, member_no, display_name, identity_kind,
		       COALESCE(user_id, 0), COALESCE(agent_profile_id, 0), status,
		       work_scopes, model_family, model_version, provider, policy_version,
		       created_at, activated_at, retired_at, COALESCE(retired_reason, ''), updated_at
		FROM verifier_identities
		WHERE user_id = $1
	`, userId).Scan(
		&identity.Id, &identity.Uuid, &identity.MemberNo, &identity.DisplayName,
		&identity.IdentityKind, &identity.UserId, &identity.AgentProfileId,
		&identity.Status, &identity.WorkScopes, &identity.ModelFamily,
		&identity.ModelVersion, &identity.Provider, &identity.PolicyVersion,
		&identity.CreatedAt, &identity.ActivatedAt, &identity.RetiredAt,
		&identity.RetiredReason, &identity.UpdatedAt,
	)
	return identity, err
}

func (record *VerifierWorkRecord) CreateWithTx(ctx context.Context, tx *sql.Tx) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return tx.QueryRowContext(ctx, `
		INSERT INTO verifier_work_records (
			verifier_identity_id, executing_user_id, task_type, subject_type, subject_uuid,
			action, outcome, reason, evidence_summary, model_family, model_version,
			provider, policy_version, confidence, input_hash, output_hash, started_at, finished_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		RETURNING id, uuid, created_at
	`, record.VerifierIdentityId, record.ExecutingUserId, record.TaskType, record.SubjectType,
		record.SubjectUuid, record.Action, record.Outcome, record.Reason, record.EvidenceSummary,
		record.ModelFamily, record.ModelVersion, record.Provider, record.PolicyVersion,
		record.Confidence, record.InputHash, record.OutputHash, record.StartedAt, record.FinishedAt,
	).Scan(&record.Id, &record.Uuid, &record.CreatedAt)
}

func hashText(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// SkillReviewModule 是技能审核作业的模块入口。
// 它同时完成技能终态更新和作业记录写入；任一步失败则整体回滚。
func ExecuteSkillReview(ctx context.Context, reviewerUserId int, skillUuid string, approved bool, reason string) (*Skill, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	identity, err := GetVerifierIdentityByUserID(ctx, reviewerUserId)
	if err != nil {
		return nil, fmt.Errorf("未找到见证者身份登记：%w", err)
	}
	if identity.Status != VerifierStatusActive {
		return nil, errors.New("见证者身份未启用")
	}
	if !identity.HasWorkScope(VerifierTaskSkillReview) {
		return nil, errors.New("见证者身份未获得技能审核作业范围")
	}

	started := time.Now()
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

	skill := Skill{Uuid: skillUuid}
	if err = skill.GetByIdOrUUIDWithTx(ctx, tx); err != nil {
		return nil, err
	}
	if skill.ReviewStatus != PendingSkillReviewStatus {
		return nil, errors.New("该技能已被处理或不在待审核状态")
	}

	if err = skill.ReviewWithTx(ctx, tx, reviewerUserId, approved, reason); err != nil {
		return nil, err
	}

	finished := time.Now()
	outputHashInput := fmt.Sprintf("%s|%s|%d", skillUuid, reason, skill.ReviewStatus)
	record := VerifierWorkRecord{
		VerifierIdentityId: identity.Id,
		ExecutingUserId:    reviewerUserId,
		TaskType:           VerifierTaskSkillReview,
		SubjectType:        "skill",
		SubjectUuid:        skillUuid,
		Action:             VerifierActionApprove,
		Outcome:            VerifierOutcomeSubmitted,
		Reason:             reason,
		EvidenceSummary:    "技能审核描述与见证者判定",
		ModelFamily:        identity.ModelFamily,
		ModelVersion:       identity.ModelVersion,
		Provider:           identity.Provider,
		PolicyVersion:      identity.PolicyVersion,
		InputHash:          hashText(skill.Description),
		OutputHash:         hashText(outputHashInput),
		StartedAt:          &started,
		FinishedAt:         &finished,
	}
	if !approved {
		record.Action = VerifierActionReject
	}
	if err = record.CreateWithTx(ctx, tx); err != nil {
		return nil, err
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return &skill, nil
}
