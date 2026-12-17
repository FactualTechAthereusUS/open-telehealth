package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// TriState models yes/no/unknown answers where "unknown" must not silently
// clear a safety flag (MTC/MEN2 history).
type TriState string

const (
	TriStateYes     TriState = "yes"
	TriStateNo      TriState = "no"
	TriStateUnknown TriState = "unknown"
)

// Comorbidities that qualify a patient for GLP-1 at BMI 27–29.9.
const (
	ComorbidityHighCholesterol   = "high_cholesterol"
	ComorbidityHighBloodPressure = "high_blood_pressure"
	ComorbidityPCOS              = "pcos"
	ComorbidityType2Diabetes     = "type2_diabetes"
)

type Intake struct {
	ID        uuid.UUID `json:"id"`
	PatientID uuid.UUID `json:"patient_id"`

	HeightIn float64 `json:"height_in"`
	WeightLb float64 `json:"weight_lb"`
	BMI      float64 `json:"bmi"`

	MTCHistory  TriState `json:"mtc_history"`
	MEN2History TriState `json:"men2_history"`

	HypersensitivityGLP1      bool    `json:"hypersensitivity_glp1"`
	HypersensitivitySubstance *string `json:"hypersensitivity_substance,omitempty"`
	PregnantOrBreastfeeding   bool    `json:"pregnant_or_breastfeeding"`
	TryingToConceive          bool    `json:"trying_to_conceive"`
	ActivePancreatitis        bool    `json:"active_pancreatitis"`
	Type1Diabetes             bool    `json:"type1_diabetes"`
	DKAHistory                bool    `json:"dka_history"`
	PancreatitisHistory       bool    `json:"pancreatitis_history"`

	Comorbidities []string `json:"comorbidities"`

	GLP1Use               bool       `json:"glp1_use"`
	GLP1LastInjectionDate *time.Time `json:"glp1_last_injection_date,omitempty"`
	GLP1MonthsOnTherapy   *int       `json:"glp1_months_on_therapy,omitempty"`
	GLP1MedicationName    *string    `json:"glp1_medication_name,omitempty"`

	CurrentMedications *string `json:"current_medications,omitempty"`
	Allergies          *string `json:"allergies,omitempty"`
	MedicalConditions  *string `json:"medical_conditions,omitempty"`
	PastSurgeries      *string `json:"past_surgeries,omitempty"`

	Answers       json.RawMessage `json:"answers"`
	SchemaVersion int             `json:"schema_version"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
