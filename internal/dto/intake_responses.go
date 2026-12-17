package dto

import (
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// PlanPriceResponse is one public (product, plan) price for the checkout display.
// Amounts are in cents. RenewalPriceCents is set only for the monthly plan. The
// doctor fee is deliberately NOT exposed — it's internal economics, never shown to
// the customer; the refund math reads it server-side.
type PlanPriceResponse struct {
	Product           string `json:"product"`
	Plan              string `json:"plan"`
	CycleMonths       int    `json:"cycle_months"`
	PriceCents        int    `json:"price_cents"`
	RenewalPriceCents *int   `json:"renewal_price_cents,omitempty"`
}

// PricesResponse is the public price list plus the flat, server-owned add-on fees
// the checkout displays. The fees are flat (not per-plan), so they sit beside the
// list rather than being repeated on every row.
type PricesResponse struct {
	Plans []PlanPriceResponse `json:"plans"`
	// One-time server-owned add-on fees. The client displays these; the charge
	// itself always uses the server's own values.
	PriorityReviewFeeCents     int `json:"priority_review_fee_cents"`
	ShippingProtectionFeeCents int `json:"shipping_protection_fee_cents"`
}

func NewPricesResponse(prices []*domain.PlanPrice, priorityReviewFeeCents, shippingProtectionFeeCents int) PricesResponse {
	return PricesResponse{
		Plans:                      NewPlanPricesResponse(prices),
		PriorityReviewFeeCents:     priorityReviewFeeCents,
		ShippingProtectionFeeCents: shippingProtectionFeeCents,
	}
}

func NewPlanPricesResponse(prices []*domain.PlanPrice) []PlanPriceResponse {
	out := make([]PlanPriceResponse, 0, len(prices))
	for _, p := range prices {
		out = append(out, PlanPriceResponse{
			Product:           string(p.Product),
			Plan:              string(p.Plan),
			CycleMonths:       p.CycleMonths,
			PriceCents:        p.PriceCents,
			RenewalPriceCents: p.RenewalPriceCents,
		})
	}
	return out
}

// CaseSummaryResponse is the compact case shape returned to the intake funnel /
// patient portal (no physician-only fields).
type CaseSummaryResponse struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	Type        string    `json:"type"`
	Product     string    `json:"product"`
	Plan        string    `json:"plan"`
	FlagStatus  string    `json:"flag_status"`
	SubmittedAt time.Time `json:"submitted_at"`
}

func NewCaseSummaryResponse(c *domain.Case) CaseSummaryResponse {
	return CaseSummaryResponse{
		ID:          c.ID.String(),
		Status:      string(c.Status),
		Type:        string(c.Type),
		Product:     string(c.Product),
		Plan:        string(c.Plan),
		FlagStatus:  string(c.FlagStatus),
		SubmittedAt: c.SubmittedAt,
	}
}

// MyCaseResponse is the patient portal's own case + identity + weight metrics.
type MyCaseResponse struct {
	Case    CaseSummaryResponse `json:"case"`
	Patient MyCasePatient       `json:"patient"`
	Weight  *MyCaseWeight       `json:"weight,omitempty"`
}

type MyCasePatient struct {
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Email     string    `json:"email"`
	ShipState string    `json:"ship_state"`
	JoinedAt  time.Time `json:"joined_at"`
}

// MyCaseWeight is the patient's weight snapshot. CurrentLb equals StartLb until a
// weight-tracking backend exists (check-ins are client-only today). GoalLb comes
// from the intake answers.
type MyCaseWeight struct {
	StartLb   *float64 `json:"start_lb,omitempty"`
	CurrentLb *float64 `json:"current_lb,omitempty"`
	GoalLb    *float64 `json:"goal_lb,omitempty"`
}

func NewMyCaseResponse(c *domain.Case, p *domain.Patient, intake *domain.Intake, goalLb *float64) MyCaseResponse {
	res := MyCaseResponse{
		Case: NewCaseSummaryResponse(c),
		Patient: MyCasePatient{
			FirstName: p.FirstName,
			LastName:  p.LastName,
			Email:     p.Email,
			ShipState: p.ShipState,
			JoinedAt:  p.CreatedAt,
		},
	}
	if intake != nil {
		start := intake.WeightLb
		res.Weight = &MyCaseWeight{
			StartLb:   &start,
			CurrentLb: &start, // no weight-tracking source yet
			GoalLb:    goalLb,
		}
	}
	return res
}

