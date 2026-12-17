package domain

import (
	"time"

	"github.com/google/uuid"
)

type AuthClaims struct {
	UserID string
	Email  string
	Role   string
}

type RefreshToken struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"user_id"`
	TokenHash  string     `json:"-"`
	DeviceInfo *string    `json:"device_info,omitempty"`
	IPAddress  *string    `json:"ip_address,omitempty"`
	UserAgent  *string    `json:"user_agent,omitempty"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (rt *RefreshToken) IsExpired() bool { return rt.ExpiresAt.Before(time.Now()) }
func (rt *RefreshToken) IsRevoked() bool { return rt.RevokedAt != nil }

type PasswordResetToken struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	TokenHash string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func (prt *PasswordResetToken) IsExpired() bool { return prt.ExpiresAt.Before(time.Now()) }
func (prt *PasswordResetToken) IsUsed() bool    { return prt.UsedAt != nil }

type EmailVerificationToken struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	TokenHash string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func (evt *EmailVerificationToken) IsExpired() bool { return evt.ExpiresAt.Before(time.Now()) }
func (evt *EmailVerificationToken) IsUsed() bool    { return evt.UsedAt != nil }
