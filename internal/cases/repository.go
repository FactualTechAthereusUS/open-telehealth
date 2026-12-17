package cases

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
	PatientID     uuid.UUID
	IntakeID      *uuid.UUID
	Type          domain.CaseType
	Status        domain.CaseStatus
	AssignedState string
	Product       domain.Product
	Plan          domain.Plan
	FlagStatus    domain.FlagStatus
	FlagSnapshot  []byte
	SubmittedAt   time.Time
}

// ReorderParams spawns a follow-on box for a renewal payment. AssignedPhysicianID is
// the prior physician (sticky-claimed); StripeInvoiceID is the renewal invoice that
// triggered it (the unique replay guard).
type ReorderParams struct {
	PatientID           uuid.UUID
	IntakeID            *uuid.UUID
	// Status the case starts in: awaiting_doctor_review for a normal in-quarter box,
	// or awaiting_checkin for a gated box held until its 90-day check-in is approved.
	Status              domain.CaseStatus
	AssignedState       string
	Product             domain.Product
	Plan                domain.Plan
	FlagStatus          domain.FlagStatus
	FlagSnapshot        []byte
	SubscriptionID      uuid.UUID
	BoxSequence         int
	StripeInvoiceID     string
	AssignedPhysicianID *uuid.UUID
}

// QueueRow is one case joined with the patient/intake fields the queue card needs.
type QueueRow struct {
	CaseID        uuid.UUID
	Type          domain.CaseType
	Status        domain.CaseStatus
	AssignedState string
	Product       domain.Product
	FlagStatus    domain.FlagStatus
	FlagSnapshot  []byte
	SubmittedAt   time.Time
	FirstName     string
	LastName      string
	DateOfBirth   time.Time
	SexAtBirth    string
	BMI           *float64
}

type QueueCounts struct {
	Total         int
	Red           int
	Yellow        int
	ReviewedToday int
}

// UpdateDecisionParams carries a physician's decision onto a case. Reject fields
// are nil for non-reject decisions; PhysicianNote is optional on any decision.
type UpdateDecisionParams struct {
	CaseID           uuid.UUID
	Status           domain.CaseStatus
	Decision         domain.CaseDecision
	ReviewedBy       *uuid.UUID
	ReviewedAt       *time.Time
	RejectReasonCode *string
	RejectReasonText *string
	PhysicianNote    *string
}

// MarkCasePaidParams records the chosen product + plan and moves an awaiting_payment case
// into the doctor's review queue at checkout (client-side flow; patient already set).
type MarkCasePaidParams struct {
	CaseID  uuid.UUID
	Product domain.Product
	Plan    domain.Plan
	Status  domain.CaseStatus
}

type Repository interface {
	Create(ctx context.Context, params CreateParams) (*domain.Case, error)
	// CreateReorder spawns a reorder case for a renewal. Returns ErrReorderAlreadyExists
	// when the invoice already spawned one (unique-invoice guard → no row inserted).
	CreateReorder(ctx context.Context, params ReorderParams) (*domain.Case, error)
	// GetLatestBySubscription returns the highest-box case of a plan (reorders linked by
	// subscription_id plus the original case, passed as originalCaseID).
	GetLatestBySubscription(ctx context.Context, subscriptionID, originalCaseID uuid.UUID) (*domain.Case, error)
	// GetHeldBoxByPatient returns the patient's box held awaiting its 90-day check-in
	// (status awaiting_checkin). ErrHeldBoxNotFound when none — its renewal payment
	// hasn't landed yet, so there's nothing for a check-in approval to sign.
	GetHeldBoxByPatient(ctx context.Context, patientID uuid.UUID) (*domain.Case, error)
	// LinkToSubscription backfills the subscription link onto the original case (idempotent).
	LinkToSubscription(ctx context.Context, caseID, subscriptionID uuid.UUID) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Case, error)
	// ClaimCaseIfUnclaimed atomically assigns an unclaimed case to a physician (sticky-claim);
	// returns ErrCaseClaimedByAnother if another physician already owns it.
	ClaimCaseIfUnclaimed(ctx context.Context, caseID, physicianID uuid.UUID) (*domain.Case, error)
	ListQueue(ctx context.Context, states []string, limit, offset int32) ([]QueueRow, error)
	CountQueue(ctx context.Context, states []string) (QueueCounts, error)
	CountReviewedToday(ctx context.Context, physicianUserID uuid.UUID) (int, error)
	UpdateDecision(ctx context.Context, params UpdateDecisionParams) (*domain.Case, error)

	// Request-info Q&A thread: append a question round; merge the patient's answer
	// into the open (last) round and send the case back to the review queue.
	AppendInfoRequest(ctx context.Context, caseID uuid.UUID, entry []byte) (*domain.Case, error)
	AnswerInfoRequest(ctx context.Context, caseID uuid.UUID, answer []byte) (*domain.Case, error)

	// CompleteByPrescriptionID flips the prescription's case approved → completed
	// when the pharmacy reports the box shipped. Idempotent (approved-only guard).
	CompleteByPrescriptionID(ctx context.Context, prescriptionID uuid.UUID) (*domain.Case, error)

	// Checkout: record the plan + move an awaiting_payment case into the review queue.
	MarkCasePaid(ctx context.Context, params MarkCasePaidParams) (*domain.Case, error)
	// Requeue: patient answered a request-for-info; send the case back to review (clears decision).
	Requeue(ctx context.Context, caseID uuid.UUID) (*domain.Case, error)
	// Edit-before-payment: keep routing state in sync if the patient changed states.
	UpdateAssignedState(ctx context.Context, caseID uuid.UUID, state string) (*domain.Case, error)
	GetByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.Case, error)
	// Patient portal: the patient's submitted cases (list), and an authz'd fetch by
	// id (patient_id is the ownership check → ErrCaseNotFound when it isn't theirs).
	ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]*domain.Case, error)
	GetByIDForPatient(ctx context.Context, caseID, patientID uuid.UUID) (*domain.Case, error)

	// WithTx returns a copy of this repository bound to tx, so its writes join
	// the caller's transaction.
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

