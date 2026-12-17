package dto

import (
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

type PhysicianLicenseResponse struct {
	ID            string     `json:"id"`
	PhysicianID   string     `json:"physician_id"`
	State         string     `json:"state"`
	LicenseNumber *string    `json:"license_number,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type PhysicianResponse struct {
	ID          string                     `json:"id"`
	UserID      string                     `json:"user_id"`
	Email       *string                    `json:"email,omitempty"`
	FirstName   *string                    `json:"first_name,omitempty"`
	LastName    *string                    `json:"last_name,omitempty"`
	NPI         string                     `json:"npi"`
	DEA         *string                    `json:"dea,omitempty"`
	DEAExp      *time.Time                 `json:"dea_exp,omitempty"`
	Credentials *string                    `json:"credentials,omitempty"`
	Status      string                     `json:"status"`
	CreatedAt   time.Time                  `json:"created_at"`
	UpdatedAt   time.Time                  `json:"updated_at"`
	Licenses    []PhysicianLicenseResponse `json:"licenses"`
}

func NewPhysicianLicenseResponse(l *domain.PhysicianLicense) PhysicianLicenseResponse {
	return PhysicianLicenseResponse{
		ID:            l.ID.String(),
		PhysicianID:   l.PhysicianID.String(),
		State:         l.State,
		LicenseNumber: l.LicenseNumber,
		ExpiresAt:     l.ExpiresAt,
		Status:        string(l.Status),
		CreatedAt:     l.CreatedAt,
		UpdatedAt:     l.UpdatedAt,
	}
}

func NewPhysicianResponse(p *domain.Physician) PhysicianResponse {
	licenses := make([]PhysicianLicenseResponse, 0, len(p.Licenses))
	for _, l := range p.Licenses {
		licenses = append(licenses, NewPhysicianLicenseResponse(l))
	}
	return PhysicianResponse{
		ID:          p.ID.String(),
		UserID:      p.UserID.String(),
		Email:       p.Email,
		FirstName:   p.FirstName,
		LastName:    p.LastName,
		NPI:         p.NPI,
		DEA:         p.DEA,
		DEAExp:      p.DEAExp,
		Credentials: p.Credentials,
		Status:      string(p.Status),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
		Licenses:    licenses,
	}
}

type CreatePhysicianResponse struct {
	Physician         PhysicianResponse `json:"physician"`
	TemporaryPassword string            `json:"temporary_password"`
}

func NewCreatePhysicianResponse(p *domain.Physician, tempPassword string) CreatePhysicianResponse {
	return CreatePhysicianResponse{
		Physician:         NewPhysicianResponse(p),
		TemporaryPassword: tempPassword,
	}
}
