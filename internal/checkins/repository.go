package checkins

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CreateParams opens a new pending check-in for a patient's 90-day cycle.
type CreateParams struct {
	PatientID     uuid.UUID
	CycleIndex    int
	SchemaVersion int
	DueAt         time.Time
}

type Repository interface {
	Create(ctx context.Context, p CreateParams) (*domain.CheckIn, error)
	// GetPendingByPatientID is the patient's current fillable check-in; ErrCheckInNotFound if none.
	GetPendingByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.CheckIn, error)
	// GetLatestByPatientID is the most recent check-in of any status (physician review).
	GetLatestByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.CheckIn, error)
	// GetByID fetches a check-in by id; ErrCheckInNotFound if missing. The physician
	// continuation-approval path loads it to verify it's submitted before releasing.
	GetByID(ctx context.Context, id uuid.UUID) (*domain.CheckIn, error)
	// MarkReviewed flips a submitted check-in to reviewed, stamping the reviewing
	// physician and the signed box's case id. Guarded on status='submitted' (idempotent).
	MarkReviewed(ctx context.Context, id, physicianID, caseID uuid.UUID) (*domain.CheckIn, error)
	// Submit records the patient's answers on their pending check-in (ownership-guarded).
	Submit(ctx context.Context, id, patientID uuid.UUID, answers []domain.CheckInAnswer) (*domain.CheckIn, error)
	// ListSubmittedForStates is the physician queue: submitted check-ins for patients in
	// the given licensed states, with the card fields.
	ListSubmittedForStates(ctx context.Context, states []string) ([]PhysicianQueueItem, error)
	// ListByPatientID is a patient's full check-in history (newest first) for the modal.
	ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]*domain.CheckIn, error)
	WithTx(tx pgx.Tx) Repository
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository { return &repository{q: db.New(pool)} }

func (r *repository) WithTx(tx pgx.Tx) Repository { return &repository{q: r.q.WithTx(tx)} }

func (r *repository) Create(ctx context.Context, p CreateParams) (*domain.CheckIn, error) {
	sv := p.SchemaVersion
	if sv == 0 {
		sv = CheckInSchemaVersion
	}
	row, err := r.q.CreateCheckIn(ctx, db.CreateCheckInParams{
		PatientID:     p.PatientID,
		CycleIndex:    int32(p.CycleIndex),
		SchemaVersion: int32(sv),
		DueAt:         p.DueAt,
	})
	if err != nil {
		return nil, err
	}
	return dbCheckInToDomain(row), nil
}

func (r *repository) GetPendingByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.CheckIn, error) {
	row, err := r.q.GetPendingCheckInByPatientID(ctx, patientID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCheckInNotFound
		}
		return nil, err
	}
	return dbCheckInToDomain(row), nil
}

func (r *repository) GetLatestByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.CheckIn, error) {
	row, err := r.q.GetLatestCheckInByPatientID(ctx, patientID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCheckInNotFound
		}
		return nil, err
	}
	return dbCheckInToDomain(row), nil
}

func (r *repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.CheckIn, error) {
	row, err := r.q.GetCheckInByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCheckInNotFound
		}
		return nil, err
	}
	return dbCheckInToDomain(row), nil
}

func (r *repository) MarkReviewed(ctx context.Context, id, physicianID, caseID uuid.UUID) (*domain.CheckIn, error) {
	row, err := r.q.MarkCheckInReviewed(ctx, db.MarkCheckInReviewedParams{
		ID:         id,
		ReviewedBy: mapper.UUIDToPgUUID(physicianID),
		CaseID:     mapper.UUIDToPgUUID(caseID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCheckInNotFound
		}
		return nil, err
	}
	return dbCheckInToDomain(row), nil
}

func (r *repository) Submit(ctx context.Context, id, patientID uuid.UUID, answers []domain.CheckInAnswer) (*domain.CheckIn, error) {
	payload := []byte("[]")
	if len(answers) > 0 {
		b, err := json.Marshal(answers)
		if err != nil {
			return nil, err
		}
		payload = b
	}
	row, err := r.q.SubmitCheckIn(ctx, db.SubmitCheckInParams{
		ID:        id,
		Answers:   payload,
		PatientID: patientID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCheckInNotFound
		}
		return nil, err
	}
	return dbCheckInToDomain(row), nil
}

func (r *repository) ListSubmittedForStates(ctx context.Context, states []string) ([]PhysicianQueueItem, error) {
	rows, err := r.q.ListSubmittedCheckInsForStates(ctx, states)
	if err != nil {
		return nil, err
	}
	out := make([]PhysicianQueueItem, 0, len(rows))
	for _, row := range rows {
		var answers []domain.CheckInAnswer
		if len(row.Answers) > 0 {
			_ = json.Unmarshal(row.Answers, &answers)
		}
		out = append(out, PhysicianQueueItem{
			CheckInID:        row.ID,
			PatientID:        row.PatientID,
			PatientName:      strings.TrimSpace(row.FirstName + " " + row.LastName),
			State:            row.ShipState,
			Product:          row.Product,
			DoseStrength:     row.DoseStrength,
			BoxSequence:      int(row.BoxSequence),
			CycleIndex:       int(row.CycleIndex),
			SubmittedAt:      mapper.PgTimestamptzToTimePtr(row.SubmittedAt),
			BaselineWeightLb: parseFloatPtr(row.BaselineWeightLb),
			CurrentWeightLb:  currentWeightFromAnswers(answers),
		})
	}
	return out, nil
}

func (r *repository) ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]*domain.CheckIn, error) {
	rows, err := r.q.ListCheckInsByPatientID(ctx, patientID)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.CheckIn, 0, len(rows))
	for _, row := range rows {
		out = append(out, dbCheckInToDomain(row))
	}
	return out, nil
}

func dbCheckInToDomain(c *db.CheckIn) *domain.CheckIn {
	if c == nil {
		return nil
	}
	var answers []domain.CheckInAnswer
	if len(c.Answers) > 0 {
		_ = json.Unmarshal(c.Answers, &answers)
	}
	return &domain.CheckIn{
		ID:            c.ID,
		PatientID:     c.PatientID,
		CycleIndex:    int(c.CycleIndex),
		SchemaVersion: int(c.SchemaVersion),
		Answers:       answers,
		Status:        domain.CheckInStatus(c.Status),
		DueAt:         c.DueAt,
		CaseID:        mapper.PgUUIDToUUIDPtr(c.CaseID),
		SubmittedAt:   mapper.PgTimestamptzToTimePtr(c.SubmittedAt),
		ReviewedBy:    mapper.PgUUIDToUUIDPtr(c.ReviewedBy),
		ReviewedAt:    mapper.PgTimestamptzToTimePtr(c.ReviewedAt),
		CreatedAt:     c.CreatedAt,
		UpdatedAt:     c.UpdatedAt,
	}
}
