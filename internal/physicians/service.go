package physicians

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// UserProvisioner is the slice of the auth/user machinery the physicians service
// needs: hash a temporary password and create the backing user row. The concrete
// implementation is wired in the container to avoid an import cycle.
type UserProvisioner interface {
	EmailExists(ctx context.Context, email string) (bool, error)
	HashPassword(password string) (string, error)
	ValidatePassword(password string) error
	CreatePhysicianUser(ctx context.Context, email, passwordHash string, firstName, lastName *string) (*domain.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	UpdatePassword(ctx context.Context, userID uuid.UUID, passwordHash string) error
	UpdateMustChangePassword(ctx context.Context, userID uuid.UUID, mustChange bool) error
	RevokeAllSessions(ctx context.Context, userID uuid.UUID) error
	// WithTx returns a provisioner whose writes join tx.
	WithTx(tx pgx.Tx) UserProvisioner
}

// Transactor runs a set of writes in one transaction. Wired to txn.Transactor.
type Transactor interface {
	RunInTx(ctx context.Context, fn func(pgx.Tx) error) error
}

type LicenseInput struct {
	State         string
	LicenseNumber *string
	ExpiresAt     *time.Time
}

type CreateInput struct {
	Email       string
	FirstName   *string
	LastName    *string
	NPI         string
	DEA         *string
	DEAExp      *time.Time
	Credentials *string
	Licenses    []LicenseInput
}

type Service interface {
	// CreatePhysician provisions the backing user (role=physician, must change
	// password) and the physician profile, returning the profile plus the
	// plaintext temporary password ONCE.
	CreatePhysician(ctx context.Context, in CreateInput) (*domain.Physician, string, error)
	Get(ctx context.Context, id uuid.UUID) (*domain.Physician, error)
	GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Physician, error)
	List(ctx context.Context, limit, offset int32) ([]*domain.Physician, error)
	// SetPassword replaces a physician's password (admin action, keyed by email):
	// validates and hashes the new password, forces a change on next login, and
	// revokes the physician's active sessions — all in one transaction.
	SetPassword(ctx context.Context, email, newPassword string) error
}

type service struct {
	repo        Repository
	provisioner UserProvisioner
	tx          Transactor
}

func NewService(repo Repository, provisioner UserProvisioner, tx Transactor) Service {
	return &service{repo: repo, provisioner: provisioner, tx: tx}
}

func (s *service) CreatePhysician(ctx context.Context, in CreateInput) (*domain.Physician, string, error) {
	exists, err := s.provisioner.EmailExists(ctx, in.Email)
	if err != nil {
		return nil, "", err
	}
	if exists {
		return nil, "", domain.ErrEmailAlreadyExists
	}

	tempPassword, err := generateTempPassword()
	if err != nil {
		return nil, "", err
	}

	passwordHash, err := s.provisioner.HashPassword(tempPassword)
	if err != nil {
		return nil, "", err
	}

	// The user, physician, and licenses are created in one transaction so a
	// partial failure never leaves a half-provisioned physician.
	var u *domain.User
	var phys *domain.Physician
	licenses := make([]*domain.PhysicianLicense, 0, len(in.Licenses))

	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		var err error
		u, err = s.provisioner.WithTx(tx).CreatePhysicianUser(ctx, in.Email, passwordHash, in.FirstName, in.LastName)
		if err != nil {
			return err
		}

		txRepo := s.repo.WithTx(tx)
		phys, err = txRepo.Create(ctx, CreateParams{
			UserID:      u.ID,
			NPI:         in.NPI,
			DEA:         in.DEA,
			DEAExp:      in.DEAExp,
			Credentials: in.Credentials,
			FirstName:   in.FirstName,
			LastName:    in.LastName,
		})
		if err != nil {
			return err
		}

		for _, l := range in.Licenses {
			lic, err := txRepo.AddLicense(ctx, AddLicenseParams{
				PhysicianID:   phys.ID,
				State:         l.State,
				LicenseNumber: l.LicenseNumber,
				ExpiresAt:     l.ExpiresAt,
			})
			if err != nil {
				return err
			}
			licenses = append(licenses, lic)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}

	phys.Licenses = licenses
	// Name is persisted on the physicians row (mapper populates it). Email lives
	// only on users, so enrich it here for the create response.
	phys.Email = &u.Email

	return phys, tempPassword, nil
}

