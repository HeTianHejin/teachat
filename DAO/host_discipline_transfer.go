package dao

import (
	"context"
	"fmt"
	"time"
)

// 主持人转移数据搬迁（HOST_PUNISHMENT_MASKING_SPEC）。
// 设计原则：转移先于冻结；转移必须留痕（记录原位置与目标位置）。
//
// 归属关系：
//   - project（茶台）→ 属于 objective（茶围）：projects.objective_id
//   - thread（茶议）→ 属于 project（茶台）：threads.project_id
//   - post（品味）→ 属于 thread（茶议）：posts.thread_id

// HostTransferResult 记录一次转移的前后归属，供审计与返回。
type HostTransferResult struct {
	SubjectType string
	SubjectUuid string
	FromId      int
	FromUuid    string
	ToId        int
	ToUuid      string
	Transferred bool
}

// TransferProjectToObjective 把茶台转移到目标茶围下。
// 若目标茶围不存在或茶台不存在则返回错误；同归属视为无操作（Transferred=false）。
func TransferProjectToObjective(ctx context.Context, projectUuid, targetObjectiveUuid string) (*HostTransferResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var projectId, fromObjectiveId int
	if err := DB.QueryRowContext(ctx, `SELECT id, COALESCE(objective_id,0) FROM projects WHERE uuid = $1`, projectUuid).
		Scan(&projectId, &fromObjectiveId); err != nil {
		return nil, fmt.Errorf("茶台不存在：%w", err)
	}
	var objectiveId int
	var objectiveUuid string
	if err := DB.QueryRowContext(ctx, `SELECT id, uuid FROM objectives WHERE uuid = $1`, targetObjectiveUuid).
		Scan(&objectiveId, &objectiveUuid); err != nil {
		return nil, fmt.Errorf("目标茶围不存在：%w", err)
	}

	result := &HostTransferResult{
		SubjectType: "project",
		SubjectUuid: projectUuid,
		FromId:      fromObjectiveId,
		ToId:        objectiveId,
		ToUuid:      objectiveUuid,
	}

	if fromObjectiveId == objectiveId {
		return result, nil
	}
	if _, err := DB.ExecContext(ctx, `UPDATE projects SET objective_id = $2, edit_at = CURRENT_TIMESTAMP WHERE id = $1`,
		projectId, objectiveId); err != nil {
		return nil, err
	}
	result.Transferred = true
	return result, nil
}

// TransferThreadToProject 把茶议转移到目标茶台下。
func TransferThreadToProject(ctx context.Context, threadUuid, targetProjectUuid string) (*HostTransferResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var threadId, fromProjectId int
	if err := DB.QueryRowContext(ctx, `SELECT id, COALESCE(project_id,0) FROM threads WHERE uuid = $1`, threadUuid).
		Scan(&threadId, &fromProjectId); err != nil {
		return nil, fmt.Errorf("茶议不存在：%w", err)
	}
	var targetId int
	var targetUuid string
	if err := DB.QueryRowContext(ctx, `SELECT id, uuid FROM projects WHERE uuid = $1`, targetProjectUuid).
		Scan(&targetId, &targetUuid); err != nil {
		return nil, fmt.Errorf("目标茶台不存在：%w", err)
	}

	result := &HostTransferResult{
		SubjectType: "thread",
		SubjectUuid: threadUuid,
		FromId:      fromProjectId,
		ToId:        targetId,
		ToUuid:      targetUuid,
	}
	if fromProjectId == targetId {
		return result, nil
	}
	if _, err := DB.ExecContext(ctx, `UPDATE threads SET project_id = $2, edit_at = CURRENT_TIMESTAMP WHERE id = $1`,
		threadId, targetId); err != nil {
		return nil, err
	}
	result.Transferred = true
	return result, nil
}

// TransferPostToThread 把品味（post）转移到目标茶议下。
func TransferPostToThread(ctx context.Context, postUuid, targetThreadUuid string) (*HostTransferResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var postId, fromThreadId int
	if err := DB.QueryRowContext(ctx, `SELECT id, COALESCE(thread_id,0) FROM posts WHERE uuid = $1`, postUuid).
		Scan(&postId, &fromThreadId); err != nil {
		return nil, fmt.Errorf("品味不存在：%w", err)
	}
	var targetId int
	var targetUuid string
	if err := DB.QueryRowContext(ctx, `SELECT id, uuid FROM threads WHERE uuid = $1`, targetThreadUuid).
		Scan(&targetId, &targetUuid); err != nil {
		return nil, fmt.Errorf("目标茶议不存在：%w", err)
	}

	result := &HostTransferResult{
		SubjectType: "taste",
		SubjectUuid: postUuid,
		FromId:      fromThreadId,
		ToId:        targetId,
		ToUuid:      targetUuid,
	}
	if fromThreadId == targetId {
		return result, nil
	}
	if _, err := DB.ExecContext(ctx, `UPDATE posts SET thread_id = $2, edit_at = CURRENT_TIMESTAMP WHERE id = $1`,
		postId, targetId); err != nil {
		return nil, err
	}
	result.Transferred = true
	return result, nil
}
