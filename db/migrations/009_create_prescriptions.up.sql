CREATE TABLE prescriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id UUID NOT NULL UNIQUE REFERENCES cases(id) ON DELETE CASCADE,
    patient_id UUID NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    physician_id UUID NOT NULL REFERENCES physicians(id) ON DELETE RESTRICT,

    molecule VARCHAR(20) NOT NULL,
    form VARCHAR(20) NOT NULL DEFAULT 'injectable',
    strength VARCHAR(30) NOT NULL,
    carrier VARCHAR(30) NOT NULL,

    sig TEXT NOT NULL,
    quantity INT NOT NULL,
    days_supply INT NOT NULL,
    refills INT NOT NULL DEFAULT 0,

    pharmacy VARCHAR(20) NOT NULL,
    pharmacy_product_id VARCHAR(50),

    -- Snapshot of the prescribing physician's identifiers at approval time.
    physician_npi VARCHAR(20) NOT NULL,
    physician_dea VARCHAR(20),

    esign_hash TEXT,
    -- Pharmacy transmission is stubbed for launch; status tracks the eventual send.
    transmission_status VARCHAR(20) NOT NULL DEFAULT 'pending',
    transmitted_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT prescriptions_molecule_check CHECK (molecule IN ('semaglutide', 'tirzepatide')),
    CONSTRAINT prescriptions_form_check CHECK (form IN ('injectable')),
    CONSTRAINT prescriptions_pharmacy_check CHECK (pharmacy IN ('lifefile', 'partner_b', 'partner_c')),
    CONSTRAINT prescriptions_transmission_status_check CHECK (transmission_status IN ('pending', 'sent', 'confirmed', 'failed'))
);

CREATE INDEX idx_prescriptions_case_id ON prescriptions(case_id);
CREATE INDEX idx_prescriptions_patient_id ON prescriptions(patient_id);
CREATE INDEX idx_prescriptions_physician_id ON prescriptions(physician_id);

CREATE TRIGGER trigger_prescriptions_updated_at
    BEFORE UPDATE ON prescriptions
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
