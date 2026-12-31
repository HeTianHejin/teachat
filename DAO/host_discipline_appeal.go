package dao

import (
	"context"
	"time"
)

// HostAppealList 返回申诉列表（复核工作台用）。
// status 为空时默认返回 pending（待复核）。
type HostAppealView struct {
	Appeal        HostAppeal
	AppellantName string
	ReviewerName  string
}

// ListHostAppeals 按状态列出申诉，附带申诉人与复核人显示名。
func ListHostAppeals(ctx context.Context, status string, limit int) ([]HostAppealView, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if status == "" {
		status = HostAppealStatusPending
	}
	if limit <= 0 {
		limit = 50
	}

	rows, err := DB.QueryContext(ctx, `
		SELECT a.id, a.uuid, a.appeal_kind, a.target_uuid, a.appellant_user_id,
		       a.statement, a.status, COALESCE(a.reviewer_user_id,0), COALESCE(a.review_note,''),
		       a.created_at, a.reviewed_at,
		       COALESCE(NULLIF(ap.alias_name,''), NULLIF(ap.name,''), ''),
		       COALESCE(NULLIF(rv.alias_name,''), NULLIF(rv.name,''), '')
		FROM host_appeals a
		LEFT JOIN users ap ON ap.id = a.appellant_user_id
		LEFT JOIN users rv ON rv.id = a.reviewer_user_id
		WHERE a.status = $1
		ORDER BY a.created_at DESC LIMIT $2
	`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []HostAppealView
	for rows.Next() {
		var v HostAppealView
		var a HostAppeal
		if err := rows.Scan(
			&a.Id, &a.Uuid, &a.AppealKind, &a.TargetUuid, &a.AppellantUserId,
			&a.Statement, &a.Status, &a.ReviewerUserId, &a.ReviewNote,
			&a.CreatedAt, &a.ReviewedAt,
			&v.AppellantName, &v.ReviewerName,
		); err != nil {
			return nil, err
		}
		v.Appeal = a
		list = append(list, v)
	}
	return list, rows.Err()
}
