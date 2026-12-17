-- Expand the prescription e-signature from a bare hash into a full record: the
-- content hash (tamper-evidence), the attestation the physician agreed to, and
-- the signed-at timestamp. Physician identity is already on the row (physician_id
-- + physician_npi snapshot). A prescription only ever exists post-approval, so
-- all three are NOT NULL. Safe: no prescriptions exist until the approve flow.

ALTER TABLE prescriptions RENAME COLUMN esign_hash TO esign_content_hash;

ALTER TABLE prescriptions
    ADD COLUMN esign_attestation TEXT NOT NULL,
    ADD COLUMN esign_signed_at TIMESTAMPTZ NOT NULL;

ALTER TABLE prescriptions ALTER COLUMN esign_content_hash SET NOT NULL;
