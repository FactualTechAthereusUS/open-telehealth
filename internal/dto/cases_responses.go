package dto

import (
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

type QueueItemResponse struct {
	ID          string    `json:"id"`
	PatientName string    `json:"patient_name"`
	Age         int       `json:"age"`
	Sex         string    `json:"sex"`
	Product     string    `json:"product"`
	BMI         *float64  `json:"bmi,omitempty"`
	State       string    `json:"state"`
	FlagStatus  string    `json:"flag_status"`
	FlagSummary string    `json:"flag_summary,omitempty"`
	Type        string    `json:"type"`
	Status      string    `json:"status"`
	SubmittedAt time.Time `json:"submitted_at"`
}

type QueueCountsResponse struct {
	Total         int `json:"total"`
	Red           int `json:"red"`
	Yellow        int `json:"yellow"`
	ReviewedToday int `json:"reviewed_today"`
}

type QueueResponse struct {
	Counts QueueCountsResponse `json:"counts"`
	Items  []QueueItemResponse `json:"items"`
}

// ---- Case review (physician cockpit) ----

type ReviewResponse struct {
	Case        ReviewCaseResponse        `json:"case"`
	Patient     ReviewPatientResponse     `json:"patient"`
	Eligibility ReviewEligibilityResponse `json:"eligibility"`
	Flags       []ReviewFlagResponse      `json:"flags"`
	Intake      ReviewIntakeResponse      `json:"intake"`
	// InfoRequests is the request-info Q&A thread, oldest first (open round last).
	InfoRequests []domain.InfoRequest `json:"info_requests,omitempty"`
	Suggested    *SuggestedRxResponse `json:"suggested"`
}

type ReviewCaseResponse struct {
	ID          string    `json:"id"`
	Product     string    `json:"product"`
	Plan        string    `json:"plan"`
	Type        string    `json:"type"`
	Status      string    `json:"status"`
	FlagStatus  string    `json:"flag_status"`
	SubmittedAt time.Time `json:"submitted_at"`
}

type ReviewPatientResponse struct {
	Name  string `json:"name"`
	Age   int    `json:"age"`
	Sex   string `json:"sex"`
	State string `json:"state"`
}

type ReviewEligibilityResponse struct {
	BMI           float64  `json:"bmi"`
	HeightIn      float64  `json:"height_in"`
	WeightLb      float64  `json:"weight_lb"`
	Qualifies     bool     `json:"qualifies"`
	Comorbidities []string `json:"comorbidities"`
}

type ReviewFlagResponse struct {
	Level      string `json:"level"`
	Code       string `json:"code"`
	Summary    string `json:"summary"`
	RejectCode string `json:"reject_code,omitempty"`
}

// ReviewIntakeResponse groups the intake into the clinical sections the review
// screen renders. Each section is a flat label→value list so the frontend can
// render it without knowing the schema.
type ReviewIntakeResponse struct {
	Contraindications []IntakeField `json:"contraindications"`
	GLP1History       []IntakeField `json:"glp1_history"`
	MedsAndHistory    []IntakeField `json:"meds_and_history"`
	Vitals            []IntakeField `json:"vitals"`
}

type IntakeField struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type SuggestedRxResponse struct {
	Molecule     string             `json:"molecule"`
	Pharmacy     string             `json:"pharmacy"`
	Carrier      string             `json:"carrier"`
	SKU          string             `json:"sku"`
	Dose         DoseStepResponse   `json:"dose"`
	Ladder       []DoseStepResponse `json:"ladder"`
	Alternatives []AltFormResponse  `json:"alternatives"`
	// ClinicalDifferenceStatement pre-fills the physician's 503A significant-
	// difference box; the physician may edit it before signing.
	ClinicalDifferenceStatement string `json:"clinical_difference_statement"`
}

type DoseStepResponse struct {
	Label      string `json:"label"`
	DrugName   string `json:"drug_name"`
	Strength   string `json:"strength"`
	QtyML      int    `json:"qty_ml"`
	DaysSupply int    `json:"days_supply"`
	Sig        string `json:"sig"`
	// Lines is the option's drug-line breakdown, present only for multi-line options
	// (sema Version 1 = 3 lines). Single-line options render from the fields above.
	Lines []RxLineResponse `json:"lines,omitempty"`
}

// RxLineResponse is one drug line of a dose option or prescription.
type RxLineResponse struct {
	Label      string `json:"label"`
	DrugName   string `json:"drug_name"`
	Strength   string `json:"strength"`
	QtyML      int    `json:"qty_ml"`
	DaysSupply int    `json:"days_supply"`
	Sig        string `json:"sig"`
}

type AltFormResponse struct {
	Pharmacy string `json:"pharmacy"`
	Carrier  string `json:"carrier"`
	SKU      string `json:"sku"`
}

// ---- Decision (approve / reject / request-info) ----

// CaseDecisionResponse is returned by the decision endpoints: the updated case,
// plus the created prescription on approval.
type CaseDecisionResponse struct {
	Case         *domain.Case          `json:"case"`
	Prescription *PrescriptionResponse `json:"prescription,omitempty"`
}

// PrescriptionResponse is the created Rx, including the e-sign proof. Lines is the
// authoritative drug-line breakdown (1 for monthly / consolidated tirz, 3 for sema
// Version 1); the flat fields above mirror the headline (first) line.
type PrescriptionResponse struct {
	ID                string           `json:"id"`
	CaseID            string           `json:"case_id"`
	Molecule          string           `json:"molecule"`
	Strength          string           `json:"strength"`
	Carrier           string           `json:"carrier"`
	Sig               string           `json:"sig"`
	Quantity          int              `json:"quantity"`
	DaysSupply        int              `json:"days_supply"`
	Pharmacy          string           `json:"pharmacy"`
	PharmacyProductID string           `json:"pharmacy_product_id,omitempty"`
	Lines             []RxLineResponse `json:"lines,omitempty"`
	EsignSignedAt     time.Time        `json:"esign_signed_at"`
	EsignContentHash  string           `json:"esign_content_hash"`
}
