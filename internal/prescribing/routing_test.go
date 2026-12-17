package prescribing

import (
	"testing"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// sample sema formulations: LifeFile (+B6, primary) → Partner B (+Glycine, backup).
func semaForms() []Formulation {
	return []Formulation{
		{domain.PharmacyLifeFile, domain.AdditivePyridoxineB6, "Semaglutide/Pyridoxine B6", "202468305"},
		{domain.PharmacyPartnerB, domain.AdditiveGlycine, "Semaglutide/Glycine", ""},
	}
}

func ptr(c domain.Additive) *domain.Additive { return &c }

func TestResolveFormulation(t *testing.T) {
	t.Run("nil coverage defaults to primary", func(t *testing.T) {
		chosen, alts, ok := ResolveFormulation(semaForms(), "TX", nil, nil)
		if !ok || chosen.Pharmacy != domain.PharmacyLifeFile || chosen.Carrier != domain.AdditivePyridoxineB6 {
			t.Fatalf("want LifeFile/B6, got %+v ok=%v", chosen, ok)
		}
		if len(alts) != 1 || alts[0].Pharmacy != domain.PharmacyPartnerB {
			t.Errorf("want Partner B as alternative, got %+v", alts)
		}
	})

	t.Run("preferred carrier overrides pharmacy", func(t *testing.T) {
		chosen, _, ok := ResolveFormulation(semaForms(), "TX", nil, ptr(domain.AdditiveGlycine))
		if !ok || chosen.Pharmacy != domain.PharmacyPartnerB || chosen.Carrier != domain.AdditiveGlycine {
			t.Fatalf("want Partner B/Glycine, got %+v ok=%v", chosen, ok)
		}
	})

	t.Run("coverage excludes primary, backup becomes default", func(t *testing.T) {
		coverage := map[domain.Pharmacy][]string{
			domain.PharmacyLifeFile: {"TX"},
			domain.PharmacyPartnerB:   {"CA"},
		}
		chosen, alts, ok := ResolveFormulation(semaForms(), "CA", coverage, nil)
		if !ok || chosen.Pharmacy != domain.PharmacyPartnerB {
			t.Fatalf("want Partner B for CA, got %+v ok=%v", chosen, ok)
		}
		if len(alts) != 0 {
			t.Errorf("want no alternatives, got %+v", alts)
		}
	})

	t.Run("no pharmacy serves the state", func(t *testing.T) {
		coverage := map[domain.Pharmacy][]string{
			domain.PharmacyLifeFile: {"TX"},
			domain.PharmacyPartnerB:   {"TX"},
		}
		_, _, ok := ResolveFormulation(semaForms(), "CA", coverage, nil)
		if ok {
			t.Error("want ok=false when no pharmacy serves the state")
		}
	})

	t.Run("preferred carrier ignored when it does not serve the state", func(t *testing.T) {
		// Patient wants Glycine, but Partner B does not ship to their state — fall
		// back to the only eligible formulation (LifeFile/B6).
		coverage := map[domain.Pharmacy][]string{
			domain.PharmacyLifeFile: {"TX"},
			domain.PharmacyPartnerB:   {"CA"},
		}
		chosen, _, ok := ResolveFormulation(semaForms(), "TX", coverage, ptr(domain.AdditiveGlycine))
		if !ok || chosen.Pharmacy != domain.PharmacyLifeFile {
			t.Fatalf("want fallback to LifeFile, got %+v ok=%v", chosen, ok)
		}
	})
}
