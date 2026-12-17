package dto

import (
	"encoding/json"
	"time"
)

// AttributionInput is the first-touch ad-click blob the browser captured on
// landing (from attribution.ts). Optional; all fields nullable. No PHI.
type AttributionInput struct {
	Fbclid         *string    `json:"fbclid"`
	Gclid          *string    `json:"gclid"`
	Ttclid         *string    `json:"ttclid"`
	UtmSource      *string    `json:"utm_source"`
	UtmMedium      *string    `json:"utm_medium"`
	UtmCampaign    *string    `json:"utm_campaign"`
	UtmContent     *string    `json:"utm_content"`
	UtmTerm        *string    `json:"utm_term"`
	UtmID          *string    `json:"utm_id"`
	AffiliateRef   *string    `json:"affiliate_ref"`
	LandingURL     *string    `json:"landing_url"`
	LandingReferer *string    `json:"landing_referer"`
	LandingAt      *time.Time `json:"landing_at"`
}

// SubmitRequest carries the full client-side intake in one shot: the camelCase
// form answers (including identity) collected across the whole funnel, plus the
// optional first-touch ad attribution.
type SubmitRequest struct {
	Answers     json.RawMessage   `json:"answers"`
	Attribution *AttributionInput `json:"attribution"`
	// Meta ad-tracking, resolved in the browser (same pair the checkout sends).
	// Optional — organic visitors have neither. Used only to raise the CAPI match
	// rate on the Lead event; never stored against the intake answers.
	Fbc *string `json:"fbc"`
	Fbp *string `json:"fbp"`
}

// CheckoutRequest completes the (stubbed) payment for the logged-in patient's
// awaiting_payment case; Plan is the chosen billing plan.
type CheckoutRequest struct {
	Product string `json:"product" binding:"required"`
	Plan    string `json:"plan" binding:"required"`
	// Shipping address (optional during rollout; the pharmacy send needs it).
	ShipStreet string `json:"ship_street"`
	ShipApt    string `json:"ship_apt"`
	ShipCity   string `json:"ship_city"`
	ShipState  string `json:"ship_state"`
	ShipZip    string `json:"ship_zip"`
	// Optional one-time upsells added to the first charge. Amounts are server-owned,
	// never taken from the client. PriorityReview = "front of the line" review;
	// ShippingProtection = shipping insurance.
	PriorityReview     bool `json:"priority_review"`
	ShippingProtection bool `json:"shipping_protection"`
	// Meta ad-tracking, resolved in the browser at checkout (guide §6d). Optional.
	// Stored in meta_attribution and sent to Meta with InitiateCheckout + Purchase.
	Fbc *string `json:"fbc"`
	Fbp *string `json:"fbp"`
}

// CheckoutResponse returns the Stripe client secret the browser confirms the first
// charge with (via the Payment Element). The case advances to review only after the
// payment webhook — never from the browser.
type CheckoutResponse struct {
	ClientSecret string `json:"client_secret"`
}

// CheckEmailRequest is the screen-1 call: is this email available? FirstName is
// optional and only used to enrich the captured retargeting lead.
type CheckEmailRequest struct {
	Email     string `json:"email" binding:"required"`
	FirstName string `json:"first_name"`
}

// DisqualifyLeadRequest marks a mid-funnel lead permanently ineligible after a
// client-side hard stop (e.g. MTC/MEN2 or a prior GLP-1 allergic reaction) so it's
// excluded from win-back. Reason is the stop code, stored for analytics.
type DisqualifyLeadRequest struct {
	Email  string `json:"email" binding:"required"`
	Reason string `json:"reason"`
}

// AnswerInfoRequestRequest is the patient's reply to the physician's open
// request-info question on their case.
type AnswerInfoRequestRequest struct {
	Answer string `json:"answer" binding:"required"`
}
