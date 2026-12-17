// Package prescriptions persists the prescription record created when a physician
// approves a case. It is separate from internal/prescribing, which is the pure
// suggestion logic (no DB).
package prescriptions

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CreateParams is one approved prescription plus its e-sign record.
type CreateParams struct {
	CaseID      uuid.UUID
	PatientID   uuid.UUID
	PhysicianID uuid.UUID

	Molecule domain.Molecule
	Form     string
	Strength string
	Carrier  domain.Additive

	Sig        string
	Quantity   int
	DaysSupply int
	Refills    int

	Pharmacy          domain.Pharmacy
	PharmacyProductID *string

	// ClinicalDifferenceStatement is the prescriber's FDA 503A "significant
	// difference" note, sent to the pharmacy on the compounded drug lines.
	ClinicalDifferenceStatement string

	PhysicianNPI string
	PhysicianDEA *string

	EsignContentHash string
	EsignAttestation string
	EsignSignedAt    time.Time

	// DoseOption is the chosen dose step's label (the structured dose choice), stored so
	// refills can continue the ladder and the directions stay consistent with the option.
	DoseOption *string

	// Lines is the authoritative ordered array of drug lines (1 for monthly /
	// consolidated tirz, 3 for sema Version 1). Persisted as JSONB.
	Lines []domain.DoseLine
}

type Repository interface {
	Create(ctx context.Context, params CreateParams) (*domain.Prescription, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Prescription, error)
	// GetLatestByPatientID returns the patient's most recent prescription (their
	// current box). ErrPrescriptionNotFound when they have none yet.
	GetLatestByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.Prescription, error)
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

func (r *repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Prescription, error) {
	row, err := r.q.GetPrescriptionByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPrescriptionNotFound
		}
		return nil, err
	}
	return mapper.DBPrescriptionToDomain(row), nil
}

func (r *repository) GetLatestByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.Prescription, error) {
	row, err := r.q.GetLatestPrescriptionByPatientID(ctx, patientID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPrescriptionNotFound
		}
		return nil, err
	}
	return mapper.DBPrescriptionToDomain(row), nil
}

func (r *repository) Create(ctx context.Context, p CreateParams) (*domain.Prescription, error) {
	lines := []byte("[]")
	if len(p.Lines) > 0 {
		b, err := json.Marshal(p.Lines)
		if err != nil {
			return nil, err
		}
		lines = b
	}
	row, err := r.q.CreatePrescription(ctx, db.CreatePrescriptionParams{
		CaseID:                      p.CaseID,
		PatientID:                   p.PatientID,
		PhysicianID:                 p.PhysicianID,
		Molecule:                    string(p.Molecule),
		Form:                        p.Form,
		Strength:                    p.Strength,
		Carrier:                     string(p.Carrier),
		Sig:                         p.Sig,
		Quantity:                    int32(p.Quantity),
		DaysSupply:                  int32(p.DaysSupply),
		Refills:                     int32(p.Refills),
		Pharmacy:                    string(p.Pharmacy),
		PharmacyProductID:           p.PharmacyProductID,
		PhysicianNpi:                p.PhysicianNPI,
		PhysicianDea:                p.PhysicianDEA,
		EsignContentHash:            p.EsignContentHash,
		EsignAttestation:            p.EsignAttestation,
		EsignSignedAt:               p.EsignSignedAt,
		DoseOption:                  p.DoseOption,
		Lines:                       lines,
		ClinicalDifferenceStatement: p.ClinicalDifferenceStatement,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBPrescriptionToDomain(row), nil
}
