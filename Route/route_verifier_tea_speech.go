package route

import (
	"encoding/json"
	"net/http"
	"strings"

	dao "teachat/DAO"
)

type teaSpeechAnalysisRequest struct {
	SubjectType string `json:"subject_type"`
	SubjectUuid string `json:"subject_uuid"`
}

// HandleTeaSpeechAnalysisAPI invokes the appropriate tea-speech submodule and persists an advisory result.
func HandleTeaSpeechAnalysisAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "请求方法错误")
		return
	}
	user, ok := verifierAPIUser(w, r)
	if !ok {
		return
	}

	var req teaSpeechAnalysisRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.SubjectType = strings.ToLower(strings.TrimSpace(req.SubjectType))
	req.SubjectUuid = strings.TrimSpace(req.SubjectUuid)
	if req.SubjectUuid == "" {
		respondWithError(w, http.StatusBadRequest, "茶语对象UUID不能为空")
		return
	}

	var title, text, taskType string
	switch req.SubjectType {
	case "objective":
		var objective dao.Objective
		objective.Uuid = req.SubjectUuid
		if err := objective.GetByUuid(); err != nil {
			respondWithError(w, http.StatusNotFound, "未能找到指定茶围")
			return
		}
		title, text = objective.Title, objective.Body
		taskType = dao.VerifierTaskTeaSpeechObjective
	case "project":
		project := dao.Project{Uuid: req.SubjectUuid}
		if err := project.GetByUuid(); err != nil {
			respondWithError(w, http.StatusNotFound, "未能找到指定茶台")
			return
		}
		title, text = project.Title, project.Body
		taskType = dao.VerifierTaskTeaSpeechProject
	case "thread":
		thread, err := dao.GetThreadByUUID(req.SubjectUuid)
		if err != nil {
			respondWithError(w, http.StatusNotFound, "未能找到指定茶议")
			return
		}
		title, text = thread.Title, thread.Body
		taskType = dao.VerifierTaskTeaSpeechThread
	case "taste":
		post := dao.Post{Uuid: req.SubjectUuid}
		if err := post.GetByUuid(); err != nil {
			respondWithError(w, http.StatusNotFound, "未能找到指定品味")
			return
		}
		text = post.Body
		taskType = dao.VerifierTaskTeaSpeechTaste
	default:
		respondWithError(w, http.StatusBadRequest, "不支持的茶语对象类型，subject_type只能为objective、project、thread或taste")
		return
	}

	output, err := dao.ExecuteVerifierTask(r.Context(), user.Id, taskType, dao.VerifierTaskInput{
		SubjectType: req.SubjectType,
		SubjectUuid: req.SubjectUuid,
		Action:      "suggest",
		Payload: dao.TeaSpeechAnalysisPayload{
			SubjectType: req.SubjectType,
			SubjectUuid: req.SubjectUuid,
			Title:       title,
			Text:        text,
		},
	})
	if err != nil {
		respondWithError(w, http.StatusConflict, "茶语分析未能完成："+err.Error())
		return
	}
	analysis, ok := output.Result.(*dao.TeaSpeechAnalysis)
	if !ok {
		respondWithError(w, http.StatusInternalServerError, "茶语分析模块未返回有效结果")
		return
	}

	respondWithSuccess(w, "茶语多目标辅助分析完成", analysis)
}
