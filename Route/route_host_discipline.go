package route

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	dao "teachat/DAO"
	util "teachat/Util"
)

/*
主持人处罚与打码 HTTP 路由层（HOST_PUNISHMENT_MASKING_SPEC 第三层）。
规范见 GUIDE-FEATURES/HOST_PUNISHMENT_MASKING_SPEC.md。

权限校验：
  - 人类主持人：见证者集团成员（dao.IsVerifier）或茶围/茶台归属团队的管理成员；
  - 电子见证者（AGI）：须通过 AGI 代理范围校验，且只能出黄牌/升级人工，红牌须人工确认。
*/

// ---------------------------------------------------------------------------
// 权限与登录
// ---------------------------------------------------------------------------

// hostAssistUser 校验登录用户是否具备主持人资格（见证者或茶围/茶台归属团队管理成员）。
// subjectType + subjectUuid 用于判断该主持人对该对象归属活动是否有管理权。
func hostAssistUser(w http.ResponseWriter, r *http.Request, subjectType, subjectUuid string) (*dao.User, bool) {
	sess, err := session(r)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "请先登录")
		return nil, false
	}
	user, err := sess.User()
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "请先登录")
		return nil, false
	}

	// 见证者集团成员天然具有主持人资格。
	if dao.IsVerifier(user.Id) {
		return &user, true
	}

	// 茶围/茶台归属团队的管理成员可作为本活动主持人。
	if ok := canManageHostSubject(&user, subjectType, subjectUuid); ok {
		return &user, true
	}

	respondWithError(w, http.StatusForbidden, "您不是该茶围/茶台的主持人或见证者，无法执行该操作")
	return nil, false
}

// canManageHostSubject 判断用户是否为该茶语对象归属茶围的团队管理成员。
func canManageHostSubject(user *dao.User, subjectType, subjectUuid string) bool {
	switch subjectType {
	case "objective":
		ob := dao.Objective{Uuid: subjectUuid}
		if err := ob.GetByUuid(); err != nil {
			return false
		}
		ok, err := checkObjectiveAdminPermission(&ob, user.Id)
		return err == nil && ok
	case "project":
		pr := dao.Project{Uuid: subjectUuid}
		if err := pr.GetByUuid(); err != nil {
			return false
		}
		ok, err := checkProjectMasterPermission(&pr, user.Id)
		return err == nil && ok
	case "thread":
		thread, err := dao.GetThreadByUUID(subjectUuid)
		if err != nil {
			return false
		}
		pr, err := thread.Project()
		if err != nil {
			return false
		}
		ok, err := checkProjectMasterPermission(&pr, user.Id)
		return err == nil && ok
	case "taste":
		post := dao.Post{Uuid: subjectUuid}
		if err := post.GetByUuid(); err != nil {
			return false
		}
		pr, err := post.Project()
		if err != nil {
			return false
		}
		ok, err := checkProjectMasterPermission(&pr, user.Id)
		return err == nil && ok
	}
	return false
}

// isAgentHost 判断当前用户是否为电子见证者（AGI 角色）。
func isAgentHost(user *dao.User) bool {
	return user != nil && strings.EqualFold(strings.TrimSpace(user.Role), dao.User_Role_AGI)
}

// ---------------------------------------------------------------------------
// 转移（转移必须先于冻结）
// ---------------------------------------------------------------------------

type hostTransferRequest struct {
	SubjectType         string `json:"subject_type"` // project / thread / taste
	SubjectUuid         string `json:"subject_uuid"`
	TargetObjectiveUuid string `json:"target_objective_uuid,omitempty"` // 目标茶围（茶台转移）
	TargetProjectUuid   string `json:"target_project_uuid,omitempty"`   // 目标茶台（茶议转移；品味转移目标）
	TargetThreadUuid    string `json:"target_thread_uuid,omitempty"`    // 目标茶议（品味转移）
	Reason              string `json:"reason"`
}

