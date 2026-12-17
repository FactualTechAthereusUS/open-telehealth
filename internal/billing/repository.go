// Package billing persists payment history — one row per paid Stripe invoice,
// written by the invoice.paid webhook and read by the patient portal's billing
// history view.
package billing

import (
	"context"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CreateParams struct {
	StripeInvoiceID  string
	PatientID        uuid.UUID
	SubscriptionID   uuid.UUID
	AmountCents      int
	HostedInvoiceURL *string
	PaidAt           time.Time
}

type Repository interface {
	// Create records a paid invoice. A duplicate stripe_invoice_id (Stripe
	// redelivery) is a silent no-op.
	Create(ctx context.Context, p CreateParams) error
	ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]domain.Payment, error)
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

func (r *repository) Create(ctx context.Context, p CreateParams) error {
	return r.q.CreatePayment(ctx, db.CreatePaymentParams{
		StripeInvoiceID:  p.StripeInvoiceID,
		PatientID:        p.PatientID,
		SubscriptionID:   p.SubscriptionID,
		AmountCents:      int32(p.AmountCents),
		HostedInvoiceUrl: p.HostedInvoiceURL,
		PaidAt:           p.PaidAt,
	})
}

func (r *repository) ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]domain.Payment, error) {
	rows, err := r.q.ListPaymentsByPatientID(ctx, patientID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Payment, 0, len(rows))
	for _, row := range rows {
		out = append(out, *mapper.DBPaymentToDomain(row))
	}
	return out, nil
}
