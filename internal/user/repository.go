package user

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"
	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CreateParams is the input shape for creating a user. It mirrors the columns
// the auth service controls — anything not listed here defaults at the DB level
// (timestamps, deleted_at).
type CreateParams struct {
	Email              string
	PasswordHash       *string
	Role               domain.UserRole
	Status             domain.UserStatus
	EmailVerified      bool
	MustChangePassword bool
	AuthProvider       domain.AuthProvider
	FirstName          *string
	LastName           *string
	Phone              *string
	Country            *string
	DateOfBirth        *time.Time
}

// UpdateParams is the partial-update shape for profile edits. Only non-nil
// fields are written to the DB.
type UpdateParams struct {
	FirstName   *string
	LastName    *string
	Phone       *string
	Country     *string
	DateOfBirth *time.Time
	AvatarURL   *string
}

type Repository interface {
	Create(ctx context.Context, params CreateParams) (*domain.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	Update(ctx context.Context, id uuid.UUID, params UpdateParams) (*domain.User, error)
	UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string) error
	UpdateMustChangePassword(ctx context.Context, id uuid.UUID, mustChange bool) error
	VerifyEmail(ctx context.Context, id uuid.UUID) error
	UpdateStatus(ctx context.Context, id uuid.UUID, status domain.UserStatus) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	List(ctx context.Context, limit, offset int32) ([]*domain.User, error)
	Count(ctx context.Context) (int64, error)
	ExistsByEmail(ctx context.Context, email string) (bool, error)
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

// normalizeEmail lowercases the address so storage and lookup are
// case-insensitive — GetUserByEmail is an exact match, and auto-capitalizing
// keyboards otherwise turn a valid login into "invalid credentials".
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (r *repository) Create(ctx context.Context, p CreateParams) (*domain.User, error) {
	u, err := r.q.CreateUser(ctx, db.CreateUserParams{
		Email:              normalizeEmail(p.Email),
		PasswordHash:       p.PasswordHash,
		Role:               string(p.Role),
		Status:             string(p.Status),
		EmailVerified:      p.EmailVerified,
		MustChangePassword: p.MustChangePassword,
		FirstName:          p.FirstName,
		LastName:           p.LastName,
		Phone:              p.Phone,
		Country:            p.Country,
		DateOfBirth:        mapper.TimePtrToPgDate(p.DateOfBirth),
		AuthProvider:       string(p.AuthProvider),
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBUserToDomain(u), nil
}

func (r *repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	u, err := r.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return mapper.DBUserToDomain(u), nil
}

func (r *repository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	u, err := r.q.GetUserByEmail(ctx, normalizeEmail(email))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return mapper.DBUserToDomain(u), nil
}

func (r *repository) Update(ctx context.Context, id uuid.UUID, p UpdateParams) (*domain.User, error) {
	u, err := r.q.UpdateUser(ctx, db.UpdateUserParams{
		ID:          id,
		FirstName:   p.FirstName,
		LastName:    p.LastName,
		Phone:       p.Phone,
		Country:     p.Country,
		DateOfBirth: mapper.TimePtrToPgDate(p.DateOfBirth),
		AvatarUrl:   p.AvatarURL,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return mapper.DBUserToDomain(u), nil
}

func (r *repository) UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	return r.q.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
		ID:           id,
		PasswordHash: &passwordHash,
	})
}

func (r *repository) UpdateMustChangePassword(ctx context.Context, id uuid.UUID, mustChange bool) error {
	return r.q.UpdateMustChangePassword(ctx, db.UpdateMustChangePasswordParams{
		ID:                 id,
		MustChangePassword: mustChange,
	})
}

func (r *repository) VerifyEmail(ctx context.Context, id uuid.UUID) error {
	return r.q.VerifyUserEmail(ctx, id)
}

func (r *repository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.UserStatus) error {
	return r.q.UpdateUserStatus(ctx, db.UpdateUserStatusParams{
		ID:     id,
		Status: string(status),
	})
}

func (r *repository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	return r.q.SoftDeleteUser(ctx, id)
}

func (r *repository) List(ctx context.Context, limit, offset int32) ([]*domain.User, error) {
	rows, err := r.q.ListUsers(ctx, db.ListUsersParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.User, 0, len(rows))
	for _, u := range rows {
		out = append(out, mapper.DBUserToDomain(u))
	}
	return out, nil
}

func (r *repository) Count(ctx context.Context) (int64, error) {
	return r.q.CountUsers(ctx)
}

func (r *repository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	return r.q.UserExistsByEmail(ctx, normalizeEmail(email))
}
