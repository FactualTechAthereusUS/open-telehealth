ALTER TABLE prescriptions DROP COLUMN IF EXISTS esign_attestation;
ALTER TABLE prescriptions DROP COLUMN IF EXISTS esign_signed_at;
ALTER TABLE prescriptions RENAME COLUMN esign_content_hash TO esign_hash;
