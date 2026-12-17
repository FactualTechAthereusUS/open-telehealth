package intake

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/patients"

	"github.com/google/uuid"
)

// answers is the subset of the frontend intake form (stored verbatim in
// intakes.answers as camelCase JSON) that the GLP-1 clinical mapping reads. Every
// field is optional at the JSON level — completeness is validated at submit.
type answers struct {
	Product string `json:"product"`

	HeightFt      flexFloat `json:"heightFt"`
	HeightIn      flexFloat `json:"heightIn"`
	WeightLbs     flexFloat `json:"weightLbs"`
	GoalWeightLbs flexFloat `json:"goalWeightLbs"`

	SexAtBirth string `json:"sexAtBirth"`
	Dob        string `json:"dob"`
	State      string `json:"state"`

	GLP1Contra           []string  `json:"glp1Contra"`
	GLP1Hypersensitivity *string   `json:"glp1Hypersensitivity"`
	WeightConditions     []string  `json:"weightConditions"`
	PancreatitisSet      []string  `json:"pancreatitisSet"`
	PregnancySet         []string  `json:"pregnancySet"`
	PriorGLP1            flexBool  `json:"priorGlp1"`
	LastInjectionDate    string    `json:"lastInjectionDate"`
	MonthsOnGLP1         flexFloat `json:"monthsOnGlp1"`

	OtherConditions    *string `json:"otherConditions"`
	PastSurgeries      *string `json:"pastSurgeries"`
	CurrentMedications *string `json:"currentMedications"`
	Allergies          *string `json:"allergies"`

	// Identity (collected on the account step; used at checkout to create the account).
	FirstName string  `json:"firstName"`
	LastName  string  `json:"lastName"`
	Email     string  `json:"email"`
	Phone     *string `json:"phone"`
}

// identity is the patient-account data extracted from the answers at checkout.
type identity struct {
	FirstName   string
	LastName    string
	Email       string
	Phone       *string
	DateOfBirth time.Time
	SexAtBirth  string
	State       string
}