// MySubscriptionResponse is the patient portal's own plan: product, plan tier,
// status, and the server-owned price. Billing fields fill in once Stripe is wired.
type MySubscriptionResponse struct {
	ID               string     `json:"id"`
	Product          string     `json:"product"`
	Plan             string     `json:"plan"`
	Status           string     `json:"status"`
	AmountCents      int        `json:"amount_cents"`
	StartedAt        time.Time  `json:"started_at"`
	CurrentPeriodEnd *time.Time `json:"current_period_end,omitempty"`
	CardLast4        *string    `json:"card_last4,omitempty"`
	CardBrand        *string    `json:"card_brand,omitempty"`
}

func NewMySubscriptionResponse(s *domain.Subscription) MySubscriptionResponse {
	return MySubscriptionResponse{
		ID:               s.ID.String(),
		Product:          string(s.Product),
		Plan:             string(s.Plan),
		Status:           string(s.Status),
		AmountCents:      s.AmountCents,
		StartedAt:        s.StartedAt,
		CurrentPeriodEnd: s.CurrentPeriodEnd,
		CardLast4:        s.CardLast4,
		CardBrand:        s.CardBrand,
	}
}

// ---- Patient "My Cases" (list + detail) ----

// MyCaseListItemResponse is one row of the patient's own case list. Status is the
// canonical UI status (in_review / needs_info / approved / denied / completed).
type MyCaseListItemResponse struct {
	ID            string    `json:"id"`
	Product       string    `json:"product"`
	Plan          string    `json:"plan"`
	Type          string    `json:"type"`
	Status        string    `json:"status"`
	PhysicianName *string   `json:"physician_name,omitempty"`
	SubmittedAt   time.Time `json:"submitted_at"`
}

type MyCasePhysicianResponse struct {
	Name        string `json:"name"`
	Credentials string `json:"credentials"`
	Specialty   string `json:"specialty"`
}

type MyCaseIntakeField struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type MyCaseIntakeSection struct {
	Section string              `json:"section"`
	Fields  []MyCaseIntakeField `json:"fields"`
}

type MyCaseWeightResponse struct {
	StartLb   *float64 `json:"start_lb,omitempty"`
	CurrentLb *float64 `json:"current_lb,omitempty"`
	GoalLb    *float64 `json:"goal_lb,omitempty"`
}

// MyCaseDetailResponse is the patient's own case with intake answers, the assigned
// physician (nil until claimed), and the weight snapshot. PhysicianNote carries the
// doctor's request-info question so the patient knows exactly what to provide.
type MyCaseDetailResponse struct {
	MyCaseListItemResponse
	Physician     *MyCasePhysicianResponse `json:"physician,omitempty"`
	PhysicianNote *string                  `json:"physician_note,omitempty"`
	// InfoRequests is the request-info Q&A thread, oldest first. While the case
	// is needs_info the last round is the open question the patient must answer.
	InfoRequests []domain.InfoRequest  `json:"info_requests,omitempty"`
	Weight       *MyCaseWeightResponse `json:"weight,omitempty"`
	Intake       []MyCaseIntakeSection `json:"intake"`
	Notes        []MyCaseTreatmentNote `json:"notes,omitempty"`
}

// MyCaseTreatmentNote is a physician's treatment note shown in the patient's
// "Treatment notes for you" block. Matches the frontend TreatmentNote shape.
type MyCaseTreatmentNote struct {
	ID     string    `json:"id"`
	Date   time.Time `json:"date"`
	Author string    `json:"author,omitempty"`
	Body   string    `json:"body"`
}

// CheckEmailResponse reports whether an email is still available for signup.
type CheckEmailResponse struct {
	Available bool `json:"available"`
}

// SubmitResponse is returned when the client-side intake is submitted: the
// freshly-provisioned + auto-logged-in patient, their new case, and the access
// token (the session is primarily carried by the HttpOnly bl_session cookie).
type SubmitResponse struct {
	User   UserResponse        `json:"user"`
	Case   CaseSummaryResponse `json:"case"`
	Tokens TokensResponse      `json:"tokens"`
}
