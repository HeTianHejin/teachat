package dao

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	VerifierLeaseStatusActive    = "active"
	VerifierLeaseStatusCompleted = "completed"
	VerifierLeaseStatusReleased  = "released"
	VerifierLeaseStatusExpired   = "expired"

	VerifierOpinionStatusRecorded = "recorded"
	VerifierOpinionStatusAdopted  = "adopted"
	VerifierOpinionStatusRejected = "rejected"
)

// VerifierTaskLease prevents duplicate execution while keeping the subject and task available for fallback.
type VerifierTaskLease struct {
	Id              int
	Uuid            string
	TaskType        string
	SubjectType     string
	SubjectUuid     string
	LeaseIdentityId int
	LeaseUserId     int
	Status          string
	LeaseToken      string
	Attempt         int
	LeaseExpiresAt  time.Time
	CompletedAt     *time.Time
	ReleasedAt      *time.Time
	FailureReason   string
	CreatedAt       time.Time
	UpdatedAt       *time.Time
}

// VerifierIndependentOpinion keeps second opinions separate instead of silently averaging or merging them.
type VerifierIndependentOpinion struct {
	Id                 int
	Uuid               string
	TaskType           string
	SubjectType        string
	SubjectUuid        string
	VerifierIdentityId int
	ExecutingUserId    int
	AnalysisUuid       string
	WorkRecordUuid     string
	Status             string
	Suggestion         string
	EvidenceSummary    string
	Confidence         *float64
	InputHash          string
	OutputHash         string
	CreatedAt          time.Time
	UpdatedAt          *time.Time
}

