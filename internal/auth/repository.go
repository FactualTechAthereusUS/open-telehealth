package auth

import (
	"context"
	"errors"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"
	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// =============================================================================
// REFRESH TOKEN REPOSITORY
// =============================================================================

type RefreshTokenRepository interface {
	Create(ctx context.Context, userID uuid.UUID, tokenHash, deviceInfo, ipAddress, userAgent string, expiresAt time.Time) (*domain.RefreshToken, error)
	GetValidByHash(ctx context.Context, tokenHash string) (*domain.RefreshToken, error)
	RevokeByHash(ctx context.Context, tokenHash string) error
	RevokeAllByUserID(ctx context.Context, userID uuid.UUID) (int64, error)
	DeleteExpired(ctx context.Context) (int64, error)
	CountActiveByUserID(ctx context.Context, userID uuid.UUID) (int64, error)
	WithTx(tx pgx.Tx) RefreshTokenRepository
}

type refreshTokenRepository struct {
	q *db.Queries
}

func NewRefreshTokenRepository(pool *pgxpool.Pool) RefreshTokenRepository {
	return &refreshTokenRepository{q: db.New(pool)}
}

func (r *refreshTokenRepository) WithTx(tx pgx.Tx) RefreshTokenRepository {
	return &refreshTokenRepository{q: r.q.WithTx(tx)}
}

func (r *refreshTokenRepository) Create(ctx context.Context, userID uuid.UUID, tokenHash, deviceInfo, ipAddress, userAgent string, expiresAt time.Time) (*domain.RefreshToken, error) {
	rt, err := r.q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID:     userID,
		TokenHash:  tokenHash,
		DeviceInfo: nullableString(deviceInfo),
		IpAddress:  nullableString(ipAddress),
		UserAgent:  nullableString(userAgent),
		ExpiresAt:  expiresAt,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBRefreshTokenToDomain(rt), nil
}

func (r *refreshTokenRepository) GetValidByHash(ctx context.Context, tokenHash string) (*domain.RefreshToken, error) {
	rt, err := r.q.GetValidRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidToken
		}
		return nil, err
	}
	return mapper.DBRefreshTokenToDomain(rt), nil
}

func (r *refreshTokenRepository) RevokeByHash(ctx context.Context, tokenHash string) error {
	return r.q.RevokeRefreshTokenByHash(ctx, tokenHash)
}

func (r *refreshTokenRepository) RevokeAllByUserID(ctx context.Context, userID uuid.UUID) (int64, error) {
	return r.q.RevokeAllRefreshTokensByUserID(ctx, userID)
}

func (r *refreshTokenRepository) DeleteExpired(ctx context.Context) (int64, error) {
	return r.q.DeleteExpiredRefreshTokens(ctx)
}

func (r *refreshTokenRepository) CountActiveByUserID(ctx context.Context, userID uuid.UUID) (int64, error) {
	return r.q.CountActiveSessionsByUserID(ctx, userID)
}

// =============================================================================
// PASSWORD RESET TOKEN REPOSITORY
// =============================================================================

type PasswordResetTokenRepository interface {
	Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (*domain.PasswordResetToken, error)
	GetValidByHash(ctx context.Context, tokenHash string) (*domain.PasswordResetToken, error)
	MarkUsedByHash(ctx context.Context, tokenHash string) error
	InvalidateAllByUserID(ctx context.Context, userID uuid.UUID) error
	DeleteExpired(ctx context.Context) (int64, error)
	CountRecentByUserID(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error)
	WithTx(tx pgx.Tx) PasswordResetTokenRepository
}

type passwordResetTokenRepository struct {
	q *db.Queries
}

func NewPasswordResetTokenRepository(pool *pgxpool.Pool) PasswordResetTokenRepository {
	return &passwordResetTokenRepository{q: db.New(pool)}
}

func (r *passwordResetTokenRepository) WithTx(tx pgx.Tx) PasswordResetTokenRepository {
	return &passwordResetTokenRepository{q: r.q.WithTx(tx)}
}

