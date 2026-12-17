// Package pharmacyorders persists the fulfillment/transmission record for a
// prescription (what we sent the pharmacy and the status it pushed back). The
// clinical record stays in internal/prescriptions; the send mechanics live in
// internal/pharmacygateway.
package pharmacyorders

import (
	"context"
	"errors"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	// Create opens a pending order for a prescription.
	Create(ctx context.Context, prescriptionID uuid.UUID, pharmacyCode, referenceID string) (*domain.PharmacyOrder, error)
	GetByReferenceID(ctx context.Context, referenceID string) (*domain.PharmacyOrder, error)
	GetByPrescriptionID(ctx context.Context, prescriptionID uuid.UUID) (*domain.PharmacyOrder, error)
	// ListByPatientID returns every order for the patient's prescriptions,
	// newest first, joined with the shipped product (order history view).
	ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]domain.PatientOrder, error)
	// ListPending atomically claims up to limit orders awaiting transmission (for
	// the outbox worker): it stamps claimed_at under FOR UPDATE SKIP LOCKED so two
	// workers never grab the same order. Stale claims (crashed mid-send) are reclaimed.
	ListPending(ctx context.Context, limit int) ([]domain.PharmacyOrder, error)
	// MarkSent records a successful transmission + the pharmacy's order id.
	MarkSent(ctx context.Context, id uuid.UUID, externalOrderID *string, rawRequest, rawResponse []byte) (*domain.PharmacyOrder, error)
	// MarkFailed records a failed transmission attempt.
	MarkFailed(ctx context.Context, id uuid.UUID, errMsg string) (*domain.PharmacyOrder, error)
	// UpdateFulfillment applies an inbound status update, matched on reference_id.
	UpdateFulfillment(ctx context.Context, referenceID, status string, tracking *string, rawStatus []byte) (*domain.PharmacyOrder, error)
	// ConfirmDelivered records the patient's "yes, it arrived". Scoped to patientID
	// so nobody can confirm another patient's box; only valid once shipped.
	ConfirmDelivered(ctx context.Context, orderID, patientID uuid.UUID) (*domain.PharmacyOrder, error)
	// ClaimDeliveryEmail wins the right to send the guidance email exactly once.
	// Returns ErrPharmacyOrderNotFound when it has already been sent.
	ClaimDeliveryEmail(ctx context.Context, orderID uuid.UUID) (*domain.PharmacyOrder, error)
	// ListAwaitingDeliveryEmail returns orders shipped more than afterDays ago whose
	// guidance email has not gone out — the fallback for patients who never confirm.
	ListAwaitingDeliveryEmail(ctx context.Context, afterDays, limit int) ([]domain.PharmacyOrder, error)
	// WithTx returns a copy of this repository bound to tx.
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

func (r *repository) Create(ctx context.Context, prescriptionID uuid.UUID, pharmacyCode, referenceID string) (*domain.PharmacyOrder, error) {
	row, err := r.q.CreatePharmacyOrder(ctx, db.CreatePharmacyOrderParams{
		PrescriptionID: prescriptionID,
		PharmacyCode:   pharmacyCode,
		ReferenceID:    referenceID,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBPharmacyOrderToDomain(row), nil
}

func (r *repository) GetByReferenceID(ctx context.Context, referenceID string) (*domain.PharmacyOrder, error) {
	row, err := r.q.GetPharmacyOrderByReferenceID(ctx, referenceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPharmacyOrderNotFound
		}
		return nil, err
	}
	return mapper.DBPharmacyOrderToDomain(row), nil
}

func (r *repository) GetByPrescriptionID(ctx context.Context, prescriptionID uuid.UUID) (*domain.PharmacyOrder, error) {
	row, err := r.q.GetPharmacyOrderByPrescriptionID(ctx, prescriptionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPharmacyOrderNotFound
		}
		return nil, err
	}
	return mapper.DBPharmacyOrderToDomain(row), nil
}

