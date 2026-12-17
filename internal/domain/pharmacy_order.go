package domain

import (
	"time"

	"github.com/google/uuid"
)

// PharmacyOrder is the fulfillment/transmission record for a prescription: what we
// sent the pharmacy and the status it reported back. Separate from Prescription
// (the clinical/legal record). Raw audit payloads live in the DB, not here.
// PatientOrder is a fulfillment record joined with the product it ships — one
// row of the patient portal's order history.
type PatientOrder struct {
	Order    PharmacyOrder
	Molecule Molecule
	Strength string
}

type PharmacyOrder struct {
	ID                uuid.UUID  `json:"id"`
	PrescriptionID    uuid.UUID  `json:"prescription_id"`
	PharmacyCode      string     `json:"pharmacy_code"`
	ReferenceID       string     `json:"reference_id"`
	ExternalOrderID   *string    `json:"external_order_id,omitempty"`
	TransmitStatus    string     `json:"transmit_status"`
	FulfillmentStatus *string    `json:"fulfillment_status,omitempty"`
	TrackingNumber    *string    `json:"tracking_number,omitempty"`
	TransmitAttempts  int        `json:"transmit_attempts"`
	LastError         *string    `json:"last_error,omitempty"`
	TransmittedAt     *time.Time `json:"transmitted_at,omitempty"`
	ShippedAt         *time.Time `json:"shipped_at,omitempty"`
	// DeliveredAt is patient-confirmed — no pharmacy reports delivery.
	DeliveredAt     *time.Time `json:"delivered_at,omitempty"`
	StatusUpdatedAt *time.Time `json:"status_updated_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// TrackerStage is the patient-facing progress step, shared by the portal tracker
// and the order emails so the two can never drift apart.
type TrackerStage struct {
	Step  int    `json:"step"` // 1-4
	Label string `json:"label"`
}

// fulfillmentShipped is the only fulfillment status that changes the stage; the
// pharmacy's earlier statuses (scheduled, ready_for_fulfillment, fulfillment,
// final_verification) all mean the same thing to a patient — "at the pharmacy".
const fulfillmentShipped = "shipped"

// ShipmentStage maps a pharmacy order to the 4-step tracker the patient sees.
// Steps 1-2 (Order Placed, Physician Review) are complete by definition: an order
// only exists after payment and a physician approval.
//
// Step 4 reads "Shipped" on carrier pickup and only becomes "Delivered" once the
// patient confirms it in the portal — no pharmacy reports delivery, so the tracker
// never claims one it can't observe.
func ShipmentStage(fulfillmentStatus *string, deliveredAt *time.Time) TrackerStage {
	if deliveredAt != nil {
		return TrackerStage{Step: 4, Label: "Delivered"}
	}
	if fulfillmentStatus != nil && *fulfillmentStatus == fulfillmentShipped {
		return TrackerStage{Step: 4, Label: "Shipped"}
	}
	return TrackerStage{Step: 3, Label: "Pharmacy"}
}