func (r *passwordResetTokenRepository) Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (*domain.PasswordResetToken, error) {
	t, err := r.q.CreatePasswordResetToken(ctx, db.CreatePasswordResetTokenParams{
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBPasswordResetTokenToDomain(t), nil
}

func (r *passwordResetTokenRepository) GetValidByHash(ctx context.Context, tokenHash string) (*domain.PasswordResetToken, error) {
	t, err := r.q.GetValidPasswordResetTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidToken
		}
		return nil, err
	}
	return mapper.DBPasswordResetTokenToDomain(t), nil
}

func (r *passwordResetTokenRepository) MarkUsedByHash(ctx context.Context, tokenHash string) error {
	return r.q.MarkPasswordResetTokenUsedByHash(ctx, tokenHash)
}

func (r *passwordResetTokenRepository) InvalidateAllByUserID(ctx context.Context, userID uuid.UUID) error {
	return r.q.InvalidatePasswordResetTokensByUserID(ctx, userID)
}

func (r *passwordResetTokenRepository) DeleteExpired(ctx context.Context) (int64, error) {
	return r.q.DeleteExpiredPasswordResetTokens(ctx)
}

func (r *passwordResetTokenRepository) CountRecentByUserID(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error) {
	return r.q.CountRecentPasswordResetTokensByUserID(ctx, db.CountRecentPasswordResetTokensByUserIDParams{
		UserID:    userID,
		CreatedAt: since,
	})
}

// =============================================================================
// EMAIL VERIFICATION TOKEN REPOSITORY
// =============================================================================

type EmailVerificationTokenRepository interface {
	Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (*domain.EmailVerificationToken, error)
	GetValidByHash(ctx context.Context, tokenHash string) (*domain.EmailVerificationToken, error)
	MarkUsedByHash(ctx context.Context, tokenHash string) error
	InvalidateAllByUserID(ctx context.Context, userID uuid.UUID) error
	DeleteExpired(ctx context.Context) (int64, error)
	CountRecentByUserID(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error)
	WithTx(tx pgx.Tx) EmailVerificationTokenRepository
}

type emailVerificationTokenRepository struct {
	q *db.Queries
}

func NewEmailVerificationTokenRepository(pool *pgxpool.Pool) EmailVerificationTokenRepository {
	return &emailVerificationTokenRepository{q: db.New(pool)}
}

func (r *emailVerificationTokenRepository) WithTx(tx pgx.Tx) EmailVerificationTokenRepository {
	return &emailVerificationTokenRepository{q: r.q.WithTx(tx)}
}

func (r *emailVerificationTokenRepository) Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (*domain.EmailVerificationToken, error) {
	t, err := r.q.CreateEmailVerificationToken(ctx, db.CreateEmailVerificationTokenParams{
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBEmailVerificationTokenToDomain(t), nil
}

func (r *emailVerificationTokenRepository) GetValidByHash(ctx context.Context, tokenHash string) (*domain.EmailVerificationToken, error) {
	t, err := r.q.GetValidEmailVerificationTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidToken
		}
		return nil, err
	}
	return mapper.DBEmailVerificationTokenToDomain(t), nil
}

func (r *emailVerificationTokenRepository) MarkUsedByHash(ctx context.Context, tokenHash string) error {
	return r.q.MarkEmailVerificationTokenUsedByHash(ctx, tokenHash)
}

func (r *emailVerificationTokenRepository) InvalidateAllByUserID(ctx context.Context, userID uuid.UUID) error {
	return r.q.InvalidateEmailVerificationTokensByUserID(ctx, userID)
}

func (r *emailVerificationTokenRepository) DeleteExpired(ctx context.Context) (int64, error) {
	return r.q.DeleteExpiredEmailVerificationTokens(ctx)
}

func (r *emailVerificationTokenRepository) CountRecentByUserID(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error) {
	return r.q.CountRecentEmailVerificationTokensByUserID(ctx, db.CountRecentEmailVerificationTokensByUserIDParams{
		UserID:    userID,
		CreatedAt: since,
	})
}

// nullableString returns nil for empty strings (so Postgres stores NULL),
// otherwise a pointer to the string. sqlc's emit_pointers_for_null_types
// option means nullable VARCHAR columns become *string in generated params.
func nullableString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
