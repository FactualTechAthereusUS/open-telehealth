package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/service/messaging"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/user"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	PasswordResetTokenExpiry       = 1 * time.Hour
	EmailVerificationTokenExpiry   = 24 * time.Hour
	PasswordResetRateLimitDuration = 1 * time.Hour
	PasswordResetRateLimitCount    = 3
	// WelcomeSetupTokenExpiry is longer than a normal reset (1h) because the welcome
	// email is the patient's primary path to set their first password and may sit
	// unopened for days; an expired link still falls back to Forgot Password.
	WelcomeSetupTokenExpiry = 7 * 24 * time.Hour
)

type Service interface {
	Register(ctx context.Context, email, password string, firstName, lastName *string) (*domain.User, error)
	RegisterAdmin(ctx context.Context, email, password string, firstName, lastName *string) (*domain.User, error)
	Login(ctx context.Context, email, password, deviceInfo, ipAddress, userAgent string) (*domain.User, *TokenPair, error)
	RefreshTokens(ctx context.Context, refreshToken, deviceInfo, ipAddress, userAgent string) (*TokenPair, error)
	Logout(ctx context.Context, refreshToken string) error
	ForgotPassword(ctx context.Context, email, portal string) error
	// SetupPasswordRequest emails a first-time set-password link, but only for an
	// auto-provisioned account that has no password yet (checkout-created patients).
	// It reuses the reset-token machinery; ResetPassword consumes the link.
	SetupPasswordRequest(ctx context.Context, email string) error
	// SendWelcomeWithPasswordSetup sends the post-checkout welcome email, embedding a
	// one-time set-password link for a passwordless (checkout-provisioned) account so
	// the patient can set their first password from any device.
	SendWelcomeWithPasswordSetup(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, token, newPassword string) error
	ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error
	// SetPassword sets a first-time password for an authenticated, passwordless
	// account (checkout-provisioned). No current-password check; fails if the
	// account already has one (those must use ChangePassword).
	SetPassword(ctx context.Context, userID, newPassword string) error
	VerifyEmail(ctx context.Context, token string) (*domain.User, error)
	ResendVerification(ctx context.Context, email string) error
	ValidateAccessToken(token string) (*domain.AuthClaims, error)
}

// Transactor runs a set of writes in one transaction. Wired to txn.Transactor.
type Transactor interface {
	RunInTx(ctx context.Context, fn func(pgx.Tx) error) error
}

type service struct {
	userRepo               user.Repository
	refreshTokenRepo       RefreshTokenRepository
	passwordResetTokenRepo PasswordResetTokenRepository
	emailVerificationRepo  EmailVerificationTokenRepository
	authProvider           AuthProvider
	messagingService       messaging.Service
	tx                     Transactor
	appEnv                 string
}

func NewService(
	userRepo user.Repository,
	refreshTokenRepo RefreshTokenRepository,
	passwordResetTokenRepo PasswordResetTokenRepository,
	emailVerificationRepo EmailVerificationTokenRepository,
	authProvider AuthProvider,
	messagingService messaging.Service,
	tx Transactor,
	appEnv string,
) Service {
	return &service{
		userRepo:               userRepo,
		refreshTokenRepo:       refreshTokenRepo,
		passwordResetTokenRepo: passwordResetTokenRepo,
		emailVerificationRepo:  emailVerificationRepo,
		authProvider:           authProvider,
		messagingService:       messagingService,
		tx:                     tx,
		appEnv:                 appEnv,
	}
}

// =============================================================================
// REGISTRATION
// =============================================================================

func (s *service) Register(ctx context.Context, email, password string, firstName, lastName *string) (*domain.User, error) {
	return s.registerUser(ctx, email, password, firstName, lastName, domain.UserRolePatient, false)
}

func (s *service) RegisterAdmin(ctx context.Context, email, password string, firstName, lastName *string) (*domain.User, error) {
	return s.registerUser(ctx, email, password, firstName, lastName, domain.UserRoleAdmin, true)
}

func (s *service) registerUser(ctx context.Context, email, password string, firstName, lastName *string, role domain.UserRole, preVerified bool) (*domain.User, error) {
	exists, err := s.userRepo.ExistsByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, domain.ErrEmailAlreadyExists
	}

	if err := s.authProvider.ValidatePassword(password); err != nil {
		return nil, err
	}

	hashedPassword, err := s.authProvider.HashPassword(password)
	if err != nil {
		return nil, err
	}

	newUser, err := s.userRepo.Create(ctx, user.CreateParams{
		Email:         email,
		PasswordHash:  &hashedPassword,
		Role:          role,
		Status:        domain.UserStatusActive,
		EmailVerified: preVerified,
		AuthProvider:  domain.AuthProviderEmail,
		FirstName:     firstName,
		LastName:      lastName,
	})
	if err != nil {
		return nil, err
	}

	// Pre-verified accounts (admin bootstrap) skip verification — nothing to
	// verify, so no email. Self-signup fires a fire-and-forget verification email;
	// failure here doesn't fail signup, the user can request a resend.
	if !preVerified {
		if err := s.sendVerificationEmail(ctx, newUser); err != nil {
			// Log but don't return — user is created.
			_ = err
		}
	}

	return newUser, nil
}

