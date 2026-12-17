package dto

// SubmitCheckInRequest carries the patient's answers keyed by question key
// (e.g. {"current_weight_lb":"188","on_glp1":"yes","glp1_months":"6"}).
type SubmitCheckInRequest struct {
	Answers map[string]string `json:"answers" binding:"required"`
}