func (s *service) SetPassword(ctx context.Context, email, newPassword string) error {
	u, err := s.provisioner.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrPhysicianNotFound
		}
		return err
	}
	// This endpoint only manages physician logins — never a patient or admin.
	if u.Role != domain.UserRolePhysician {
		return domain.ErrPhysicianNotFound
	}

	if err := s.provisioner.ValidatePassword(newPassword); err != nil {
		return err
	}

	hashed, err := s.provisioner.HashPassword(newPassword)
	if err != nil {
		return err
	}

	// One transaction: set the new hash, force a reset on next login, and boot
	// every active session so the old password can't keep one alive.
	return s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		p := s.provisioner.WithTx(tx)
		if err := p.UpdatePassword(ctx, u.ID, hashed); err != nil {
			return err
		}
		if err := p.UpdateMustChangePassword(ctx, u.ID, true); err != nil {
			return err
		}
		return p.RevokeAllSessions(ctx, u.ID)
	})
}

func (s *service) Get(ctx context.Context, id uuid.UUID) (*domain.Physician, error) {
	phys, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.hydrate(ctx, phys)
}

func (s *service) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Physician, error) {
	phys, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.hydrate(ctx, phys)
}

func (s *service) List(ctx context.Context, limit, offset int32) ([]*domain.Physician, error) {
	physicians, err := s.repo.List(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	// N+1 user lookups are acceptable for a paginated admin roster.
	for _, phys := range physicians {
		if _, err := s.hydrate(ctx, phys); err != nil {
			return nil, err
		}
	}
	return physicians, nil
}

// hydrate attaches licenses and the backing user's email for read responses.
// Name is already on the physician row (no user lookup needed for it).
func (s *service) hydrate(ctx context.Context, phys *domain.Physician) (*domain.Physician, error) {
	if _, err := s.withLicenses(ctx, phys); err != nil {
		return nil, err
	}
	return s.withUser(ctx, phys)
}

func (s *service) withLicenses(ctx context.Context, phys *domain.Physician) (*domain.Physician, error) {
	licenses, err := s.repo.ListLicenses(ctx, phys.ID)
	if err != nil {
		return nil, err
	}
	phys.Licenses = licenses
	return phys, nil
}

// withUser attaches the backing user's email (the only identity field not stored
// on the physician row).
func (s *service) withUser(ctx context.Context, phys *domain.Physician) (*domain.Physician, error) {
	u, err := s.provisioner.GetUserByID(ctx, phys.UserID)
	if err != nil {
		return nil, err
	}
	phys.Email = &u.Email
	return phys, nil
}

// =============================================================================
// TEMP PASSWORD
// =============================================================================

const (
	tempPasswordUpper   = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	tempPasswordLower   = "abcdefghijkmnpqrstuvwxyz"
	tempPasswordNumber  = "23456789"
	tempPasswordSpecial = "!@#$%^&*"
	tempPasswordLength  = 16
)

// generateTempPassword returns a cryptographically random password guaranteed to
// satisfy the auth complexity rules (upper, lower, number, special, length >= 8).
func generateTempPassword() (string, error) {
	classes := []string{tempPasswordUpper, tempPasswordLower, tempPasswordNumber, tempPasswordSpecial}
	all := tempPasswordUpper + tempPasswordLower + tempPasswordNumber + tempPasswordSpecial

	chars := make([]byte, 0, tempPasswordLength)

	// One character from each class guarantees complexity.
	for _, class := range classes {
		ch, err := randomChar(class)
		if err != nil {
			return "", err
		}
		chars = append(chars, ch)
	}

	for len(chars) < tempPasswordLength {
		ch, err := randomChar(all)
		if err != nil {
			return "", err
		}
		chars = append(chars, ch)
	}

	if err := shuffle(chars); err != nil {
		return "", err
	}

	return string(chars), nil
}

func randomChar(charset string) (byte, error) {
	idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
	if err != nil {
		return 0, err
	}
	return charset[idx.Int64()], nil
}

func shuffle(b []byte) error {
	for i := len(b) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return err
		}
		j := n.Int64()
		b[i], b[j] = b[j], b[i]
	}
	return nil
}
