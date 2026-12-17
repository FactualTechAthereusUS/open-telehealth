package dto

import "time"

// Admin pharmacy-operations responses. Like the rest of the admin surface,
// statuses are returned RAW (the database's own enum values) and the frontend
// humanises casing only — so the console always matches the DB, the logs, and
// the API.

// AdminPharmacyPolicy is the partner's operational rulebook. Configured is false
// when the partner has no pharmacy_policies row at all, which is different from
// a policy of zeroes: it means the rules were never agreed, so the numbers here
// must not be shown as facts.
type AdminPharmacyPolicy struct {
	Configured      bool `json:"configured"`
	HonorsRefills   bool `json:"honors_refills"`
	SealedBudDays   int  `json:"sealed_bud_days"`
	PunctureBudDays int  `json:"puncture_bud_days"`
	MaxRxPerMonth   int  `json:"max_rx_per_month"`
}

// AdminPharmacyCounts are fulfillment tallies for one partner, keyed by the
// database's own status values so a new pharmacy status never needs a Go change.
//
// AwaitingTransmit is OUR backlog (we have not sent it yet); AwaitingDispense is
// THEIRS (sent, not yet shipped). The old console blurred these into one "queue
// depth" figure, which hid whether a stall was on our side or the pharmacy's.
type AdminPharmacyCounts struct {
	Transmit         map[string]int `json:"transmit"`
	Fulfillment      map[string]int `json:"fulfillment"`
	Total            int            `json:"total"`
	AwaitingTransmit int            `json:"awaiting_transmit"`
	AwaitingDispense int            `json:"awaiting_dispense"`
	Shipped          int            `json:"shipped"`
	Delivered        int            `json:"delivered"`
	Failed           int            `json:"failed"`
}

// AdminPharmacy is one partner in the console.
//
// Products is empty when the partner has no active formulation — it is
// configured but the routing resolver will never select it, which is the single
// most important fact about Partner B and Partner C today.
//
// AvgPrepHours is nil rather than 0 when nothing has shipped in the window, so
// the UI can render an em dash instead of claiming a zero-hour turnaround.
type AdminPharmacy struct {
	Code          string              `json:"code"`
	Name          string              `json:"name"`
	Integration   string              `json:"integration"`
	Status        string              `json:"status"`
	StatesCovered int                 `json:"states_covered"`
	Products      []string            `json:"products"`
	IsPrimary     bool                `json:"is_primary"`
	Policy        AdminPharmacyPolicy `json:"policy"`
	Counts        AdminPharmacyCounts `json:"counts"`
	AvgPrepHours  *float64            `json:"avg_prep_hours"`
	ShippedIn30d  int                 `json:"shipped_in_30d"`
	Throughput30d []int               `json:"throughput_30d"`
}

// AdminPharmacyEvent is one moment from a fulfillment record, reconstructed from
// the timestamps pharmacy_orders already keeps. Kind is transmitted / status /
// shipped / delivered / failed, and Detail's meaning follows from it.
type AdminPharmacyEvent struct {
	PharmacyCode string    `json:"pharmacy_code"`
	Kind         string    `json:"kind"`
	At           time.Time `json:"at"`
	ReferenceID  string    `json:"reference_id"`
	Detail       string    `json:"detail"`
}

// AdminPharmacyList is the whole console payload. Events ship alongside the
// partners because there are only ever a handful of partners and the UI filters
// the feed to whichever one is selected.
type AdminPharmacyList struct {
	Items  []AdminPharmacy      `json:"items"`
	Events []AdminPharmacyEvent `json:"events"`
	// UnservedStates are states no ROUTABLE pharmacy covers — active partners
	// that actually have a formulation. A patient in one of these cannot be
	// filled at all, which is invisible from coverage counts alone.
	UnservedStates []string `json:"unserved_states"`
}

// AdminPharmacyOrder is the transmission view of a fulfillment record: what we
// sent, what they answered, where it is. Deliberately not the customer-facing
// order shape, which carries plan and money instead.
type AdminPharmacyOrder struct {
	ID                string     `json:"id"`
	ReferenceID       string     `json:"reference_id"`
	ExternalOrderID   string     `json:"external_order_id"`
	TransmitStatus    string     `json:"transmit_status"`
	FulfillmentStatus string     `json:"fulfillment_status"`
	TrackingNumber    string     `json:"tracking_number"`
	TransmitAttempts  int        `json:"transmit_attempts"`
	LastError         string     `json:"last_error"`
	PatientName       string     `json:"patient_name"`
	Medication        string     `json:"medication"`
	CreatedAt         time.Time  `json:"created_at"`
	TransmittedAt     *time.Time `json:"transmitted_at"`
	ShippedAt         *time.Time `json:"shipped_at"`
	DeliveredAt       *time.Time `json:"delivered_at"`
}

type AdminPharmacyOrderList struct {
	Items []AdminPharmacyOrder `json:"items"`
}
