CREATE TABLE check_ins (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    patient_id UUID NOT NULL REFERENCES patients(id) ON DELETE CASCADE,

    -- 1st, 2nd, 3rd… 90-day check-in for this patient (rolling per-patient clock).
    cycle_index INT NOT NULL,
    schema_version INT NOT NULL DEFAULT 1,

    -- Self-describing answers: [{key, question, type, answer}]. The question text is
    -- snapshotted alongside each answer so a historical check-in stays interpretable
    -- even after the code-defined schema changes — it's a medical record.
    answers JSONB NOT NULL DEFAULT '[]',

    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    -- End of this 90-day cycle: the box gate. A due-but-unfilled check-in blocks the next box.
    due_at TIMESTAMPTZ NOT NULL,

    -- The continuation-review case spawned when the patient submits (null until then).
    case_id UUID REFERENCES cases(id) ON DELETE SET NULL,
    submitted_at TIMESTAMPTZ,

    reviewed_by UUID REFERENCES physicians(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT check_ins_status_check CHECK (status IN ('pending', 'submitted', 'reviewed'))
);

CREATE INDEX idx_check_ins_patient_id ON check_ins(patient_id);
CREATE INDEX idx_check_ins_status ON check_ins(status);
CREATE INDEX idx_check_ins_due_at ON check_ins(due_at);

-- At most one OPEN (not-yet-reviewed) check-in per patient. Makes the ticker worker's
-- "insert a pending row only when none is open" idempotent under races, and encodes
-- the model: one 90-day check-in cycle in flight at a time.
CREATE UNIQUE INDEX idx_check_ins_one_open_per_patient
    ON check_ins(patient_id)
    WHERE status IN ('pending', 'submitted');

CREATE TRIGGER trigger_check_ins_updated_at
    BEFORE UPDATE ON check_ins
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
