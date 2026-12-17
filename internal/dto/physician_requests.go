package dto

import "time"

type CreatePhysicianRequest struct {
	Email       string                   `json:"email" binding:"required,email"`
	FirstName   *string                  `json:"first_name" binding:"omitempty,max=50"`
	LastName    *string                  `json:"last_name" binding:"omitempty,max=50"`
	NPI         string                   `json:"npi" binding:"required,max=20"`
	DEA         *string                  `json:"dea" binding:"omitempty,max=20"`
	DEAExp      *time.Time               `json:"dea_exp" binding:"omitempty"`
	Credentials *string                  `json:"credentials" binding:"omitempty,max=100"`
	Licenses    []CreatePhysicianLicense `json:"licenses" binding:"omitempty,dive"`
}

type CreatePhysicianLicense struct {
	State         string     `json:"state" binding:"required,len=2"`
	LicenseNumber *string    `json:"license_number" binding:"omitempty,max=50"`
	ExpiresAt     *time.Time `json:"expires_at" binding:"omitempty"`
}

// AdminSetPhysicianPasswordRequest is the admin-panel body to replace a
// physician's password. Complexity is enforced server-side (ValidatePassword).
type AdminSetPhysicianPasswordRequest struct {
	Email       string `json:"email" binding:"required,email"`
	NewPassword string `json:"new_password" binding:"required"`
}