func (r *repository) ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]domain.PatientOrder, error) {
	rows, err := r.q.ListPharmacyOrdersByPatientID(ctx, patientID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.PatientOrder, 0, len(rows))
	for _, row := range rows {
		o := db.PharmacyOrder{
			ID: row.ID, PrescriptionID: row.PrescriptionID, PharmacyCode: row.PharmacyCode,
			ReferenceID: row.ReferenceID, ExternalOrderID: row.ExternalOrderID,
			TransmitStatus: row.TransmitStatus, FulfillmentStatus: row.FulfillmentStatus,
			TrackingNumber: row.TrackingNumber, TransmitAttempts: row.TransmitAttempts,
			LastError: row.LastError, TransmittedAt: row.TransmittedAt, ShippedAt: row.ShippedAt,
			StatusUpdatedAt: row.StatusUpdatedAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		out = append(out, domain.PatientOrder{
			Order:    *mapper.DBPharmacyOrderToDomain(&o),
			Molecule: domain.Molecule(row.Molecule),
			Strength: row.Strength,
		})
	}
	return out, nil
}

func (r *repository) ListPending(ctx context.Context, limit int) ([]domain.PharmacyOrder, error) {
	rows, err := r.q.ClaimPendingPharmacyOrders(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]domain.PharmacyOrder, 0, len(rows))
	for _, row := range rows {
		out = append(out, *mapper.DBPharmacyOrderToDomain(row))
	}
	return out, nil
}

func (r *repository) MarkSent(ctx context.Context, id uuid.UUID, externalOrderID *string, rawRequest, rawResponse []byte) (*domain.PharmacyOrder, error) {
	row, err := r.q.MarkPharmacyOrderSent(ctx, db.MarkPharmacyOrderSentParams{
		ID:              id,
		ExternalOrderID: externalOrderID,
		RawRequest:      rawRequest,
		RawResponse:     rawResponse,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBPharmacyOrderToDomain(row), nil
}

func (r *repository) MarkFailed(ctx context.Context, id uuid.UUID, errMsg string) (*domain.PharmacyOrder, error) {
	row, err := r.q.MarkPharmacyOrderFailed(ctx, db.MarkPharmacyOrderFailedParams{
		ID:        id,
		LastError: &errMsg,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBPharmacyOrderToDomain(row), nil
}

func (r *repository) UpdateFulfillment(ctx context.Context, referenceID, status string, tracking *string, rawStatus []byte) (*domain.PharmacyOrder, error) {
	row, err := r.q.UpdatePharmacyOrderFulfillment(ctx, db.UpdatePharmacyOrderFulfillmentParams{
		ReferenceID:       referenceID,
		FulfillmentStatus: &status,
		TrackingNumber:    tracking,
		RawLastStatus:     rawStatus,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPharmacyOrderNotFound
		}
		return nil, err
	}
	return mapper.DBPharmacyOrderToDomain(row), nil
}

func (r *repository) ConfirmDelivered(ctx context.Context, orderID, patientID uuid.UUID) (*domain.PharmacyOrder, error) {
	row, err := r.q.ConfirmPharmacyOrderDelivered(ctx, db.ConfirmPharmacyOrderDeliveredParams{
		ID:        orderID,
		PatientID: patientID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPharmacyOrderNotFound
		}
		return nil, err
	}
	return mapper.DBPharmacyOrderToDomain(row), nil
}

func (r *repository) ClaimDeliveryEmail(ctx context.Context, orderID uuid.UUID) (*domain.PharmacyOrder, error) {
	row, err := r.q.MarkDeliveryEmailSent(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPharmacyOrderNotFound
		}
		return nil, err
	}
	return mapper.DBPharmacyOrderToDomain(row), nil
}

func (r *repository) ListAwaitingDeliveryEmail(ctx context.Context, afterDays, limit int) ([]domain.PharmacyOrder, error) {
	rows, err := r.q.ListOrdersAwaitingDeliveryEmail(ctx, db.ListOrdersAwaitingDeliveryEmailParams{
		Column1: int32(afterDays),
		Limit:   int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.PharmacyOrder, 0, len(rows))
	for _, row := range rows {
		out = append(out, *mapper.DBPharmacyOrderToDomain(row))
	}
	return out, nil
}