// =============================================================================
// LOGIN
// =============================================================================

func (s *service) Login(ctx context.Context, email, password, deviceInfo, ipAddress, userAgent string) (*domain.User, *TokenPair, error) {
	u, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			// No email in the log (PHI) — this reason alone means the typed
			// email matched no account (typo / wrong address).
			slog.Warn("login failed", "reason", "user_not_found")
			return nil, nil, domain.ErrInvalidCredentials
		}
		return nil, nil, err
	}

	if u.AuthProvider != domain.AuthProviderEmail || u.PasswordHash == nil {
		slog.Warn("login failed", "reason", "no_password_auth", "user_id", u.ID.String(), "provider", string(u.AuthProvider))
		return nil, nil, domain.ErrInvalidCredentials
	}

	if err := s.authProvider.ComparePassword(*u.PasswordHash, password); err != nil {
		slog.Warn("login failed", "reason", "wrong_password", "user_id", u.ID.String(), "role", string(u.Role))
		return nil, nil, domain.ErrInvalidCredentials
	}

	if err := s.checkAccountStatus(u); err != nil {
		slog.Warn("login failed", "reason", "account_status", "user_id", u.ID.String(), "status", string(u.Status))
		return nil, nil, err
	}

	slog.Info("login ok", "user_id", u.ID.String(), "role", string(u.Role))

	tokens, err := s.issueTokenPair(ctx, u, deviceInfo, ipAddress, userAgent)
	if err != nil {
		return nil, nil, err
	}

	return u, tokens, nil
}

// =============================================================================
// REFRESH / LOGOUT
// =============================================================================

func (s *service) RefreshTokens(ctx context.Context, refreshToken, deviceInfo, ipAddress, userAgent string) (*TokenPair, error) {
	hash := s.authProvider.HashToken(refreshToken)

	rt, err := s.refreshTokenRepo.GetValidByHash(ctx, hash)
	if err != nil {
		return nil, err
	}

	u, err := s.userRepo.GetByID(ctx, rt.UserID)
	if err != nil {
		return nil, err
	}

	if err := s.checkAccountStatus(u); err != nil {
		return nil, err
	}

	// Token rotation — revoke the old one and issue a new pair.
	if err := s.refreshTokenRepo.RevokeByHash(ctx, hash); err != nil {
		return nil, err
	}

	return s.issueTokenPair(ctx, u, deviceInfo, ipAddress, userAgent)
}

func (s *service) Logout(ctx context.Context, refreshToken string) error {
	hash := s.authProvider.HashToken(refreshToken)
	return s.refreshTokenRepo.RevokeByHash(ctx, hash)
}

// =============================================================================
// PASSWORD RESET / CHANGE
// =============================================================================

func (s *service) ForgotPassword(ctx context.Context, email, portal string) error {
	u, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		// Don't leak whether the email exists. Pretend success.
		if errors.Is(err, domain.ErrUserNotFound) {
			// The caller sees success but no email will arrive — this log is
			// the only trace that the typed address matched no account.
			slog.Warn("forgot password", "reason", "user_not_found", "portal", portal)
			return nil
		}
		return err
	}

	// Rate limit.
	since := time.Now().Add(-PasswordResetRateLimitDuration)
	count, err := s.passwordResetTokenRepo.CountRecentByUserID(ctx, u.ID, since)
	if err != nil {
		return err
	}
	if count >= PasswordResetRateLimitCount {
		slog.Warn("forgot password", "reason", "rate_limited", "user_id", u.ID.String(), "portal", portal)
		return domain.ErrRateLimited
	}

	rawToken, err := s.authProvider.GenerateSecureToken()
	if err != nil {
		return err
	}
	hash := s.authProvider.HashToken(rawToken)

	if _, err := s.passwordResetTokenRepo.Create(ctx, u.ID, hash, time.Now().Add(PasswordResetTokenExpiry)); err != nil {
		return err
	}

	slog.Info("password reset email sent", "user_id", u.ID.String(), "portal", portal)

	return s.messagingService.SendPasswordResetEmail(ctx, u, rawToken, portal)
}

