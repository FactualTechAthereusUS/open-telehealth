package dto

import (
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// BillingHistoryItem is one row of the portal's billing history. status is
// "paid" (a recorded Stripe invoice; receipt_url is Stripe's hosted receipt)
// or "upcoming" (derived from the live subscription's next charge).
type BillingHistoryItem struct {
	AmountCents int       `json:"amount_cents"`
	Date        time.Time `json:"date"`
	Status      string    `json:"status"`
	ReceiptURL  *string   `json:"receipt_url,omitempty"`
}

type MyBillingHistoryResponse struct {
	Items []BillingHistoryItem `json:"items"`
}

// NewMyBillingHistoryResponse renders the upcoming charge (if an active
// subscription has a next period end) followed by paid rows, newest first.
func NewMyBillingHistoryResponse(payments []domain.Payment, sub *domain.Subscription) MyBillingHistoryResponse {
	items := make([]BillingHistoryItem, 0, len(payments)+1)
	if sub != nil && sub.Status == domain.SubscriptionStatusActive && sub.CurrentPeriodEnd != nil {
		items = append(items, BillingHistoryItem{
			AmountCents: sub.AmountCents,
			Date:        *sub.CurrentPeriodEnd,
			Status:      "upcoming",
		})
	}
	for _, p := range payments {
		items = append(items, BillingHistoryItem{
			AmountCents: p.AmountCents,
			Date:        p.PaidAt,
			Status:      "paid",
			ReceiptURL:  p.HostedInvoiceURL,
		})
	}
	return MyBillingHistoryResponse{Items: items}
}
