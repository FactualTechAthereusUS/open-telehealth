CREATE TABLE intakes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    patient_id UUID NOT NULL REFERENCES patients(id) ON DELETE CASCADE,

    -- Anthropometrics (drive BMI eligibility). NUMERIC per DECIMAL house style.
    height_in NUMERIC(5, 2) NOT NULL,
    weight_lb NUMERIC(6, 2) NOT NULL,
    bmi NUMERIC(5, 2) NOT NULL,

    -- Red-flag contraindications (structured). mtc/men2 are 3-valued: "unknown"
    -- is clinically meaningful and must not silently clear the flag.
    mtc_history VARCHAR(10) NOT NULL DEFAULT 'no',
    men2_history VARCHAR(10) NOT NULL DEFAULT 'no',
    hypersensitivity_glp1 BOOLEAN NOT NULL DEFAULT FALSE,
    hypersensitivity_substance TEXT,
    pregnant_or_breastfeeding BOOLEAN NOT NULL DEFAULT FALSE,
    trying_to_conceive BOOLEAN NOT NULL DEFAULT FALSE,
    active_pancreatitis BOOLEAN NOT NULL DEFAULT FALSE,
    type1_diabetes BOOLEAN NOT NULL DEFAULT FALSE,
    dka_history BOOLEAN NOT NULL DEFAULT FALSE,

    -- Yellow-flag / physician discretion.
    pancreatitis_history BOOLEAN NOT NULL DEFAULT FALSE,

    -- BMI 27-29.9 eligibility gate (structured checkboxes on the intake form):
    -- high_cholesterol | high_blood_pressure | pcos | type2_diabetes
    comorbidities TEXT[] NOT NULL DEFAULT '{}',

    -- Prior/current GLP-1 use (yellow: dose-match / stacking).
    glp1_use BOOLEAN NOT NULL DEFAULT FALSE,
    glp1_last_injection_date DATE,
    glp1_months_on_therapy INT,
    glp1_medication_name TEXT,

    -- Clinical history collected as free text on the intake form. Physician reads
    -- these; carrier-allergy and drug-interaction yellow checks stay manual.
    current_medications TEXT,
    allergies TEXT,
    medical_conditions TEXT,
    past_surgeries TEXT,

    -- Full raw form + schema version for forward-compatible answer storage.
    answers JSONB NOT NULL DEFAULT '{}',
    schema_version INT NOT NULL DEFAULT 1,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT intakes_mtc_history_check CHECK (mtc_history IN ('yes', 'no', 'unknown')),
    CONSTRAINT intakes_men2_history_check CHECK (men2_history IN ('yes', 'no', 'unknown'))
);

CREATE INDEX idx_intakes_patient_id ON intakes(patient_id);

CREATE TRIGGER trigger_intakes_updated_at
    BEFORE UPDATE ON intakes
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