func (s *service) SetupPasswordRequest(ctx context.Context, email string) error {
	u, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		// Don't leak whether the email exists.
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil
		}
		return err
	}

	// Only accounts provisioned without a password get a set-password link; anyone
	// who already has one should use the normal Forgot Password flow. Silent no-op
	// keeps the response indistinguishable.
	if u.PasswordHash != nil {
		return nil
	}

	since := time.Now().Add(-PasswordResetRateLimitDuration)
	count, err := s.passwordResetTokenRepo.CountRecentByUserID(ctx, u.ID, since)
	if err != nil {
		return err
	}
	if count >= PasswordResetRateLimitCount {
		return domain.ErrRateLimited
	}

	rawToken, err := s.authProvider.GenerateSecureToken()
	if err != nil {
		return err
	}
	hash := s.authProvider.HashToken(rawToken)

	if _, err := s.passwordResetTokenRepo.Create(ctx, u.ID, hash, time.Now().Add(PasswordResetTokenExpiry)); err != nil {
		return err
	}

	return s.messagingService.SendPasswordResetEmail(ctx, u, rawToken, "patient")
}

// SendWelcomeWithPasswordSetup sends the post-checkout welcome email. A
// checkout-provisioned account has no password yet, so we mint a one-time
// set-password link (reusing the reset-token machinery) and embed it in the welcome
// CTA — letting the patient set their password from any device, not just the browser
// that still holds the checkout cookie. An account that already has a password gets
// the plain welcome. Best-effort: the caller logs and ignores the error.
func (s *service) SendWelcomeWithPasswordSetup(ctx context.Context, email string) error {
	u, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil
		}
		return err
	}

	var rawToken string
	if u.PasswordHash == nil {
		rawToken, err = s.authProvider.GenerateSecureToken()
		if err != nil {
			return err
		}
		hash := s.authProvider.HashToken(rawToken)
		if _, err := s.passwordResetTokenRepo.Create(ctx, u.ID, hash, time.Now().Add(WelcomeSetupTokenExpiry)); err != nil {
			return err
		}
	}

	return s.messagingService.SendWelcomeEmail(ctx, u, rawToken)
}

func (s *service) ResetPassword(ctx context.Context, token, newPassword string) error {
	hash := s.authProvider.HashToken(token)

	t, err := s.passwordResetTokenRepo.GetValidByHash(ctx, hash)
	if err != nil {
		slog.Warn("password reset failed", "reason", "invalid_or_expired_token")
		return err
	}

	if err := s.authProvider.ValidatePassword(newPassword); err != nil {
		slog.Warn("password reset failed", "reason", "weak_password", "user_id", t.UserID.String())
		return err
	}

	hashed, err := s.authProvider.HashPassword(newPassword)
	if err != nil {
		return err
	}

	// All-or-nothing: change the password, burn the used link, invalidate any
	// other outstanding links, and boot every session. A partial failure here
	// could leave a reused reset link or a surviving session, so they commit
	// together or not at all.
	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		if err := s.userRepo.WithTx(tx).UpdatePassword(ctx, t.UserID, hashed); err != nil {
			return err
		}
		if err := s.userRepo.WithTx(tx).UpdateMustChangePassword(ctx, t.UserID, false); err != nil {
			return err
		}
		if err := s.passwordResetTokenRepo.WithTx(tx).MarkUsedByHash(ctx, hash); err != nil {
			return err
		}
		if err := s.passwordResetTokenRepo.WithTx(tx).InvalidateAllByUserID(ctx, t.UserID); err != nil {
			return err
		}
		if _, err := s.refreshTokenRepo.WithTx(tx).RevokeAllByUserID(ctx, t.UserID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}

	slog.Info("password reset ok", "user_id", t.UserID.String())

	return nil
}

func (s *service) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return domain.ErrUnauthorized
	}

	u, err := s.userRepo.GetByID(ctx, uid)
	if err != nil {
		return err
	}

	if u.AuthProvider != domain.AuthProviderEmail || u.PasswordHash == nil {
		return domain.ErrPasswordChangeNotAllowed
	}

	if err := s.authProvider.ComparePassword(*u.PasswordHash, currentPassword); err != nil {
		slog.Warn("password change failed", "reason", "incorrect_current_password", "user_id", u.ID.String())
		return domain.ErrIncorrectPassword
	}

	if err := s.authProvider.ValidatePassword(newPassword); err != nil {
		slog.Warn("password change failed", "reason", "weak_password", "user_id", u.ID.String())
		return err
	}

	hashed, err := s.authProvider.HashPassword(newPassword)
	if err != nil {
		return err
	}

	if err := s.userRepo.UpdatePassword(ctx, u.ID, hashed); err != nil {
		return err
	}

	if err := s.userRepo.UpdateMustChangePassword(ctx, u.ID, false); err != nil {
		return err
	}

	// Boot every other session.
	revoked, _ := s.refreshTokenRepo.RevokeAllByUserID(ctx, u.ID)

	slog.Info("password changed", "user_id", u.ID.String(), "role", string(u.Role), "sessions_revoked", revoked)

	return nil
}

