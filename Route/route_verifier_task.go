package route

import (
	"encoding/json"
	"net/http"
	"strings"

	dao "teachat/DAO"
)

type verifierTaskLeaseRequest struct {
	TaskType     string `json:"task_type"`
	SubjectType  string `json:"subject_type"`
	SubjectUuid  string `json:"subject_uuid"`
	LeaseSeconds int    `json:"lease_seconds"`
}

type verifierTaskReleaseRequest struct {
	TaskType      string `json:"task_type"`
	SubjectType   string `json:"subject_type"`
	SubjectUuid   string `json:"subject_uuid"`
	LeaseToken    string `json:"lease_token"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason"`
}

type verifierHotStandbyClaimRequest struct {
	TaskType     string `json:"task_type"`
	SubjectType  string `json:"subject_type"`
	SubjectUuid  string `json:"subject_uuid"`
	LeaseSeconds int    `json:"lease_seconds"`
}

type verifierOpinionStatusRequest struct {
	OpinionUuid string `json:"opinion_uuid"`
	Status      string `json:"status"`
}

// HandleVerifierTaskClaimAPI atomically claims a task lease for the current verifier identity.
func HandleVerifierTaskClaimAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	user, ok := verifierAPIUser(w, r)
	if !ok {
		return
	}
	var req verifierTaskLeaseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	lease, err := dao.ClaimVerifierTask(r.Context(), user.Id, strings.TrimSpace(req.TaskType), strings.TrimSpace(req.SubjectType), strings.TrimSpace(req.SubjectUuid), req.LeaseSeconds)
	if err != nil {
		respondWithError(w, http.StatusConflict, "作业认领失败："+err.Error())
		return
	}
	respondWithSuccess(w, "作业认领成功", lease)
}

// HandleVerifierTaskReleaseAPI releases or completes a lease only with the returned lease token.
func HandleVerifierTaskReleaseAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	user, ok := verifierAPIUser(w, r)
	if !ok {
		return
	}
	var req verifierTaskReleaseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if strings.TrimSpace(req.LeaseToken) == "" {
		respondWithError(w, http.StatusBadRequest, "租约令牌不能为空")
		return
	}
	if err := dao.ReleaseVerifierTask(r.Context(), user.Id, strings.TrimSpace(req.TaskType), strings.TrimSpace(req.SubjectType), strings.TrimSpace(req.SubjectUuid), strings.TrimSpace(req.LeaseToken), strings.TrimSpace(req.Status), strings.TrimSpace(req.FailureReason)); err != nil {
		respondWithError(w, http.StatusConflict, "作业租约释放失败："+err.Error())
		return
	}
	respondWithSuccess(w, "作业租约已更新", nil)
}

// HandleVerifierHotStandbyClaimAPI allows only member 4 to take over an expired or released lease.
func HandleVerifierHotStandbyClaimAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	user, ok := verifierAPIUser(w, r)
	if !ok {
		return
	}
	var req verifierHotStandbyClaimRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	lease, err := dao.ClaimHotStandbyVerifierTask(r.Context(), user.Id, strings.TrimSpace(req.TaskType), strings.TrimSpace(req.SubjectType), strings.TrimSpace(req.SubjectUuid), req.LeaseSeconds)
	if err != nil {
		respondWithError(w, http.StatusConflict, "热备用接手失败："+err.Error())
		return
	}
	respondWithSuccess(w, "热备用见证者已接手", lease)
}

// HandleVerifierOpinionsAPI returns independent opinions without ranking or merging them.
func HandleVerifierOpinionsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	if _, ok := verifierAPIUser(w, r); !ok {
		return
	}
	taskType := strings.TrimSpace(r.URL.Query().Get("task_type"))
	subjectType := strings.TrimSpace(r.URL.Query().Get("subject_type"))
	subjectUuid := strings.TrimSpace(r.URL.Query().Get("subject_uuid"))
	if taskType == "" || subjectType == "" || subjectUuid == "" {
		respondWithError(w, http.StatusBadRequest, "作业参数不完整")
		return
	}
	opinions, err := dao.ListIndependentOpinions(r.Context(), taskType, subjectType, subjectUuid)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "读取独立意见失败："+err.Error())
		return
	}
	respondWithSuccess(w, "独立意见列表", opinions)
}

// HandleVerifierOpinionStatusAPI adopts or rejects one independent opinion explicitly.
func HandleVerifierOpinionStatusAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	if _, ok := verifierAPIUser(w, r); !ok {
		return
	}
	var req verifierOpinionStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if strings.TrimSpace(req.OpinionUuid) == "" {
		respondWithError(w, http.StatusBadRequest, "独立意见UUID不能为空")
		return
	}
	if err := dao.SetIndependentOpinionStatus(r.Context(), strings.TrimSpace(req.OpinionUuid), strings.TrimSpace(req.Status)); err != nil {
		respondWithError(w, http.StatusConflict, "独立意见复核失败："+err.Error())
		return
	}
	respondWithSuccess(w, "独立意见状态已更新", nil)
}
