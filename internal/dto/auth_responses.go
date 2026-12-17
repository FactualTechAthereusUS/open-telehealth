package dto

import (
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

type UserResponse struct {
	ID                 string `json:"id"`
	Email              string `json:"email"`
	Role               string `json:"role"`
	Status             string `json:"status"`
	EmailVerified      bool   `json:"email_verified"`
	MustChangePassword bool   `json:"must_change_password"`
	// PasswordSet is false for accounts auto-provisioned at checkout that haven't
	// set a password yet — the portal uses it to prompt "Secure your account".
	PasswordSet  bool       `json:"password_set"`
	AuthProvider string     `json:"auth_provider"`
	FirstName    *string    `json:"first_name,omitempty"`
	LastName     *string    `json:"last_name,omitempty"`
	Phone        *string    `json:"phone,omitempty"`
	Country      *string    `json:"country,omitempty"`
	DateOfBirth  *time.Time `json:"date_of_birth,omitempty"`
	AvatarURL    *string    `json:"avatar_url,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func NewUserResponse(user *domain.User) UserResponse {
	return UserResponse{
		ID:                 user.ID.String(),
		Email:              user.Email,
		Role:               string(user.Role),
		Status:             string(user.Status),
		EmailVerified:      user.EmailVerified,
		MustChangePassword: user.MustChangePassword,
		PasswordSet:        user.PasswordHash != nil,
		AuthProvider:       string(user.AuthProvider),
		FirstName:          user.FirstName,
		LastName:           user.LastName,
		Phone:              user.Phone,
		Country:            user.Country,
		DateOfBirth:        user.DateOfBirth,
		AvatarURL:          user.AvatarURL,
		CreatedAt:          user.CreatedAt,
		UpdatedAt:          user.UpdatedAt,
	}
}

type UserResponseMinimal struct {
	ID            string  `json:"id"`
	Email         string  `json:"email"`
	Role          string  `json:"role"`
	EmailVerified bool    `json:"email_verified"`
	FirstName     *string `json:"first_name,omitempty"`
	LastName      *string `json:"last_name,omitempty"`
}

func NewUserResponseMinimal(user *domain.User) UserResponseMinimal {
	return UserResponseMinimal{
		ID:            user.ID.String(),
		Email:         user.Email,
		Role:          string(user.Role),
		EmailVerified: user.EmailVerified,
		FirstName:     user.FirstName,
		LastName:      user.LastName,
	}
}

type TokensResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

type SignupResponse struct {
	User    UserResponseMinimal `json:"user"`
	Message string              `json:"message"`
}

type AuthResponse struct {
	User   UserResponse   `json:"user"`
	Tokens TokensResponse `json:"tokens"`
}

type RefreshResponse struct {
	Tokens TokensResponse `json:"tokens"`
}

type LogoutResponse struct {
	Message string `json:"message"`
}

type VerifyEmailResponse struct {
	User    VerifyEmailUserResponse `json:"user"`
	Message string                  `json:"message"`
}

type VerifyEmailUserResponse struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}