// HandleHostTransfer 把发错位置的茶语对象转移到正确的层级（真实数据搬迁）。
//   - project（茶台）→ 目标茶围：target_objective_uuid
//   - thread（茶议）→ 目标茶台：target_project_uuid
//   - taste（品味）→ 目标茶议：target_thread_uuid
//
// 设计原则：转移先于冻结，避免误伤原位置讨论；转移本身必须留痕。
func HandleHostTransfer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	var req hostTransferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.SubjectType = strings.ToLower(strings.TrimSpace(req.SubjectType))
	req.SubjectUuid = strings.TrimSpace(req.SubjectUuid)

	user, ok := hostAssistUser(w, r, req.SubjectType, req.SubjectUuid)
	if !ok {
		return
	}

	var (
		result *dao.HostTransferResult
		err    error
	)
	switch req.SubjectType {
	case "project":
		if req.TargetObjectiveUuid == "" {
			respondWithError(w, http.StatusBadRequest, "茶台转移必须提供 target_objective_uuid")
			return
		}
		result, err = dao.TransferProjectToObjective(r.Context(), req.SubjectUuid, req.TargetObjectiveUuid)
	case "thread":
		if req.TargetProjectUuid == "" {
			respondWithError(w, http.StatusBadRequest, "茶议转移必须提供 target_project_uuid")
			return
		}
		result, err = dao.TransferThreadToProject(r.Context(), req.SubjectUuid, req.TargetProjectUuid)
	case "taste":
		if req.TargetThreadUuid == "" {
			respondWithError(w, http.StatusBadRequest, "品味转移必须提供 target_thread_uuid")
			return
		}
		result, err = dao.TransferPostToThread(r.Context(), req.SubjectUuid, req.TargetThreadUuid)
	default:
		respondWithError(w, http.StatusBadRequest, "不支持的转移对象类型")
		return
	}
	if err != nil {
		respondWithError(w, http.StatusConflict, "转移失败："+err.Error())
		return
	}

	// 审计留痕：记录原位置 → 目标位置。
	util.Info("主持人转移茶语：user=%d subject=%s/%s from=%d to=%d reason=%s",
		user.Id, req.SubjectType, req.SubjectUuid, result.FromId, result.ToId, req.Reason)

	respondWithSuccess(w, "转移已完成，请随后执行冻结与处罚", map[string]any{
		"subject_type": req.SubjectType,
		"subject_uuid": req.SubjectUuid,
		"from_id":      result.FromId,
		"to_id":        result.ToId,
		"transferred":  result.Transferred,
	})
}

// ---------------------------------------------------------------------------
// 冻结 / 解冻
// ---------------------------------------------------------------------------

type hostFreezeRequest struct {
	SubjectType string `json:"subject_type"`
	SubjectUuid string `json:"subject_uuid"`
	Reason      string `json:"reason"`
}

// HandleHostFreeze 冻结茶台展示内容（不可继续讨论）。
func HandleHostFreeze(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	var req hostFreezeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.SubjectType = strings.ToLower(strings.TrimSpace(req.SubjectType))
	req.SubjectUuid = strings.TrimSpace(req.SubjectUuid)

	user, ok := hostAssistUser(w, r, req.SubjectType, req.SubjectUuid)
	if !ok {
		return
	}

	state, err := dao.CreateHostFreeze(r.Context(), dao.HostFreezeState{
		SubjectType:       req.SubjectType,
		SubjectUuid:       req.SubjectUuid,
		Reason:            req.Reason,
		TriggeredByUserId: user.Id,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "冻结失败："+err.Error())
		return
	}
	respondWithSuccess(w, "已冻结该对象，讨论不可继续", state)
}

type hostUnfreezeRequest struct {
	Reason string `json:"reason"`
}

// HandleHostUnfreeze 解除某对象的冻结（申诉复核或人工解冻）。
func HandleHostUnfreeze(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	subjectType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("subject_type")))
	subjectUuid := strings.TrimSpace(r.URL.Query().Get("subject_uuid"))
	if subjectType == "" || subjectUuid == "" {
		respondWithError(w, http.StatusBadRequest, "缺少 subject_type 或 subject_uuid")
		return
	}
	user, ok := hostAssistUser(w, r, subjectType, subjectUuid)
	if !ok {
		return
	}

	state, err := dao.GetActiveHostFreeze(r.Context(), subjectType, subjectUuid)
	if err != nil {
		respondWithError(w, http.StatusNotFound, "该对象未处于冻结状态")
		return
	}

	var req hostUnfreezeRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	if err := dao.ReleaseHostFreeze(r.Context(), state.Uuid, user.Id, req.Reason); err != nil {
		respondWithError(w, http.StatusInternalServerError, "解冻失败："+err.Error())
		return
	}
	respondWithSuccess(w, "已解除冻结", map[string]any{"subject_uuid": subjectUuid})
}

