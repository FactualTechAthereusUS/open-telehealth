-- The structured dose choice (a key into the dosing playbook) the physician confirmed at
-- approval. Drives refill continuity and keeps the directions/sig text consistent with the option.
ALTER TABLE prescriptions ADD COLUMN dose_option VARCHAR(50);
