package dao

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
)

const (
	TeaSpeechStatusAtomic   = "atomic"
	TeaSpeechStatusMultiple = "multiple"
	TeaSpeechStatusUnclear  = "unclear"
)

// TeaSpeechAnalysis 是茶围、茶台、茶议、品味的统一多目标辅助分析结果。
type TeaSpeechAnalysis struct {
	Id              int
	Uuid            string
	SubjectType     string
	SubjectUuid     string
	Title           string
	Status          string
	CoreClaim       string
	SuggestedSplit  []string
	Clarifications  []string
	StanceSuitable  bool
	ProviderSummary string
	Confidence      float64
	InputHash       string
	Confirmed       bool
	CreatedAt       time.Time
	UpdatedAt       *time.Time
}

// TeaSpeechAnalysisPayload 是四类茶语模块共享的保守启发式输入。
type TeaSpeechAnalysisPayload struct {
	SubjectType string
	SubjectUuid string
	Title       string
	Text        string
}

var teaSpeechSplitPattern = regexp.MustCompile(`并且|同时|另外|以及|还需要|既.+又|并|或者|或|、|；|;|\n+`)

// AnalyzeTeaSpeech conservatively identifies whether the text appears to contain multiple independently actionable goals.
func AnalyzeTeaSpeech(subjectType, title, text string) TeaSpeechAnalysis {
	combined := strings.TrimSpace(title + " " + text)
	result := TeaSpeechAnalysis{
		SubjectType: subjectType,
		Title:       strings.TrimSpace(title),
		Status:      TeaSpeechStatusUnclear,
		Confidence:  0.35,
	}

	if len([]rune(combined)) < 8 {
		result.Clarifications = []string{"请用一句话说明希望促成的主要目标、主张或方案承诺。"}
		return result
	}

	parts := teaSpeechSplitPattern.Split(combined, -1)
	independentParts := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(strings.Trim(part, " ，,。.!！?？"))
		if len([]rune(part)) >= 4 {
			independentParts = append(independentParts, part)
		}
	}

	if len(independentParts) >= 2 {
		result.Status = TeaSpeechStatusMultiple
		result.SuggestedSplit = independentParts
		result.Clarifications = []string{"请确认这些事项是否应拆为多个茶围、茶台、茶议或品味；保留原文时仍会提示参与者注意。"}
		result.Confidence = 0.68
		result.StanceSuitable = subjectType == "thread" && len(independentParts) == 1
		return result
	}

	result.Status = TeaSpeechStatusAtomic
	result.CoreClaim = strings.TrimSpace(combined)
	result.Confidence = 0.72
	result.StanceSuitable = subjectType == "thread" || subjectType == "taste"
	if subjectType == "objective" {
		result.Clarifications = []string{"请确认这是否是本茶围唯一的主要愿景，并补充可观察的完成或进展标准。"}
	}
	return result
}

func (analysis *TeaSpeechAnalysis) CreateWithTx(ctx context.Context, tx *sql.Tx) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return tx.QueryRowContext(ctx, `
		INSERT INTO tea_speech_analyses (
			subject_type, subject_uuid, title, status, core_claim,
			suggested_split, clarifications, stance_suitable,
			provider_summary, confidence, input_hash
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id, uuid, confirmed, created_at, updated_at
	`, analysis.SubjectType, analysis.SubjectUuid, analysis.Title, analysis.Status,
		analysis.CoreClaim, strings.Join(analysis.SuggestedSplit, "\n"),
		strings.Join(analysis.Clarifications, "\n"), analysis.StanceSuitable,
		analysis.ProviderSummary, analysis.Confidence, analysis.InputHash,
	).Scan(&analysis.Id, &analysis.Uuid, &analysis.Confirmed, &analysis.CreatedAt, &analysis.UpdatedAt)
}

