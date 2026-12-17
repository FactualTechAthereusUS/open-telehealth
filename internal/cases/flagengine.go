package cases

import (
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// Flag is a single safety flag raised by the engine.
type Flag struct {
	Level      domain.FlagStatus       `json:"level"`
	Code       string                  `json:"code"`
	Summary    string                  `json:"summary"`
	RejectCode domain.RejectReasonCode `json:"reject_code,omitempty"`
}

// FlagResult is the engine's verdict, frozen onto a case as flag_snapshot.
type FlagResult struct {
	Status domain.FlagStatus `json:"status"`
	Flags  []Flag            `json:"flags"`
}

// EvalInput is everything the engine needs. It is intentionally self-contained:
// the engine reads no database and no wall clock — the caller supplies the
// patient's age and the set of served states so the function stays pure.
type EvalInput struct {
	Intake       *domain.Intake
	PatientState string
	AgeYears     int
	// ServedStates is the set of states with an active licensed physician.
	// Nil skips the state-not-served check (e.g. when checked elsewhere).
	ServedStates map[string]bool
}

var qualifyingComorbidities = map[string]bool{
	domain.ComorbidityHighCholesterol:   true,
	domain.ComorbidityHighBloodPressure: true,
	domain.ComorbidityPCOS:              true,
	domain.ComorbidityType2Diabetes:     true,
}

// Evaluate runs the safety rules and returns the verdict. It never decides the
// case — only a licensed physician approves or rejects. Reds carry a pre-filled
// reject code for the review screen.
func Evaluate(in EvalInput) FlagResult {
	var flags []Flag
	intake := in.Intake

	// --- Administrative red flags ---
	if in.AgeYears < 18 {
		flags = append(flags, Flag{domain.FlagStatusRed, "under_18", "Patient under 18", domain.RejectOther})
	}
	if in.ServedStates != nil && !in.ServedStates[in.PatientState] {
		flags = append(flags, Flag{domain.FlagStatusRed, "state_not_served", "State not served: " + in.PatientState, domain.RejectStateNotServed})
	}

	// --- Absolute contraindications (red) ---
	if intake.MTCHistory == domain.TriStateYes || intake.MEN2History == domain.TriStateYes {
		flags = append(flags, Flag{domain.FlagStatusRed, "mtc_men2_history", "MTC/MEN2 history", domain.RejectContraindicationMTCMEN2})
	}
	if intake.HypersensitivityGLP1 {
		flags = append(flags, Flag{domain.FlagStatusRed, "hypersensitivity", "Hypersensitivity to drug/carrier", domain.RejectContraindicationHypersensitivity})
	}
	if intake.PregnantOrBreastfeeding || intake.TryingToConceive {
		flags = append(flags, Flag{domain.FlagStatusRed, "pregnancy", "Pregnant / breastfeeding / trying to conceive", domain.RejectContraindicationPregnancy})
	}
	if intake.ActivePancreatitis {
		flags = append(flags, Flag{domain.FlagStatusRed, "active_pancreatitis", "Active pancreatitis", domain.RejectContraindicationPancreatitis})
	}
	if intake.Type1Diabetes || intake.DKAHistory {
		flags = append(flags, Flag{domain.FlagStatusRed, "type1_dka", "Type 1 diabetes / DKA", domain.RejectContraindicationType1Diabetes})
	}
	if f := evaluateBMI(intake); f != nil {
		flags = append(flags, *f)
	}

	// --- Physician discretion (yellow) ---
	if intake.MTCHistory == domain.TriStateUnknown || intake.MEN2History == domain.TriStateUnknown {
		flags = append(flags, Flag{Level: domain.FlagStatusYellow, Code: "mtc_men2_unknown", Summary: "MTC/MEN2 history unknown — clarify"})
	}
	if intake.PancreatitisHistory {
		flags = append(flags, Flag{Level: domain.FlagStatusYellow, Code: "pancreatitis_history", Summary: "History of pancreatitis (resolved)"})
	}
	if intake.GLP1Use {
		flags = append(flags, Flag{Level: domain.FlagStatusYellow, Code: "prior_glp1", Summary: "Prior/current GLP-1 use — match dose"})
	}

	return FlagResult{Status: overallStatus(flags), Flags: flags}
}

// evaluateBMI returns a red flag if the patient fails GLP-1 BMI eligibility:
// eligible at BMI >= 30, or 27-29.9 with a qualifying weight-related comorbidity.
func evaluateBMI(in *domain.Intake) *Flag {
	switch {
	case in.BMI >= 30:
		return nil
	case in.BMI >= 27:
		if hasQualifyingComorbidity(in.Comorbidities) {
			return nil
		}
		return &Flag{domain.FlagStatusRed, "bmi_below_threshold", "BMI 27-30, no qualifying comorbidity", domain.RejectBMIBelowThreshold}
	default:
		return &Flag{domain.FlagStatusRed, "bmi_below_threshold", "BMI below 27", domain.RejectBMIBelowThreshold}
	}
}

func hasQualifyingComorbidity(c []string) bool {
	for _, x := range c {
		if qualifyingComorbidities[x] {
			return true
		}
	}
	return false
}

func overallStatus(flags []Flag) domain.FlagStatus {
	status := domain.FlagStatusNone
	for _, f := range flags {
		if f.Level == domain.FlagStatusRed {
			return domain.FlagStatusRed
		}
		if f.Level == domain.FlagStatusYellow {
			status = domain.FlagStatusYellow
		}
	}
	return status
}
