package dto

import (
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// MyShipmentResponse is the patient's current shipment for the portal's Next Shipment
// card: the product from the prescription + the pharmacy's fulfillment status. Tracking
// and shipped_at stay null until the pharmacy pushes an update.
type MyShipmentResponse struct {
	Product           string              `json:"product"`  // molecule (e.g. "tirzepatide")
	Strength          string              `json:"strength"` // e.g. "22mg-4mg/mL MDV"
	Pharmacy          string              `json:"pharmacy"` // pharmacy_code (e.g. "lifefile")
	TransmitStatus    string              `json:"transmit_status"`
	FulfillmentStatus *string             `json:"fulfillment_status,omitempty"`
	Stage             domain.TrackerStage `json:"stage"`
	TrackingNumber    *string             `json:"tracking_number,omitempty"`
	ShippedAt         *time.Time          `json:"shipped_at,omitempty"`
	CreatedAt         time.Time           `json:"created_at"`
}

func NewMyShipmentResponse(order *domain.PharmacyOrder, rx *domain.Prescription) MyShipmentResponse {
	return MyShipmentResponse{
		Product:           string(rx.Molecule),
		Strength:          rx.Strength,
		Pharmacy:          order.PharmacyCode,
		TransmitStatus:    order.TransmitStatus,
		FulfillmentStatus: order.FulfillmentStatus,
		Stage:             domain.ShipmentStage(order.FulfillmentStatus, order.DeliveredAt),
		TrackingNumber:    order.TrackingNumber,
		ShippedAt:         order.ShippedAt,
		CreatedAt:         order.CreatedAt,
	}
}

// MyShipmentListItem is one row of the portal's order history: a pharmacy order
// joined with the product it ships. id drives the tracking modal.
type MyShipmentListItem struct {
	ID                string              `json:"id"`
	Product           string              `json:"product"`
	Strength          string              `json:"strength"`
	Pharmacy          string              `json:"pharmacy"`
	TransmitStatus    string              `json:"transmit_status"`
	FulfillmentStatus *string             `json:"fulfillment_status,omitempty"`
	Stage             domain.TrackerStage `json:"stage"`
	TrackingNumber    *string             `json:"tracking_number,omitempty"`
	ShippedAt         *time.Time          `json:"shipped_at,omitempty"`
	CreatedAt         time.Time           `json:"created_at"`
}

func NewMyShipmentListItem(o domain.PatientOrder) MyShipmentListItem {
	return MyShipmentListItem{
		ID:                o.Order.ID.String(),
		Product:           string(o.Molecule),
		Strength:          o.Strength,
		Pharmacy:          o.Order.PharmacyCode,
		TransmitStatus:    o.Order.TransmitStatus,
		FulfillmentStatus: o.Order.FulfillmentStatus,
		Stage:             domain.ShipmentStage(o.Order.FulfillmentStatus, o.Order.DeliveredAt),
		TrackingNumber:    o.Order.TrackingNumber,
		ShippedAt:         o.Order.ShippedAt,
		CreatedAt:         o.Order.CreatedAt,
	}
}
