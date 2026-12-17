package domain

import (
	"time"

	"github.com/google/uuid"
)

// Server-owned one-time add-on fees, charged on the first invoice at approval when
// the patient opted in at checkout. Never taken from the client.
const (
	PriorityReviewFeeCents     = 4995
	ShippingProtectionFeeCents = 395
)

type SubscriptionStatus string

const (
	// Pending: subscription created at checkout, first charge not yet confirmed.
	SubscriptionStatusPending  SubscriptionStatus = "pending"
	SubscriptionStatusActive   SubscriptionStatus = "active"
	SubscriptionStatusPaused   SubscriptionStatus = "paused"
	SubscriptionStatusCanceled SubscriptionStatus = "canceled"
	SubscriptionStatusPastDue  SubscriptionStatus = "past_due"
	// Refunded: physician rejected; the charge was refunded (minus the doctor fee).
	SubscriptionStatusRefunded SubscriptionStatus = "refunded"
)

// Subscription is a patient's recurring plan. Created (pending) at checkout, flipped
// active by the Stripe webhook. The Stripe*/DoctorFee fields are internal (json:"-"):
// StripeCustomerID + StripePaymentIntentID drive renewals/refunds server-side.
type Subscription struct {
	ID                    uuid.UUID          `json:"id"`
	PatientID             uuid.UUID          `json:"patient_id"`
	CaseID                *uuid.UUID         `json:"case_id,omitempty"`
	Plan                  Plan               `json:"plan"`
	Product               Product            `json:"product"`
	Status                SubscriptionStatus `json:"status"`
	AmountCents           int                `json:"amount_cents"`
	DoctorFeeCents        int                `json:"-"`
	StartedAt             time.Time          `json:"started_at"`
	CurrentPeriodEnd      *time.Time         `json:"current_period_end,omitempty"`
	StripeCustomerID      *string            `json:"-"`
	StripeSubscriptionID  *string            `json:"stripe_subscription_id,omitempty"`
	StripePaymentIntentID *string            `json:"-"`
	// Charge-on-approval: card saved at checkout, charged on approval.
	StripeSetupIntentID   *string            `json:"-"`
	StripePaymentMethodID *string            `json:"-"`
	CardLast4             *string            `json:"card_last4,omitempty"`
	CardBrand             *string            `json:"card_brand,omitempty"`
	PriorityReview        bool               `json:"-"`
	ShippingProtection    bool               `json:"-"`
	CreatedAt             time.Time          `json:"created_at"`
	UpdatedAt             time.Time          `json:"updated_at"`
}
