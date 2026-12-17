package subscriptions

import (
	"context"
	"errors"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CreateParams struct {
	PatientID             uuid.UUID
	CaseID                *uuid.UUID
	Plan                  domain.Plan
	Status                domain.SubscriptionStatus
	Product               domain.Product
	AmountCents           int
	DoctorFeeCents        int
	StripeCustomerID      *string
	StripeSubscriptionID  *string
	StripePaymentIntentID *string
	StripeSetupIntentID   *string
	PriorityReview        bool
	ShippingProtection    bool
}

// AdminRow is one subscription joined with the patient identity the admin table shows.
type AdminRow struct {
	Subscription *domain.Subscription
	FirstName    string
	LastName     string
	Email        string
}

type AdminCounts struct {
	Total   int
	Active  int
	PastDue int
}

type Repository interface {
	Create(ctx context.Context, params CreateParams) (*domain.Subscription, error)
	GetByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.Subscription, error)
	GetByStripeSubscriptionID(ctx context.Context, stripeSubID string) (*domain.Subscription, error)
	GetByCaseID(ctx context.Context, caseID uuid.UUID) (*domain.Subscription, error)
	GetBySetupIntentID(ctx context.Context, setupIntentID string) (*domain.Subscription, error)
	SetPaymentMethodBySetupIntent(ctx context.Context, setupIntentID, paymentMethodID string, cardLast4, cardBrand *string) (*domain.Subscription, error)
	// SetCardByStripeSubID records the saved card + payment method on a subscription
	// after invoice.paid confirms the checkout charge. Keyed by the Stripe subscription
	// id (set at checkout). Returns ErrSubscriptionNotFound when no row matches.
	SetCardByStripeSubID(ctx context.Context, stripeSubID, paymentMethodID string, cardLast4, cardBrand *string) (*domain.Subscription, error)
	SetCharged(ctx context.Context, id uuid.UUID, stripeSubID, paymentIntentID string) (*domain.Subscription, error)
	// MarkActiveByStripeSubID flips a pending subscription to active (first invoice
	// paid). Returns ErrSubscriptionNotFound when no pending row matches — the guard
	// that makes the webhook idempotent for redeliveries and renewals.
	MarkActiveByStripeSubID(ctx context.Context, stripeSubID string, currentPeriodEnd *time.Time) (*domain.Subscription, error)
	MarkRefunded(ctx context.Context, id uuid.UUID, refundAmountCents int) (*domain.Subscription, error)
	// MarkPastDueByStripeSubID flips an active subscription to past_due when Stripe
	// reports a failed renewal charge. Idempotent: a repeated failure for the same
	// subscription is a no-op. Returns ErrSubscriptionNotFound when nothing matches.
	MarkPastDueByStripeSubID(ctx context.Context, stripeSubID string) (*domain.Subscription, error)
	// MarkCanceledByStripeSubID records a subscription Stripe has ended (dunning gave
	// up, or it was cancelled in the dashboard). Refunded rows are left alone so a
	// clinician rejection keeps its own status.
	MarkCanceledByStripeSubID(ctx context.Context, stripeSubID string) (*domain.Subscription, error)
	ListAdmin(ctx context.Context, limit, offset int32) ([]AdminRow, error)
	CountAdmin(ctx context.Context) (AdminCounts, error)
	WithTx(tx pgx.Tx) Repository
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

func (r *repository) WithTx(tx pgx.Tx) Repository {
	return &repository{q: r.q.WithTx(tx)}
}

func (r *repository) Create(ctx context.Context, p CreateParams) (*domain.Subscription, error) {
	status := p.Status
	if status == "" {
		status = domain.SubscriptionStatusActive
	}
	product := string(p.Product)
	amount := int32(p.AmountCents)
	fee := int32(p.DoctorFeeCents)
	row, err := r.q.CreateSubscription(ctx, db.CreateSubscriptionParams{
		PatientID:             p.PatientID,
		CaseID:                mapper.UUIDPtrToPgUUID(p.CaseID),
		Plan:                  string(p.Plan),
		Status:                string(status),
		Product:               &product,
		AmountCents:           &amount,
		DoctorFeeCents:        &fee,
		StripeCustomerID:      p.StripeCustomerID,
		StripeSubscriptionID:  p.StripeSubscriptionID,
		StripePaymentIntentID: p.StripePaymentIntentID,
		StripeSetupIntentID:   p.StripeSetupIntentID,
		PriorityReview:        p.PriorityReview,
		ShippingProtection:    p.ShippingProtection,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) GetBySetupIntentID(ctx context.Context, setupIntentID string) (*domain.Subscription, error) {
	row, err := r.q.GetSubscriptionBySetupIntentID(ctx, &setupIntentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

// SetPaymentMethodBySetupIntent records the saved card once the SetupIntent
// succeeds. Returns ErrSubscriptionNotFound when no pending row matches (idempotent
// on webhook redelivery).
func (r *repository) SetPaymentMethodBySetupIntent(ctx context.Context, setupIntentID, paymentMethodID string, cardLast4, cardBrand *string) (*domain.Subscription, error) {
	row, err := r.q.SetSubscriptionPaymentMethod(ctx, db.SetSubscriptionPaymentMethodParams{
		StripeSetupIntentID:   &setupIntentID,
		StripePaymentMethodID: &paymentMethodID,
		CardLast4:             cardLast4,
		CardBrand:             cardBrand,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

// SetCardByStripeSubID records the saved card + payment method after invoice.paid
// confirms the checkout charge, keyed by the Stripe subscription id.
func (r *repository) SetCardByStripeSubID(ctx context.Context, stripeSubID, paymentMethodID string, cardLast4, cardBrand *string) (*domain.Subscription, error) {
	row, err := r.q.SetSubscriptionCardByStripeSubID(ctx, db.SetSubscriptionCardByStripeSubIDParams{
		StripeSubscriptionID:  &stripeSubID,
		StripePaymentMethodID: &paymentMethodID,
		CardLast4:             cardLast4,
		CardBrand:             cardBrand,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

// SetCharged attaches the Stripe subscription + payment intent created by the
// approval charge to the pending row.
func (r *repository) SetCharged(ctx context.Context, id uuid.UUID, stripeSubID, paymentIntentID string) (*domain.Subscription, error) {
	row, err := r.q.SetSubscriptionCharged(ctx, db.SetSubscriptionChargedParams{
		ID:                    id,
		StripeSubscriptionID:  &stripeSubID,
		StripePaymentIntentID: &paymentIntentID,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) GetByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.Subscription, error) {
	row, err := r.q.GetSubscriptionByPatientID(ctx, patientID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) GetByStripeSubscriptionID(ctx context.Context, stripeSubID string) (*domain.Subscription, error) {
	row, err := r.q.GetSubscriptionByStripeSubID(ctx, &stripeSubID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) GetByCaseID(ctx context.Context, caseID uuid.UUID) (*domain.Subscription, error) {
	row, err := r.q.GetSubscriptionByCaseID(ctx, mapper.UUIDToPgUUID(caseID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) MarkActiveByStripeSubID(ctx context.Context, stripeSubID string, currentPeriodEnd *time.Time) (*domain.Subscription, error) {
	row, err := r.q.MarkSubscriptionActiveByStripeSubID(ctx, db.MarkSubscriptionActiveByStripeSubIDParams{
		StripeSubscriptionID: &stripeSubID,
		CurrentPeriodEnd:     mapper.TimePtrToPgTimestamptz(currentPeriodEnd),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) MarkRefunded(ctx context.Context, id uuid.UUID, refundAmountCents int) (*domain.Subscription, error) {
	amount := int32(refundAmountCents)
	row, err := r.q.MarkSubscriptionRefunded(ctx, db.MarkSubscriptionRefundedParams{
		ID:                id,
		RefundAmountCents: &amount,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) MarkPastDueByStripeSubID(ctx context.Context, stripeSubID string) (*domain.Subscription, error) {
	row, err := r.q.MarkSubscriptionPastDueByStripeSubID(ctx, &stripeSubID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) MarkCanceledByStripeSubID(ctx context.Context, stripeSubID string) (*domain.Subscription, error) {
	row, err := r.q.MarkSubscriptionCanceledByStripeSubID(ctx, &stripeSubID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSubscriptionNotFound
		}
		return nil, err
	}
	return mapper.DBSubscriptionToDomain(row), nil
}

func (r *repository) ListAdmin(ctx context.Context, limit, offset int32) ([]AdminRow, error) {
	rows, err := r.q.ListSubscriptionsAdmin(ctx, db.ListSubscriptionsAdminParams{
		RowLimit:  limit,
		RowOffset: offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]AdminRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, AdminRow{
			Subscription: &domain.Subscription{
				ID:                   row.ID,
				PatientID:            row.PatientID,
				CaseID:               mapper.PgUUIDToUUIDPtr(row.CaseID),
				Plan:                 domain.Plan(row.Plan),
				Status:               domain.SubscriptionStatus(row.Status),
				StartedAt:            row.StartedAt,
				CurrentPeriodEnd:     mapper.PgTimestamptzToTimePtr(row.CurrentPeriodEnd),
				StripeSubscriptionID: row.StripeSubscriptionID,
				CreatedAt:            row.CreatedAt,
				UpdatedAt:            row.UpdatedAt,
			},
			FirstName: row.FirstName,
			LastName:  row.LastName,
			Email:     row.Email,
		})
	}
	return out, nil
}

func (r *repository) CountAdmin(ctx context.Context) (AdminCounts, error) {
	row, err := r.q.CountSubscriptionsAdmin(ctx)
	if err != nil {
		return AdminCounts{}, err
	}
	return AdminCounts{
		Total:   int(row.Total),
		Active:  int(row.Active),
		PastDue: int(row.PastDue),
	}, nil
}
