package prescribing

import "github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

// SuggestedPrescription is the physician's pre-filled Rx for a case: the chosen
// pharmacy formulation and the default starting dose, plus the menus the
// physician may switch to (other eligible formulations, other dose rungs). It is
// pure/deterministic and computed fresh at review time — never stored.
type SuggestedPrescription struct {
	Molecule     domain.Molecule
	Formulation  Formulation         // chosen: pharmacy + additive + SKU
	Dose         domain.DosingStep   // default new-patient starting dose (lowest rung)
	Alternatives []Formulation       // other eligible pharmacies the physician may switch to
	Ladder       []domain.DosingStep // the full dose menu for the chosen pharmacy
}

// Suggest builds the pre-filled prescription for a new case: it routes to the
// filling pharmacy for the patient's state (primary first), narrows that pharmacy's
// ladder to the plan's box supply (targetDaysSupply — 28 monthly / 84 multi-month),
// then defaults the dose to the lowest rung/first option — every new patient starts
// low. ladders maps each pharmacy to its full dose ladder for the case's product.
// ok=false when no pharmacy serves the state, or the chosen pharmacy has no dosing
// ladder for that box supply.
func Suggest(
	product domain.Product,
	patientState string,
	targetDaysSupply int,
	wantMaintenance bool,
	candidates []Formulation,
	coverage map[domain.Pharmacy][]string,
	ladders map[domain.Pharmacy][]domain.DosingStep,
) (SuggestedPrescription, bool) {
	chosen, alternatives, ok := ResolveFormulation(candidates, patientState, coverage, nil)
	if !ok {
		return SuggestedPrescription{}, false
	}
	ladder := ladderForSupply(ladders[chosen.Pharmacy], targetDaysSupply)
	ladder = filterByKind(ladder, wantMaintenance)
	if len(ladder) == 0 {
		return SuggestedPrescription{}, false
	}
	return SuggestedPrescription{
		Molecule:     moleculeFor(product),
		Formulation:  chosen,
		Dose:         ladder[0],
		Alternatives: alternatives,
		Ladder:       ladder,
	}, true
}

// ladderForSupply keeps only the options whose box days-supply matches the plan,
// preserving order. This is how the plan picks the 28-day vs 84-day ladder.
func ladderForSupply(ladder []domain.DosingStep, days int) []domain.DosingStep {
	out := make([]domain.DosingStep, 0, len(ladder))
	for _, s := range ladder {
		if s.DaysSupply == days {
			out = append(out, s)
		}
	}
	return out
}

// filterByKind narrows the ladder to the titration rungs for a new patient, or the
// maintenance rungs for one already on a GLP-1 (intake glp1_use). An empty result
// (e.g. maintenance not yet seeded for this box supply) yields no suggestion — the
// caller treats that as ok=false rather than defaulting to the wrong kind.
func filterByKind(ladder []domain.DosingStep, wantMaintenance bool) []domain.DosingStep {
	want := domain.DoseKindTitration
	if wantMaintenance {
		want = domain.DoseKindMaintenance
	}
	out := make([]domain.DosingStep, 0, len(ladder))
	for _, s := range ladder {
		if s.Kind == want {
			out = append(out, s)
		}
	}
	return out
}

func moleculeFor(product domain.Product) domain.Molecule {
	switch product {
	case domain.ProductSemaInjectable:
		return domain.MoleculeSemaglutide
	case domain.ProductTirzInjectable:
		return domain.MoleculeTirzepatide
	default:
		return ""
	}
}
