package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
	"unicode"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	AccessTokenExpiry  = 24 * time.Hour
	RefreshTokenExpiry = 7 * 24 * time.Hour
	PasswordMinLength  = 8
	PasswordMaxLength  = 20
	BcryptCost         = 12
	SecureTokenLength  = 32
)

type JWTClaims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// JWTProvider is the default AuthProvider implementation: HS256-signed JWTs
// for access tokens, random base64 strings for refresh tokens, bcrypt for
// passwords. It satisfies the AuthProvider interface.
type JWTProvider struct {
	secretKey []byte
}

func NewJWTProvider(secretKey string) *JWTProvider {
	return &JWTProvider{
		secretKey: []byte(secretKey),
	}
}

func (p *JWTProvider) GenerateTokenPair(userID, email, role string) (*TokenPair, error) {
	now := time.Now()
	expiresAt := now.Add(AccessTokenExpiry)

	claims := JWTClaims{
		UserID: userID,
		Email:  email,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	accessToken, err := token.SignedString(p.secretKey)
	if err != nil {
		return nil, err
	}

	refreshToken, err := p.GenerateSecureToken()
	if err != nil {
		return nil, err
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(AccessTokenExpiry.Seconds()),
	}, nil
}

func (p *JWTProvider) ValidateAccessToken(tokenString string) (*domain.AuthClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return p.secretKey, nil
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, domain.ErrTokenExpired
		}
		return nil, domain.ErrInvalidToken
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		return nil, domain.ErrInvalidToken
	}

	return &domain.AuthClaims{
		UserID: claims.UserID,
		Email:  claims.Email,
		Role:   claims.Role,
	}, nil
}

func (p *JWTProvider) HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func (p *JWTProvider) GenerateSecureToken() (string, error) {
	bytes := make([]byte, SecureTokenLength)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

func (p *JWTProvider) HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func (p *JWTProvider) ComparePassword(hashedPassword, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
}

func (p *JWTProvider) ValidatePassword(password string) error {
	if len(password) < PasswordMinLength {
		return domain.ErrPasswordTooShort
	}
	if len(password) > PasswordMaxLength {
		return domain.ErrPasswordTooLong
	}

	var hasUpper, hasLower, hasNumber, hasSpecial bool
	for _, char := range password {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsNumber(char):
			hasNumber = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSpecial = true
		}
	}

	if !hasUpper {
		return domain.ErrPasswordNoUppercase
	}
	if !hasLower {
		return domain.ErrPasswordNoLowercase
	}
	if !hasNumber {
		return domain.ErrPasswordNoNumber
	}
	if !hasSpecial {
		return domain.ErrPasswordNoSpecial
	}

	return nil
}