func parseAnswers(raw json.RawMessage) (*answers, error) {
	var a answers
	if len(raw) == 0 {
		return &a, nil
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// toPromoteParams maps the collected GLP-1 answers to the structured intake
// columns the flag engine reads. MTC/MEN2 are yes/no only (the UI has no
// "unknown" option). BMI is recomputed server-side from height + weight.
func (a *answers) toPromoteParams(intakeID uuid.UUID) patients.PromoteIntakeParams {
	totalIn := a.HeightFt.value()*12 + a.HeightIn.value()
	weight := a.WeightLbs.value()
	bmi := 0.0
	if totalIn > 0 && weight > 0 {
		bmi = math.Round((703*weight/(totalIn*totalIn))*10) / 10
	}

	tri := func(has bool) domain.TriState {
		if has {
			return domain.TriStateYes
		}
		return domain.TriStateNo
	}

	p := patients.PromoteIntakeParams{
		IntakeID:                  intakeID,
		HeightIn:                  totalIn,
		WeightLb:                  weight,
		BMI:                       bmi,
		MTCHistory:                tri(contains(a.GLP1Contra, "mtc")),
		MEN2History:               tri(contains(a.GLP1Contra, "men2")),
		HypersensitivityGLP1:      contains(a.GLP1Contra, "hypersensitivity"),
		HypersensitivitySubstance: a.GLP1Hypersensitivity,
		PregnantOrBreastfeeding:   contains(a.PregnancySet, "pregnant") || contains(a.PregnancySet, "breastfeeding"),
		TryingToConceive:          contains(a.PregnancySet, "trying"),
		ActivePancreatitis:        contains(a.PancreatitisSet, "pancreatitis_active"),
		Type1Diabetes:             contains(a.PancreatitisSet, "type1_diabetes"),
		DKAHistory:                contains(a.PancreatitisSet, "dka"),
		PancreatitisHistory:       contains(a.PancreatitisSet, "pancreatitis_past"),
		Comorbidities:             mapComorbidities(a.WeightConditions),
		GLP1Use:                   a.PriorGLP1.value(),
		CurrentMedications:        a.CurrentMedications,
		Allergies:                 a.Allergies,
		MedicalConditions:         a.OtherConditions,
		PastSurgeries:             a.PastSurgeries,
	}

	if a.PriorGLP1.value() {
		if d, ok := parseDate(a.LastInjectionDate); ok {
			p.GLP1LastInjectionDate = &d
		}
		if m := int(a.MonthsOnGLP1.value()); m > 0 {
			p.GLP1MonthsOnTherapy = &m
		}
	}
	return p
}

// toIdentity extracts the patient-account fields. Returns false if the required
// identity is incomplete (missing name/email/dob/sex/state).
func (a *answers) toIdentity() (identity, bool) {
	dob, ok := parseDate(a.Dob)
	sex := strings.ToLower(strings.TrimSpace(a.SexAtBirth))
	state := stateCode(a.State)
	if !ok || a.FirstName == "" || a.LastName == "" || a.Email == "" || sex == "" || state == "" {
		return identity{}, false
	}
	return identity{
		FirstName:   a.FirstName,
		LastName:    a.LastName,
		Email:       strings.TrimSpace(a.Email),
		Phone:       a.Phone,
		DateOfBirth: dob,
		SexAtBirth:  sex,
		State:       state,
	}, true
}

// mapComorbidities converts the weight-condition slugs to the domain comorbidity
// constants the BMI eligibility rule recognises. The UI's "diabetes" maps to
// type2_diabetes; "none" is dropped.
func mapComorbidities(conds []string) []string {
	out := make([]string, 0, len(conds))
	for _, c := range conds {
		switch c {
		case "high_cholesterol":
			out = append(out, domain.ComorbidityHighCholesterol)
		case "high_blood_pressure":
			out = append(out, domain.ComorbidityHighBloodPressure)
		case "pcos":
			out = append(out, domain.ComorbidityPCOS)
		case "diabetes", "type2_diabetes":
			out = append(out, domain.ComorbidityType2Diabetes)
		}
	}
	return out
}

// stateCode normalises the intake's `state` answer to a 2-letter USPS code. The
// frontend stores the full state name (e.g. "Texas"); a raw 2-letter code is also
// accepted. Returns "" when unrecognised.
func stateCode(s string) string {
	s = strings.TrimSpace(s)
	if len(s) == 2 {
		return strings.ToUpper(s)
	}
	if code, ok := stateNameToCode[strings.ToLower(s)]; ok {
		return code
	}
	return ""
}

var stateNameToCode = map[string]string{
	"alabama": "AL", "alaska": "AK", "arizona": "AZ", "arkansas": "AR", "california": "CA",
	"colorado": "CO", "connecticut": "CT", "delaware": "DE", "district of columbia": "DC",
	"florida": "FL", "georgia": "GA", "hawaii": "HI", "idaho": "ID", "illinois": "IL",
	"indiana": "IN", "iowa": "IA", "kansas": "KS", "kentucky": "KY", "louisiana": "LA",
	"maine": "ME", "maryland": "MD", "massachusetts": "MA", "michigan": "MI", "minnesota": "MN",
	"mississippi": "MS", "missouri": "MO", "montana": "MT", "nebraska": "NE", "nevada": "NV",
	"new hampshire": "NH", "new jersey": "NJ", "new mexico": "NM", "new york": "NY",
	"north carolina": "NC", "north dakota": "ND", "ohio": "OH", "oklahoma": "OK", "oregon": "OR",
	"pennsylvania": "PA", "rhode island": "RI", "south carolina": "SC", "south dakota": "SD",
	"tennessee": "TN", "texas": "TX", "utah": "UT", "vermont": "VT", "virginia": "VA",
	"washington": "WA", "west virginia": "WV", "wisconsin": "WI", "wyoming": "WY",
}

func contains(xs []string, target string) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
}

func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02T15:04:05.000Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// flexFloat accepts a JSON number OR a numeric string (RHF stores some numeric
// fields as strings until validation) and yields 0 when absent/unparseable.
type flexFloat struct{ v float64 }

func (f flexFloat) value() float64 { return f.v }

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == `""` || s == "" {
		return nil
	}
	s = strings.Trim(s, `"`)
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil // tolerate garbage as 0
	}
	f.v = n
	return nil
}

// flexBool accepts a JSON bool OR "true"/"false" string; anything else is false.
type flexBool struct{ v bool }

func (f flexBool) value() bool { return f.v }

func (f *flexBool) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	f.v = s == "true"
	return nil
}
