package prescribing

import (
	"testing"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

func lifeFileSema() []Formulation {
	return []Formulation{
		{domain.PharmacyLifeFile, domain.AdditivePyridoxineB6, "Semaglutide/Pyridoxine B6", ""},
	}
}

// lifeFileLadder is a minimal 2-rung LifeFile sema titration ladder for the tests,
// keyed by pharmacy the way the repo hands ladders to Suggest.
func lifeFileLadder() map[domain.Pharmacy][]domain.DosingStep {
	return map[domain.Pharmacy][]domain.DosingStep{
		domain.PharmacyLifeFile: {
			{Label: "Month 1", Kind: domain.DoseKindTitration, ProductID: "202468305", QtyML: 1, DaysSupply: 28, Sig: "Inject 0.21 mg (14 units) subcutaneously once weekly."},
			{Label: "Month 2", Kind: domain.DoseKindTitration, ProductID: "202468305", QtyML: 2, DaysSupply: 28, Sig: "Inject 0.42 mg (28 units) subcutaneously once weekly."},
		},
	}
}

func TestSuggest(t *testing.T) {
	coverageTX := map[domain.Pharmacy][]string{domain.PharmacyLifeFile: {"TX"}}

	t.Run("new sema case routes to LifeFile at the lowest dose", func(t *testing.T) {
		got, ok := Suggest(domain.ProductSemaInjectable, "TX", 28, false, lifeFileSema(), coverageTX, lifeFileLadder())
		if !ok {
			t.Fatal("want ok")
		}
		if got.Molecule != domain.MoleculeSemaglutide {
			t.Errorf("molecule: got %q", got.Molecule)
		}
		if got.Formulation.Pharmacy != domain.PharmacyLifeFile || got.Formulation.Carrier != domain.AdditivePyridoxineB6 {
			t.Errorf("formulation: got %+v", got.Formulation)
		}
		// A new patient starts at the lowest titration rung.
		if got.Dose.Label != "Month 1" || got.Dose.ProductID != "202468305" {
			t.Errorf("default dose should be the lowest rung: got %+v", got.Dose)
		}
		if len(got.Ladder) != 2 {
			t.Errorf("want the chosen pharmacy's titration ladder, got %d", len(got.Ladder))
		}
	})

	t.Run("no pharmacy serves the state -> not ok", func(t *testing.T) {
		if _, ok := Suggest(domain.ProductSemaInjectable, "CA", 28, false, lifeFileSema(), coverageTX, lifeFileLadder()); ok {
			t.Error("want ok=false when no pharmacy serves the state")
		}
	})

	t.Run("chosen pharmacy has no ladder -> not ok", func(t *testing.T) {
		empty := map[domain.Pharmacy][]domain.DosingStep{}
		if _, ok := Suggest(domain.ProductSemaInjectable, "TX", 28, false, lifeFileSema(), coverageTX, empty); ok {
			t.Error("want ok=false when the chosen pharmacy has no dosing ladder")
		}
	})

	t.Run("extra eligible pharmacies become alternatives", func(t *testing.T) {
		candidates := []Formulation{
			{domain.PharmacyLifeFile, domain.AdditivePyridoxineB6, "Semaglutide/Pyridoxine B6", ""},
			{domain.PharmacyPartnerB, domain.AdditiveGlycine, "Semaglutide/Glycine", ""},
		}
		coverage := map[domain.Pharmacy][]string{
			domain.PharmacyLifeFile: {"TX"},
			domain.PharmacyPartnerB:   {"TX"},
		}
		got, ok := Suggest(domain.ProductSemaInjectable, "TX", 28, false, candidates, coverage, lifeFileLadder())
		if !ok {
			t.Fatal("want ok")
		}
		if got.Formulation.Pharmacy != domain.PharmacyLifeFile {
			t.Errorf("primary should be chosen: got %+v", got.Formulation)
		}
		if len(got.Alternatives) != 1 || got.Alternatives[0].Pharmacy != domain.PharmacyPartnerB {
			t.Errorf("want Partner B as the alternative, got %+v", got.Alternatives)
		}
	})
}

// mixedLadder holds both the 28-day monthly rungs and a single 84-day sema titration
// option that expands to three lines (per-month vials) — the shape the plan filters.
func mixedLadder() map[domain.Pharmacy][]domain.DosingStep {
	return map[domain.Pharmacy][]domain.DosingStep{
		domain.PharmacyLifeFile: {
			{Label: "Month 1", Kind: domain.DoseKindTitration, ProductID: "202468305", QtyML: 1, DaysSupply: 28, Sig: "m1"},
			{Label: "Month 2", Kind: domain.DoseKindTitration, ProductID: "202468305", QtyML: 2, DaysSupply: 28, Sig: "m2"},
			{Label: "84-Day Titration", Kind: domain.DoseKindTitration, ProductID: "202468305", QtyML: 1, DaysSupply: 84, Sig: "headline",
				Lines: []domain.DoseLine{
					{Label: "Month 1", ProductID: "202468305", QtyML: 1, DaysSupply: 28, Sig: "m1"},
					{Label: "Month 2", ProductID: "202468305", QtyML: 2, DaysSupply: 28, Sig: "m2"},
					{Label: "Month 3", ProductID: "201234168", QtyML: 1, DaysSupply: 28, Sig: "m3"},
				}},
		},
	}
}

func TestSuggestPicksLadderByPlanSupply(t *testing.T) {
	coverageTX := map[domain.Pharmacy][]string{domain.PharmacyLifeFile: {"TX"}}

	t.Run("monthly plan keeps only the 28-day rungs", func(t *testing.T) {
		got, ok := Suggest(domain.ProductSemaInjectable, "TX", 28, false, lifeFileSema(), coverageTX, mixedLadder())
		if !ok {
			t.Fatal("want ok")
		}
		if len(got.Ladder) != 2 {
			t.Errorf("28-day ladder should be the 2 monthly rungs, got %d", len(got.Ladder))
		}
		if got.Dose.DaysSupply != 28 {
			t.Errorf("monthly box days-supply: got %d", got.Dose.DaysSupply)
		}
		if len(got.Dose.ResolveLines()) != 1 {
			t.Errorf("a monthly rung is single-line, got %d", len(got.Dose.ResolveLines()))
		}
	})

	t.Run("multi-month plan picks the 84-day option that expands to 3 lines", func(t *testing.T) {
		got, ok := Suggest(domain.ProductSemaInjectable, "TX", 84, false, lifeFileSema(), coverageTX, mixedLadder())
		if !ok {
			t.Fatal("want ok")
		}
		if len(got.Ladder) != 1 {
			t.Errorf("84-day ladder should be the single option, got %d", len(got.Ladder))
		}
		if got.Dose.DaysSupply != 84 {
			t.Errorf("box days-supply locked to 84: got %d", got.Dose.DaysSupply)
		}
		if lines := got.Dose.ResolveLines(); len(lines) != 3 {
			t.Fatalf("per-month box expands to 3 lines, got %d", len(lines))
		}
	})

	t.Run("no ladder for the plan's box supply -> not ok", func(t *testing.T) {
		if _, ok := Suggest(domain.ProductSemaInjectable, "TX", 84, false, lifeFileSema(), coverageTX, lifeFileLadder()); ok {
			t.Error("want ok=false when the pharmacy has no 84-day ladder")
		}
	})
}

// kindLadder has one titration rung and one maintenance rung at the same box supply,
// so the pre-fill must pick by the patient's glp1_use.
func kindLadder() map[domain.Pharmacy][]domain.DosingStep {
	return map[domain.Pharmacy][]domain.DosingStep{
		domain.PharmacyLifeFile: {
			{Label: "Month 1", Kind: domain.DoseKindTitration, ProductID: "202468305", QtyML: 1, DaysSupply: 28, Sig: "t"},
			{Label: "Maintenance 1", Kind: domain.DoseKindMaintenance, ProductID: "201234168", QtyML: 2, DaysSupply: 28, Sig: "m"},
		},
	}
}

func TestSuggestBranchesOnGLP1Use(t *testing.T) {
	coverageTX := map[domain.Pharmacy][]string{domain.PharmacyLifeFile: {"TX"}}

	t.Run("new patient (glp1_use=false) gets the titration rung", func(t *testing.T) {
		got, ok := Suggest(domain.ProductSemaInjectable, "TX", 28, false, lifeFileSema(), coverageTX, kindLadder())
		if !ok || got.Dose.Kind != domain.DoseKindTitration {
			t.Fatalf("want titration, got ok=%v kind=%q", ok, got.Dose.Kind)
		}
	})

	t.Run("patient already on a GLP-1 (glp1_use=true) gets the maintenance rung", func(t *testing.T) {
		got, ok := Suggest(domain.ProductSemaInjectable, "TX", 28, true, lifeFileSema(), coverageTX, kindLadder())
		if !ok || got.Dose.Kind != domain.DoseKindMaintenance {
			t.Fatalf("want maintenance, got ok=%v kind=%q", ok, got.Dose.Kind)
		}
	})

	t.Run("existing patient but no maintenance rung -> no suggestion (never auto-titrates)", func(t *testing.T) {
		if _, ok := Suggest(domain.ProductSemaInjectable, "TX", 28, true, lifeFileSema(), coverageTX, lifeFileLadder()); ok {
			t.Error("want ok=false when no maintenance rung is seeded for the box")
		}
	})
}
