package dto

import "github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

// UpdateMyProfileRequest is the patient-editable identity slice. Email, phone,
// and DOB are support-only changes.
type UpdateMyProfileRequest struct {
	FirstName string `json:"first_name" binding:"required,max=50"`
	LastName  string `json:"last_name" binding:"required,max=50"`
}

type MyProfileResponse struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// MyShippingAddressResponse is the current delivery address — what the next
// pharmacy send will ship to.
type MyShippingAddressResponse struct {
	Street string `json:"street"`
	Apt    string `json:"apt,omitempty"`
	City   string `json:"city"`
	State  string `json:"state"`
	Zip    string `json:"zip"`
}

func NewMyShippingAddressResponse(p *domain.Patient) MyShippingAddressResponse {
	return MyShippingAddressResponse{
		Street: p.ShipStreet,
		Apt:    p.ShipApt,
		City:   p.ShipCity,
		State:  p.ShipState,
		Zip:    p.ShipZip,
	}
}

// UpdateMyShippingAddressRequest omits state on purpose — state drives pharmacy
// licensing/routing, so a state move goes through support.
type UpdateMyShippingAddressRequest struct {
	Street string `json:"street" binding:"required,max=120"`
	Apt    string `json:"apt" binding:"omitempty,max=40"`
	City   string `json:"city" binding:"required,max=80"`
	Zip    string `json:"zip" binding:"required,len=5,numeric"`
}
