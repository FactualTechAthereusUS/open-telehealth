package dto

// ApproveCaseRequest is the body for POST /cases/:id/approve. All fields optional;
// dose_step_index overrides the default start-dose (e.g. a prior-GLP-1 patient
// starting on a higher rung).
type ApproveCaseRequest struct {
	DoseStepIndex *int `json:"dose_step_index"`
	// ClinicalDifferenceStatement is the physician's (possibly edited) 503A
	// significant-difference note. Blank/omitted falls back to the default.
	ClinicalDifferenceStatement *string `json:"clinical_difference_statement"`
}

// RejectCaseRequest is the body for POST /cases/:id/reject.
type RejectCaseRequest struct {
	ReasonCode string  `json:"reason_code" binding:"required"`
	ReasonText *string `json:"reason_text"`
	Note       *string `json:"note"`
}

// RequestInfoCaseRequest is the body for POST /cases/:id/request-info.
type RequestInfoCaseRequest struct {
	Note *string `json:"note"`
}
