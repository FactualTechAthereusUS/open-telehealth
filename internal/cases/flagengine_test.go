package cases

import (
	"sort"
	"testing"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// baseIntake is an all-clear intake: BMI 32, no contraindications. Tests mutate
// a copy to isolate a single rule.
func baseIntake() *domain.Intake {
	return &domain.Intake{
		BMI:         32,
		MTCHistory:  domain.TriStateNo,
		MEN2History: domain.TriStateNo,
	}
}

func baseInput() EvalInput {
	return EvalInput{
		Intake:       baseIntake(),
		PatientState: "TX",
		AgeYears:     35,
		ServedStates: map[string]bool{"TX": true},
	}
}

func codes(r FlagResult) []string {
	out := make([]string, 0, len(r.Flags))
	for _, f := range r.Flags {
		out = append(out, f.Code)
	}
	sort.Strings(out)
	return out
}

func equalCodes(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestEvaluate(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(in *EvalInput)
		wantStatus domain.FlagStatus
		wantCodes  []string
	}{
		{"clean", func(in *EvalInput) {}, domain.FlagStatusNone, []string{}},

		// BMI eligibility
		{"bmi 28 no comorbidity", func(in *EvalInput) { in.Intake.BMI = 28 }, domain.FlagStatusRed, []string{"bmi_below_threshold"}},
		{"bmi 28 with comorbidity", func(in *EvalInput) {
			in.Intake.BMI = 28
			in.Intake.Comorbidities = []string{domain.ComorbidityHighBloodPressure}
		}, domain.FlagStatusNone, []string{}},
		{"bmi 26", func(in *EvalInput) { in.Intake.BMI = 26 }, domain.FlagStatusRed, []string{"bmi_below_threshold"}},
		{"bmi exactly 30", func(in *EvalInput) { in.Intake.BMI = 30 }, domain.FlagStatusNone, []string{}},
		{"bmi exactly 27 no comorbidity", func(in *EvalInput) { in.Intake.BMI = 27 }, domain.FlagStatusRed, []string{"bmi_below_threshold"}},
		{"bmi 27 with pcos", func(in *EvalInput) {
			in.Intake.BMI = 27
			in.Intake.Comorbidities = []string{domain.ComorbidityPCOS}
		}, domain.FlagStatusNone, []string{}},

		// Absolute contraindications (red)
		{"mtc yes", func(in *EvalInput) { in.Intake.MTCHistory = domain.TriStateYes }, domain.FlagStatusRed, []string{"mtc_men2_history"}},
		{"men2 yes", func(in *EvalInput) { in.Intake.MEN2History = domain.TriStateYes }, domain.FlagStatusRed, []string{"mtc_men2_history"}},
		{"hypersensitivity", func(in *EvalInput) { in.Intake.HypersensitivityGLP1 = true }, domain.FlagStatusRed, []string{"hypersensitivity"}},
		{"pregnant", func(in *EvalInput) { in.Intake.PregnantOrBreastfeeding = true }, domain.FlagStatusRed, []string{"pregnancy"}},
		{"trying to conceive", func(in *EvalInput) { in.Intake.TryingToConceive = true }, domain.FlagStatusRed, []string{"pregnancy"}},
		{"active pancreatitis", func(in *EvalInput) { in.Intake.ActivePancreatitis = true }, domain.FlagStatusRed, []string{"active_pancreatitis"}},
		{"type1 diabetes", func(in *EvalInput) { in.Intake.Type1Diabetes = true }, domain.FlagStatusRed, []string{"type1_dka"}},
		{"dka history", func(in *EvalInput) { in.Intake.DKAHistory = true }, domain.FlagStatusRed, []string{"type1_dka"}},

		// Administrative (red)
		{"under 18", func(in *EvalInput) { in.AgeYears = 16 }, domain.FlagStatusRed, []string{"under_18"}},
		{"state not served", func(in *EvalInput) { in.PatientState = "CA" }, domain.FlagStatusRed, []string{"state_not_served"}},
		{"served states nil skips state check", func(in *EvalInput) {
			in.PatientState = "CA"
			in.ServedStates = nil
		}, domain.FlagStatusNone, []string{}},

		// Discretion (yellow)
		{"mtc unknown", func(in *EvalInput) { in.Intake.MTCHistory = domain.TriStateUnknown }, domain.FlagStatusYellow, []string{"mtc_men2_unknown"}},
		{"pancreatitis history", func(in *EvalInput) { in.Intake.PancreatitisHistory = true }, domain.FlagStatusYellow, []string{"pancreatitis_history"}},
		{"prior glp1", func(in *EvalInput) { in.Intake.GLP1Use = true }, domain.FlagStatusYellow, []string{"prior_glp1"}},

		// Precedence: a red alongside a yellow yields red, both flags recorded
		{"red beats yellow", func(in *EvalInput) {
			in.Intake.GLP1Use = true
			in.Intake.MTCHistory = domain.TriStateYes
		}, domain.FlagStatusRed, []string{"mtc_men2_history", "prior_glp1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := baseInput()
			tt.mutate(&in)
			got := Evaluate(in)

			if got.Status != tt.wantStatus {
				t.Errorf("status = %q, want %q", got.Status, tt.wantStatus)
			}
			want := append([]string{}, tt.wantCodes...)
			sort.Strings(want)
			if gotCodes := codes(got); !equalCodes(gotCodes, want) {
				t.Errorf("codes = %v, want %v", gotCodes, want)
			}
		})
	}
}

func TestEvaluateRedCarriesRejectCode(t *testing.T) {
	in := baseInput()
	in.Intake.BMI = 25
	got := Evaluate(in)
	if len(got.Flags) != 1 {
		t.Fatalf("expected 1 flag, got %d", len(got.Flags))
	}
	if got.Flags[0].RejectCode != domain.RejectBMIBelowThreshold {
		t.Errorf("reject code = %q, want %q", got.Flags[0].RejectCode, domain.RejectBMIBelowThreshold)
	}
}
