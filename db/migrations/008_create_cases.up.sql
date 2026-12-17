CREATE TABLE cases (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    patient_id UUID NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    intake_id UUID REFERENCES intakes(id) ON DELETE SET NULL,

    type VARCHAR(20) NOT NULL DEFAULT 'new',
    status VARCHAR(30) NOT NULL DEFAULT 'pending',
    assigned_state VARCHAR(2) NOT NULL,

    product VARCHAR(30) NOT NULL,
    plan VARCHAR(20) NOT NULL,

    -- Safety-flag engine stamps these at case creation; snapshot is frozen.
    flag_status VARCHAR(10) NOT NULL DEFAULT 'none',
    flag_snapshot JSONB NOT NULL DEFAULT '{}',

    reviewed_by UUID REFERENCES physicians(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,
    decision VARCHAR(20),
    -- reject_reason_code is validated at the app layer (domain constants); the
    -- code list is still pending medical-director sign-off and will change.
    reject_reason_code VARCHAR(50),
    reject_reason_text TEXT,
    physician_note TEXT,

    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT cases_type_check CHECK (type IN ('new', 'refill')),
    CONSTRAINT cases_status_check CHECK (status IN ('pending', 'awaiting_info', 'awaiting_patient_response', 'approved', 'rejected', 'completed')),
    CONSTRAINT cases_product_check CHECK (product IN ('sema_injectable', 'tirz_injectable')),
    CONSTRAINT cases_plan_check CHECK (plan IN ('monthly', 'three_month', 'six_month', 'twelve_month')),
    CONSTRAINT cases_flag_status_check CHECK (flag_status IN ('none', 'red', 'yellow')),
    CONSTRAINT cases_decision_check CHECK (decision IS NULL OR decision IN ('approved', 'rejected', 'request_info'))
);

CREATE INDEX idx_cases_status ON cases(status);
CREATE INDEX idx_cases_assigned_state ON cases(assigned_state);
CREATE INDEX idx_cases_flag_status ON cases(flag_status);
CREATE INDEX idx_cases_reviewed_by ON cases(reviewed_by);
CREATE INDEX idx_cases_patient_id ON cases(patient_id);

CREATE TRIGGER trigger_cases_updated_at
    BEFORE UPDATE ON cases
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