// ClaimVerifierTask atomically claims or renews a lease for one subject/task pair.
func ClaimVerifierTask(ctx context.Context, executingUserId int, taskType, subjectType, subjectUuid string, leaseSeconds int) (VerifierTaskLease, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	taskType = strings.TrimSpace(taskType)
	subjectType = strings.TrimSpace(subjectType)
	subjectUuid = strings.TrimSpace(subjectUuid)
	if taskType == "" || subjectType == "" || subjectUuid == "" {
		return VerifierTaskLease{}, errors.New("作业认领参数不完整")
	}
	if leaseSeconds < 5 {
		leaseSeconds = 300
	}

	identity, err := GetVerifierIdentityByUserID(ctx, executingUserId)
	if err != nil {
		return VerifierTaskLease{}, fmt.Errorf("未找到见证者身份登记：%w", err)
	}
	if identity.Status != VerifierStatusActive {
		return VerifierTaskLease{}, errors.New("见证者身份未启用")
	}

	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return VerifierTaskLease{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var lease VerifierTaskLease
	now := time.Now()
	expires := now.Add(time.Duration(leaseSeconds) * time.Second)

	err = tx.QueryRowContext(ctx, `
		SELECT id, uuid, task_type, subject_type, subject_uuid,
		       lease_identity_id, lease_user_id, status, lease_token, attempt,
		       lease_expires_at, completed_at, released_at,
		       COALESCE(failure_reason,''), created_at, updated_at
		FROM verifier_task_leases
		WHERE task_type=$1 AND subject_type=$2 AND subject_uuid=$3
		  AND status='active' AND lease_expires_at > $4
		FOR UPDATE
	`, taskType, subjectType, subjectUuid, now).Scan(
		&lease.Id, &lease.Uuid, &lease.TaskType, &lease.SubjectType, &lease.SubjectUuid,
		&lease.LeaseIdentityId, &lease.LeaseUserId, &lease.Status, &lease.LeaseToken,
		&lease.Attempt, &lease.LeaseExpiresAt, &lease.CompletedAt, &lease.ReleasedAt,
		&lease.FailureReason, &lease.CreatedAt, &lease.UpdatedAt,
	)
	if err == nil {
		if lease.LeaseIdentityId != identity.Id {
			return VerifierTaskLease{}, fmt.Errorf("作业已由见证者%d号认领至%s", lease.LeaseIdentityId, lease.LeaseExpiresAt.Format(FMT_DATE_TIME_CN))
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE verifier_task_leases
			SET lease_expires_at=$2, updated_at=CURRENT_TIMESTAMP
			WHERE id=$1
		`, lease.Id, expires)
		if err != nil {
			return VerifierTaskLease{}, err
		}
		lease.LeaseExpiresAt = expires
		if err = tx.Commit(); err != nil {
			return VerifierTaskLease{}, err
		}
		return lease, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return VerifierTaskLease{}, err
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE verifier_task_leases
		SET status='expired', updated_at=CURRENT_TIMESTAMP
		WHERE task_type=$1 AND subject_type=$2 AND subject_uuid=$3
		  AND status='active' AND lease_expires_at <= $4
	`, taskType, subjectType, subjectUuid, now)
	if err != nil {
		return VerifierTaskLease{}, err
	}

	attempt := 1
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(attempt),0)+1
		FROM verifier_task_leases
		WHERE task_type=$1 AND subject_type=$2 AND subject_uuid=$3
	`, taskType, subjectType, subjectUuid).Scan(&attempt)
	if err != nil {
		return VerifierTaskLease{}, err
	}

	token := hashText(fmt.Sprintf("%s|%s|%s|%d|%d", taskType, subjectUuid, identity.Uuid, attempt, now.UnixNano()))
	err = tx.QueryRowContext(ctx, `
		INSERT INTO verifier_task_leases (
			task_type, subject_type, subject_uuid, lease_identity_id,
			lease_user_id, status, lease_token, attempt, lease_expires_at
		) VALUES ($1,$2,$3,$4,$5,'active',$6,$7,$8)
		RETURNING id, uuid, task_type, subject_type, subject_uuid,
			lease_identity_id, lease_user_id, status, lease_token, attempt,
			lease_expires_at, completed_at, released_at,
			COALESCE(failure_reason,''), created_at, updated_at
	`, taskType, subjectType, subjectUuid, identity.Id, executingUserId,
		token, attempt, expires).Scan(
		&lease.Id, &lease.Uuid, &lease.TaskType, &lease.SubjectType, &lease.SubjectUuid,
		&lease.LeaseIdentityId, &lease.LeaseUserId, &lease.Status, &lease.LeaseToken,
		&lease.Attempt, &lease.LeaseExpiresAt, &lease.CompletedAt, &lease.ReleasedAt,
		&lease.FailureReason, &lease.CreatedAt, &lease.UpdatedAt,
	)
	if err != nil {
		return VerifierTaskLease{}, err
	}
	if err = tx.Commit(); err != nil {
		return VerifierTaskLease{}, err
	}
	return lease, nil
}

// ReleaseVerifierTask completes or releases a lease; only the identity holding the token may change it.
func ReleaseVerifierTask(ctx context.Context, executingUserId int, taskType, subjectType, subjectUuid, leaseToken, releaseStatus, failureReason string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	identity, err := GetVerifierIdentityByUserID(ctx, executingUserId)
	if err != nil {
		return err
	}
	releaseStatus = strings.TrimSpace(releaseStatus)
	if releaseStatus != VerifierLeaseStatusCompleted && releaseStatus != VerifierLeaseStatusReleased && releaseStatus != VerifierLeaseStatusExpired {
		return errors.New("无效的租约释放状态")
	}

	result, err := DB.ExecContext(ctx, `
		UPDATE verifier_task_leases
		SET status=$6,
			failure_reason=$7,
			completed_at=CASE WHEN $6='completed' THEN CURRENT_TIMESTAMP ELSE completed_at END,
			released_at=CASE WHEN $6<> 'completed' THEN CURRENT_TIMESTAMP ELSE released_at END,
			updated_at=CURRENT_TIMESTAMP
		WHERE task_type=$1 AND subject_type=$2 AND subject_uuid=$3
		  AND lease_identity_id=$4 AND lease_token=$5 AND status='active'
	`, taskType, subjectType, subjectUuid, identity.Id, leaseToken, releaseStatus, strings.TrimSpace(failureReason))
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return errors.New("租约不存在、已释放或见证者身份不匹配")
	}
	return nil
}

// RecordIndependentOpinion stores a separate opinion and never replaces an existing analysis or opinion.
func RecordIndependentOpinion(ctx context.Context, identity VerifierIdentity, taskType, subjectType, subjectUuid, analysisUuid, workRecordUuid, suggestion, evidenceSummary string, confidence *float64, inputHash, outputHash string) (VerifierIndependentOpinion, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var opinion VerifierIndependentOpinion
	err := DB.QueryRowContext(ctx, `
		INSERT INTO verifier_independent_opinions (
			task_type, subject_type, subject_uuid, verifier_identity_id,
			executing_user_id, analysis_uuid, work_record_uuid, status,
			suggestion, evidence_summary, confidence, input_hash, output_hash
		) VALUES ($1,$2,$3,$4,$5,$6,$7,'recorded',$8,$9,$10,$11,$12)
		RETURNING id, uuid, task_type, subject_type, subject_uuid,
			verifier_identity_id, executing_user_id, analysis_uuid,
			COALESCE(work_record_uuid,''), status, suggestion, evidence_summary,
			confidence, input_hash, output_hash, created_at, updated_at
	`, taskType, subjectType, subjectUuid, identity.Id, identity.UserId,
		analysisUuid, workRecordUuid, suggestion, evidenceSummary,
		confidence, inputHash, outputHash,
	).Scan(
		&opinion.Id, &opinion.Uuid, &opinion.TaskType, &opinion.SubjectType, &opinion.SubjectUuid,
		&opinion.VerifierIdentityId, &opinion.ExecutingUserId, &opinion.AnalysisUuid,
		&opinion.WorkRecordUuid, &opinion.Status, &opinion.Suggestion, &opinion.EvidenceSummary,
		&opinion.Confidence, &opinion.InputHash, &opinion.OutputHash, &opinion.CreatedAt, &opinion.UpdatedAt,
	)
	return opinion, err
}

// ListIndependentOpinions lists opinions without merging or ranking them.
func ListIndependentOpinions(ctx context.Context, taskType, subjectType, subjectUuid string) ([]VerifierIndependentOpinion, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	rows, err := DB.QueryContext(ctx, `
		SELECT id, uuid, task_type, subject_type, subject_uuid,
		       verifier_identity_id, executing_user_id, COALESCE(analysis_uuid,''),
		       COALESCE(work_record_uuid,''), status, suggestion, evidence_summary,
			confidence, COALESCE(input_hash,''), COALESCE(output_hash,''), created_at, updated_at
		FROM verifier_independent_opinions
		WHERE task_type=$1 AND subject_type=$2 AND subject_uuid=$3
		ORDER BY created_at ASC, id ASC
	`, taskType, subjectType, subjectUuid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	opinions := make([]VerifierIndependentOpinion, 0)
	for rows.Next() {
		var opinion VerifierIndependentOpinion
		if err := rows.Scan(
			&opinion.Id, &opinion.Uuid, &opinion.TaskType, &opinion.SubjectType, &opinion.SubjectUuid,
			&opinion.VerifierIdentityId, &opinion.ExecutingUserId, &opinion.AnalysisUuid,
			&opinion.WorkRecordUuid, &opinion.Status, &opinion.Suggestion, &opinion.EvidenceSummary,
			&opinion.Confidence, &opinion.InputHash, &opinion.OutputHash, &opinion.CreatedAt, &opinion.UpdatedAt,
		); err != nil {
			return nil, err
		}
		opinions = append(opinions, opinion)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return opinions, nil
}

// SetIndependentOpinionStatus lets human review adopt or reject a specific opinion.
func SetIndependentOpinionStatus(ctx context.Context, opinionUuid, status string) error {
	status = strings.TrimSpace(status)
	if status != VerifierOpinionStatusAdopted && status != VerifierOpinionStatusRejected {
		return errors.New("独立意见状态只能为adopted或rejected")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result, err := DB.ExecContext(ctx, `
		UPDATE verifier_independent_opinions
		SET status=$2, updated_at=CURRENT_TIMESTAMP
		WHERE uuid=$1 AND status='recorded'
	`, opinionUuid, status)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return errors.New("独立意见不存在或已复核")
	}
	return nil
}

// ClaimHotStandbyVerifierTask allows member 4 to take over only after a lease is expired or released.
func ClaimHotStandbyVerifierTask(ctx context.Context, executingUserId int, taskType, subjectType, subjectUuid string, leaseSeconds int) (VerifierTaskLease, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	identity, err := GetVerifierIdentityByUserID(ctx, executingUserId)
	if err != nil {
		return VerifierTaskLease{}, err
	}
	if identity.MemberNo != 4 {
		return VerifierTaskLease{}, errors.New("只有见证者4号可作为热备用接手")
	}

	var fallbackable bool
	err = DB.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM verifier_task_leases
			WHERE task_type=$1 AND subject_type=$2 AND subject_uuid=$3
			  AND status IN ('expired','released')
		)
	`, taskType, subjectType, subjectUuid).Scan(&fallbackable)
	if err != nil {
		return VerifierTaskLease{}, err
	}
	if !fallbackable {
		return VerifierTaskLease{}, errors.New("当前租约未失败或释放，热备用不接手")
	}
	return ClaimVerifierTask(ctx, executingUserId, taskType, subjectType, subjectUuid, leaseSeconds)
}