func (r *repository) Create(ctx context.Context, p CreateParams) (*domain.Case, error) {
	row, err := r.q.CreateCase(ctx, db.CreateCaseParams{
		PatientID:     mapper.UUIDToPgUUID(p.PatientID),
		IntakeID:      mapper.UUIDPtrToPgUUID(p.IntakeID),
		Type:          string(p.Type),
		Status:        string(p.Status),
		AssignedState: p.AssignedState,
		Product:       string(p.Product),
		Plan:          string(p.Plan),
		FlagStatus:    string(p.FlagStatus),
		FlagSnapshot:  p.FlagSnapshot,
		SubmittedAt:   p.SubmittedAt,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) CreateReorder(ctx context.Context, p ReorderParams) (*domain.Case, error) {
	invoiceID := p.StripeInvoiceID
	var claimedAt *time.Time
	if p.AssignedPhysicianID != nil {
		now := time.Now()
		claimedAt = &now
	}
	row, err := r.q.CreateReorderCase(ctx, db.CreateReorderCaseParams{
		PatientID:           mapper.UUIDToPgUUID(p.PatientID),
		IntakeID:            mapper.UUIDPtrToPgUUID(p.IntakeID),
		Status:              string(p.Status),
		AssignedState:       p.AssignedState,
		Product:             string(p.Product),
		Plan:                string(p.Plan),
		FlagStatus:          string(p.FlagStatus),
		FlagSnapshot:        p.FlagSnapshot,
		SubscriptionID:      mapper.UUIDToPgUUID(p.SubscriptionID),
		BoxSequence:         int32(p.BoxSequence),
		StripeInvoiceID:     &invoiceID,
		AssignedPhysicianID: mapper.UUIDPtrToPgUUID(p.AssignedPhysicianID),
		ClaimedAt:           mapper.TimePtrToPgTimestamptz(claimedAt),
	})
	if err != nil {
		// ON CONFLICT DO NOTHING returns no row when this invoice already spawned a case.
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrReorderAlreadyExists
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) GetLatestBySubscription(ctx context.Context, subscriptionID, originalCaseID uuid.UUID) (*domain.Case, error) {
	row, err := r.q.GetLatestCaseBySubscription(ctx, db.GetLatestCaseBySubscriptionParams{
		SubscriptionID: mapper.UUIDToPgUUID(subscriptionID),
		ID:             originalCaseID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) GetHeldBoxByPatient(ctx context.Context, patientID uuid.UUID) (*domain.Case, error) {
	row, err := r.q.GetHeldBoxByPatient(ctx, mapper.UUIDToPgUUID(patientID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrHeldBoxNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) LinkToSubscription(ctx context.Context, caseID, subscriptionID uuid.UUID) error {
	return r.q.LinkCaseToSubscription(ctx, db.LinkCaseToSubscriptionParams{
		ID:             caseID,
		SubscriptionID: mapper.UUIDToPgUUID(subscriptionID),
	})
}

func (r *repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Case, error) {
	row, err := r.q.GetCaseByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) ListQueue(ctx context.Context, states []string, limit, offset int32) ([]QueueRow, error) {
	rows, err := r.q.ListQueue(ctx, db.ListQueueParams{
		States:    states,
		RowLimit:  limit,
		RowOffset: offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]QueueRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, QueueRow{
			CaseID:        row.ID,
			Type:          domain.CaseType(row.Type),
			Status:        domain.CaseStatus(row.Status),
			AssignedState: row.AssignedState,
			Product:       domain.Product(row.Product),
			FlagStatus:    domain.FlagStatus(row.FlagStatus),
			FlagSnapshot:  row.FlagSnapshot,
			SubmittedAt:   row.SubmittedAt,
			FirstName:     row.FirstName,
			LastName:      row.LastName,
			DateOfBirth:   row.DateOfBirth.Time,
			SexAtBirth:    row.SexAtBirth,
			BMI:           mapper.PgNumericToFloatPtr(row.Bmi),
		})
	}
	return out, nil
}

func (r *repository) UpdateDecision(ctx context.Context, p UpdateDecisionParams) (*domain.Case, error) {
	decision := string(p.Decision)
	row, err := r.q.UpdateCaseDecision(ctx, db.UpdateCaseDecisionParams{
		ID:               p.CaseID,
		Status:           string(p.Status),
		Decision:         &decision,
		ReviewedBy:       mapper.UUIDPtrToPgUUID(p.ReviewedBy),
		ReviewedAt:       mapper.TimePtrToPgTimestamptz(p.ReviewedAt),
		RejectReasonCode: p.RejectReasonCode,
		RejectReasonText: p.RejectReasonText,
		PhysicianNote:    p.PhysicianNote,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) MarkCasePaid(ctx context.Context, p MarkCasePaidParams) (*domain.Case, error) {
	row, err := r.q.MarkCasePaid(ctx, db.MarkCasePaidParams{
		ID:      p.CaseID,
		Product: string(p.Product),
		Plan:    string(p.Plan),
		Status:  string(p.Status),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) CompleteByPrescriptionID(ctx context.Context, prescriptionID uuid.UUID) (*domain.Case, error) {
	row, err := r.q.CompleteCaseByPrescriptionID(ctx, prescriptionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Already completed (redelivery / second line) or unknown prescription.
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) AppendInfoRequest(ctx context.Context, caseID uuid.UUID, entry []byte) (*domain.Case, error) {
	row, err := r.q.AppendCaseInfoRequest(ctx, db.AppendCaseInfoRequestParams{ID: caseID, Entry: entry})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) AnswerInfoRequest(ctx context.Context, caseID uuid.UUID, answer []byte) (*domain.Case, error) {
	row, err := r.q.AnswerCaseInfoRequest(ctx, db.AnswerCaseInfoRequestParams{ID: caseID, Answer: answer})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// No row matched: wrong status (not awaiting_info) or no open question.
			return nil, domain.ErrCaseAlreadyDecided
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) Requeue(ctx context.Context, caseID uuid.UUID) (*domain.Case, error) {
	row, err := r.q.RequeueCase(ctx, caseID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) ClaimCaseIfUnclaimed(ctx context.Context, caseID, physicianID uuid.UUID) (*domain.Case, error) {
	row, err := r.q.ClaimCaseIfUnclaimed(ctx, db.ClaimCaseIfUnclaimedParams{
		ID:                  caseID,
		AssignedPhysicianID: mapper.UUIDPtrToPgUUID(&physicianID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseClaimedByAnother
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) UpdateAssignedState(ctx context.Context, caseID uuid.UUID, state string) (*domain.Case, error) {
	row, err := r.q.UpdateCaseAssignedState(ctx, db.UpdateCaseAssignedStateParams{
		ID:            caseID,
		AssignedState: state,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) GetByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.Case, error) {
	row, err := r.q.GetCaseByPatientID(ctx, mapper.UUIDToPgUUID(patientID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]*domain.Case, error) {
	rows, err := r.q.ListCasesByPatientID(ctx, mapper.UUIDToPgUUID(patientID))
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Case, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapper.DBCaseToDomain(row))
	}
	return out, nil
}

func (r *repository) GetByIDForPatient(ctx context.Context, caseID, patientID uuid.UUID) (*domain.Case, error) {
	row, err := r.q.GetPatientCaseByID(ctx, db.GetPatientCaseByIDParams{
		ID:        caseID,
		PatientID: mapper.UUIDToPgUUID(patientID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) CountQueue(ctx context.Context, states []string) (QueueCounts, error) {
	row, err := r.q.CountQueue(ctx, states)
	if err != nil {
		return QueueCounts{}, err
	}
	return QueueCounts{
		Total:  int(row.Total),
		Red:    int(row.Red),
		Yellow: int(row.Yellow),
	}, nil
}

func (r *repository) CountReviewedToday(ctx context.Context, physicianUserID uuid.UUID) (int, error) {
	n, err := r.q.CountCasesReviewedToday(ctx, physicianUserID)
	if err != nil {
		return 0, err
	}
	return int(n), nil
}
