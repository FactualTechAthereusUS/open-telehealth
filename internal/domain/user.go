package domain

import (
	"time"

	"github.com/google/uuid"
)

type UserRole string

const (
	UserRolePatient   UserRole = "patient"
	UserRolePhysician UserRole = "physician"
	UserRoleAdmin     UserRole = "admin"
)

type UserStatus string

const (
	UserStatusActive    UserStatus = "active"
	UserStatusSuspended UserStatus = "suspended"
	UserStatusBanned    UserStatus = "banned"
)

type AuthProvider string

const (
	AuthProviderEmail AuthProvider = "email"
)

type User struct {
	ID                 uuid.UUID    `json:"id"`
	Email              string       `json:"email"`
	PasswordHash       *string      `json:"-"`
	Role               UserRole     `json:"role"`
	Status             UserStatus   `json:"status"`
	EmailVerified      bool         `json:"email_verified"`
	MustChangePassword bool         `json:"must_change_password"`
	AuthProvider       AuthProvider `json:"auth_provider"`
	FirstName          *string      `json:"first_name,omitempty"`
	LastName           *string      `json:"last_name,omitempty"`
	Phone              *string      `json:"phone,omitempty"`
	Country            *string      `json:"country,omitempty"`
	DateOfBirth        *time.Time   `json:"date_of_birth,omitempty"`
	AvatarURL          *string      `json:"avatar_url,omitempty"`
	CreatedAt          time.Time    `json:"created_at"`
	UpdatedAt          time.Time    `json:"updated_at"`
	DeletedAt          *time.Time   `json:"-"`
}

func (u *User) IsDeleted() bool   { return u.DeletedAt != nil }
func (u *User) IsActive() bool    { return u.Status == UserStatusActive && !u.IsDeleted() }
func (u *User) IsSuspended() bool { return u.Status == UserStatusSuspended }
func (u *User) IsBanned() bool    { return u.Status == UserStatusBanned }

func (u *User) FullName() string {
	firstName, lastName := "", ""
	if u.FirstName != nil {
		firstName = *u.FirstName
	}
	if u.LastName != nil {
		lastName = *u.LastName
	}
	if firstName == "" && lastName == "" {
		return ""
	}
	if firstName == "" {
		return lastName
	}
	if lastName == "" {
		return firstName
	}
	return firstName + " " + lastName
}
