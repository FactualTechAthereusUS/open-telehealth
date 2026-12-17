package domain

import (
	"time"

	"github.com/google/uuid"
)

// Payment is one paid Stripe invoice — a row of the patient's billing history.
// Written by the invoice.paid webhook; amount is the real charged total
// (including one-time addons), not the recurring plan price.
type Payment struct {
	ID               uuid.UUID `json:"id"`
	StripeInvoiceID  string    `json:"-"`
	PatientID        uuid.UUID `json:"patient_id"`
	SubscriptionID   uuid.UUID `json:"subscription_id"`
	AmountCents      int       `json:"amount_cents"`
	HostedInvoiceURL *string   `json:"hosted_invoice_url,omitempty"`
	PaidAt           time.Time `json:"paid_at"`
	CreatedAt        time.Time `json:"created_at"`
}
