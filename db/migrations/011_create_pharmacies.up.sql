-- Partner pharmacies + the states each is licensed to ship to. The routing
-- resolver (internal/prescribing) reads this coverage to pick which pharmacy
-- fills a given patient's Rx, and the additive is bound to the filling pharmacy.
--
-- Coverage is stored as a POSITIVE served-states list (one row per served
-- state), mirroring physician_licenses, because that is what the resolver
-- consumes. The source data was given as EXCLUSIONS; the served lists below are
-- derived from the jurisdiction universe (50 states + DC) minus each pharmacy's
-- excluded states:
--   LifeFile — excluded (15): CA VA WA NV AR IN MI AL WV NC SC MA CT MD NJ  → serves 36 (incl DC)
--   Partner B    — excluded (4):  AR IN MN SC                                    → serves 46 (states only, no DC)
--   Partner C  — excluded (4):  CA MA AL AR (sterile/injectable)               → serves 46 (states only, no DC)
-- DC is served only by LifeFile (the primary for both products), so backup
-- coverage of DC is moot for current routing.

CREATE TABLE pharmacies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(30) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    integration VARCHAR(30) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT pharmacies_integration_check CHECK (integration IN ('lifefile', 'partner_c_api')),
    CONSTRAINT pharmacies_status_check CHECK (status IN ('active', 'inactive'))
);

CREATE TRIGGER trigger_pharmacies_updated_at
    BEFORE UPDATE ON pharmacies
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE pharmacy_states (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pharmacy_id UUID NOT NULL REFERENCES pharmacies(id) ON DELETE CASCADE,
    state VARCHAR(2) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT pharmacy_states_pharmacy_state_unique UNIQUE (pharmacy_id, state)
);

CREATE INDEX idx_pharmacy_states_pharmacy_id ON pharmacy_states(pharmacy_id);
CREATE INDEX idx_pharmacy_states_state ON pharmacy_states(state);

-- Additive/carrier is NOT stored on the pharmacy — it is per-formulation (see the
-- formulations catalog), so only confirmed LifeFile additives are recorded. The
-- carrier for Partner B / Partner C is added to the catalog when confirmed.
INSERT INTO pharmacies (code, name, integration) VALUES
    ('lifefile',   'Partner Pharmacy A',     'lifefile'),
    ('partner_b',  'Partner Pharmacy B',     'lifefile'),
    ('partner_c',  'Partner Pharmacy C',     'partner_c_api');

-- LifeFile — 36 served states (50 + DC, minus the 15 excluded).
INSERT INTO pharmacy_states (pharmacy_id, state)
SELECT p.id, s.state
FROM pharmacies p, (VALUES
    ('AK'),('AZ'),('CO'),('DE'),('FL'),('GA'),('HI'),('ID'),('IL'),('IA'),
    ('KS'),('KY'),('LA'),('ME'),('MN'),('MS'),('MO'),('MT'),('NE'),('NH'),
    ('NM'),('NY'),('ND'),('OH'),('OK'),('OR'),('PA'),('RI'),('SD'),('TN'),
    ('TX'),('UT'),('VT'),('WI'),('WY'),('DC')
) AS s(state)
WHERE p.code = 'lifefile';

-- Partner B — 46 served states (50 states, minus AR IN MN SC).
INSERT INTO pharmacy_states (pharmacy_id, state)
SELECT p.id, s.state
FROM pharmacies p, (VALUES
    ('AL'),('AK'),('AZ'),('CA'),('CO'),('CT'),('DE'),('FL'),('GA'),('HI'),
    ('ID'),('IL'),('IA'),('KS'),('KY'),('LA'),('ME'),('MD'),('MA'),('MI'),
    ('MS'),('MO'),('MT'),('NE'),('NV'),('NH'),('NJ'),('NM'),('NY'),('NC'),
    ('ND'),('OH'),('OK'),('OR'),('PA'),('RI'),('SD'),('TN'),('TX'),('UT'),
    ('VT'),('VA'),('WA'),('WV'),('WI'),('WY')
) AS s(state)
WHERE p.code = 'partner_b';

-- Partner C — 46 served states, sterile/injectable (50 states, minus CA MA AL AR).
INSERT INTO pharmacy_states (pharmacy_id, state)
SELECT p.id, s.state
FROM pharmacies p, (VALUES
    ('AK'),('AZ'),('CO'),('CT'),('DE'),('FL'),('GA'),('HI'),('ID'),('IL'),
    ('IN'),('IA'),('KS'),('KY'),('LA'),('ME'),('MD'),('MI'),('MN'),('MS'),
    ('MO'),('MT'),('NE'),('NV'),('NH'),('NJ'),('NM'),('NY'),('NC'),('ND'),
    ('OH'),('OK'),('OR'),('PA'),('RI'),('SC'),('SD'),('TN'),('TX'),('UT'),
    ('VT'),('VA'),('WA'),('WV'),('WI'),('WY')
) AS s(state)
WHERE p.code = 'partner_c';
