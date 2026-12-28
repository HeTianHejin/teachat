package dao

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	VerifierStatusActive  = 1
	VerifierStatusPaused  = 2
	VerifierStatusRetired = 3

	VerifierTaskSkillReview        = "skill-review"
	VerifierTaskTeaCircleAnalysis  = "tea-circle-analysis"
	VerifierTaskTeaSpeechObjective = "tea-speech-objective"
	VerifierTaskTeaSpeechProject   = "tea-speech-project"
	VerifierTaskTeaSpeechThread    = "tea-speech-thread"
	VerifierTaskTeaSpeechTaste     = "tea-speech-taste"
	VerifierTaskTeaSpeechAnalysis  = "tea-speech-analysis"
	VerifierTaskSourceResearch     = "source-research"
	VerifierTaskHumanReview        = "human-review"

	VerifierActionApprove = "approve"
	VerifierActionReject  = "reject"

	VerifierOutcomeSubmitted = "submitted"
	VerifierOutcomeApproved  = "approved"
	VerifierOutcomeRejected  = "rejected"
	VerifierOutcomeDeferred  = "deferred"
	VerifierOutcomeFailed    = "failed"
	VerifierOutcomeRecorded  = "recorded"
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

// ExecuteSkillReview 保留旧调用兼容入口，内部由技能审核作业模块执行。
func ExecuteSkillReview(ctx context.Context, reviewerUserId int, skillUuid string, approved bool, reason string) (*Skill, error) {
	action := VerifierActionReject
	if approved {
		action = VerifierActionApprove
	}
	output, err := ExecuteVerifierTask(ctx, reviewerUserId, VerifierTaskSkillReview, VerifierTaskInput{
		SubjectType: "skill",
		SubjectUuid: skillUuid,
		Action:      action,
		Reason:      reason,
		Payload:     approved,
	})
	if err != nil {
		return nil, err
	}
	if skill, ok := output.Result.(*Skill); ok {
		return skill, nil
	}
	return nil, errors.New("技能审核模块未返回审核后的技能")
}

// VerifierTaskInput 是作业模块的通用输入。
// 模块特有字段可放入 Payload，通用调度层不解析业务语义。
type VerifierTaskInput struct {
	SubjectType string
	SubjectUuid string
	Action      string
	Reason      string
	Payload     any
}

// VerifierTaskOutput 是作业模块的通用输出。
// Result 可为模块特有结构（例如审核后的 Skill），不进入通用注册表。
type VerifierTaskOutput struct {
	SubjectType     string
	SubjectUuid     string
	Action          string
	Outcome         string
	Reason          string
	EvidenceSummary string
	Confidence      *float64
	InputHash       string
	OutputHash      string
	Result          any
}

// VerifierTaskModule 是独立作业模块必须实现的接口。
type VerifierTaskModule interface {
	TaskType() string
	RequiredScope() string
	Execute(ctx context.Context, identity VerifierIdentity, input VerifierTaskInput) (*VerifierTaskOutput, error)
}

var verifierTaskModules = struct {
	sync.RWMutex
	modules map[string]VerifierTaskModule
}{modules: make(map[string]VerifierTaskModule)}

// RegisterVerifierTaskModule 注册独立作业模块；重复注册同一任务类型视为配置冲突。
func RegisterVerifierTaskModule(module VerifierTaskModule) error {
	if module == nil {
		return errors.New("作业模块不能为空")
	}
	taskType := strings.TrimSpace(module.TaskType())
	if taskType == "" {
		return errors.New("作业模块类型不能为空")
	}

	verifierTaskModules.Lock()
	defer verifierTaskModules.Unlock()
	if _, exists := verifierTaskModules.modules[taskType]; exists {
		return errors.New("作业模块类型已注册：" + taskType)
	}
	verifierTaskModules.modules[taskType] = module
	return nil
}

// ExecuteVerifierTask 是统一作业调度入口：校验身份、状态、作业范围后再调用模块。
func ExecuteVerifierTask(ctx context.Context, reviewerUserId int, taskType string, input VerifierTaskInput) (*VerifierTaskOutput, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	taskType = strings.TrimSpace(taskType)
	verifierTaskModules.RLock()
	module, exists := verifierTaskModules.modules[taskType]
	verifierTaskModules.RUnlock()
	if !exists {
		return nil, errors.New("未注册的见证者作业模块：" + taskType)
	}

	identity, err := GetVerifierIdentityByUserID(ctx, reviewerUserId)
	if err != nil {
		return nil, fmt.Errorf("未找到见证者身份登记：%w", err)
	}
	if identity.Status != VerifierStatusActive {
		return nil, errors.New("见证者身份未启用")
	}
	requiredScope := strings.TrimSpace(module.RequiredScope())
	if requiredScope == "" || !identity.HasWorkScope(requiredScope) {
		return nil, errors.New("见证者身份未获得该作业范围：" + taskType)
	}

	return module.Execute(ctx, identity, input)
}
