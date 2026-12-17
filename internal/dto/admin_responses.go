package dto

import "time"

// Admin oversight responses. Statuses are returned RAW (backend enum); the admin
// frontend adapter maps them to its display enum. MRR/pricing is derived on the
// frontend (single source of pricing there).

type AdminCaseListItem struct {
	ID           string `json:"id"`
	PatientID    string `json:"patient_id"`
	PatientName  string `json:"patient_name"`
	PatientAge   int    `json:"patient_age"`
	PatientSex   string `json:"patient_sex"`
	PatientState string `json:"patient_state"`
	// Null when the case has no intake attached.
	PatientBMI    *float64   `json:"patient_bmi"`
	Product       string     `json:"product"`
	Plan          string     `json:"plan"`
	CaseType      string     `json:"case_type"`
	Status        string     `json:"status"`
	FlagStatus    string     `json:"flag_status"`
	PhysicianName string     `json:"physician_name"`
	SubmittedAt   time.Time  `json:"submitted_at"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
	Flags         []string   `json:"flags"`
}

// AdminCaseCounts are queue tallies over every case, not the returned page.
// status / flag / type are independent dimensions, so they are counted separately.
type AdminCaseCounts struct {
	Total                   int     `json:"total"`
	AwaitingDoctorReview    int     `json:"awaiting_doctor_review"`
	AwaitingInfo            int     `json:"awaiting_info"`
	AwaitingPatientResponse int     `json:"awaiting_patient_response"`
	AwaitingCheckin         int     `json:"awaiting_checkin"`
	Approved                int     `json:"approved"`
	Rejected                int     `json:"rejected"`
	Completed               int     `json:"completed"`
	Flagged                 int     `json:"flagged"`
	Reorder                 int     `json:"reorder"`
	ApprovedToday           int     `json:"approved_today"`
	RejectedToday           int     `json:"rejected_today"`
	AvgOpenWaitHours        float64 `json:"avg_open_wait_hours"`
}

type AdminCaseList struct {
	Items  []AdminCaseListItem `json:"items"`
	Total  int                 `json:"total"`
	Counts AdminCaseCounts     `json:"counts"`
}

type AdminCaseDetail struct {
	AdminCaseListItem
	IntakeSummary []IntakeField `json:"intake_summary"`
}

// AdminPatientListItem is one roster row. Two status fields, deliberately:
//
//	status      — the patient's LIFECYCLE state. Subscription-driven, falling back
//	              to case_status only for patients who have no subscription yet.
//	case_status — what a physician last did. A clinical event, not a lifecycle
//	              state: a paying patient whose refill is rejected is still active.
//
// Collapsing them into one field is what makes an active patient read as
// "Denied" the moment a refill is declined.
type AdminPatientListItem struct {
	ID            string     `json:"id"`
	FirstName     string     `json:"first_name"`
	LastName      string     `json:"last_name"`
	Email         string     `json:"email"`
	Age           int        `json:"age"`
	Sex           string     `json:"sex"`
	State         string     `json:"state"`
	Plan          string     `json:"plan"`
	Status        string     `json:"status"`
	CaseStatus    string     `json:"case_status"`
	CaseType      string     `json:"case_type"`
	CaseID        string     `json:"case_id,omitempty"`
	PhysicianName string     `json:"physician_name"`
	StartWeightLb *float64   `json:"start_weight_lb,omitempty"`
	GoalWeightLb  *float64   `json:"goal_weight_lb,omitempty"`
	JoinedAt      time.Time  `json:"joined_at"`
	LastActive    *time.Time `json:"last_active,omitempty"`

	SubscriptionStatus string     `json:"subscription_status"`
	SubscriptionPlan   string     `json:"subscription_plan"`
	MonthsOnPlan       int        `json:"months_on_plan"`
	TotalMonths        int        `json:"total_months"`
	NextBilling        *time.Time `json:"next_billing,omitempty"`
	CaseCount          int        `json:"case_count"`
	OpenCaseCount      int        `json:"open_case_count"`
}

// AdminPatientCounts are roster tallies over EVERY patient, ignoring both the
// page and the active filters — the KPI strip, status tabs and segment pills
// show whole-roster totals, so they must not shrink as the user pages or filters.
// past_due_by_plan carries the plan mix so the frontend can price MRR-at-risk;
// pricing is single-sourced there, not here.
type AdminPatientCounts struct {
	Total         int            `json:"total"`
	Active        int            `json:"active"`
	Paused        int            `json:"paused"`
	Canceled      int            `json:"canceled"`
	PastDue       int            `json:"past_due"`
	Denied        int            `json:"denied"`
	Pending       int            `json:"pending"`
	Month1        int            `json:"month1"`
	Month2        int            `json:"month2"`
	Segments      map[string]int `json:"segments"`
	PastDueByPlan map[string]int `json:"past_due_by_plan"`
}

type AdminPatientList struct {
	Items []AdminPatientListItem `json:"items"`
	// Total matching the CURRENT filters — drives the pager.
	Total  int                `json:"total"`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
	Counts AdminPatientCounts `json:"counts"`
}

type AdminSubscriptionBrief struct {
	Plan        string     `json:"plan"`
	Status      string     `json:"status"`
	StartedAt   time.Time  `json:"started_at"`
	NextBilling *time.Time `json:"next_billing,omitempty"`
	CardLast4   *string    `json:"card_last4,omitempty"`
}

type AdminRxItem struct {
	ID            string `json:"id"`
	Drug          string `json:"drug"`
	Dose          string `json:"dose"`
	PhysicianName string `json:"physician_name"`
	Refills       int    `json:"refills"`
	Status        string `json:"status"`
}

type AdminCaseBrief struct {
	ID            string    `json:"id"`
	Product       string    `json:"product"`
	PhysicianName string    `json:"physician_name"`
	Status        string    `json:"status"`
	Type          string    `json:"type"`
	Plan          string    `json:"plan"`
	SubmittedAt   time.Time `json:"submitted_at"`
}

type AdminPatientDetail struct {
	Patient       AdminPatientListItem    `json:"patient"`
	Intake        []IntakeField           `json:"intake"`
	Subscription  *AdminSubscriptionBrief `json:"subscription"`
	Prescriptions []AdminRxItem           `json:"prescriptions"`
	Cases         []AdminCaseBrief        `json:"cases"`
}

type AdminSubscriptionItem struct {
	ID          string    `json:"id"`
	PatientID   string    `json:"patient_id"`
	PatientName string    `json:"patient_name"`
	Plan        string    `json:"plan"`
	Status      string    `json:"status"`
	StartedAt   time.Time `json:"started_at"`
}

type AdminSubscriptionSummary struct {
	Total   int `json:"total"`
	Active  int `json:"active"`
	PastDue int `json:"past_due"`
}

type AdminSubscriptionsResponse struct {
	Items   []AdminSubscriptionItem  `json:"items"`
	Summary AdminSubscriptionSummary `json:"summary"`
}

// AdminOrderLine is one dispensed line on an order — either a compounded drug
// month from the prescription, or the syringe supply line. Mirrors what the
// pharmacy is actually sent, so an operator reading this sees the real order.
type AdminOrderLine struct {
	Label     string `json:"label"`
	DrugName  string `json:"drug_name"`
	Strength  string `json:"strength"`
	Sig       string `json:"sig"`
	Quantity  int    `json:"quantity"`
	Units     string `json:"units"`
	ProductID string `json:"product_id"`
}

// AdminOrderListItem is one row of the admin fulfillment roster.
//
// Two status fields, deliberately kept apart:
//
//	state              — the single state an operator acts on, resolved from
//	                     delivered_at + fulfillment_status + transmit_status.
//	transmit_status /  — the raw columns behind it, so the table can show what
//	fulfillment_status   the pharmacy actually said without the resolution
//	                     hiding a transmit failure.
//
// Nothing here is derived from anything the system cannot observe: there is no
// "in transit" because no pharmacy reports one, and delivered is patient-confirmed.
type AdminOrderListItem struct {
	ID              string `json:"id"`
	ReferenceID     string `json:"reference_id"`
	ExternalOrderID string `json:"external_order_id,omitempty"`
	State           string `json:"state"`
	TransmitStatus  string `json:"transmit_status"`
	// Null until the pharmacy pushes its first status.
	FulfillmentStatus *string `json:"fulfillment_status"`
	Pharmacy          string  `json:"pharmacy"`
	TrackingNumber    *string `json:"tracking_number"`
	// The transmit error an operator has to act on; null on a healthy order.
	LastError        *string    `json:"last_error"`
	TransmitAttempts int        `json:"transmit_attempts"`
	PlacedAt         time.Time  `json:"placed_at"`
	TransmittedAt    *time.Time `json:"transmitted_at"`
	ShippedAt        *time.Time `json:"shipped_at"`
	DeliveredAt      *time.Time `json:"delivered_at"`

	PatientID    string  `json:"patient_id"`
	PatientName  string  `json:"patient_name"`
	PatientEmail string  `json:"patient_email"`
	PatientPhone *string `json:"patient_phone"`
	// The real shipping address. An operator acts on this, so it is never
	// synthesized -- an order with an incomplete address shows it as blank.
	ShipStreet string `json:"ship_street"`
	ShipApt    string `json:"ship_apt"`
	ShipCity   string `json:"ship_city"`
	ShipState  string `json:"ship_state"`
	ShipZip    string `json:"ship_zip"`

	CaseID        string `json:"case_id"`
	CaseType      string `json:"case_type"`
	Plan          string `json:"plan"`
	PhysicianName string `json:"physician_name"`

	PrescriptionID string           `json:"prescription_id"`
	Molecule       string           `json:"molecule"`
	Strength       string           `json:"strength"`
	DoseOption     string           `json:"dose_option,omitempty"`
	DaysSupply     int              `json:"days_supply"`
	Refills        int              `json:"refills"`
	Additive       string           `json:"additive"`
	Sig            string           `json:"sig"`
	Lines          []AdminOrderLine `json:"lines"`

	// 1 is the patient's first fill; 2+ is a refill. Drives the row's tag.
	RefillNumber int `json:"refill_number"`

	// Billing, from the subscription that paid for this order. amount_cents is
	// the plan price; there is no per-order discount/tax split to report.
	SubscriptionStatus string  `json:"subscription_status"`
	PaymentState       string  `json:"payment_state"`
	AmountCents        *int32  `json:"amount_cents"`
	CardLast4          *string `json:"card_last4"`
	CardBrand          *string `json:"card_brand"`
	RefundAmountCents  *int32  `json:"refund_amount_cents"`
	PriorityReview     bool    `json:"priority_review"`
	ShippingProtection bool    `json:"shipping_protection"`
}

// AdminOrderCounts are tallies over EVERY order, independent of page and filter.
// The six state buckets are mutually exclusive and sum to total.
type AdminOrderCounts struct {
	Total             int     `json:"total"`
	Pending           int     `json:"pending"`
	Sent              int     `json:"sent"`
	AtPharmacy        int     `json:"at_pharmacy"`
	Shipped           int     `json:"shipped"`
	Delivered         int     `json:"delivered"`
	Failed            int     `json:"failed"`
	PlacedToday       int     `json:"placed_today"`
	RevenueTodayCents int64   `json:"revenue_today_cents"`
	AvgHoursToShip    float64 `json:"avg_hours_to_ship"`
}

type AdminOrderList struct {
	Items  []AdminOrderListItem `json:"items"`
	Total  int                  `json:"total"`
	Limit  int                  `json:"limit"`
	Offset int                  `json:"offset"`
	Counts AdminOrderCounts     `json:"counts"`
}