func GetLatestTeaSpeechAnalysis(ctx context.Context, subjectType, subjectUuid string) (TeaSpeechAnalysis, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var analysis TeaSpeechAnalysis
	var splitText, clarificationText sql.NullString
	err := DB.QueryRowContext(ctx, `
		SELECT id, uuid, subject_type, subject_uuid, title, status, core_claim,
		       COALESCE(suggested_split,''), COALESCE(clarifications,''), stance_suitable,
		       provider_summary, confidence, input_hash, confirmed, created_at, updated_at
		FROM tea_speech_analyses
		WHERE subject_type=$1 AND subject_uuid=$2
		ORDER BY created_at DESC, id DESC LIMIT 1
	`, subjectType, subjectUuid).Scan(
		&analysis.Id, &analysis.Uuid, &analysis.SubjectType, &analysis.SubjectUuid,
		&analysis.Title, &analysis.Status, &analysis.CoreClaim,
		&splitText, &clarificationText, &analysis.StanceSuitable,
		&analysis.ProviderSummary, &analysis.Confidence, &analysis.InputHash,
		&analysis.Confirmed, &analysis.CreatedAt, &analysis.UpdatedAt,
	)
	if err != nil {
		return analysis, err
	}
	if splitText.Valid && splitText.String != "" {
		analysis.SuggestedSplit = strings.Split(splitText.String, "\n")
	}
	if clarificationText.Valid && clarificationText.String != "" {
		analysis.Clarifications = strings.Split(clarificationText.String, "\n")
	}
	return analysis, nil
}

// TeaSpeechAnalysisModule is the shared interface implementation base for four subject modules.
type TeaSpeechAnalysisModule struct {
	taskType string
	subject  string
}

func (module TeaSpeechAnalysisModule) TaskType() string      { return module.taskType }
func (module TeaSpeechAnalysisModule) RequiredScope() string { return VerifierTaskTeaSpeechAnalysis }

func (module TeaSpeechAnalysisModule) Execute(ctx context.Context, identity VerifierIdentity, input VerifierTaskInput) (*VerifierTaskOutput, error) {
	payload, ok := input.Payload.(TeaSpeechAnalysisPayload)
	if !ok {
		return nil, errors.New("茶语分析输入格式无效")
	}
	analysis := AnalyzeTeaSpeech(module.subject, payload.Title, payload.Text)
	analysis.SubjectUuid = input.SubjectUuid
	analysis.InputHash = hashText(payload.Title + "\n" + payload.Text)
	analysis.ProviderSummary = "保守启发式；当前未调用云模型或外部资料检索。"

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
	if err = analysis.CreateWithTx(ctx, tx); err != nil {
		return nil, err
	}

	started := time.Now()
	record := VerifierWorkRecord{
		VerifierIdentityId: identity.Id,
		ExecutingUserId:    identity.UserId,
		TaskType:           VerifierTaskTeaSpeechAnalysis,
		SubjectType:        module.subject,
		SubjectUuid:        input.SubjectUuid,
		Action:             "suggest",
		Outcome:            VerifierOutcomeRecorded,
		Reason:             analysis.Status,
		EvidenceSummary:    "茶语多目标结构辅助分析；未替作者确认或修改目标",
		ModelFamily:        identity.ModelFamily,
		ModelVersion:       identity.ModelVersion,
		Provider:           identity.Provider,
		PolicyVersion:      identity.PolicyVersion,
		Confidence:         &analysis.Confidence,
		InputHash:          analysis.InputHash,
		StartedAt:          &started,
		FinishedAt:         ptrTime(time.Now()),
	}
	if err = record.CreateWithTx(ctx, tx); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	committed = true

	return &VerifierTaskOutput{
		SubjectType:     module.subject,
		SubjectUuid:     input.SubjectUuid,
		Action:          "suggest",
		Outcome:         VerifierOutcomeRecorded,
		Reason:          analysis.Status,
		EvidenceSummary: record.EvidenceSummary,
		Confidence:      &analysis.Confidence,
		InputHash:       analysis.InputHash,
		Result:          &analysis,
	}, nil
}

func ptrTime(value time.Time) *time.Time { return &value }

func init() {
	modules := []TeaSpeechAnalysisModule{
		{taskType: VerifierTaskTeaSpeechObjective, subject: "objective"},
		{taskType: VerifierTaskTeaSpeechProject, subject: "project"},
		{taskType: VerifierTaskTeaSpeechThread, subject: "thread"},
		{taskType: VerifierTaskTeaSpeechTaste, subject: "taste"},
	}
	for _, module := range modules {
		if err := RegisterVerifierTaskModule(module); err != nil {
			panic(err)
		}
	}
}