// HandleHostFreezeStatus 查询某对象当前冻结状态。
func HandleHostFreezeStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	subjectType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("subject_type")))
	subjectUuid := strings.TrimSpace(r.URL.Query().Get("subject_uuid"))
	if subjectType == "" || subjectUuid == "" {
		respondWithError(w, http.StatusBadRequest, "缺少 subject_type 或 subject_uuid")
		return
	}
	frozen, err := dao.IsHostSubjectFrozen(r.Context(), subjectType, subjectUuid)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "查询失败："+err.Error())
		return
	}
	respondWithSuccess(w, "查询完成", map[string]any{"frozen": frozen})
}

// ---------------------------------------------------------------------------
// 局部打码
// ---------------------------------------------------------------------------

type hostMaskRequest struct {
	SubjectType  string `json:"subject_type"`
	SubjectUuid  string `json:"subject_uuid"`
	OriginalText string `json:"original_text"`
	RuleBasis    string `json:"rule_basis"`
}

// HandleHostMask 对违规内容做局部打码：汉字/字母随机 60% 替换为"？"，结果写入时固定一次。
func HandleHostMask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	var req hostMaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.SubjectType = strings.ToLower(strings.TrimSpace(req.SubjectType))
	req.SubjectUuid = strings.TrimSpace(req.SubjectUuid)

	user, ok := hostAssistUser(w, r, req.SubjectType, req.SubjectUuid)
	if !ok {
		return
	}
	if strings.TrimSpace(req.OriginalText) == "" {
		respondWithError(w, http.StatusBadRequest, "原文不能为空")
		return
	}

	// 打码结果：汉字/字母 60% 随机替换，写入时固定一次。
	masked := util.MaskText(req.OriginalText, util.DefaultMaskRatio, nil)

	mask, err := dao.CreateHostMask(r.Context(), dao.HostMask{
		SubjectType:       req.SubjectType,
		SubjectUuid:       req.SubjectUuid,
		OriginalText:      req.OriginalText,
		MaskedText:        masked,
		MaskRatio:         util.DefaultMaskRatio,
		TriggeredByUserId: user.Id,
		RuleBasis:         req.RuleBasis,
		Appealable:        true,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "打码失败："+err.Error())
		return
	}
	respondWithSuccess(w, "打码完成（结果已固定落库）", map[string]any{
		"mask_uuid":  mask.Uuid,
		"masked":     mask.MaskedText,
		"mask_ratio": mask.MaskRatio,
		"appealable": mask.Appealable,
	})
}

// HandleHostMaskStatus 查询某对象当前打码展示结果（不返回原文给普通用户）。
func HandleHostMaskStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	subjectType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("subject_type")))
	subjectUuid := strings.TrimSpace(r.URL.Query().Get("subject_uuid"))
	if subjectType == "" || subjectUuid == "" {
		respondWithError(w, http.StatusBadRequest, "缺少 subject_type 或 subject_uuid")
		return
	}
	mask, err := dao.GetActiveHostMask(r.Context(), subjectType, subjectUuid)
	if err != nil {
		respondWithSuccess(w, "未打码", map[string]any{"masked": false})
		return
	}
	respondWithSuccess(w, "查询完成", map[string]any{
		"masked":      true,
		"masked_text": mask.MaskedText,
	})
}

// ---------------------------------------------------------------------------
// 处罚（黄牌/红牌/警告/轻度）
// ---------------------------------------------------------------------------

type hostPunishRequest struct {
	PunishedUserId string `json:"punished_user_id"` // 兼容表单，字符串转 int
	SubjectType    string `json:"subject_type"`
	SubjectUuid    string `json:"subject_uuid"`
	Level          string `json:"level"`
	TriggerKind    string `json:"trigger_kind"`
	RuleBasis      string `json:"rule_basis"`
	Reason         string `json:"reason"`
	HumanConfirmed bool   `json:"human_confirmed"`
}

