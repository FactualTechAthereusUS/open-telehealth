-- Patient <-> physician secure messaging (v1). The patient IS the thread key:
-- one thread per patient, and the physician is the case's assigned_physician_id
-- (so there is no separate conversations table). kind='note' is a physician-authored
-- treatment note that also surfaces on the patient's case detail. attachments is a
-- JSONB array of S3 file objects (no separate attachments table for v1).
CREATE TABLE messages (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    patient_id     UUID NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    sender_user_id UUID NOT NULL REFERENCES users(id),
    sender_role    VARCHAR(20) NOT NULL,
    kind           VARCHAR(10) NOT NULL DEFAULT 'text',
    body           TEXT,
    attachments    JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_read        BOOLEAN NOT NULL DEFAULT FALSE,
    read_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT messages_kind_check CHECK (kind IN ('text', 'note')),
    CONSTRAINT messages_sender_role_check CHECK (sender_role IN ('patient', 'physician'))
);

-- Thread load (last ~100, newest first then reversed in-app) + unread count + notes list.
CREATE INDEX idx_messages_patient_created ON messages(patient_id, created_at DESC);
CREATE INDEX idx_messages_unread ON messages(patient_id) WHERE is_read = FALSE;
CREATE INDEX idx_messages_notes ON messages(patient_id, created_at DESC) WHERE kind = 'note';
