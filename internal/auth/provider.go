package auth

import (
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// TokenPair is what gets returned to the client after a successful login or refresh.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"` // access-token TTL in seconds
}

// AuthProvider abstracts JWT issuance and verification, plus the password
// hashing utilities. The default implementation is JWTProvider (HS256 + bcrypt).
//
// Strategy pattern: swap to PASETO, RSA-signed JWTs, or Argon2 by writing a
// new struct that satisfies this interface. No call site needs to change.
type AuthProvider interface {
	// Token issuance and verification
	GenerateTokenPair(userID, email, role string) (*TokenPair, error)
	ValidateAccessToken(token string) (*domain.AuthClaims, error)
	GenerateSecureToken() (string, error)
	HashToken(token string) string

	// Password handling
	HashPassword(password string) (string, error)
	ComparePassword(hashedPassword, password string) error
	ValidatePassword(password string) error
}
