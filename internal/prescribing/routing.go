// Package prescribing computes the physician's pre-filled prescription: the
// formulation (pharmacy + additive), dosing sig, and plan terms. It is pure —
// no DB, no clock — so it stays fully unit-testable.
package prescribing

import "github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

// Formulation is one pharmacy's version of a product: the same active drug, its
// own additive/carrier, its own SKU and product id. It is bound to the filling
// pharmacy so the written Rx matches what is dispensed.
type Formulation struct {
	Pharmacy  domain.Pharmacy
	Carrier   domain.Additive
	SKU       string // physician/pharmacy-facing name, includes the carrier
	ProductID string // LifeFile lfProductID (starting step); used at transmission
}

// ResolveFormulation picks which formulation to dispense from a product's
// candidate formulations (primary first).
//
// Default path: the pharmacy determines the additive — the primary formulation
// that serves the patient's state is chosen. Override path: a physician may pass
// a preferred carrier (e.g. the patient is allergic to B6, or niacinamide suits
// their injection-site reactions), which reroutes to the pharmacy that makes it.
//
// Only pharmacies that ship to the patient's state are eligible. coverage maps a
// pharmacy to the states it serves; a nil coverage disables the filter (used
// before real coverage data is wired). A non-nil coverage is authoritative — a
// pharmacy with no listed states serves nowhere.
//
// Returns the chosen formulation, the other eligible formulations (the
// alternatives the physician may switch to), and ok=false if none serve the state.
func ResolveFormulation(
	candidates []Formulation,
	patientState string,
	coverage map[domain.Pharmacy][]string,
	preferred *domain.Additive,
) (chosen Formulation, alternatives []Formulation, ok bool) {
	eligible := make([]Formulation, 0, len(candidates))
	for _, f := range candidates {
		if serves(coverage, f.Pharmacy, patientState) {
			eligible = append(eligible, f)
		}
	}
	if len(eligible) == 0 {
		return Formulation{}, nil, false
	}

	// Default to the primary (first) eligible; honor a preferred carrier if it is
	// available in the patient's state.
	idx := 0
	if preferred != nil {
		for i, f := range eligible {
			if f.Carrier == *preferred {
				idx = i
				break
			}
		}
	}

	chosen = eligible[idx]
	for i, f := range eligible {
		if i != idx {
			alternatives = append(alternatives, f)
		}
	}
	return chosen, alternatives, true
}

func serves(coverage map[domain.Pharmacy][]string, ph domain.Pharmacy, state string) bool {
	if coverage == nil {
		return true
	}
	for _, s := range coverage[ph] {
		if s == state {
			return true
		}
	}
	return false
}
