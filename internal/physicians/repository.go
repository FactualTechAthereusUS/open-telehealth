package physicians

import (
	"context"
	"errors"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CreateParams struct {
	UserID      uuid.UUID
	NPI         string
	DEA         *string
	DEAExp      *time.Time
	Credentials *string
	FirstName   *string
	LastName    *string
}

type AddLicenseParams struct {
	PhysicianID   uuid.UUID
	State         string
	LicenseNumber *string
	ExpiresAt     *time.Time
}

type Repository interface {
	Create(ctx context.Context, params CreateParams) (*domain.Physician, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Physician, error)
	GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Physician, error)
	List(ctx context.Context, limit, offset int32) ([]*domain.Physician, error)
	AddLicense(ctx context.Context, params AddLicenseParams) (*domain.PhysicianLicense, error)
	ListLicenses(ctx context.Context, physicianID uuid.UUID) ([]*domain.PhysicianLicense, error)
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

func (r *repository) Create(ctx context.Context, p CreateParams) (*domain.Physician, error) {
	phys, err := r.q.CreatePhysician(ctx, db.CreatePhysicianParams{
		UserID:      p.UserID,
		Npi:         p.NPI,
		Dea:         p.DEA,
		DeaExp:      mapper.TimePtrToPgDate(p.DEAExp),
		Credentials: p.Credentials,
		FirstName:   p.FirstName,
		LastName:    p.LastName,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrPhysicianAlreadyExists
		}
		return nil, err
	}
	return mapper.DBPhysicianToDomain(phys), nil
}

func (r *repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Physician, error) {
	phys, err := r.q.GetPhysicianByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPhysicianNotFound
		}
		return nil, err
	}
	return mapper.DBPhysicianToDomain(phys), nil
}

func (r *repository) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Physician, error) {
	phys, err := r.q.GetPhysicianByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPhysicianNotFound
		}
		return nil, err
	}
	return mapper.DBPhysicianToDomain(phys), nil
}

func (r *repository) List(ctx context.Context, limit, offset int32) ([]*domain.Physician, error) {
	rows, err := r.q.ListPhysicians(ctx, db.ListPhysiciansParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Physician, 0, len(rows))
	for _, p := range rows {
		out = append(out, mapper.DBPhysicianToDomain(p))
	}
	return out, nil
}

func (r *repository) AddLicense(ctx context.Context, p AddLicenseParams) (*domain.PhysicianLicense, error) {
	lic, err := r.q.AddPhysicianLicense(ctx, db.AddPhysicianLicenseParams{
		PhysicianID:   p.PhysicianID,
		State:         p.State,
		LicenseNumber: p.LicenseNumber,
		ExpiresAt:     mapper.TimePtrToPgDate(p.ExpiresAt),
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBPhysicianLicenseToDomain(lic), nil
}

func (r *repository) ListLicenses(ctx context.Context, physicianID uuid.UUID) ([]*domain.PhysicianLicense, error) {
	rows, err := r.q.ListLicensesByPhysician(ctx, physicianID)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.PhysicianLicense, 0, len(rows))
	for _, l := range rows {
		out = append(out, mapper.DBPhysicianLicenseToDomain(l))
	}
	return out, nil
}
