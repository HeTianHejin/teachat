package dao

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SkillReviewTaskModule 是技能审核作业的独立模块实现。
type SkillReviewTaskModule struct{}

func (SkillReviewTaskModule) TaskType() string {
	return VerifierTaskSkillReview
}

func (SkillReviewTaskModule) RequiredScope() string {
	return VerifierTaskSkillReview
}

func (SkillReviewTaskModule) Execute(ctx context.Context, identity VerifierIdentity, input VerifierTaskInput) (*VerifierTaskOutput, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	skillUuid := strings.TrimSpace(input.SubjectUuid)
	if skillUuid == "" {
		return nil, errors.New("技能UUID不能为空")
	}

	approved, ok := input.Payload.(bool)
	if !ok {
		approved = input.Action == VerifierActionApprove
	}
	reason := strings.TrimSpace(input.Reason)
	if !approved && reason == "" {
		return nil, errors.New("婉拒展示时必须填写原因")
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
	if err = skill.ReviewWithTx(ctx, tx, identity.UserId, approved, reason); err != nil {
		return nil, err
	}

	finished := time.Now()
	action := VerifierActionReject
	outcome := VerifierOutcomeRejected
	if approved {
		action = VerifierActionApprove
		outcome = VerifierOutcomeApproved
		reason = ""
	}
	outputHashInput := fmt.Sprintf("%s|%s|%d", skillUuid, reason, skill.ReviewStatus)
	record := VerifierWorkRecord{
		VerifierIdentityId: identity.Id,
		ExecutingUserId:    identity.UserId,
		TaskType:           VerifierTaskSkillReview,
		SubjectType:        "skill",
		SubjectUuid:        skillUuid,
		Action:             action,
		Outcome:            outcome,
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
	if err = record.CreateWithTx(ctx, tx); err != nil {
		return nil, err
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	committed = true

	return &VerifierTaskOutput{
		SubjectType:     "skill",
		SubjectUuid:     skillUuid,
		Action:          action,
		Outcome:         outcome,
		Reason:          reason,
		EvidenceSummary: record.EvidenceSummary,
		InputHash:       record.InputHash,
		OutputHash:      record.OutputHash,
		Result:          &skill,
	}, nil
}

func init() {
	if err := RegisterVerifierTaskModule(SkillReviewTaskModule{}); err != nil {
		panic(err)
	}
}