func (s *service) SetPassword(ctx context.Context, userID, newPassword string) error {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return domain.ErrUnauthorized
	}

	u, err := s.userRepo.GetByID(ctx, uid)
	if err != nil {
		return err
	}

	// First-time set only. An account that already has a password must go through
	// ChangePassword (which verifies the current one).
	if u.PasswordHash != nil {
		return domain.ErrPasswordChangeNotAllowed
	}

	if err := s.authProvider.ValidatePassword(newPassword); err != nil {
		return err
	}

	hashed, err := s.authProvider.HashPassword(newPassword)
	if err != nil {
		return err
	}

	if err := s.userRepo.UpdatePassword(ctx, u.ID, hashed); err != nil {
		return err
	}

	if err := s.userRepo.UpdateMustChangePassword(ctx, u.ID, false); err != nil {
		return err
	}

	// No session revocation: the caller's bl_session is a self-contained JWT (not a
	// DB refresh token), and a brand-new account has no other sessions to boot. The
	// patient stays logged in and keeps browsing.
	return nil
}

// =============================================================================
// EMAIL VERIFICATION
// =============================================================================

func (s *service) VerifyEmail(ctx context.Context, token string) (*domain.User, error) {
	hash := s.authProvider.HashToken(token)

	t, err := s.emailVerificationRepo.GetValidByHash(ctx, hash)
	if err != nil {
		return nil, err
	}

	if err := s.userRepo.VerifyEmail(ctx, t.UserID); err != nil {
		return nil, err
	}

	if err := s.emailVerificationRepo.MarkUsedByHash(ctx, hash); err != nil {
		return nil, err
	}
	_ = s.emailVerificationRepo.InvalidateAllByUserID(ctx, t.UserID)

	u, err := s.userRepo.GetByID(ctx, t.UserID)
	if err != nil {
		return nil, err
	}

	return u, nil
}

func (s *service) ResendVerification(ctx context.Context, email string) error {
	u, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		// Don't leak existence.
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil
		}
		return err
	}

	if u.EmailVerified {
		return domain.ErrAlreadyVerified
	}

	// Rate limit.
	since := time.Now().Add(-PasswordResetRateLimitDuration)
	count, err := s.emailVerificationRepo.CountRecentByUserID(ctx, u.ID, since)
	if err != nil {
		return err
	}
	if count >= PasswordResetRateLimitCount {
		return domain.ErrRateLimited
	}

	return s.sendVerificationEmail(ctx, u)
}

// =============================================================================
// TOKEN VALIDATION (for middleware)
// =============================================================================

func (s *service) ValidateAccessToken(token string) (*domain.AuthClaims, error) {
	return s.authProvider.ValidateAccessToken(token)
}

// =============================================================================
// HELPERS
// =============================================================================

func (s *service) checkAccountStatus(u *domain.User) error {
	switch u.Status {
	case domain.UserStatusSuspended:
		return domain.ErrAccountSuspended
	case domain.UserStatusBanned:
		return domain.ErrAccountBanned
	}
	return nil
}

func (s *service) issueTokenPair(ctx context.Context, u *domain.User, deviceInfo, ipAddress, userAgent string) (*TokenPair, error) {
	tokens, err := s.authProvider.GenerateTokenPair(u.ID.String(), u.Email, string(u.Role))
	if err != nil {
		return nil, err
	}

	hash := s.authProvider.HashToken(tokens.RefreshToken)
	if _, err := s.refreshTokenRepo.Create(ctx, u.ID, hash, deviceInfo, ipAddress, userAgent, time.Now().Add(RefreshTokenExpiry)); err != nil {
		return nil, err
	}

	return tokens, nil
}

func (s *service) sendVerificationEmail(ctx context.Context, u *domain.User) error {
	rawToken, err := s.authProvider.GenerateSecureToken()
	if err != nil {
		return err
	}
	hash := s.authProvider.HashToken(rawToken)

	if _, err := s.emailVerificationRepo.Create(ctx, u.ID, hash, time.Now().Add(EmailVerificationTokenExpiry)); err != nil {
		return err
	}

	return s.messagingService.SendVerificationEmail(ctx, u, rawToken)
}
