package dto

import (
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// CheckInShowIf mirrors a question's conditional-display rule for the fill UI.
type CheckInShowIf struct {
	Key    string `json:"key"`
	Equals string `json:"equals"`
}

// CheckInQuestionResponse is one code-defined question, serialized for the patient form.
type CheckInQuestionResponse struct {
	Key      string         `json:"key"`
	Question string         `json:"question"`
	Type     string         `json:"type"`
	ShowIf   *CheckInShowIf `json:"show_if,omitempty"`
}

// CheckInAnswerResponse is one stored self-describing answer.
type CheckInAnswerResponse struct {
	Key      string `json:"key"`
	Question string `json:"question"`
	Type     string `json:"type"`
	Answer   string `json:"answer"`
}

// CheckInResponse is the patient's current check-in: status + due date, plus either the
// questions to answer (pending) or the answers already given (submitted).
type CheckInResponse struct {
	ID            string                    `json:"id"`
	CycleIndex    int                       `json:"cycle_index"`
	SchemaVersion int                       `json:"schema_version"`
	Status        string                    `json:"status"`
	DueAt         time.Time                 `json:"due_at"`
	SubmittedAt   *time.Time                `json:"submitted_at,omitempty"`
	Questions     []CheckInQuestionResponse `json:"questions,omitempty"`
	Answers       []CheckInAnswerResponse   `json:"answers,omitempty"`
}

// PhysicianCheckInItemResponse is one continuation-queue card for the physician: basic
// patient info + weight-since-start. The full Q&A comes from the per-patient history call.
type PhysicianCheckInItemResponse struct {
	CheckInID        string     `json:"check_in_id"`
	PatientID        string     `json:"patient_id"`
	PatientName      string     `json:"patient_name"`
	State            string     `json:"state"`
	Product          string     `json:"product,omitempty"`
	DoseStrength     string     `json:"dose_strength,omitempty"`
	BoxSequence      int        `json:"box_sequence,omitempty"`
	CycleIndex       int        `json:"cycle_index"`
	SubmittedAt      *time.Time `json:"submitted_at,omitempty"`
	BaselineWeightLb *float64   `json:"baseline_weight_lb,omitempty"`
	CurrentWeightLb  *float64   `json:"current_weight_lb,omitempty"`
	WeightChangeLb   *float64   `json:"weight_change_lb,omitempty"` // current - baseline (negative = loss)
}

func NewCheckInResponse(ci *domain.CheckIn, questions []CheckInQuestionResponse) CheckInResponse {
	resp := CheckInResponse{
		ID:            ci.ID.String(),
		CycleIndex:    ci.CycleIndex,
		SchemaVersion: ci.SchemaVersion,
		Status:        string(ci.Status),
		DueAt:         ci.DueAt,
		SubmittedAt:   ci.SubmittedAt,
		Questions:     questions,
	}
	for _, a := range ci.Answers {
		resp.Answers = append(resp.Answers, CheckInAnswerResponse(a))
	}
	return resp
}
