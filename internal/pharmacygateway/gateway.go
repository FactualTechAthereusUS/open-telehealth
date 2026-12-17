// Package pharmacygateway is the Strategy slot for transmitting prescriptions to
// a pharmacy and reading status back. Each pharmacy has its own implementation
// (LifeFile = LifeFile; Partner C = its own vendor API; etc.). The rest of the app talks
// to PharmacyGateway and never knows which pharmacy it is dealing with.
package pharmacygateway

import (
	"context"
	"errors"
)

// ErrNotImplemented is returned by gateway methods that are not wired yet.
var ErrNotImplemented = errors.New("pharmacygateway: not implemented")

// Patient is the ship-to / clinical subject on an order.
type Patient struct {
	FirstName    string
	LastName     string
	Gender       string // "m" | "f" | "u"
	DateOfBirth  string // yyyy-mm-dd
	AddressLine1 string
	AddressLine2 string
	City         string
	State        string // 2-letter
	Zip          string
	PhoneMobile  string
	Email        string
}

// Prescriber is the signing physician. NPI + LastName are the LifeFile minimum.
type Prescriber struct {
	NPI          string
	FirstName    string
	LastName     string
	LicenseState string // 2-letter
}

// Shipping is where the box goes. ServiceCode is the pharmacy's carrier code.
type Shipping struct {
	AddressLine1 string
	AddressLine2 string
	City         string
	State        string
	Zip          string
	ServiceCode  int
}

// OrderLine is one dispensed item — a drug line or a supply (syringe) line.
type OrderLine struct {
	LFProductID   int
	DrugName      string
	DrugStrength  string
	DrugForm      string
	Quantity      string
	QuantityUnits string
	Directions    string
	DaysSupply    int
	Refills       int
	ScheduleCode  string // "L" for the compound, "O" for supplies
	RxType        string // "new" | "refill" (LifeFile: always "new")
	UUID          string // v4; required when RxType == "new"
	DateWritten   string // yyyy-mm-dd
	// ClinicalDifferenceStatement: LifeFile requires this on compounded lines
	// (why the compound clinically differs from the commercial product) in lieu
	// of a diagnosis code.
	ClinicalDifferenceStatement string
}

// Order is the pharmacy-agnostic order our app hands to a gateway.
type Order struct {
	MessageID   int    // unique sequence id in our system
	ReferenceID string // our prescription/order id, for correlation
	Patient     Patient
	Prescriber  Prescriber
	Shipping    Shipping
	Lines       []OrderLine
}

// OrderResult is what the pharmacy returns after accepting an order.
type OrderResult struct {
	ExternalOrderID string
	Raw             []byte
}

// OrderStatus is a point-in-time status (from a poll).
type OrderStatus struct {
	ExternalOrderID string
	Status          string
	TrackingNumber  string
}

// OrderStatusCode is the normalized, pharmacy-agnostic lifecycle status.
type OrderStatusCode string

const (
	StatusUnknown             OrderStatusCode = "unknown"
	StatusScheduled           OrderStatusCode = "scheduled"
	StatusReadyForFulfillment OrderStatusCode = "ready_for_fulfillment"
	StatusFulfillment         OrderStatusCode = "fulfillment"
	StatusFinalVerification   OrderStatusCode = "final_verification"
	StatusShipped             OrderStatusCode = "shipped"
)

// StatusUpdate is one normalized inbound status push (from a webhook). A single
// push may carry several (one per Rx line), so ParseWebhook returns a slice.
type StatusUpdate struct {
	ReferenceID     string          // our order id (primary correlation key)
	ExternalOrderID string          // the pharmacy's order id
	FillID          string          // per-Rx fill id
	RxNumber        string          // per-Rx number
	Status          OrderStatusCode // normalized
	RawStatus       string          // original status string from the pharmacy
	TrackingNumber  string
	DeliveryService string // shipping service name, e.g. "UPS next day air." (empty until shipped)
	StatusAt        string // pharmacy-reported status timestamp
	Raw             []byte // the raw object, for audit
}

// PharmacyGateway is the strategy interface. One implementation per pharmacy.
type PharmacyGateway interface {
	// Code returns the pharmacy code, e.g. "lifefile".
	Code() string
	// SubmitOrder transmits an order and returns the pharmacy's order id.
	SubmitOrder(ctx context.Context, order Order) (*OrderResult, error)
	// CheckStatus polls the pharmacy for an order's status (fallback path).
	CheckStatus(ctx context.Context, externalOrderID string) (*OrderStatus, error)
	// ParseWebhook turns an inbound status push into normalized updates. A single
	// push can carry several (one per Rx line), hence a slice.
	ParseWebhook(headers map[string]string, body []byte) ([]StatusUpdate, error)
}
