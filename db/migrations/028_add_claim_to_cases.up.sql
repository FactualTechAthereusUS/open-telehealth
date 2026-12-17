-- Sticky-claim: the first licensed physician to open a case claims it, so two doctors can't
-- decide the same case. assigned_physician_id is the owner; claimed_at when it was claimed.
-- (Sticky-for-refills routing to the prior doctor comes in a later phase.)
ALTER TABLE cases
    ADD COLUMN assigned_physician_id UUID REFERENCES physicians(id) ON DELETE SET NULL,
    ADD COLUMN claimed_at TIMESTAMPTZ;

CREATE INDEX idx_cases_assigned_physician_id ON cases(assigned_physician_id);
