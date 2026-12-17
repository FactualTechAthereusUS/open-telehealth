package domain

import (
	"time"

	"github.com/google/uuid"
)

type PhysicianStatus string

const (
	PhysicianStatusActive   PhysicianStatus = "active"
	PhysicianStatusInactive PhysicianStatus = "inactive"
)

type PhysicianLicenseStatus string

const (
	PhysicianLicenseStatusActive   PhysicianLicenseStatus = "active"
	PhysicianLicenseStatusInactive PhysicianLicenseStatus = "inactive"
	PhysicianLicenseStatusExpired  PhysicianLicenseStatus = "expired"
)

type Physician struct {
	ID          uuid.UUID       `json:"id"`
	UserID      uuid.UUID       `json:"user_id"`
	NPI         string          `json:"npi"`
	DEA         *string         `json:"dea,omitempty"`
	DEAExp      *time.Time      `json:"dea_exp,omitempty"`
	Credentials *string         `json:"credentials,omitempty"`
	Status      PhysicianStatus `json:"status"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`

	// Denormalized from the backing user row (populated on read for admin views).
	Email     *string `json:"email,omitempty"`
	FirstName *string `json:"first_name,omitempty"`
	LastName  *string `json:"last_name,omitempty"`

	Licenses []*PhysicianLicense `json:"licenses,omitempty"`
}

type PhysicianLicense struct {
	ID            uuid.UUID              `json:"id"`
	PhysicianID   uuid.UUID              `json:"physician_id"`
	State         string                 `json:"state"`
	LicenseNumber *string                `json:"license_number,omitempty"`
	ExpiresAt     *time.Time             `json:"expires_at,omitempty"`
	Status        PhysicianLicenseStatus `json:"status"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
}
