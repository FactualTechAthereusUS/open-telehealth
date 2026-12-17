package domain

// PlanPrice is the server-owned price for a (product, plan) — the source of truth for the
// charge amount. Flat per plan (not a function of dose). RenewalPriceCents is set only for the
// monthly plan (its higher recurring price); it stays nil for multi-month plans.
type PlanPrice struct {
	Product           Product
	Plan              Plan
	CycleMonths       int
	PriceCents        int
	RenewalPriceCents *int
	DoctorFeeCents    int
	// PlanName is the generic, customer-safe label for the Meta Purchase content_name
	// (e.g. "Your Company 3-Month Plan"). Never the molecule/condition.
	PlanName *string
}