// HandleHostPunish 创建处罚记录。
//   - 红牌（含累计满 12）未人工确认 → 记录 pending_confirm，不生效；
//   - AI 主持人只能出黄牌，不能直接生效红牌。
func HandleHostPunish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	var req hostPunishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.SubjectType = strings.ToLower(strings.TrimSpace(req.SubjectType))
	req.SubjectUuid = strings.TrimSpace(req.SubjectUuid)
	req.Level = strings.ToLower(strings.TrimSpace(req.Level))

	user, ok := hostAssistUser(w, r, req.SubjectType, req.SubjectUuid)
	if !ok {
		return
	}

	// 解析被处罚用户
	punishedId, ok := parseIntOrFail(req.PunishedUserId, w)
	if !ok {
		return
	}

	// AI 主持人不能直接生效红牌：强制降级为 pending_confirm。
	humanConfirmed := req.HumanConfirmed
	if isAgentHost(user) && req.Level == dao.HostPunishLevelRed {
		humanConfirmed = false
	}

	punishment, err := dao.CreateHostPunishment(r.Context(), dao.HostPunishment{
		PunishedUserId:   punishedId,
		SubjectType:      req.SubjectType,
		SubjectUuid:      req.SubjectUuid,
		Level:            req.Level,
		TriggerKind:      req.TriggerKind,
		RuleBasis:        req.RuleBasis,
		Reason:           req.Reason,
		ExecutedByUserId: user.Id,
	}, humanConfirmed)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "处罚失败："+err.Error())
		return
	}

	// 生效的处分（黄/红）累加积分并判断是否触发红牌。
	var total int
	var redTriggered bool
	if punishment.Status == dao.HostPunishStatusActive && punishment.Points > 0 {
		total, redTriggered, err = dao.AddDisciplinePoints(r.Context(), punishedId, punishment.Points)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "积分更新失败："+err.Error())
			return
		}
	}

	respondWithSuccess(w, "处罚记录已创建", map[string]any{
		"punishment_uuid": punishment.Uuid,
		"level":           punishment.Level,
		"points":          punishment.Points,
		"status":          punishment.Status,
		"total_points":    total,
		"red_triggered":   redTriggered,
	})
}

type hostConfirmRequest struct {
	PunishmentUuid string `json:"punishment_uuid"`
}

// HandleHostPunishConfirm 由人类见证者确认 pending_confirm 的红牌处罚。
func HandleHostPunishConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	// 必须人类身份（非 AGI）才能确认红牌。
	sess, err := session(r)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	user, err := sess.User()
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	if !dao.IsVerifier(user.Id) {
		respondWithError(w, http.StatusForbidden, "只有人类见证者可确认红牌处罚")
		return
	}
	if isAgentHost(&user) {
		respondWithError(w, http.StatusForbidden, "电子见证者不能确认红牌，须人类确认")
		return
	}

	var req hostConfirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := dao.ConfirmHostPunishment(r.Context(), req.PunishmentUuid, user.Id); err != nil {
		respondWithError(w, http.StatusConflict, "确认失败："+err.Error())
		return
	}
	respondWithSuccess(w, "红牌已确认生效", map[string]any{"punishment_uuid": req.PunishmentUuid})
}

// ---------------------------------------------------------------------------
// 申诉与复核
// ---------------------------------------------------------------------------

type hostAppealRequest struct {
	AppealKind      string `json:"appeal_kind"` // punishment / mask / freeze
	TargetUuid      string `json:"target_uuid"`
	AppellantUserId string `json:"appellant_user_id"`
	Statement       string `json:"statement"`
}

// HandleHostAppeal 创建申诉记录。
func HandleHostAppeal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	sess, err := session(r)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	user, err := sess.User()
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	var req hostAppealRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if req.AppealKind != dao.HostAppealKindPunishment &&
		req.AppealKind != dao.HostAppealKindMask &&
		req.AppealKind != dao.HostAppealKindFreeze {
		respondWithError(w, http.StatusBadRequest, "申诉类型无效")
		return
	}
	b := dao.HostAppeal{
		AppealKind:      req.AppealKind,
		TargetUuid:      strings.TrimSpace(req.TargetUuid),
		AppellantUserId: user.Id,
		Statement:       req.Statement,
	}
	// 若提供了 appellant_user_id，则用其覆盖（主持人代申诉场景）。默认用登录用户。
	if strings.TrimSpace(req.AppellantUserId) != "" {
		if id, ok := parseIntOrFail(req.AppellantUserId, w); ok {
			b.AppellantUserId = id
		} else {
			return
		}
	}
	if b.TargetUuid == "" {
		respondWithError(w, http.StatusBadRequest, "target_uuid 不能为空")
		return
	}
	appeal, err := dao.CreateHostAppeal(r.Context(), b)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "创建申诉失败："+err.Error())
		return
	}
	respondWithSuccess(w, "申诉已提交", appeal)
}

