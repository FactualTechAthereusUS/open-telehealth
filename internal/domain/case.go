package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type CaseType string

const (
	CaseTypeNew CaseType = "new"
	// CaseTypeReorder is any box after the first (month 2 of a monthly plan, box 2 of
	// a 6-month plan, etc.). It is still a freshly e-signed, brand-new Rx — the name is
	// our internal label, NOT the pharmacy's "refill" (LifeFile honors no refills).
	CaseTypeReorder CaseType = "reorder"
)

type CaseStatus string

const (
	// Pre-review draft-flow statuses (assessment-first).
	CaseStatusDraft           CaseStatus = "draft"
	CaseStatusAwaitingPayment CaseStatus = "awaiting_payment"

	CaseStatusAwaitingDoctorReview    CaseStatus = "awaiting_doctor_review"
	CaseStatusAwaitingInfo            CaseStatus = "awaiting_info"
	CaseStatusAwaitingPatientResponse CaseStatus = "awaiting_patient_response"
	// A gated reorder box whose payment has landed (case created with its
	// stripe_invoice_id) but held out of the review queue until the patient's
	// 90-day check-in is approved — then it is signed.
	CaseStatusAwaitingCheckin CaseStatus = "awaiting_checkin"
	CaseStatusApproved        CaseStatus = "approved"
	CaseStatusRejected                CaseStatus = "rejected"
	CaseStatusCompleted               CaseStatus = "completed"
)

type FlagStatus string

const (
	FlagStatusNone   FlagStatus = "none"
	FlagStatusRed    FlagStatus = "red"
	FlagStatusYellow FlagStatus = "yellow"
)

type CaseDecision string

const (
	CaseDecisionApproved    CaseDecision = "approved"
	CaseDecisionRejected    CaseDecision = "rejected"
	CaseDecisionRequestInfo CaseDecision = "request_info"
)

type Product string

const (
	ProductSemaInjectable Product = "sema_injectable"
	ProductTirzInjectable Product = "tirz_injectable"
)

type Plan string

const (
	PlanMonthly     Plan = "monthly"
	PlanThreeMonth  Plan = "three_month"
	PlanSixMonth    Plan = "six_month"
	PlanTwelveMonth Plan = "twelve_month"
)

// DaysSupplyForPlan is the box days-supply a plan locks and the ladder it draws
// from: monthly ships a 28-day box; every multi-month plan ships one 84-day box now
// (further boxes are future refill cases, not a longer first fill).
// InfoRequest is one round of the request-info Q&A thread stored on the case.
// Answer fields stay nil while the round is open (patient hasn't replied yet).
type InfoRequest struct {
	Question   string     `json:"question"`
	AskedAt    time.Time  `json:"asked_at"`
	Answer     *string    `json:"answer,omitempty"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
}

// ParseInfoRequests decodes the raw jsonb thread; empty or invalid input → nil.
func ParseInfoRequests(raw json.RawMessage) []InfoRequest {
	if len(raw) == 0 {
		return nil
	}
	var out []InfoRequest
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func DaysSupplyForPlan(p Plan) int {
	if p == PlanMonthly {
		return 28
	}
	return 84
}

// RejectReasonCode values are validated at the app layer (no DB CHECK) because
// the list is pending medical-director sign-off. Keep in sync with the flag engine.
type RejectReasonCode string

const (
	RejectBMIBelowThreshold                RejectReasonCode = "bmi_below_threshold"
	RejectContraindicationMTCMEN2          RejectReasonCode = "absolute_contraindication_mtc_men2"
	RejectContraindicationHypersensitivity RejectReasonCode = "absolute_contraindication_hypersensitivity"
	RejectContraindicationPregnancy        RejectReasonCode = "absolute_contraindication_pregnancy_breastfeeding"
	RejectContraindicationPancreatitis     RejectReasonCode = "absolute_contraindication_active_pancreatitis"
	RejectContraindicationType1Diabetes    RejectReasonCode = "absolute_contraindication_type1_diabetes"
	RejectStateNotServed                   RejectReasonCode = "state_not_served"
	RejectGLP1DoseMismatch                 RejectReasonCode = "glp1_dose_mismatch"
	RejectIncompleteIntake                 RejectReasonCode = "incomplete_intake"
	RejectOther                            RejectReasonCode = "other"
)

type Case struct {
	ID        uuid.UUID  `json:"id"`
	PatientID uuid.UUID  `json:"patient_id"`
	IntakeID  *uuid.UUID `json:"intake_id,omitempty"`

	Type          CaseType   `json:"type"`
	Status        CaseStatus `json:"status"`
	AssignedState string     `json:"assigned_state"`

	// SubscriptionID groups every box of a plan under one subscription; nil on legacy
	// cases created before the link existed. BoxSequence is which box this is (1 = the
	// first/new case, 2 = the first reorder, ...) and drives the dose the ladder advances to.
	SubscriptionID *uuid.UUID `json:"subscription_id,omitempty"`
	BoxSequence    int        `json:"box_sequence"`

	Product Product `json:"product"`
	Plan    Plan    `json:"plan"`

	FlagStatus   FlagStatus      `json:"flag_status"`
	FlagSnapshot json.RawMessage `json:"flag_snapshot"`

	ReviewedBy       *uuid.UUID    `json:"reviewed_by,omitempty"`
	ReviewedAt       *time.Time    `json:"reviewed_at,omitempty"`
	Decision         *CaseDecision `json:"decision,omitempty"`
	RejectReasonCode *string       `json:"reject_reason_code,omitempty"`
	RejectReasonText *string       `json:"reject_reason_text,omitempty"`
	PhysicianNote    *string       `json:"physician_note,omitempty"`
	// InfoRequests is the request-info Q&A thread (raw jsonb array of InfoRequest).
	InfoRequests json.RawMessage `json:"info_requests,omitempty"`

	// Sticky-claim: the physician who owns this case (first to decide it), and when.
	AssignedPhysicianID *uuid.UUID `json:"assigned_physician_id,omitempty"`
	ClaimedAt           *time.Time `json:"claimed_at,omitempty"`

	SubmittedAt time.Time `json:"submitted_at"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
