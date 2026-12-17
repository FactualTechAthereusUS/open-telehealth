package domain

// PharmacyPolicy is a pharmacy's operational rulebook — the rules that differ from
// pharmacy to pharmacy and drive Rx generation plus the box/refill cadence. LifeFile's
// "no refills, one box at a time" lives here as data, not as hardcoded logic,
// so a refill-friendly pharmacy is a config row rather than a code change.
type PharmacyPolicy struct {
	Pharmacy        Pharmacy
	HonorsRefills   bool // false → a fresh e-signed Rx per box; true → standing refills on one Rx
	SealedBUDDays   int  // unopened shelf life → how far ahead we can ship → box size
	PunctureBUDDays int  // in-use limit once punctured → forces per-month vials in a multi-month box
	MaxRxPerMonth   int  // FDA copy cap per compounder per month (0 = n/a)
}

// BoxesForPlan returns how many sealed boxes (and therefore e-signed Rx, when the
// pharmacy honors no refills) are needed to cover a plan of planMonths, given that
// one box can hold at most the sealed BUD's worth of medication. e.g. a 90-day BUD
// yields 3-month boxes: 3-month plan → 1, 6-month → 2, 12-month → 4.
//
// This is the multi-month (84-day-box) path; the monthly plan is a fixed 1-box-per-
// month cadence by design and does not go through here.
func (p PharmacyPolicy) BoxesForPlan(planMonths int) int {
	if planMonths <= 0 {
		return 0
	}
	boxMonths := p.SealedBUDDays / 30
	if boxMonths < 1 {
		boxMonths = 1
	}
	return (planMonths + boxMonths - 1) / boxMonths // ceil(planMonths / boxMonths)
}