type hostReviewAppealRequest struct {
	AppealUuid string `json:"appeal_uuid"`
	Status     string `json:"status"` // accepted / rejected
	Note       string `json:"note"`
}

// HandleHostAppealReview 由非处罚执行者的仲裁/复核角色复核申诉。
func HandleHostAppealReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	sess, err := session(r)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	user, err := sess.User()
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "请先登录")
		return
	}
	if !dao.IsVerifier(user.Id) {
		respondWithError(w, http.StatusForbidden, "只有见证者可复核申诉")
		return
	}
	var req hostReviewAppealRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := dao.ReviewHostAppeal(r.Context(), req.AppealUuid, user.Id, req.Status, req.Note); err != nil {
		respondWithError(w, http.StatusConflict, "复核失败："+err.Error())
		return
	}
	respondWithSuccess(w, "申诉复核完成", map[string]any{"appeal_uuid": req.AppealUuid, "status": req.Status})
}

// ---------------------------------------------------------------------------
// 申诉复核页面入口（HTML，见证者使用）
// ---------------------------------------------------------------------------

// hostAppealsPageData 是申诉复核页面渲染数据。
type hostAppealsPageData struct {
	SessUser dao.User
	Items    []dao.HostAppealView
}

// HandleHostAppealsPage 显示待复核的申诉列表（见证者入口）。
// GET /v1/host/appeals
func HandleHostAppealsPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	sess, err := session(r)
	if err != nil {
		http.Redirect(w, r, "/v1/login", http.StatusFound)
		return
	}
	user, err := sess.User()
	if err != nil {
		report(w, user, "请稍后再试。")
		return
	}
	if !dao.IsVerifier(user.Id) {
		report(w, user, "你好，您没有权限访问主持人申诉复核工作间。")
		return
	}

	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = dao.HostAppealStatusPending
	}
	items, err := dao.ListHostAppeals(r.Context(), status, 100)
	if err != nil {
		report(w, user, "读取申诉列表失败，请稍后再试。")
		return
	}

	pageData := hostAppealsPageData{SessUser: user, Items: items}
	generateHTML(w, &pageData, "layout", "navbar.private", "host.appeals")
}

// HandleHostAppealReviewPage 处理申诉复核表单提交（见证者使用）。
// POST /v1/host/appeal/review
func HandleHostAppealReviewPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	sess, err := session(r)
	if err != nil {
		http.Redirect(w, r, "/v1/login", http.StatusFound)
		return
	}
	user, err := sess.User()
	if err != nil {
		report(w, user, "请稍后再试。")
		return
	}
	if !dao.IsVerifier(user.Id) {
		report(w, user, "你好，您没有权限复核申诉。")
		return
	}

	if err := r.ParseForm(); err != nil {
		report(w, user, "表单解析失败。")
		return
	}
	appealUuid := strings.TrimSpace(r.PostFormValue("appeal_uuid"))
	status := strings.TrimSpace(r.PostFormValue("status"))
	note := strings.TrimSpace(r.PostFormValue("note"))
	if appealUuid == "" {
		report(w, user, "缺少申诉编号。")
		return
	}
	if status != dao.HostAppealStatusAccepted && status != dao.HostAppealStatusRejected {
		report(w, user, "复核状态无效。")
		return
	}
	if err := dao.ReviewHostAppeal(r.Context(), appealUuid, user.Id, status, note); err != nil {
		report(w, user, "复核失败："+err.Error())
		return
	}
	http.Redirect(w, r, "/v1/host/appeals", http.StatusSeeOther)
}

// ---------------------------------------------------------------------------
// 小工具
// ---------------------------------------------------------------------------

func parseIntOrFail(value string, w http.ResponseWriter) (int, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		respondWithError(w, http.StatusBadRequest, "缺少数字字段")
		return 0, false
	}
	id := 0
	if _, err := fmt.Sscanf(value, "%d", &id); err != nil || id <= 0 {
		respondWithError(w, http.StatusBadRequest, "数字字段无效")
		return 0, false
	}
	return id, true
}
