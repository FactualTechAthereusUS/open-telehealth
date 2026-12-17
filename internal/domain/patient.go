package domain

import (
	"time"

	"github.com/google/uuid"
)

type Patient struct {
	ID          uuid.UUID  `json:"id"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	FirstName   string     `json:"first_name"`
	LastName    string     `json:"last_name"`
	DateOfBirth time.Time  `json:"date_of_birth"`
	SexAtBirth  string     `json:"sex_at_birth"`
	Email       string     `json:"email"`
	Phone       *string    `json:"phone,omitempty"`
	ShipStreet  string     `json:"ship_street"`
	ShipApt     string     `json:"ship_apt"`
	ShipCity    string     `json:"ship_city"`
	ShipState   string     `json:"ship_state"`
	ShipZip     string     `json:"ship_zip"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ShippingAddress is the delivery address captured at checkout for the pharmacy send.
type ShippingAddress struct {
	Street string
	Apt    string
	City   string
	State  string
	Zip    string
}
