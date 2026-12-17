package container

import (
	"context"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/auth"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/physicians"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/user"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// physicianProvisioner adapts the auth password hasher and the user repository
// into the physicians.UserProvisioner interface. It lives in the container
// (composition root) so the physicians package never imports auth or user.
type physicianProvisioner struct {
	authProvider     auth.AuthProvider
	userRepo         user.Repository
	refreshTokenRepo auth.RefreshTokenRepository
}

func newPhysicianProvisioner(authProvider auth.AuthProvider, userRepo user.Repository, refreshTokenRepo auth.RefreshTokenRepository) *physicianProvisioner {
	return &physicianProvisioner{authProvider: authProvider, userRepo: userRepo, refreshTokenRepo: refreshTokenRepo}
}

func (p *physicianProvisioner) EmailExists(ctx context.Context, email string) (bool, error) {
	return p.userRepo.ExistsByEmail(ctx, email)
}

func (p *physicianProvisioner) HashPassword(password string) (string, error) {
	return p.authProvider.HashPassword(password)
}

func (p *physicianProvisioner) CreatePhysicianUser(ctx context.Context, email, passwordHash string, firstName, lastName *string) (*domain.User, error) {
	return p.userRepo.Create(ctx, user.CreateParams{
		Email:              email,
		PasswordHash:       &passwordHash,
		Role:               domain.UserRolePhysician,
		Status:             domain.UserStatusActive,
		EmailVerified:      true,
		MustChangePassword: true,
		AuthProvider:       domain.AuthProviderEmail,
		FirstName:          firstName,
		LastName:           lastName,
	})
}

func (p *physicianProvisioner) GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return p.userRepo.GetByID(ctx, id)
}

func (p *physicianProvisioner) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return p.userRepo.GetByEmail(ctx, email)
}

func (p *physicianProvisioner) ValidatePassword(password string) error {
	return p.authProvider.ValidatePassword(password)
}

func (p *physicianProvisioner) UpdatePassword(ctx context.Context, userID uuid.UUID, passwordHash string) error {
	return p.userRepo.UpdatePassword(ctx, userID, passwordHash)
}

func (p *physicianProvisioner) UpdateMustChangePassword(ctx context.Context, userID uuid.UUID, mustChange bool) error {
	return p.userRepo.UpdateMustChangePassword(ctx, userID, mustChange)
}

func (p *physicianProvisioner) RevokeAllSessions(ctx context.Context, userID uuid.UUID) error {
	_, err := p.refreshTokenRepo.RevokeAllByUserID(ctx, userID)
	return err
}

// WithTx binds the user writes to tx so physician provisioning is atomic with the
// physician + license inserts.
func (p *physicianProvisioner) WithTx(tx pgx.Tx) physicians.UserProvisioner {
	return &physicianProvisioner{
		authProvider:     p.authProvider,
		userRepo:         p.userRepo.WithTx(tx),
		refreshTokenRepo: p.refreshTokenRepo.WithTx(tx),
	}
}
