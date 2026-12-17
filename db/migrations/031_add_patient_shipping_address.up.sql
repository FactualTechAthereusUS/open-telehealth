-- Capture the full shipping address at checkout. Only ship_state existed before;
-- the pharmacy send needs street/city/zip. Existing rows backfill to '' (empty).
ALTER TABLE patients
    ADD COLUMN ship_street VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN ship_apt    VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN ship_city   VARCHAR(120) NOT NULL DEFAULT '',
    ADD COLUMN ship_zip    VARCHAR(10)  NOT NULL DEFAULT '';
